package api_test

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/STGime/laamo/backend/internal/api"
	"github.com/STGime/laamo/backend/internal/engine"
	"github.com/STGime/laamo/backend/internal/holidu"
	"github.com/STGime/laamo/backend/internal/osm"
	"github.com/STGime/laamo/backend/internal/store"
	"github.com/STGime/laamo/backend/internal/store/memory"
)

func TestLists(t *testing.T) {
	st := memory.New()
	srv := httptest.NewServer(api.NewServer(api.Deps{Store: st, Auth: fakeAuth{"anna": anna, "ben": ben}}).Handler())
	t.Cleanup(srv.Close)
	e := env{url: srv.URL, store: st}
	ctx := context.Background()
	ws := st.PutWorkspace(store.Workspace{UserID: anna.ID, Name: "Bäckerei", Locale: "en", Timezone: "Europe/Berlin"})
	st.PutMember(store.Member{WorkspaceID: ws.ID, UserID: anna.ID, Role: store.RoleOwner})
	c := e.client(t, "anna")

	created := must(c.CreateListWithResponse(ctx, wsID(ws.ID), api.NewList{Name: "  Leads "}))
	if created.StatusCode() != 201 || created.JSON201.Name != "Leads" || created.JSON201.Rows != 0 {
		t.Fatalf("create: %d %s", created.StatusCode(), created.Body)
	}
	l := created.JSON201
	if r := must(c.CreateListWithResponse(ctx, wsID(ws.ID), api.NewList{Name: "Leads"})); r.StatusCode() != 409 {
		t.Fatalf("same name: %d", r.StatusCode())
	}
	clock := time.Date(2026, 11, 1, 9, 0, 0, 0, time.UTC)
	for _, d := range []map[string]any{
		{"name": "Café Kuchenzeit", "email": "hallo@kuchenzeit.de", "rating": 4.5},
		{"name": "eiscafé Venezia", "note": "=HYPERLINK(\"evil\")"},
		{"name": "Bäckerei Ost", "rating": 3.0},
	} {
		clock = clock.Add(time.Hour)
		r := store.ListRow{WorkspaceID: ws.ID, UserID: anna.ID, ListID: l.Id.String(), Data: d, CreatedAt: clock}
		if err := st.AddListRow(ctx, &r); err != nil {
			t.Fatal(err)
		}
	}
	cols := []map[string]any{{"key": "name"}, {"key": "email"}, {"key": "rating"}, {"key": "note"}}
	_, _ = st.UpdateList(ctx, l.Id.String(), store.ListPatch{Columns: &cols})

	// Newest first by default; search; sort by a column.
	got := must(c.GetListWithResponse(ctx, l.Id, nil)).JSON200
	if got.Matching != 3 || got.Rows[0].Data["name"] != "Bäckerei Ost" || len(got.Columns) != 4 || got.List.Rows != 3 {
		t.Fatalf("list %+v", got)
	}
	q, sortBy, asc := "CAFÉ", "name", api.Asc
	got = must(c.GetListWithResponse(ctx, l.Id, &api.GetListParams{Q: &q, Sort: &sortBy, Order: &asc})).JSON200
	if got.Matching != 2 || got.Rows[0].Data["name"] != "Café Kuchenzeit" {
		t.Fatalf("search+sort %+v", got.Rows)
	}
	sortBy = "rating"
	got = must(c.GetListWithResponse(ctx, l.Id, &api.GetListParams{Sort: &sortBy, Order: &asc})).JSON200
	if got.Rows[0].Data["name"] != "Bäckerei Ost" || got.Rows[2].Data["name"] != "eiscafé Venezia" { // empty last
		t.Fatalf("by rating %v", got.Rows)
	}

	// CSV: header, BOM, formulas defused.
	res := must(c.ExportListWithResponse(ctx, l.Id))
	body := string(res.Body)
	if res.StatusCode() != 200 || !strings.HasPrefix(body, "\ufeffname,email,rating,note,saved_at\n") || !strings.Contains(body, `"'=HYPERLINK(""evil"")"`) {
		t.Fatalf("csv %d:\n%s", res.StatusCode(), body)
	}

	// Someone else sees nothing.
	b := e.client(t, "ben")
	if r := must(b.GetListWithResponse(ctx, l.Id, nil)); r.StatusCode() != 404 {
		t.Fatalf("ben: %d", r.StatusCode())
	}

	// Share: a public read-only link, until it's turned off.
	shared := must(c.ShareListWithResponse(ctx, l.Id)).JSON200
	if shared.ShareToken == nil || len(*shared.ShareToken) < 30 {
		t.Fatalf("share %+v", shared)
	}
	public := func() (int, string) { // no sign-in
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+api.BaseURL+"/shared/lists/"+*shared.ShareToken, nil)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = res.Body.Close() }()
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(b)
	}
	if code, body := public(); code != 200 || !strings.Contains(body, "Kuchenzeit") {
		t.Fatalf("public: %d %s", code, body)
	}
	if r := must(c.UnshareListWithResponse(ctx, l.Id)); r.StatusCode() != 204 {
		t.Fatalf("unshare %d", r.StatusCode())
	}
	if code, _ := public(); code != 404 {
		t.Fatalf("after unshare: %d", code)
	}

	// Empty it: rows go, the list stays. Not for someone else.
	if r := must(e.client(t, "ben").EmptyListWithResponse(ctx, l.Id)); r.StatusCode() != 404 {
		t.Fatalf("ben empties: %d", r.StatusCode())
	}
	extra := store.ListRow{WorkspaceID: ws.ID, UserID: anna.ID, ListID: l.Id.String(), Data: map[string]any{"name": "Extra"}}
	_ = st.AddListRow(ctx, &extra)
	if n, _ := st.CountListRows(ctx, l.Id.String()); n != 4 {
		t.Fatalf("before emptying: %d", n)
	}
	if r := must(c.EmptyListWithResponse(ctx, l.Id)); r.StatusCode() != 204 {
		t.Fatalf("empty: %d", r.StatusCode())
	}
	if got := must(c.GetListWithResponse(ctx, l.Id, nil)).JSON200; got.List.Rows != 0 || got.List.Name != "Leads" {
		t.Fatalf("after emptying %+v", got.List)
	}
	for _, d := range []map[string]any{{"name": "Café Kuchenzeit"}, {"name": "eiscafé Venezia"}, {"name": "Bäckerei Ost"}} {
		r := store.ListRow{WorkspaceID: ws.ID, UserID: anna.ID, ListID: l.Id.String(), Data: d}
		_ = st.AddListRow(ctx, &r)
	}
	got = must(c.GetListWithResponse(ctx, l.Id, nil)).JSON200

	// Delete a row, rename, delete the list.
	if r := must(c.DeleteListRowWithResponse(ctx, l.Id, got.Rows[0].Id)); r.StatusCode() != 204 {
		t.Fatalf("delete row %d", r.StatusCode())
	}
	if r := must(c.UpdateListWithResponse(ctx, l.Id, api.NewList{Name: "Cafés"})); r.StatusCode() != 200 || r.JSON200.Rows != 2 {
		t.Fatalf("rename %d %s", r.StatusCode(), r.Body)
	}
	if ls := must(c.ListListsWithResponse(ctx, wsID(ws.ID))).JSON200; len(*ls) != 1 || (*ls)[0].Name != "Cafés" {
		t.Fatalf("lists %+v", ls)
	}
	if r := must(c.DeleteListWithResponse(ctx, l.Id)); r.StatusCode() != 204 {
		t.Fatalf("delete %d", r.StatusCode())
	}
	if n, _ := st.CountListRows(ctx, l.Id.String()); n != 0 {
		t.Fatalf("rows left: %d", n)
	}
}

