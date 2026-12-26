// Package holidu searches holiday homes with Holidu's public Search MCP
// (https://developer.holidu.com/reference/search-mcp): read-only, no key.
// Every offer has its coordinates, a price for the dates asked and a link
// to book it on Holidu.
//
// Always search around a point. A place Holidu doesn't know by name isn't
// an error there: "Blåvand" gave homes from half of Denmark while saying it
// had found Blåvand.
package holidu

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/STGime/laamo/backend/internal/search"
)

const (
	DefaultURL = "https://api.holidu.com/search/agents/mcp"
	userAgent  = "Laamo/0.1 (+https://laamo.app/bot)"
	protocol   = "2025-06-18"
	maxBytes   = 8 << 20
)

// ErrBusy: Holidu didn't answer or asks us to slow down; try later.
var ErrBusy = errors.New("holidu: not answering")

// houses: whole homes, not rooms or hotels.
var houses = []string{"VACATION_HOME", "COTTAGE", "BUNGALOW", "CABIN", "LOG_CABIN", "CHALET", "VILLA", "BEACH_HOUSE", "STUGA",
	"FINCA", "GITE", "HUT", "CASA_RUSTICA", "TRULLO"}

// Query is one search: homes free for these exact dates.
type Query struct {
	Lat, Lon  float64
	RadiusKM  float64 // 0.5–50
	CheckIn   string  // YYYY-MM-DD
	CheckOut  string
	Adults    int
	ChildAges []int
	Page      int    // from 1
	Country   string // where the user lives: decides currency and booking site
	Locale    string // de-DE, en-GB
}

// Offer is one home, with its price for the dates and guests asked.
type Offer struct {
	ID         string   `json:"offerId"`
	Name       string   `json:"name"`
	Location   string   `json:"location"`
	Lat        *float64 `json:"latitude"`
	Lon        *float64 `json:"longitude"`
	Bedrooms   int      `json:"bedrooms"`
	MaxGuests  int      `json:"maxGuests"`
	AreaM2     int      `json:"areaSquareMeters"`
	CheckIn    string   `json:"checkIn"`
	CheckOut   string   `json:"checkOut"`
	TotalPrice int      `json:"totalPrice"`
	Currency   string   `json:"currency"`
	Rating     float64  `json:"rating"` // 0–10, 0 = none
	Link       string   `json:"bookingLink"`
	Image      string   `json:"mainImageUrl"`
}

// Page is one page of offers (20).
type Page struct {
	Offers []Offer `json:"offers"`
	More   bool    `json:"hasMorePages"`
	Total  int     `json:"totalCount"`
}

// Client talks to the Search MCP. The zero value uses the public server.
type Client struct {
	URL  string
	HTTP *http.Client
	// Limit spaces the calls out; nil = none.
	Limit *search.Limiter
}

// Search returns one page of homes. The server keeps no session, so each
// call stands alone.
func (c *Client) Search(ctx context.Context, q Query) (Page, error) {
	args := map[string]any{
		"latitude": q.Lat, "longitude": q.Lon, "radiusKm": q.RadiusKM,
		"checkIn": q.CheckIn, "checkOut": q.CheckOut, "adults": q.Adults, "page": max(1, q.Page),
		"propertyTypes": houses,
	}
	if len(q.ChildAges) > 0 {
		args["childrenAges"] = q.ChildAges
	}
	if q.Country != "" {
		args["country"] = q.Country
	}
	if q.Locale != "" {
		args["locale"] = q.Locale
	}
	body, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call",
		"params": map[string]any{"name": "search_vacation_rentals", "arguments": args}})
	if err != nil {
		return Page{}, err
	}
	if c.Limit != nil {
		if err := c.Limit.Wait(ctx); err != nil {
			return Page{}, err
		}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, cmp.Or(c.URL, DefaultURL), bytes.NewReader(body))
	if err != nil {
		return Page{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("MCP-Protocol-Version", protocol)
	req.Header.Set("User-Agent", userAgent)
	hc := c.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 30 * time.Second}
	}
	res, err := hc.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return Page{}, ctx.Err()
		}
		return Page{}, fmt.Errorf("%w: %w", ErrBusy, err)
	}
	defer func() { _ = res.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(res.Body, maxBytes))
	if err != nil {
		return Page{}, fmt.Errorf("%w: %w", ErrBusy, err)
	}
	switch {
	case res.StatusCode == http.StatusTooManyRequests || res.StatusCode >= 500:
		return Page{}, fmt.Errorf("%w: %s", ErrBusy, res.Status)
	case res.StatusCode != http.StatusOK:
		return Page{}, fmt.Errorf("holidu: %s", res.Status)
	}
	return parse(raw)
}

// parse reads the answer: JSON, or the same JSON as a server-sent event.
func parse(raw []byte) (Page, error) {
	var msg struct {
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
		Result *struct {
			IsError bool  `json:"isError"`
			Data    *Page `json:"structuredContent"`
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
		} `json:"result"`
	}
	if err := json.Unmarshal(eventData(raw), &msg); err != nil {
		return Page{}, fmt.Errorf("holidu: answer not understood: %w", err)
	}
	switch {
	case msg.Error != nil:
		return Page{}, fmt.Errorf("holidu: %s", cut(msg.Error.Message))
	case msg.Result == nil:
		return Page{}, errors.New("holidu: empty answer")
	case msg.Result.IsError:
		text := "search failed"
		if len(msg.Result.Content) > 0 {
			text = msg.Result.Content[0].Text
		}
		return Page{}, fmt.Errorf("holidu: %s", cut(text))
	case msg.Result.Data == nil:
		return Page{}, errors.New("holidu: answer without offers")
	}
	return *msg.Result.Data, nil
}

func eventData(raw []byte) []byte {
	if t := bytes.TrimSpace(raw); bytes.HasPrefix(t, []byte("{")) {
		return t
	}
	var last []byte
	sc := bufio.NewScanner(bytes.NewReader(raw))
	sc.Buffer(nil, maxBytes)
	for sc.Scan() {
		if d, ok := bytes.CutPrefix(sc.Bytes(), []byte("data:")); ok {
			last = bytes.Clone(d)
		}
	}
	return last
}

func cut(s string) string {
	if r := []rune(strings.TrimSpace(s)); len(r) > 200 {
		return string(r[:200]) + "…"
	}
	return strings.TrimSpace(s)
}

// BookingLink returns the offer's link if it leads to Holidu, else "".
func (o Offer) BookingLink() string {
	u, err := url.Parse(o.Link)
	if err != nil || u.Scheme != "https" {
		return ""
	}
	host := "." + strings.ToLower(u.Hostname())
	i := strings.LastIndex(host, ".holidu.")
	if i < 0 {
		return ""
	}
	// holidu.de, holidu.com, holidu.co.uk, but not holidu.evil.com.
	switch tld := host[i+len(".holidu."):]; {
	case len(tld) == 2 || tld == "com", strings.HasPrefix(tld, "co.") && len(tld) == 5, strings.HasPrefix(tld, "com.") && len(tld) == 6:
		return o.Link
	}
	return ""
}
