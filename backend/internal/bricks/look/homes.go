package look

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/STGime/laamo/backend/internal/engine"
	"github.com/STGime/laamo/backend/internal/engine/tmpl"
	"github.com/STGime/laamo/backend/internal/geo"
	"github.com/STGime/laamo/backend/internal/holidu"
	"github.com/STGime/laamo/backend/internal/osm"
	"github.com/STGime/laamo/backend/internal/queue"
)

// HomeFinder searches holiday homes around a point (holidu.Client).
type HomeFinder interface {
	Search(ctx context.Context, q holidu.Query) (holidu.Page, error)
}

// PlaceFinder looks a place up on the map (osm.Geoapify, osm.Client).
type PlaceFinder interface {
	Geocode(ctx context.Context, q, lang string) (osm.Place, error)
}

// FindHomes is the Find homes together brick (look.find_homes): holiday
// homes for several families, one each, close together and free on the same
// dates. No booking site searches for that, so it asks for each family's
// homes by themselves and puts the sets together here. Plain code does
// that, not the AI: every home, price and link is as Holidu gave it.
//
// Each card is one set: a home per family.
type FindHomes struct {
	Homes  HomeFinder
	Places PlaceFinder
}

const (
	// maxHomeCalls caps the searches one run makes; about 20 homes each.
	maxHomeCalls  = 90
	homesParallel = 4
	maxHomeAreas  = 5
	// denseSpots: where a first look found too few sets, look again right
	// around this many of its busiest spots.
	denseSpots  = 3
	maxHomeSets = 10
	// The best homes are tried first, so stopping early loses little.
	maxPerStart     = 200
	maxCombineSteps = 5000
	isoDay          = "2006-01-02"
	wideRadiusKM    = 50 // a region: as far as Holidu goes
	// inPlaceKM: a set this close to the town asked for is in it. The
	// search goes further out, and what it finds there comes after.
	inPlaceKM = 3
)

// house is one home with what it costs the family it would be for.
type house struct {
	holidu.Offer
	lat, lon float64
	link     string
}

// homeSet is one answer: homes[i] is for family i.
type homeSet struct {
	area     int
	from, to time.Time
	homes    []house
	total    int
	apartKM  float64 // between the two furthest apart
	rank     float64 // lower is better
	// awayKM: from the place asked for to the middle of the homes. outside:
	// the place is a town and these homes are in the next one.
	awayKM  float64
	outside bool
}

// better: sets in the place asked for first, then the best.
func (set homeSet) better(o homeSet) int {
	switch {
	case set.outside == o.outside:
		return cmp.Compare(set.rank, o.rank)
	case o.outside:
		return -1
	}
	return 1
}

type homeSpot struct {
	lat, lon, radius float64
}

type homeJob struct {
	area, party, page int
	from              time.Time
	spot              homeSpot
}

// homeKey: homes only go together in the same area on the same dates.
type homeKey struct {
	area int
	from string
}

