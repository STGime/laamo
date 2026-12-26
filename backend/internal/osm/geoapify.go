package osm

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"math"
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
	mu    sync.Mutex
	cache map[string]cached
	now   func() time.Time
}

// Broad: the categories to look through when the kind has no category of
// its own (the caller then filters by words in the name).
var Broad = []string{"commercial", "catering", "service", "office", "healthcare", "accommodation", "education", "pet", "childcare"}

// ErrNotConfigured: no API key.
var ErrNotConfigured = errors.New("osm: no Geoapify API key")

func (g *Geoapify) init() {
	g.once.Do(func() {
		g.limit = search.NewLimiter(4) // under the free plan's 5/s
		g.cache = map[string]cached{}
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
	if err := g.limit.Wait(ctx); err != nil {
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

// PinMap is a small map like StaticMap that shows several places.
func (g *Geoapify) PinMap(ctx context.Context, pins [][2]float64) ([]byte, error) {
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

// MapView is what a map to look around on shows: its middle and how close
// it is. Zoom is the map service's: the world is 512·2^Zoom points wide.
type MapView struct {
	Lat, Lon, Zoom float64
}

const (
	// The big map is 560×420 points; a pin is drawn above its place.
	viewWidth, viewHeight = 560, 420
	MinZoom, MaxZoom      = 3, 19
	// fitZoom: a first look is never closer than this (about 400 m across).
	fitZoom = 16
)

// mercY is where a latitude is between the top (0) and the bottom (1) of
// the map of the world.
func mercY(lat float64) float64 {
	r := lat * math.Pi / 180
	return (1 - math.Log(math.Tan(r)+1/math.Cos(r))/math.Pi) / 2
}

// FitView is the view that shows all pins with room around them.
func FitView(pins [][2]float64) MapView {
	south, west, north, east := 90.0, 180.0, -90.0, -180.0
	for _, p := range pins {
		south, north = min(south, p[0]), max(north, p[0])
		west, east = min(west, p[1]), max(east, p[1])
	}
	zoom := float64(fitZoom)
	if span := (east - west) / 360; span > 0 {
		zoom = min(zoom, math.Log2(0.6*viewWidth/(512*span)))
	}
	if span := mercY(south) - mercY(north); span > 0 {
		zoom = min(zoom, math.Log2(0.5*viewHeight/(512*span)))
	}
	// Half steps: the same pins give the same picture, and + and − land on
	// views others looked at too.
	zoom = max(MinZoom, math.Floor(zoom*2)/2)
	return MapView{Lat: (south + north) / 2, Lon: (west + east) / 2, Zoom: zoom}
}

// ViewMap is a bigger map (JPEG, 560×420) of the pins, to look around on:
// its middle and zoom are the caller's. Kept like the small maps.
func (g *Geoapify) ViewMap(ctx context.Context, pins [][2]float64, v MapView) ([]byte, error) {
	if g.APIKey == "" {
		return nil, ErrNotConfigured
	}
	if len(pins) == 0 {
		return nil, errors.New("osm: no pins")
	}
	if !(math.Abs(v.Lat) <= 85 && math.Abs(v.Lon) <= 180 && v.Zoom >= MinZoom && v.Zoom <= MaxZoom) {
		return nil, fmt.Errorf("osm: bad view %v", v)
	}
	g.init()
	markers := make([]string, len(pins))
	for i, p := range pins {
		markers[i] = fmt.Sprintf("lonlat:%.5f,%.5f;color:#ff3b5c;size:medium", p[1], p[0])
	}
	marker := strings.Join(markers, "|")
	at := fmt.Sprintf("%.5f,%.5f", v.Lon, v.Lat)
	zoom := strconv.FormatFloat(v.Zoom, 'f', 1, 64)
	key := "view|" + at + "|" + zoom + "|" + marker
	g.mu.Lock()
	if e, ok := g.cache[key]; ok && g.now().Before(e.expires) {
		g.mu.Unlock()
		return e.val.([]byte), nil
	}
	g.mu.Unlock()
	body, err := g.raw(ctx, cmp.Or(g.MapsURL, "https://maps.geoapify.com"), "/v1/staticmap", url.Values{
		"style": {"osm-bright-grey"}, "width": {strconv.Itoa(viewWidth)}, "height": {strconv.Itoa(viewHeight)}, "scaleFactor": {"2"},
		"center": {"lonlat:" + at}, "zoom": {zoom}, "marker": {marker},
	})
	if err != nil {
		return nil, err
	}
	g.remember(key, body, 7*24*time.Hour)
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
