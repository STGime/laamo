package osm

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/STGime/laamo/backend/internal/search"
)

// Geoapify finds businesses with the Geoapify Places API (KEPTAGO LTD,
// Cyprus): OpenStreetMap data, so the same licence and attribution, plus
// "Powered by Geoapify" on the free plan. Free plan: 3000 requests a day,
// 5 a second. Results may be cached and stored.
type Geoapify struct {
	APIKey  string
	BaseURL string // default https://api.geoapify.com
	MapsURL string // default https://maps.geoapify.com
	HTTP    *http.Client

	once  sync.Once
	limit *search.Limiter
	// tileLimit: map tiles come a dozen at a time and Geoapify serves them
	// so (20 at once, measured); the 5/s is for its search APIs.
	tileLimit *search.Limiter
	mu        sync.Mutex
	cache     map[string]cached
	tiles     map[string]cached
	now       func() time.Time
}

// Broad: the categories to look through when the kind has no category of
// its own (the caller then filters by words in the name).
var Broad = []string{"commercial", "catering", "service", "office", "healthcare", "accommodation", "education", "pet", "childcare"}

// ErrNotConfigured: no API key.
var ErrNotConfigured = errors.New("osm: no Geoapify API key")

func (g *Geoapify) init() {
	g.once.Do(func() {
		g.limit = search.NewLimiter(4) // under the free plan's 5/s
		g.tileLimit = search.NewLimiter(25)
		g.cache = map[string]cached{}
		g.tiles = map[string]cached{}
		if g.now == nil {
			g.now = time.Now
		}
	})
}

func (g *Geoapify) get(ctx context.Context, path string, q url.Values, out any) error {
	if g.APIKey == "" {
		return ErrNotConfigured
	}
	g.init()
	key := path + "?" + q.Encode()
	g.mu.Lock()
	if e, ok := g.cache[key]; ok && g.now().Before(e.expires) {
		g.mu.Unlock()
		return json.Unmarshal(e.val.([]byte), out)
	}
	g.mu.Unlock()
	body, err := g.raw(ctx, cmp.Or(g.BaseURL, "https://api.geoapify.com"), path, q)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("geoapify: %w", err)
	}
	ttl := findTTL
	if strings.HasPrefix(path, "/v1/geocode") {
		ttl = placeTTL
	}
	g.remember(key, body, ttl)
	return nil
}

func (g *Geoapify) remember(key string, body []byte, ttl time.Duration) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if len(g.cache) >= maxCache {
		g.cache = map[string]cached{}
	}
	if strings.HasPrefix(key, "map|") { // images are big: at most maxMaps of them
		n := 0
		for k := range g.cache {
			if strings.HasPrefix(k, "map|") {
				n++
			}
		}
		if n >= maxMaps {
			maps.DeleteFunc(g.cache, func(k string, _ cached) bool { return strings.HasPrefix(k, "map|") })
		}
	}
	g.cache[key] = cached{body, g.now().Add(ttl)}
}

const maxMaps = 200

// raw makes one request (rate limited) and returns the body.
func (g *Geoapify) raw(ctx context.Context, base, path string, q url.Values) ([]byte, error) {
	return g.fetch(ctx, g.limit, base, path, q)
}

func (g *Geoapify) fetch(ctx context.Context, limit *search.Limiter, base, path string, q url.Values) ([]byte, error) {
	if err := limit.Wait(ctx); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+path+"?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	// The key goes in a header, never in the URL, so it can't end up in an
	// access log or an error.
	req.Header.Set("X-Api-Key", g.APIKey)
	req.Header.Set("User-Agent", UserAgent)
	hc := g.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 30 * time.Second}
	}
	res, err := hc.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err // without the URL: it holds what was searched for
		}
		return nil, fmt.Errorf("%w: geoapify: %w", ErrBusy, err)
	}
	defer func() { _ = res.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	if err != nil {
		return nil, err
	}
	switch {
	case res.StatusCode == http.StatusTooManyRequests || res.StatusCode >= 500:
		return nil, fmt.Errorf("%w: geoapify: %s", ErrBusy, res.Status)
	case res.StatusCode == http.StatusUnauthorized || res.StatusCode == http.StatusForbidden:
		return nil, fmt.Errorf("geoapify: the API key was refused (%s)", res.Status)
	case res.StatusCode != http.StatusOK:
		return nil, fmt.Errorf("geoapify: %s: %s", res.Status, strings.TrimSpace(string(body[:min(len(body), 200)])))
	}
	return body, nil
}