func (f FindHomes) Run(ctx context.Context, rc *engine.RunContext, _ []engine.Card, cfg engine.Config) ([]engine.Card, error) {
	if f.Homes == nil || f.Places == nil {
		return nil, queue.Permanent(errors.New("finding holiday homes isn't set up"))
	}
	resolved, err := tmpl.Config(rc, rc.Brick, cfg, nil)
	if err != nil {
		return nil, err
	}
	parties, err := parseParties(resolved.String("who"))
	if err != nil {
		return nil, queue.Permanent(err)
	}
	now := time.Now()
	if rc.Now != nil {
		now = rc.Now()
	}
	if loc, err := time.LoadLocation(rc.Workspace.Timezone); err == nil {
		now = now.In(loc)
	}
	from, to, err := parseStay(resolved.String("dates"), now)
	if err != nil {
		return nil, queue.Permanent(err)
	}
	apart := cmp.Or(resolved.Float("apart_km"), 1)
	maxPrice := resolved.Int("max_price")
	want := min(max(1, cmp.Or(resolved.Int("max"), 5)), maxHomeSets, max(1, rc.Limits.MaxCards))

	names, spots, err := f.areas(ctx, rc, resolved.String("where"), cmp.Or(resolved.Float("radius_km"), 10))
	if err != nil {
		return nil, err
	}

	s := &homeSearch{finder: f.Homes, rc: rc, parties: parties, nights: nightsBetween(from, to), centres: spots,
		country: cmp.Or(geo.Country(profileText(rc, "city"), rc.Workspace.Timezone), "DE"), locale: "en-GB",
		found: map[homeKey][]map[string]house{}}
	if rc.Workspace.Locale == "de" {
		s.locale = "de-DE"
	}

	// The day asked for first, then the days around it, nearest first. The
	// day asked for gets a second and a third page while calls last.
	starts := arrivals(from, resolved.Int("flex_days"), now)
	var jobs []homeJob
	round := func(days []time.Time, page int) {
		for _, d := range days {
			for a := range spots {
				for p := range parties {
					jobs = append(jobs, homeJob{area: a, party: p, page: page, from: d, spot: spots[a]})
				}
			}
		}
	}
	round(starts[:1], 1)
	round(starts[:1], 2)
	round(starts[1:], 1)
	round(starts[:1], 3)
	// Kept back for a closer look at areas with too few sets.
	reserve := min(len(spots)*len(parties)*denseSpots, maxHomeCalls/3)
	if err := s.run(ctx, jobs, maxHomeCalls-reserve); err != nil {
		return nil, err
	}
	sets := s.sets(apart, maxPrice)
	jobs = nil
	for a := range spots {
		n := 0
		for _, set := range sets {
			if set.area == a {
				n++
			}
		}
		if n >= want {
			continue
		}
		for _, spot := range s.busiest(homeKey{a, starts[0].Format(isoDay)}, apart) {
			for p := range parties {
				jobs = append(jobs, homeJob{area: a, party: p, page: 1, from: starts[0], spot: spot})
			}
		}
	}
	if len(jobs) > 0 {
		if err := s.run(ctx, jobs, maxHomeCalls-s.calls); err != nil {
			return nil, err
		}
		sets = s.sets(apart, maxPrice)
	}
	picked := pickSets(sets, want)
	rc.Log.Info("found homes together", "areas", names, "families", len(parties), "searches", s.calls, "failed", s.failed,
		"sets", len(sets), "shown", len(picked))

	out := make([]engine.Card, 0, len(picked))
	for _, set := range picked {
		out = append(out, homeCard(set, parties, names[set.area], rc.Workspace.Locale == "de"))
	}
	return out, nil
}

func profileText(rc *engine.RunContext, key string) string {
	s, _ := rc.Profile(key)
	return s
}

// areas looks the places up on the map.
func (f FindHomes) areas(ctx context.Context, rc *engine.RunContext, where string, radius float64) ([]string, []homeSpot, error) {
	var names, unknown, tooBig []string
	var spots []homeSpot
	for _, a := range homeAreas(where) {
		if len(names) == maxHomeAreas {
			rc.Log.Warn("only the first places are searched", "max", maxHomeAreas)
			break
		}
		p, err := f.Places.Geocode(ctx, a, rc.Workspace.Locale)
		if errors.Is(err, osm.ErrNoPlace) {
			unknown = append(unknown, a)
			continue
		}
		if err != nil {
			return nil, nil, err // busy: the job retries later
		}
		if p.Type == "country" {
			tooBig = append(tooBig, a)
			continue
		}
		r := radius
		if p.Area() {
			r = wideRadiusKM
		}
		names = append(names, a)
		spots = append(spots, homeSpot{p.Lat, p.Lon, r})
	}
	switch {
	case len(names) > 0:
		if len(unknown)+len(tooBig) > 0 {
			rc.Log.Warn("places left out", "not_found", unknown, "too_big", tooBig)
		}
		return names, spots, nil
	case len(tooBig) > 0:
		return nil, nil, queue.Permanent(fmt.Errorf("“%s” is too big to search; name towns, coasts or islands", strings.Join(tooBig, ", ")))
	case len(unknown) > 0:
		return nil, nil, queue.Permanent(fmt.Errorf("couldn't find “%s” on the map; try a town nearby", strings.Join(unknown, ", ")))
	}
	return nil, nil, queue.Permanent(errors.New("say which places to search"))
}