// "Add to list" from the Feed: picked cards from a result become rows;
// duplicates are skipped; cards come from the run, not the request.
func TestAddToListFromFeed(t *testing.T) {
	st := memory.New()
	srv := httptest.NewServer(api.NewServer(api.Deps{Store: st, Auth: fakeAuth{"anna": anna, "ben": ben}}).Handler())
	t.Cleanup(srv.Close)
	e := env{url: srv.URL, store: st}
	ctx := context.Background()
	ws := st.PutWorkspace(store.Workspace{UserID: anna.ID, Name: "Bäckerei", Locale: "en", Timezone: "Europe/Berlin"})
	st.PutMember(store.Member{WorkspaceID: ws.ID, UserID: anna.ID, Role: store.RoleOwner})
	c := e.client(t, "anna")

	runID, stepID := store.NewID(), store.NewID()
	var cards []store.Card
	var ids []string
	for i, title := range []string{"Flour prices rise", "New hygiene rules", "Christmas market fees"} {
		id := store.NewID()
		ids = append(ids, id)
		cards = append(cards, store.Card{WorkspaceID: ws.ID, UserID: anna.ID, RunID: runID, StepID: stepID, CardID: id,
			Position: i, Kind: "web_result", Data: map[string]any{"title": title, "url": "https://news.example/" + id, "page_text": "long"}})
	}
	if err := st.InsertCards(ctx, cards); err != nil {
		t.Fatal(err)
	}
	fc := store.FeedCard{WorkspaceID: ws.ID, UserID: anna.ID, RunID: &runID, StepID: &stepID, Type: "result", Title: "3 new cards"}
	if err := st.CreateFeedCard(ctx, &fc); err != nil {
		t.Fatal(err)
	}
	l := must(c.CreateListWithResponse(ctx, wsID(ws.ID), api.NewList{Name: "Read later"})).JSON201

	pick := []openapi_types.UUID{wsID(ids[0]), wsID(ids[2])}
	r := must(c.AddListRowsWithResponse(ctx, l.Id, api.AddListRows{FeedCardId: wsID(fc.ID), CardIds: &pick}))
	if r.StatusCode() != 200 || r.JSON200.Added != 2 || r.JSON200.Duplicates != 0 || r.JSON200.List.Rows != 2 {
		t.Fatalf("add: %d %s", r.StatusCode(), r.Body)
	}
	rows, _ := st.ListRows(ctx, l.Id.String(), 0)
	for _, row := range rows {
		if row.Data["page_text"] != nil || row.Data["url"] == nil {
			t.Fatalf("row %v", row.Data)
		}
	}
	// All of them: two are there already.
	r = must(c.AddListRowsWithResponse(ctx, l.Id, api.AddListRows{FeedCardId: wsID(fc.ID)}))
	if r.JSON200.Added != 1 || r.JSON200.Duplicates != 2 {
		t.Fatalf("all: %s", r.Body)
	}
	// A card that isn't on this Feed card.
	bad := []openapi_types.UUID{wsID(store.NewID())}
	if r := must(c.AddListRowsWithResponse(ctx, l.Id, api.AddListRows{FeedCardId: wsID(fc.ID), CardIds: &bad})); r.StatusCode() != 400 {
		t.Fatalf("unknown card: %d", r.StatusCode())
	}
	// A summary's source links (Morning Briefing): chosen by their url.
	sum := store.FeedCard{WorkspaceID: ws.ID, UserID: anna.ID, RunID: &runID, Type: "result", Title: "Done",
		Payload: map[string]any{"links": []any{
			map[string]any{"title": "Metzger-Ranking", "url": "https://www.rbb24.de/metzger"},
			map[string]any{"title": "Insolvenz", "url": "https://bild.de/insolvenz"},
			map[string]any{"title": "Bad", "url": "javascript:alert(1)"},
		}}}
	_ = st.CreateFeedCard(ctx, &sum)
	links := []string{"https://www.rbb24.de/metzger"}
	r = must(c.AddListRowsWithResponse(ctx, l.Id, api.AddListRows{FeedCardId: wsID(sum.ID), Links: &links}))
	if r.StatusCode() != 200 || r.JSON200.Added != 1 {
		t.Fatalf("link: %d %s", r.StatusCode(), r.Body)
	}
	if row, _ := st.GetListRowByKey(ctx, l.Id.String(), "url:https://rbb24.de/metzger"); row.Data["title"] != "Metzger-Ranking" {
		t.Fatalf("link row %+v", row)
	}
	links = []string{"https://evil.example/not-on-the-card"}
	if r := must(c.AddListRowsWithResponse(ctx, l.Id, api.AddListRows{FeedCardId: wsID(sum.ID), Links: &links})); r.StatusCode() != 400 {
		t.Fatalf("made-up link: %d", r.StatusCode())
	}
	// No step, no cards: everything means its (safe) links.
	r = must(c.AddListRowsWithResponse(ctx, l.Id, api.AddListRows{FeedCardId: wsID(sum.ID)}))
	if r.JSON200.Added != 1 || r.JSON200.Duplicates != 1 {
		t.Fatalf("all links: %s", r.Body)
	}

	// The summary card itself (as an older app asked for it): its links, not its text.
	sumStep := store.NewID()
	_ = st.InsertCards(ctx, []store.Card{{WorkspaceID: ws.ID, UserID: anna.ID, RunID: runID, StepID: sumStep, CardID: store.NewID(),
		Kind: "summary", Data: map[string]any{"summary": "Butchers ranked…", "sources": []any{
			map[string]any{"title": "Metzger-Ranking", "url": "https://www.rbb24.de/metzger"},
			map[string]any{"title": "Neu", "url": "https://example.org/neu"},
		}}}})
	sum2 := store.FeedCard{WorkspaceID: ws.ID, UserID: anna.ID, RunID: &runID, StepID: &sumStep, Type: "result", Title: "Done"}
	_ = st.CreateFeedCard(ctx, &sum2)
	r = must(c.AddListRowsWithResponse(ctx, l.Id, api.AddListRows{FeedCardId: wsID(sum2.ID)}))
	if r.JSON200.Added != 1 || r.JSON200.Duplicates != 1 {
		t.Fatalf("summary card: %s", r.Body)
	}
	if row, err := st.GetListRowByKey(ctx, l.Id.String(), "url:https://example.org/neu"); err != nil || row.Data["summary"] != nil {
		t.Fatalf("summary row %+v %v", row, err)
	}

	// Someone else can't add to it.
	if r := must(e.client(t, "ben").AddListRowsWithResponse(ctx, l.Id, api.AddListRows{FeedCardId: wsID(fc.ID)})); r.StatusCode() != 404 {
		t.Fatalf("ben: %d", r.StatusCode())
	}
}