// StaticMap is a small map (JPEG, 560×200, sharp on phones) with a pin,
// credits printed on it. Maps are kept a week.
func (g *Geoapify) StaticMap(ctx context.Context, lat, lon float64) ([]byte, error) {
	if g.APIKey == "" {
		return nil, ErrNotConfigured
	}
	if lat < -90 || lat > 90 || lon < -180 || lon > 180 {
		return nil, fmt.Errorf("osm: bad location %f,%f", lat, lon)
	}
	g.init()
	at := fmt.Sprintf("%.5f,%.5f", lon, lat)
	key := "map|" + at
	g.mu.Lock()
	if e, ok := g.cache[key]; ok && g.now().Before(e.expires) {
		g.mu.Unlock()
		return e.val.([]byte), nil
	}
	g.mu.Unlock()
	body, err := g.raw(ctx, cmp.Or(g.MapsURL, "https://maps.geoapify.com"), "/v1/staticmap", url.Values{
		"style": {"osm-bright-grey"}, "width": {"560"}, "height": {"200"}, "scaleFactor": {"2"}, "zoom": {"18"},
		"center": {"lonlat:" + at}, "marker": {"lonlat:" + at + ";color:#ff3b5c;size:medium"},
	})
	if err != nil {
		return nil, err
	}
	g.remember(key, body, 7*24*time.Hour)
	return body, nil
}

// PinMap is a small map like StaticMap that shows several places. labels,
// when given, are written on the pins in order ("1", "2"): what is listed
// next to the map can then say which pin it is.
func (g *Geoapify) PinMap(ctx context.Context, pins [][2]float64, labels []string) ([]byte, error) {
	if g.APIKey == "" {
		return nil, ErrNotConfigured
	}
	if len(pins) == 0 {
		return nil, errors.New("osm: no pins")
	}
	g.init()
	south, west, north, east := 90.0, 180.0, -90.0, -180.0
	markers := make([]string, len(pins))
	for i, p := range pins {
		south, north = min(south, p[0]), max(north, p[0])
		west, east = min(west, p[1]), max(east, p[1])
		markers[i] = fmt.Sprintf("lonlat:%.5f,%.5f;color:#ff3b5c;size:medium", p[1], p[0])
		if i < len(labels) && labels[i] != "" {
			markers[i] += ";text:" + labels[i] + ";contentcolor:#111111"
		}
	}
	// Room around the pins, and never closer than about 300 m.
	padLat, padLon := max((north-south)*0.3, 0.0015), max((east-west)*0.2, 0.003)
	marker := strings.Join(markers, "|")
	key := "map|" + marker
	g.mu.Lock()
	if e, ok := g.cache[key]; ok && g.now().Before(e.expires) {
		g.mu.Unlock()
		return e.val.([]byte), nil
	}
	g.mu.Unlock()
	body, err := g.raw(ctx, cmp.Or(g.MapsURL, "https://maps.geoapify.com"), "/v1/staticmap", url.Values{
		"style": {"osm-bright-grey"}, "width": {"560"}, "height": {"200"}, "scaleFactor": {"2"},
		"area":   {fmt.Sprintf("rect:%.5f,%.5f,%.5f,%.5f", west-padLon, south-padLat, east+padLon, north+padLat)},
		"marker": {marker},
	})
	if err != nil {
		return nil, err
	}
	g.remember(key, body, 7*24*time.Hour)
	return body, nil
}

// Tile zooms the map to look around on goes through; MaxTiles: how many
// tiles are kept here (about 50 kB each).
const (
	MinTileZoom, MaxTileZoom = 3, 18
	maxTiles                 = 400
)

// Tile is one square of the map (PNG, 512×512 pixels for 256 points, so
// it is sharp on phones) for the map to look around on: zoom z, column x
// and row y as every web map counts them. Tiles are kept a week. They have
// a rate limit of their own: one look at a map is a dozen tiles at once.
func (g *Geoapify) Tile(ctx context.Context, z, x, y int) ([]byte, error) {
	if g.APIKey == "" {
		return nil, ErrNotConfigured
	}
	if z < MinTileZoom || z > MaxTileZoom || x < 0 || y < 0 || x >= 1<<z || y >= 1<<z {
		return nil, fmt.Errorf("osm: no tile %d/%d/%d", z, x, y)
	}
	g.init()
	key := fmt.Sprintf("%d/%d/%d", z, x, y)
	g.mu.Lock()
	if e, ok := g.tiles[key]; ok && g.now().Before(e.expires) {
		g.mu.Unlock()
		return e.val.([]byte), nil
	}
	g.mu.Unlock()
	body, err := g.fetch(ctx, g.tileLimit, cmp.Or(g.MapsURL, "https://maps.geoapify.com"), "/v1/tile/osm-bright-grey/"+key+"@2x.png", url.Values{})
	if err != nil {
		return nil, err
	}
	g.mu.Lock()
	if len(g.tiles) >= maxTiles {
		g.tiles = map[string]cached{}
	}
	g.tiles[key] = cached{body, g.now().Add(7 * 24 * time.Hour)}
	g.mu.Unlock()
	return body, nil
}