// homeAreas splits "Blåvand, Løkken; Ystad, Sweden" into places: a comma
// separates too, unless a country follows it.
func homeAreas(where string) []string {
	var out []string
	for _, a := range geo.Areas(where) {
		for p := range strings.SplitSeq(a, ",") {
			p = strings.TrimSpace(p)
			switch {
			case p == "":
			case len(out) > 0 && strings.Contains(a, ",") && geo.IsCountry(p) && !geo.IsCountry(out[len(out)-1]):
				out[len(out)-1] += ", " + p
			default:
				out = append(out, p)
			}
		}
	}
	return out
}

// arrivals are the days to arrive on, the one asked for first.
func arrivals(from time.Time, flex int, now time.Time) []time.Time {
	out := []time.Time{from}
	today := now.Format(isoDay)
	for i := 1; i <= min(flex, 7); i++ {
		for _, d := range []time.Time{from.AddDate(0, 0, i), from.AddDate(0, 0, -i)} {
			if d.Format(isoDay) > today {
				out = append(out, d)
			}
		}
	}
	return out
}

// homeSearch makes the searches and keeps what they found.
type homeSearch struct {
	finder          HomeFinder
	rc              *engine.RunContext
	parties         []party
	nights          int
	country, locale string

	mu            sync.Mutex
	calls, failed int
	found         map[homeKey][]map[string]house // per family, by offer id
	// centres: the places asked for, by area. A second look searches around
	// other spots; how far a set is from its place is counted from here.
	centres []homeSpot
}

// run makes at most budget searches, in order, a few at a time.
func (s *homeSearch) run(ctx context.Context, jobs []homeJob, budget int) error {
	if len(jobs) > budget {
		s.rc.Log.Info("not every search is made", "searches", len(jobs), "max", budget)
		jobs = jobs[:max(0, budget)]
	}
	var wg sync.WaitGroup
	sem := make(chan struct{}, homesParallel)
	errs := make([]error, len(jobs))
	for i, j := range jobs {
		wg.Go(func() {
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				return
			}
			errs[i] = s.one(ctx, j)
		})
	}
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return err
	}
	s.calls += len(jobs)
	failed := 0
	var last error
	for _, err := range errs {
		if err != nil {
			failed++
			last = err
		}
	}
	s.failed += failed
	if failed > 0 {
		s.rc.Log.Warn("home searches failed", "failed", failed, "of", len(jobs), "err", last)
	}
	// Some answers are enough to go on with; none is not.
	if failed > 0 && failed == len(jobs) && len(s.found) == 0 {
		return fmt.Errorf("couldn't search for homes: %w", last)
	}
	return nil
}

func (s *homeSearch) one(ctx context.Context, j homeJob) error {
	p := s.parties[j.party]
	in, out := j.from.Format(isoDay), j.from.AddDate(0, 0, s.nights).Format(isoDay)
	page, err := s.finder.Search(ctx, holidu.Query{Lat: j.spot.lat, Lon: j.spot.lon, RadiusKM: j.spot.radius,
		CheckIn: in, CheckOut: out, Adults: p.Adults, ChildAges: p.Ages, Page: j.page, Country: s.country, Locale: s.locale})
	if err != nil {
		return err
	}
	key := homeKey{j.area, in}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.found[key] == nil {
		s.found[key] = make([]map[string]house, len(s.parties))
		for i := range s.found[key] {
			s.found[key][i] = map[string]house{}
		}
	}
	for _, o := range page.Offers {
		h := house{Offer: o, link: o.BookingLink()}
		// Without a place, a price or a way to book it, a home is no use;
		// other dates or too few beds would be wrong.
		if o.ID == "" || o.Lat == nil || o.Lon == nil || o.TotalPrice <= 0 || h.link == "" || o.CheckIn != in || o.CheckOut != out ||
			(o.MaxGuests > 0 && o.MaxGuests < p.size()) {
			continue
		}
		h.lat, h.lon = *o.Lat, *o.Lon
		// Far outside what was asked for: Holidu fell back to a wider search.
		if osm.DistanceM(j.spot.lat, j.spot.lon, h.lat, h.lon)/1000 > j.spot.radius*1.5+1 {
			continue
		}
		s.found[key][j.party][o.ID] = h
	}
	return nil
}

