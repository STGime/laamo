package look

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/STGime/laamo/backend/internal/holidu"
)

// Homes in the town asked for come before cheaper ones in the next town,
// and those say how far away they are.
func TestSetsInThePlaceComeFirst(t *testing.T) {
	henne := homeSpot{55.737, 8.178, 10}
	at := func(id string, lat, lon float64, price int) house {
		return house{Offer: holidu.Offer{ID: id, Name: id, TotalPrice: price, Currency: "EUR"}, lat: lat, lon: lon, link: "https://example.com/" + id}
	}
	set := func(a, b house) homeSet {
		s := homeSet{homes: []house{a, b}, from: time.Date(2027, 7, 2, 0, 0, 0, 0, time.UTC), to: time.Date(2027, 7, 9, 0, 0, 0, 0, time.UTC)}
		s.score(1)
		s.place(henne)
		return s
	}
	far := set(at("n1", 55.8164, 8.1943, 393), at("n2", 55.8165, 8.1950, 536)) // Nymindegab
	here := set(at("h1", 55.7382, 8.1787, 936), at("h2", 55.7383, 8.1790, 778))
	if !far.outside || here.outside || far.awayKM < 8 || far.awayKM > 10 {
		t.Fatalf("far: outside=%v %.1f km; here: outside=%v", far.outside, far.awayKM, here.outside)
	}
	sets := []homeSet{far, here}
	slices.SortFunc(sets, func(a, b homeSet) int { return a.better(b) })
	if sets[0].homes[0].ID != "h1" {
		t.Error("the cheaper set 9 km away came first")
	}
	if got := pickSets(sets, 5); len(got) != 2 || got[0].homes[0].ID != "h1" {
		t.Errorf("picked %d, first %s", len(got), got[0].homes[0].ID)
	}
	parties := []party{{Adults: 2, Ages: []int{9, 13}}, {Adults: 2}}
	if title := homeCard(far, parties, "Henne Strand", false).Text("title"); !strings.HasPrefix(title, "2 homes 9 km from Henne Strand") {
		t.Errorf("title = %q", title)
	}
	if title := homeCard(here, parties, "Henne Strand", true).Text("title"); !strings.HasPrefix(title, "2 Häuser bei Henne Strand") {
		t.Errorf("title = %q", title)
	}

	// A region has no middle: nothing in it is outside.
	coast := far
	coast.place(homeSpot{55.737, 8.178, wideRadiusKM})
	if coast.outside {
		t.Error("a home in the region asked for counts as outside")
	}
}