func (g *Geoapify) Geocode(ctx context.Context, q, lang string) (Place, error) {
	var res struct {
		Results []struct {
			Formatted  string  `json:"formatted"`
			Lat        float64 `json:"lat"`
			Lon        float64 `json:"lon"`
			PlaceID    string  `json:"place_id"`
			ResultType string  `json:"result_type"`
		} `json:"results"`
	}
	err := g.get(ctx, "/v1/geocode/search", url.Values{"text": {strings.TrimSpace(q)}, "format": {"json"}, "limit": {"1"},
		"lang": {cmp.Or(lang, "en")}}, &res)
	if err != nil {
		return Place{}, err
	}
	if len(res.Results) == 0 {
		return Place{}, ErrNoPlace
	}
	r := res.Results[0]
	return Place{Name: r.Formatted, Lat: r.Lat, Lon: r.Lon, ID: r.PlaceID, Type: r.ResultType}, nil
}

func (g *Geoapify) Find(ctx context.Context, q Query) ([]Business, error) {
	params := url.Values{
		"bias":  {fmt.Sprintf("proximity:%.6f,%.6f", q.Lon, q.Lat)},
		"limit": {strconv.Itoa(min(cmp.Or(q.Limit, 50), 200))},
	}
	switch {
	case q.PlaceID != "":
		if !placeIDRe.MatchString(q.PlaceID) {
			return nil, fmt.Errorf("osm: bad place id %q", q.PlaceID)
		}
		params.Set("filter", "place:"+q.PlaceID)
	case q.RadiusM <= 0 || q.RadiusM > 100000:
		return nil, fmt.Errorf("osm: radius %d m out of range", q.RadiusM)
	default:
		params.Set("filter", fmt.Sprintf("circle:%.6f,%.6f,%d", q.Lon, q.Lat, q.RadiusM))
	}
	if q.Offset > 0 {
		params.Set("offset", strconv.Itoa(q.Offset))
	}
	if len(q.Categories) > 0 {
		params.Set("categories", strings.Join(q.Categories, ","))
	} else {
		name := strings.Join(wordRe.FindAllString(q.Name, 5), " ")
		if name == "" {
			return nil, errors.New("osm: nothing to look for")
		}
		params.Set("categories", strings.Join(Broad, ","))
		params.Set("name", name)
	}
	var res struct {
		Features []struct {
			Properties struct {
				Name         string  `json:"name"`
				Street       string  `json:"street"`
				Housenumber  string  `json:"housenumber"`
				Postcode     string  `json:"postcode"`
				City         string  `json:"city"`
				Website      string  `json:"website"`
				OpeningHours string  `json:"opening_hours"`
				Distance     float64 `json:"distance"`
				Lat          float64 `json:"lat"`
				Lon          float64 `json:"lon"`
				Contact      struct {
					Phone string `json:"phone"`
					Email string `json:"email"`
				} `json:"contact"`
				Datasource struct {
					Sourcename string         `json:"sourcename"`
					Raw        map[string]any `json:"raw"`
				} `json:"datasource"`
			} `json:"properties"`
		} `json:"features"`
	}
	if err := g.get(ctx, "/v2/places", params, &res); err != nil {
		return nil, err
	}
	var out []Business
	seen := map[string]bool{}
	for _, f := range res.Features {
		p := f.Properties
		name := strings.TrimSpace(p.Name)
		if name == "" {
			continue
		}
		raw := p.Datasource.Raw
		str := func(k string) string {
			switch v := raw[k].(type) {
			case string:
				return v
			case float64:
				return strconv.FormatFloat(v, 'f', -1, 64)
			}
			return ""
		}
		b := Business{
			Name:         name,
			Address:      address(map[string]string{"addr:street": p.Street, "addr:housenumber": p.Housenumber, "addr:postcode": p.Postcode, "addr:city": p.City}),
			Website:      website(cmp.Or(p.Website, str("website"), str("contact:website"))),
			Phone:        cmp.Or(p.Contact.Phone, str("phone"), str("contact:phone")),
			Email:        email(cmp.Or(p.Contact.Email, str("email"), str("contact:email"))),
			OpeningHours: cmp.Or(p.OpeningHours, str("opening_hours")),
			Lat:          p.Lat,
			Lon:          p.Lon,
			DistanceM:    p.Distance,
		}
		if p.Datasource.Sourcename == "openstreetmap" {
			if kind := map[string]string{"n": "node", "w": "way", "r": "relation"}[str("osm_type")]; kind != "" && str("osm_id") != "" {
				b.OSMURL = "https://www.openstreetmap.org/" + kind + "/" + strings.TrimPrefix(str("osm_id"), "-")
			}
		}
		key := strings.ToLower(b.Name + "|" + b.Address)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, b)
	}
	// Nearest first, except when paging through a region (the order of
	// the pages must stay put).
	if q.Offset == 0 && q.PlaceID == "" {
		slices.SortStableFunc(out, func(a, b Business) int { return cmp.Compare(a.DistanceM, b.DistanceM) })
	}
	if q.Limit > 0 && len(out) > q.Limit {
		out = out[:q.Limit]
	}
	return out, nil
}

var placeIDRe = regexp.MustCompile(`^[0-9a-f]{20,200}$`)