// busiest are the spots with the most homes near each other, for a closer
// look.
func (s *homeSearch) busiest(key homeKey, apart float64) []homeSpot {
	all := map[string]house{}
	for _, m := range s.found[key] {
		for id, h := range m {
			all[id] = h
		}
	}
	type spot struct {
		h house
		n int
	}
	var list []spot
	for _, h := range all {
		n := 0
		for _, o := range all {
			if kmApart(h, o) <= max(apart, 2) {
				n++
			}
		}
		list = append(list, spot{h, n})
	}
	slices.SortFunc(list, func(a, b spot) int { return cmp.Or(b.n-a.n, cmp.Compare(a.h.ID, b.h.ID)) })
	var out []homeSpot
	radius := max(apart, 1)
	for _, c := range list {
		if len(out) == denseSpots {
			break
		}
		if !slices.ContainsFunc(out, func(o homeSpot) bool { return osm.DistanceM(o.lat, o.lon, c.h.lat, c.h.lon)/1000 < 2*radius }) {
			out = append(out, homeSpot{c.h.lat, c.h.lon, radius})
		}
	}
	return out
}

// sets puts homes together: one per family, none further than apart from
// any other.
func (s *homeSearch) sets(apart float64, maxPrice int) []homeSet {
	// How many homes per family to try around each start. Always more than
	// there are families: their cheapest homes are often the same ones.
	try := map[int]int{2: 12, 3: 10}[len(s.parties)]
	if try == 0 {
		try = len(s.parties) + 2
	}
	var out []homeSet
	for key, byParty := range s.found {
		from, _ := time.Parse(isoDay, key.from)
		// Start from the family with the fewest homes to choose from.
		start := 0
		for i := range byParty {
			if len(byParty[i]) < len(byParty[start]) {
				start = i
			}
		}
		for _, first := range byParty[start] {
			near := make([][]house, len(byParty))
			for i := range byParty {
				if i == start {
					near[i] = []house{first}
					continue
				}
				for _, h := range byParty[i] {
					if kmApart(first, h) <= apart && !sameHome(first, h) {
						near[i] = append(near[i], h)
					}
				}
				slices.SortFunc(near[i], func(a, b house) int {
					return cmp.Or(cmp.Compare(worth(a, first, apart), worth(b, first, apart)), cmp.Compare(a.ID, b.ID))
				})
				near[i] = near[i][:min(try, len(near[i]))]
			}
			n := 0
			combine(near, apart, func(homes []house) bool {
				set := homeSet{area: key.area, from: from, to: from.AddDate(0, 0, s.nights), homes: slices.Clone(homes)}
				set.score(apart)
				if key.area < len(s.centres) {
					set.place(s.centres[key.area])
				}
				if maxPrice == 0 || set.total <= maxPrice {
					out = append(out, set)
				}
				n++
				return n < maxPerStart
			})
		}
	}
	slices.SortFunc(out, func(a, b homeSet) int {
		return cmp.Or(a.better(b), a.from.Compare(b.from), cmp.Compare(a.homes[0].ID, b.homes[0].ID),
			cmp.Compare(a.homes[1].ID, b.homes[1].ID))
	})
	return out
}

// worth: a home's price, a little more the further away and the worse rated.
func worth(h, first house, apart float64) float64 {
	return float64(h.TotalPrice) * (1 + 0.15*kmApart(h, first)/apart + badRating(h))
}

// badRating is 0 for a perfect rating, up to 0.2; unrated counts as fair.
func badRating(h house) float64 {
	r := cmp.Or(h.Rating, 7.5)
	return (10 - min(10, r)) * 0.02
}