type fakeMaps struct{ calls int }

func (f *fakeMaps) StaticMap(_ context.Context, lat, lon float64) ([]byte, error) {
	f.calls++
	return []byte("JPEG"), nil
}

func (f *fakeMaps) PinMap(_ context.Context, pins [][2]float64, labels []string) ([]byte, error) {
	if len(labels) > 0 {
		return fmt.Appendf(nil, "PINS %v %v", pins, labels), nil
	}
	return fmt.Appendf(nil, "PINS %v", pins), nil
}

func (f *fakeMaps) Tile(_ context.Context, z, x, y int) ([]byte, error) {
	return fmt.Appendf(nil, "TILE %d/%d/%d", z, x, y), nil
}

func (f *fakeMaps) Geocode(_ context.Context, q, _ string) (osm.Place, error) {
	if !strings.Contains(q, "Leipzig") {
		return osm.Place{}, osm.ErrNoPlace
	}
	return osm.Place{Name: q, Lat: 51.33, Lon: 12.33}, nil
}

func TestMap(t *testing.T) {
	st := memory.New()
	m := &fakeMaps{}
	srv := httptest.NewServer(api.NewServer(api.Deps{Store: st, Auth: fakeAuth{"anna": anna}, Maps: m}).Handler())
	t.Cleanup(srv.Close)
	c := env{url: srv.URL, store: st}.client(t, "anna")
	ctx := context.Background()
	r := must(c.GetMapWithResponse(ctx, &api.GetMapParams{Lat: new(float32(51.34)), Lon: new(float32(12.37))}))
	if r.StatusCode() != 200 || string(r.Body) != "JPEG" || r.HTTPResponse.Header.Get("Content-Type") != "image/jpeg" {
		t.Fatalf("map: %d %q", r.StatusCode(), r.Body)
	}
	if r := must(c.GetMapWithResponse(ctx, &api.GetMapParams{Lat: new(float32(99)), Lon: new(float32(12))})); r.StatusCode() != 400 {
		t.Fatalf("bad lat: %d", r.StatusCode())
	}
	if r := must(c.GetMapWithResponse(ctx, &api.GetMapParams{Pins: new("55.5,8.1;55.6,8.2")})); r.StatusCode() != 200 || string(r.Body) != "PINS [[55.5 8.1] [55.6 8.2]]" {
		t.Fatalf("pins: %d %q", r.StatusCode(), r.Body)
	}
	// Numbered pins: what is listed next to the map says which is which.
	if r := must(c.GetMapWithResponse(ctx, &api.GetMapParams{Pins: new("55.5,8.1;55.6,8.2"), Labels: new("1,3")})); r.StatusCode() != 200 || string(r.Body) != "PINS [[55.5 8.1] [55.6 8.2]] [1 3]" {
		t.Fatalf("labels: %d %q", r.StatusCode(), r.Body)
	}
	for _, bad := range []string{"1", "1,2,3", "1,abc", "1,;", "1,2|x"} {
		if r := must(c.GetMapWithResponse(ctx, &api.GetMapParams{Pins: new("55.5,8.1;55.6,8.2"), Labels: &bad})); r.StatusCode() != 400 {
			t.Fatalf("labels %q: %d", bad, r.StatusCode())
		}
	}
	for _, bad := range []string{"x", "1,2;", "NaN,1", "99,1", "1,1;1,1;1,1;1,1;1,1;1,1;1,1"} {
		if r := must(c.GetMapWithResponse(ctx, &api.GetMapParams{Pins: &bad})); r.StatusCode() != 400 {
			t.Fatalf("pins %q: %d", bad, r.StatusCode())
		}
	}
	// A card with an address only: looked up, then drawn.
	if r := must(c.GetMapWithResponse(ctx, &api.GetMapParams{Address: new("Zschochersche Straße 35, 04229 Leipzig")})); r.StatusCode() != 200 || string(r.Body) != "JPEG" {
		t.Fatalf("by address: %d %q", r.StatusCode(), r.Body)
	}
	if r := must(c.GetMapWithResponse(ctx, &api.GetMapParams{Address: new("nowhere at all")})); r.StatusCode() != 404 {
		t.Fatalf("unknown address: %d", r.StatusCode())
	}
	if r := must(c.GetMapWithResponse(ctx, &api.GetMapParams{})); r.StatusCode() != 400 {
		t.Fatalf("nothing given: %d", r.StatusCode())
	}
	// The map to look around on: tiles, kept by the browser, and where an
	// address is for its pin.
	tile := must(c.GetMapTileWithResponse(ctx, 14, 8564, 5123))
	if tile.StatusCode() != 200 || string(tile.Body) != "TILE 14/8564/5123" || tile.HTTPResponse.Header.Get("Content-Type") != "image/png" ||
		!strings.Contains(tile.HTTPResponse.Header.Get("Cache-Control"), "max-age=604800") {
		t.Fatalf("tile: %d %q %v", tile.StatusCode(), tile.Body, tile.HTTPResponse.Header)
	}
	for _, bad := range [][3]int{{2, 0, 0}, {19, 0, 0}, {14, 1 << 14, 0}} {
		if r := must(c.GetMapTileWithResponse(ctx, bad[0], bad[1], bad[2])); r.StatusCode() != 400 {
			t.Fatalf("tile %v: %d", bad, r.StatusCode())
		}
	}
	pin := must(c.GetMapPinWithResponse(ctx, &api.GetMapPinParams{Address: "Zschochersche Straße 35, 04229 Leipzig"}))
	if pin.StatusCode() != 200 || pin.JSON200.Lat != 51.33 || pin.JSON200.Lon != 12.33 {
		t.Fatalf("pin: %d %s", pin.StatusCode(), pin.Body)
	}
	if r := must(c.GetMapPinWithResponse(ctx, &api.GetMapPinParams{Address: "nowhere at all"})); r.StatusCode() != 404 {
		t.Fatalf("pin, unknown address: %d", r.StatusCode())
	}
	for _, path := range []string{"/map/tile/14/8564/5123", "/map/pin?address=Leipzig"} {
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+api.BaseURL+path, nil)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		if res.StatusCode != 401 {
			t.Fatalf("signed out, %s: %d", path, res.StatusCode)
		}
	}
	// Signed out: no map (it costs credits).
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+api.BaseURL+"/map?lat=1&lon=2", nil)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != 401 || m.calls != 2 {
		t.Fatalf("signed out: %d, %d calls", res.StatusCode, m.calls)
	}
	// No map service: 503.
	off := httptest.NewServer(api.NewServer(api.Deps{Store: st, Auth: fakeAuth{"anna": anna}}).Handler())
	t.Cleanup(off.Close)
	if r := must(env{url: off.URL, store: st}.client(t, "anna").GetMapWithResponse(ctx, &api.GetMapParams{Lat: new(float32(1)), Lon: new(float32(2))})); r.StatusCode() != 503 {
		t.Fatalf("off: %d", r.StatusCode())
	}
}

