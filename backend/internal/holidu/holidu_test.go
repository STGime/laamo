package holidu

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

const answer = `{"jsonrpc":"2.0","id":1,"result":{"structuredContent":{"hasMorePages":true,"totalCount":31,"page":1,"ignoredFilters":[],"offers":[
{"offerId":"1","name":"Strandhus","location":"Vejers Strand","latitude":55.61,"longitude":8.14,"bedrooms":2,"maxGuests":4,"areaSquareMeters":null,
"checkIn":"2027-07-10","checkOut":"2027-07-17","totalPrice":1446,"currency":"EUR","rating":9.4,"bookingLink":"https://www.holidu.de/d/1","mainImageUrl":null},
{"offerId":"2","name":null,"latitude":null,"longitude":null,"bookingLink":""}]}}}`

func TestSearch(t *testing.T) {
	status, body := 200, answer
	var got struct {
		Method string `json:"method"`
		Params struct {
			Name      string         `json:"name"`
			Arguments map[string]any `json:"arguments"`
		} `json:"params"`
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&got)
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()
	c := &Client{URL: srv.URL}
	q := Query{Lat: 55.558, Lon: 8.13, RadiusKM: 10, CheckIn: "2027-07-10", CheckOut: "2027-07-17", Adults: 2, ChildAges: []int{6, 9}, Country: "DE"}
	p, err := c.Search(context.Background(), q)
	if err != nil || !p.More || p.Total != 31 || len(p.Offers) != 2 {
		t.Fatalf("%+v %v", p, err)
	}
	if o := p.Offers[0]; o.Name != "Strandhus" || *o.Lat != 55.61 || o.TotalPrice != 1446 || o.AreaM2 != 0 || o.BookingLink() == "" {
		t.Errorf("offer %+v", o)
	}
	if p.Offers[1].Lat != nil {
		t.Error("a home without a place got one")
	}
	a := got.Params.Arguments
	if got.Method != "tools/call" || got.Params.Name != "search_vacation_rentals" || a["latitude"] != 55.558 || a["checkIn"] != "2027-07-10" ||
		a["page"] != 1.0 || len(a["childrenAges"].([]any)) != 2 || a["destination"] != nil {
		t.Errorf("asked %+v", got)
	}

	// The same answer as a server-sent event.
	one, _ := json.Marshal(json.RawMessage(answer))
	body = "event: message\ndata: " + string(one) + "\n\n"
	if p, err := c.Search(context.Background(), q); err != nil || len(p.Offers) != 2 {
		t.Errorf("event: %+v %v", p, err)
	}
	for _, b := range []string{"", "<html>", `{"jsonrpc":"2.0","id":1,"error":{"message":"no"}}`, `{"result":{"isError":true,"content":[{"text":"bad dates"}]}}`, `{"result":{}}`} {
		body = b
		if _, err := c.Search(context.Background(), q); err == nil || errors.Is(err, ErrBusy) {
			t.Errorf("%q: %v", b, err)
		}
	}
	for _, s := range []int{429, 503} {
		status = s
		if _, err := c.Search(context.Background(), q); !errors.Is(err, ErrBusy) {
			t.Errorf("%d: %v", s, err)
		}
	}
}

func TestBookingLink(t *testing.T) {
	for link, ok := range map[string]bool{
		"https://www.holidu.de/d/1?x=1": true, "https://holidu.com/d/1": true, "https://www.holidu.co.uk/d/1": true,
		"http://www.holidu.de/d/1": false, "https://holidu.evil.com/d": false, "https://evil.com/holidu.de": false,
		"https://notholidu.de/d": false, "javascript:alert(1)": false, "": false,
	} {
		if got := (Offer{Link: link}).BookingLink() != ""; got != ok {
			t.Errorf("%q: %v", link, got)
		}
	}
}