func (set *homeSet) score(apart float64) {
	bad := 0.0
	for i, h := range set.homes {
		set.total += h.TotalPrice
		bad += badRating(h)
		for _, o := range set.homes[:i] {
			set.apartKM = max(set.apartKM, kmApart(h, o))
		}
	}
	set.rank = float64(set.total) * (1 + 0.15*set.apartKM/apart + bad/float64(len(set.homes)))
}

// place says how far the set is from the place asked for. A region ("the
// west coast") has no middle that matters: nothing in it is outside.
func (set *homeSet) place(centre homeSpot) {
	var lat, lon float64
	for _, h := range set.homes {
		lat, lon = lat+h.lat, lon+h.lon
	}
	n := float64(len(set.homes))
	set.awayKM = osm.DistanceM(centre.lat, centre.lon, lat/n, lon/n) / 1000
	set.outside = centre.radius < wideRadiusKM && set.awayKM > inPlaceKM
}

// combine calls yield with every choice of one home per family that are all
// within apart of each other and all different, until it returns false.
func combine(near [][]house, apart float64, yield func([]house) bool) {
	homes := make([]house, len(near))
	steps := 0
	var next func(i int) bool
	next = func(i int) bool {
		if i == len(near) {
			return yield(homes)
		}
		for _, h := range near[i] {
			if steps++; steps > maxCombineSteps {
				return false
			}
			if slices.ContainsFunc(homes[:i], func(o house) bool { return kmApart(h, o) > apart || sameHome(h, o) }) {
				continue
			}
			homes[i] = h
			if !next(i + 1) {
				return false
			}
		}
		return true
	}
	next(0)
}

// sameHome: one home can be listed more than once, by different agencies.
// Two families can't both book it.
func sameHome(a, b house) bool {
	return a.ID == b.ID || (a.Image != "" && a.Image == b.Image) ||
		(kmApart(a, b) < 0.005 && a.MaxGuests == b.MaxGuests && a.Bedrooms == b.Bedrooms && a.AreaM2 == b.AreaM2)
}

func kmApart(a, b house) float64 { return osm.DistanceM(a.lat, a.lon, b.lat, b.lon) / 1000 }

// pickSets takes the best sets that differ: the best of every area first,
// then the next best; no home twice, unless that leaves too few.
func pickSets(sets []homeSet, want int) []homeSet {
	var out []homeSet
	taken := map[string]int{}
	areas := map[int]bool{}
	pass := func(shared int, newArea bool) {
		for _, s := range sets {
			if len(out) == want {
				return
			}
			n := 0
			for _, h := range s.homes {
				n += min(1, taken[h.ID])
			}
			if n > shared || (newArea && areas[s.area]) {
				continue
			}
			if slices.ContainsFunc(out, func(o homeSet) bool { return o.sameHomes(s) }) {
				continue
			}
			out = append(out, s)
			areas[s.area] = true
			for _, h := range s.homes {
				taken[h.ID]++
			}
		}
	}
	pass(0, true)
	pass(0, false)
	pass(1, false)
	slices.SortStableFunc(out, func(a, b homeSet) int { return a.better(b) })
	return out
}

// sameHomes: the same homes, whoever gets which and whenever.
func (set homeSet) sameHomes(o homeSet) bool {
	for _, h := range set.homes {
		if !slices.ContainsFunc(o.homes, func(x house) bool { return x.ID == h.ID }) {
			return false
		}
	}
	return true
}

// ---- the card ----