// Customer Finder (#52): its list "Leads" is made on install, and a second
// helper uses the same list.
func TestCustomerFinderInstall(t *testing.T) {
	st := memory.New()
	srv := httptest.NewServer(api.NewServer(api.Deps{Store: st, Auth: fakeAuth{"anna": anna}}).Handler())
	t.Cleanup(srv.Close)
	e := env{url: srv.URL, store: st}
	ctx := context.Background()
	ws := st.PutWorkspace(store.Workspace{UserID: anna.ID, Name: "Bäckerei", Locale: "de", Timezone: "Europe/Berlin",
		Profile: map[string]any{"city": "Leipzig"}})
	st.PutMember(store.Member{WorkspaceID: ws.ID, UserID: anna.ID, Role: store.RoleOwner})
	c := e.client(t, "anna")
	var lists []string
	for range 2 {
		r := must(c.CreateHelperWithResponse(ctx, wsID(ws.ID), api.NewHelper{Template: "customer-finder",
			Answers: map[string]string{"kind": "Cafés", "where": "Sachsen", "offer": "frische Kuchen für Cafés"}}))
		if r.StatusCode() != 201 {
			t.Fatalf("install: %d %s", r.StatusCode(), r.Body)
		}
		bricks := must(c.GetHelperStackWithResponse(ctx, r.JSON201.Helper.Id)).JSON200.Stack.Bricks
		if bricks[1].Config["what"] != "Cafés" || bricks[1].Config["where"] != "Sachsen" || bricks[1].Config["radius_km"] != "whole" ||
			bricks[1].Config["skip_list"] != bricks[2].Config["list"] || bricks[2].Type != "do.list" || bricks[2].Config["only_new"] != true {
			t.Fatalf("stack %+v", bricks)
		}
		id, _ := bricks[2].Config["list"].(string)
		lists = append(lists, id)
	}
	l, err := st.GetList(ctx, lists[0])
	if err != nil || l.Name != "Leads" || l.WorkspaceID != ws.ID || lists[1] != lists[0] {
		t.Fatalf("list %+v %v, ids %v", l, err, lists)
	}
	if got, _ := st.GetWorkspace(ctx, ws.ID); got.Profile["offer"] != "frische Kuchen für Cafés" {
		t.Fatalf("offer not remembered: %v", got.Profile)
	}
}

