package look_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/STGime/laamo/backend/internal/bricks/brickstest"
	"github.com/STGime/laamo/backend/internal/bricks/look"
	"github.com/STGime/laamo/backend/internal/engine"
	"github.com/STGime/laamo/backend/internal/holidu"
	"github.com/STGime/laamo/backend/internal/osm"
	"github.com/STGime/laamo/backend/internal/queue"
)

// home is a listing; north is how many meters north of 55.5, 8.1 it is.
type home struct {
	id     string
	north  float64
	guests int
	price  int
	only   string // free for this arrival only
	image  string
}

type fakeHomes struct {
	mu    sync.Mutex
	list  []home
	got   []holidu.Query
	err   error
	shift bool // answers with other dates than asked
}

func (f *fakeHomes) Search(_ context.Context, q holidu.Query) (holidu.Page, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.got = append(f.got, q)
	if f.err != nil {
		return holidu.Page{}, f.err
	}
	var p holidu.Page
	if q.Page > 1 {
		return p, nil
	}
	for i, h := range f.list {
		if h.guests < q.Adults+len(q.ChildAges) || (h.only != "" && h.only != q.CheckIn) {
			continue
		}
		lat, lon := 55.5+h.north/111195, 8.1
		in := q.CheckIn
		if f.shift {
			in = "2027-01-01"
		}
		p.Offers = append(p.Offers, holidu.Offer{ID: h.id, Name: "House " + h.id, Location: "Blåvand", Lat: &lat, Lon: &lon,
			MaxGuests: h.guests, AreaM2: 50 + i, CheckIn: in, CheckOut: q.CheckOut, TotalPrice: h.price, Currency: "EUR", Rating: 9,
			Image: h.image, Link: "https://www.holidu.de/d/" + h.id})
	}
	return p, nil
}

var homePlaces = &fakeMap{places: map[string]osm.Place{
	"Blåvand": {Lat: 55.5, Lon: 8.1}, "Löderup, Sweden": {Lat: 55.5, Lon: 8.1}, "Dänemark": {Type: "country"},
	"Jutland": {Lat: 55.5, Lon: 8.1, Type: "region"}}}

func findHomes(t *testing.T, f *fakeHomes, cfg map[string]any, change ...func(*engine.RunContext)) ([]engine.Card, error) {
	t.Helper()
	rc := brickstest.RunContext("look.find_homes")
	for _, c := range change {
		c(rc)
	}
	full := map[string]any{"where": "Blåvand", "who": "2, 4 and 5", "dates": "10.7.2027 - 17.7.2027", "flex_days": float64(0)}
	for k, v := range cfg {
		full[k] = v
	}
	return brickstest.Contract(t, "look.find_homes", look.FindHomes{Homes: f, Places: homePlaces}, rc, nil, full)
}

func ids(c engine.Card) string {
	var out []string
	for _, h := range c.Fields["homes"].([]any) {
		u := h.(map[string]any)["url"].(string)
		out = append(out, u[strings.LastIndex(u, "/")+1:])
	}
	return strings.Join(out, " ")
}