func homeCard(set homeSet, parties []party, area string, de bool) engine.Card {
	say := func(en, deText string) string {
		if de {
			return deText
		}
		return en
	}
	var latSum, lonSum float64
	homes := make([]any, 0, len(set.homes))
	lines := make([]string, 0, len(set.homes))
	for i, h := range set.homes {
		latSum, lonSum = latSum+h.lat, lonSum+h.lon
		who := partyText(parties[i], de)
		price := money(h.TotalPrice, h.Currency, de)
		m := map[string]any{"for": who, "name": h.Name, "price": price, "url": h.link, "lat": h.lat, "lon": h.lon}
		if h.Location != "" {
			m["location"] = h.Location
		}
		for k, v := range map[string]int{"guests": h.MaxGuests, "bedrooms": h.Bedrooms} {
			if v > 0 {
				m[k] = float64(v)
			}
		}
		if id := h.PhotoID(); id != "" {
			m["photo"] = id
		}
		if h.Rating > 0 {
			m["rating"] = math.Round(h.Rating*10) / 10
		}
		homes = append(homes, m)
		lines = append(lines, fmt.Sprintf("%s: %s, %s %s", who, h.Name, price, h.link))
	}
	n := float64(len(set.homes))
	meters := int(math.Ceil(set.apartKM*100) * 10)
	dates := dayRange(set.from, set.to, de)
	far := fmt.Sprintf(say("at most %d m apart", "höchstens %d m auseinander"), meters)
	if meters >= 1000 {
		km := strconv.FormatFloat(math.Ceil(set.apartKM*10)/10, 'f', -1, 64)
		if de {
			km = strings.ReplaceAll(km, ".", ",")
		}
		far = fmt.Sprintf(say("at most %s km apart", "höchstens %s km auseinander"), km)
	}

	c := engine.Card{Kind: "homes"}
	title := fmt.Sprintf(say("%d homes near %s, %s", "%d Häuser bei %s, %s"), len(set.homes), area, dates)
	if set.outside {
		// Not in the town asked for: the card says how far it is.
		title = fmt.Sprintf(say("%d homes %d km from %s, %s", "%d Häuser %d km von %s, %s"), len(set.homes), int(math.Round(set.awayKM)), area, dates)
	}
	c.Set("title", title, engine.TrustExtracted)
	c.Set("price", money(set.total, set.homes[0].Currency, de), engine.TrustExtracted)
	c.Set("date", dates, engine.TrustExtracted)
	c.Set("place", area, engine.TrustUser)
	c.Set("homes_apart", far, engine.TrustExtracted)
	c.Set("homes", homes, engine.TrustExtracted)
	c.Set("snippet", strings.Join(lines, "\n"), engine.TrustExtracted)
	c.Set("location", fmt.Sprintf("%.6f,%.6f", latSum/n, lonSum/n), engine.TrustExtracted)
	return c
}

func partyText(p party, de bool) string {
	count := func(n int, one, many string) string {
		if n == 1 {
			return "1 " + one
		}
		return fmt.Sprintf("%d %s", n, many)
	}
	if de {
		s := count(p.Adults, "Erwachsener", "Erwachsene")
		if len(p.Ages) > 0 {
			s += ", " + count(len(p.Ages), "Kind", "Kinder")
		}
		return s
	}
	s := count(p.Adults, "adult", "adults")
	if len(p.Ages) > 0 {
		s += ", " + count(len(p.Ages), "child", "children")
	}
	return s
}

// money: "€2,679" or "2.679 €".
func money(n int, currency string, de bool) string {
	digits := strconv.Itoa(n)
	sep := ","
	if de {
		sep = "."
	}
	for i := len(digits) - 3; i > 0; i -= 3 {
		digits = digits[:i] + sep + digits[i:]
	}
	sign := map[string]string{"": "€", "EUR": "€", "GBP": "£", "USD": "$"}[currency]
	switch {
	case de:
		return digits + " " + cmp.Or(sign, currency)
	case sign == "":
		return currency + " " + digits
	}
	return sign + digits
}

var deMonths = []string{"Januar", "Februar", "März", "April", "Mai", "Juni", "Juli", "August", "September", "Oktober", "November", "Dezember"}

// dayRange: "10–17 July 2027", "28 June – 5 July 2027".
func dayRange(from, to time.Time, de bool) string {
	day := func(t time.Time, month, year bool) string {
		s := strconv.Itoa(t.Day())
		if de {
			s += "."
		}
		if month && de {
			s += " " + deMonths[t.Month()-1]
		} else if month {
			s += " " + t.Month().String()
		}
		if year {
			s += " " + strconv.Itoa(t.Year())
		}
		return s
	}
	switch {
	case from.Year() != to.Year():
		return day(from, true, true) + " – " + day(to, true, true)
	case from.Month() != to.Month():
		return day(from, true, false) + " – " + day(to, true, true)
	}
	return day(from, false, false) + "–" + day(to, true, true)
}