// Pictures from Draw a picture: members of their workspace only.
func TestImage(t *testing.T) {
	st := memory.New()
	blobs := &engine.MemoryBlobs{}
	srv := httptest.NewServer(api.NewServer(api.Deps{Store: st, Auth: fakeAuth{"anna": anna, "ben": ben}, Blobs: blobs}).Handler())
	t.Cleanup(srv.Close)
	e := env{url: srv.URL, store: st}
	ctx := context.Background()
	ws := st.PutWorkspace(store.Workspace{UserID: anna.ID, Name: "Bäckerei", Locale: "en", Timezone: "Europe/Berlin"})
	st.PutMember(store.Member{WorkspaceID: ws.ID, UserID: anna.ID, Role: store.RoleOwner})
	path := "images/" + ws.ID + "/" + store.NewID() + "/c1.jpg"
	_ = blobs.Put(ctx, path, []byte("JPEG"))
	r := must(e.client(t, "anna").GetImageWithResponse(ctx, &api.GetImageParams{Path: path}))
	if r.StatusCode() != 200 || string(r.Body) != "JPEG" || r.HTTPResponse.Header.Get("Content-Type") != "image/jpeg" {
		t.Fatalf("anna: %d %q", r.StatusCode(), r.Body)
	}
	if r := must(e.client(t, "ben").GetImageWithResponse(ctx, &api.GetImageParams{Path: path})); r.StatusCode() != 404 {
		t.Fatalf("ben: %d", r.StatusCode())
	}
	if r := must(e.client(t, "anna").GetImageWithResponse(ctx, &api.GetImageParams{Path: "images/../../etc/passwd"})); r.StatusCode() == 200 {
		t.Fatal("odd path served")
	}
}

