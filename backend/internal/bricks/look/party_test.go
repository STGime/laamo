package look

import (
	"reflect"
	"slices"
	"testing"
	"time"
)

func TestParseParties(t *testing.T) {
	for in, want := range map[string][]party{
		"2, 4 and 5":                            {{2, nil}, {4, nil}, {5, nil}},
		"2; 4; 5":                               {{2, nil}, {4, nil}, {5, nil}},
		"3 families: 2, 4, 5":                   {{2, nil}, {4, nil}, {5, nil}},
		"2, 4 und 5 Personen":                   {{2, nil}, {4, nil}, {5, nil}},
		"2 adults; 2 adults + 2 kids (6, 9)":    {{2, nil}, {2, []int{6, 9}}},
		"2 adults and 2 children (6 and 9), 3":  {{2, []int{6, 9}}, {3, nil}},
		"2 Erwachsene, 4 (6, 9), 5 (3, 11, 14)": {{2, nil}, {2, []int{6, 9}}, {2, []int{3, 11, 14}}},
		"2+2, 2+3":                              {{2, []int{10, 10}}, {2, []int{10, 10, 10}}},
	} {
		if got, err := parseParties(in); err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("%q: %+v, %v; want %+v", in, got, err, want)
		}
	}
	for _, in := range []string{"", "5", "us and them", "2 kids, 3", "2 (6, 9), 3", "2, 99", "1,1,1,1,1,1,1", "0, 2"} {
		if got, err := parseParties(in); err == nil {
			t.Errorf("%q accepted: %+v", in, got)
		}
	}
}

func TestParseStay(t *testing.T) {
	today := time.Date(2026, 12, 26, 9, 0, 0, 0, time.UTC)
	for in, want := range map[string]string{
		"10.7.2027 – 17.7.2027":       "2027-07-10 2027-07-17",
		"10.07.27-17.07.27":           "2027-07-10 2027-07-17",
		"10.-17.7.2027":               "2027-07-10 2027-07-17",
		"10.7. - 17.7.":               "2027-07-10 2027-07-17",
		"10/7/2027 to 24/7/2027":      "2027-07-10 2027-07-24",
		"2027-07-10 2027-07-17":       "2027-07-10 2027-07-17",
		"10–17 July 2027":             "2027-07-10 2027-07-17",
		"10 to 17 July":               "2027-07-10 2027-07-17",
		"10. bis 17. Juli 2027":       "2027-07-10 2027-07-17",
		"10 July to 7 August 2027":    "2027-07-10 2027-08-07",
		"July 10, 2027":               "2027-07-10 2027-07-17",
		"10 July 2027, 2 weeks":       "2027-07-10 2027-07-24",
		"10. Juli, 10 Nächte":         "2027-07-10 2027-07-20",
		"28 December - 4 January":     "2026-12-28 2027-01-04",
		"28 Dec to 4 Jan 2028":        "2027-12-28 2028-01-04",
		"from 3rd of July for a week": "2027-07-03 2027-07-10",
	} {
		from, to, err := parseStay(in, today)
		if got := from.Format("2006-01-02") + " " + to.Format("2006-01-02"); err != nil || got != want {
			t.Errorf("%q: %s, %v; want %s", in, got, err, want)
		}
	}
	for _, in := range []string{"", "summer", "10.7.2025 - 17.7.2025", "17.7.2027 - 10.7.2027", "31.6.2027", "1.5.2027 - 30.9.2027",
		"1.7.2027, 2.7.2027, 3.7.2027"} {
		if from, to, err := parseStay(in, today); err == nil {
			t.Errorf("%q accepted: %s %s", in, from, to)
		}
	}
}

// The app's pickers write this text (apps/web/src/lib/trip.ts).
func TestReadsWhatThePickersWrite(t *testing.T) {
	got, err := parseParties("2, 4 (6, 9), 2 (0), 5 (3, 11, 14)")
	if err != nil {
		t.Fatal(err)
	}
	want := []party{{Adults: 2}, {Adults: 2, Ages: []int{6, 9}}, {Adults: 1, Ages: []int{0}}, {Adults: 2, Ages: []int{3, 11, 14}}}
	if len(got) != len(want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i].Adults != want[i].Adults || !slices.Equal(got[i].Ages, want[i].Ages) {
			t.Errorf("family %d: got %+v, want %+v", i+1, got[i], want[i])
		}
	}
	today := time.Date(2026, 12, 26, 0, 0, 0, 0, time.UTC)
	from, to, err := parseStay("28.12.2027 – 4.1.2028", today)
	if err != nil {
		t.Fatal(err)
	}
	if from.Format(isoDay) != "2027-12-28" || to.Format(isoDay) != "2028-01-04" {
		t.Errorf("got %s to %s", from.Format(isoDay), to.Format(isoDay))
	}
}