func TestFindHomes(t *testing.T) {
	f := &fakeHomes{list: []home{
		{id: "a", north: 0, guests: 2, price: 800}, {id: "b", north: 300, guests: 4, price: 900}, {id: "c", north: 600, guests: 6, price: 1000,
			image: "https://img.holidu.com/images/85f36b57-7d80-4433-9d92-67858cb55775/l.jpg"},
		// Cheaper, but too far from the others.
		{id: "far", north: 5000, guests: 6, price: 100},
		// Outside the area asked for altogether.
		{id: "lost", north: 90000, guests: 6, price: 1},
	}}
	out, err := findHomes(t, f, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || ids(out[0]) != "a b c" {
		t.Fatalf("cards %+v", out)
	}
	c := out[0]
	for k, want := range map[string]string{"title": "3 homes near Blåvand, 10–17 July 2027", "price": "€2,700", "place": "Blåvand",
		"date": "10–17 July 2027", "homes_apart": "at most 600 m apart"} {
		if c.Text(k) != want {
			t.Errorf("%s = %q, want %q", k, c.Text(k), want)
		}
	}
	h := c.Fields["homes"].([]any)[2].(map[string]any)
	if h["for"] != "5 adults" || h["price"] != "€1,000" || h["guests"] != 6.0 || h["photo"] != "85f36b57-7d80-4433-9d92-67858cb55775" || h["url"] != "https://www.holidu.de/d/c" {
		t.Errorf("home %+v", h)
	}
	for _, q := range f.got {
		if q.RadiusKM > 10 || q.CheckIn != "2027-07-10" || q.CheckOut != "2027-07-17" || q.Lat == 0 || q.Country != "DE" {
			t.Fatalf("query %+v", q)
		}
	}

	// Over the price limit: nothing.
	if out, err := findHomes(t, f, map[string]any{"max_price": float64(2600)}); err != nil || len(out) != 0 {
		t.Errorf("too dear: %+v %v", out, err)
	}
	// German, with children: their ages go along.
	f.got = nil
	out, err = findHomes(t, f, map[string]any{"who": "2, 4 (6, 9)"}, func(rc *engine.RunContext) { rc.Workspace.Locale = "de" })
	if err != nil || len(out) == 0 || !strings.Contains(out[0].Text("title"), "10.–17. Juli 2027") || !strings.HasSuffix(out[0].Text("price"), " €") ||
		!strings.Contains(out[0].Text("snippet"), "2 Erwachsene, 2 Kinder: ") {
		t.Fatalf("de: %+v %v", out, err)
	}
	kids := false
	for _, q := range f.got {
		kids = kids || (q.Adults == 2 && len(q.ChildAges) == 2 && q.Locale == "de-DE")
	}
	if !kids {
		t.Errorf("no ages in %+v", f.got)
	}
}

func TestFindHomesOneHomeOnce(t *testing.T) {
	// The same house from two agencies can't take two families.
	f := &fakeHomes{list: []home{{id: "a", guests: 5, price: 500, image: "x.jpg"}, {id: "a2", north: 40, guests: 5, price: 510, image: "x.jpg"}}}
	if out, err := findHomes(t, f, map[string]any{"who": "2, 4"}); err != nil || len(out) != 0 {
		t.Fatalf("%+v %v", out, err)
	}
}

func TestFindHomesOtherDays(t *testing.T) {
	f := &fakeHomes{list: []home{{id: "a", guests: 5, price: 500}, {id: "b", north: 90, guests: 5, price: 500, only: "2027-07-11"}}}
	if out, err := findHomes(t, f, map[string]any{"who": "2, 4"}); err != nil || len(out) != 0 {
		t.Fatalf("not free that day: %+v %v", out, err)
	}
	out, err := findHomes(t, f, map[string]any{"who": "2, 4", "flex_days": float64(2)})
	if err != nil || len(out) != 1 || out[0].Text("date") != "11–18 July 2027" {
		t.Fatalf("%+v %v", out, err)
	}
	// An answer for other dates is never passed off as the ones asked for.
	f.shift = true
	if out, err := findHomes(t, f, map[string]any{"who": "2, 4", "flex_days": float64(2)}); err != nil || len(out) != 0 {
		t.Fatalf("%+v %v", out, err)
	}
}

func TestFindHomesDiffer(t *testing.T) {
	// Plenty of homes: five answers that share none, within the call budget.
	f := &fakeHomes{}
	for i := range 40 {
		f.list = append(f.list, home{id: fmt.Sprint("h", i), north: float64(i * 40), guests: 6, price: 500 + i*7})
	}
	out, err := findHomes(t, f, map[string]any{"where": "Blåvand; Löderup, Sweden", "flex_days": float64(7)})
	if err != nil || len(out) != 5 {
		t.Fatalf("%d cards, %v", len(out), err)
	}
	seen := map[string]bool{}
	for _, c := range out {
		for id := range strings.FieldsSeq(ids(c)) {
			if seen[id] {
				t.Errorf("%s twice", id)
			}
			seen[id] = true
		}
	}
	if len(f.got) > 90 {
		t.Errorf("%d searches", len(f.got))
	}
	// Six families still end quickly.
	if out, err := findHomes(t, f, map[string]any{"who": "2, 2, 3, 4, 5, 6"}); err != nil || len(out) == 0 {
		t.Fatalf("six: %d %v", len(out), err)
	}
}

func TestFindHomesProblems(t *testing.T) {
	f := &fakeHomes{}
	for name, cfg := range map[string]map[string]any{
		"families": {"who": "5"}, "dates": {"dates": "summer"}, "past": {"dates": "1.7.2025 - 8.7.2025"},
		"unknown": {"where": "Nowhereville"}, "country": {"where": "Denmark"},
	} {
		if _, err := findHomes(t, f, cfg); !errors.Is(err, queue.ErrPermanent) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if len(f.got) != 0 {
		t.Errorf("searched anyway: %+v", f.got)
	}
	// A region is searched as wide as it goes, then closer in.
	f.list = []home{{id: "a", guests: 5, price: 500}, {id: "b", north: 90, guests: 5, price: 500}}
	if out, err := findHomes(t, f, map[string]any{"where": "Jutland", "who": "2, 4"}); err != nil || len(out) != 1 {
		t.Fatalf("%+v %v", out, err)
	}
	if f.got[0].RadiusKM != 50 || f.got[len(f.got)-1].RadiusKM != 1 {
		t.Errorf("radius %v … %v", f.got[0].RadiusKM, f.got[len(f.got)-1].RadiusKM)
	}
	// Holidu down: try again later, not a wrong "nothing found".
	f.err = holidu.ErrBusy
	if _, err := findHomes(t, f, nil); !errors.Is(err, holidu.ErrBusy) || errors.Is(err, queue.ErrPermanent) {
		t.Errorf("busy: %v", err)
	}
}