type fakePhotos struct{}

func (fakePhotos) Photo(_ context.Context, id string) ([]byte, error) {
	switch id[0] {
	case 'a':
		return []byte("JPEG"), nil
	case 'b':
		return nil, holidu.ErrNoPhoto
	}
	return nil, holidu.ErrBusy
}

func TestHomePhoto(t *testing.T) {
	st := memory.New()
	srv := httptest.NewServer(api.NewServer(api.Deps{Store: st, Auth: fakeAuth{"anna": anna}, HomePhotos: fakePhotos{}}).Handler())
	t.Cleanup(srv.Close)
	const rest = "5f36b57-7d80-4433-9d92-67858cb55775"
	get := func(who, id string) (int, string) {
		req, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, srv.URL+"/api/home-photo?id="+id, nil)
		if who != "" {
			req.Header.Set("Authorization", "Bearer "+who)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = res.Body.Close() }()
		return res.StatusCode, res.Header.Get("Content-Type")
	}
	if code, kind := get("anna", "a"+rest); code != 200 || kind != "image/jpeg" {
		t.Errorf("%d %s", code, kind)
	}
	for id, want := range map[string]int{"b" + rest: 404, "c" + rest: 503, "https://evil.com/x.jpg": 400} {
		if code, _ := get("anna", id); code != want {
			t.Errorf("%s: %d, want %d", id, code, want)
		}
	}
	if code, _ := get("", "a"+rest); code != 401 {
		t.Errorf("signed out: %d", code)
	}
}
