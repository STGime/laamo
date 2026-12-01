package api_test

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/STGime/laamo/backend/internal/api"
	"github.com/STGime/laamo/backend/internal/store"
	"github.com/STGime/laamo/backend/internal/store/memory"
)

// A checklist: add items, tick them, change them, remove them, clear what
// is done. What's still to do comes first, in the order it was added.
func TestChecklist(t *testing.T) {
	st := memory.New()
	srv := httptest.NewServer(api.NewServer(api.Deps{Store: st, Auth: fakeAuth{"anna": anna, "ben": ben}}).Handler())
	t.Cleanup(srv.Close)
	e := env{url: srv.URL, store: st}
	ctx := context.Background()
	ws := st.PutWorkspace(store.Workspace{UserID: anna.ID, Name: "Home", Locale: "en", Timezone: "Europe/Berlin"})
	st.PutMember(store.Member{WorkspaceID: ws.ID, UserID: anna.ID, Role: store.RoleOwner})
	c := e.client(t, "anna")

	created := must(c.CreateListWithResponse(ctx, wsID(ws.ID), api.NewList{Name: "Shopping", Kind: new(api.Checklist)}))
	if created.StatusCode() != 201 || created.JSON201.Kind != api.Checklist || *created.JSON201.Open != 0 {
		t.Fatalf("create: %d %s", created.StatusCode(), created.Body)
	}
	id := created.JSON201.Id
	var items []api.ListRow
	for _, title := range []string{"  Milk ", "Bread", "Coffee\n beans"} {
		r := must(c.AddListItemWithResponse(ctx, id, api.NewListItem{Title: title}))
		if r.StatusCode() != 201 {
			t.Fatalf("add %q: %d %s", title, r.StatusCode(), r.Body)
		}
		items = append(items, *r.JSON201)
	}
	if items[0].Data["title"] != "Milk" || items[2].Data["title"] != "Coffee beans" || items[0].Done != nil {
		t.Fatalf("items: %+v", items)
	}
	if r := must(c.AddListItemWithResponse(ctx, id, api.NewListItem{Title: "   "})); r.StatusCode() != 400 {
		t.Fatalf("empty item: %d", r.StatusCode())
	}
	if r := must(c.AddListItemWithResponse(ctx, id, api.NewListItem{Title: strings.Repeat("a", 301)})); r.StatusCode() != 400 {
		t.Fatalf("long item: %d", r.StatusCode())
	}

	// Tick Milk: it moves below what's still to do.
	ticked := must(c.UpdateListItemWithResponse(ctx, id, items[0].Id, api.ListItemPatch{Done: new(true)}))
	if ticked.StatusCode() != 200 || ticked.JSON200.Done == nil || !*ticked.JSON200.Done {
		t.Fatalf("tick: %d %s", ticked.StatusCode(), ticked.Body)
	}
	titles := func() string {
		d := must(c.GetListWithResponse(ctx, id, nil)).JSON200
		var out []string
		for _, r := range d.Rows {
			s, _ := r.Data["title"].(string)
			if r.Done != nil && *r.Done {
				s += "✓"
			}
			out = append(out, s)
		}
		return strings.Join(out, ",")
	}
	if got := titles(); got != "Bread,Coffee beans,Milk✓" {
		t.Fatalf("order: %s", got)
	}
	if l := must(c.GetListWithResponse(ctx, id, nil)).JSON200.List; l.Rows != 3 || *l.Open != 2 {
		t.Fatalf("counts: %+v", l)
	}
	// Change a text, untick, remove one.
	must(c.UpdateListItemWithResponse(ctx, id, items[1].Id, api.ListItemPatch{Title: new("Rye bread")}))
	must(c.UpdateListItemWithResponse(ctx, id, items[0].Id, api.ListItemPatch{Done: new(false)}))
	if r := must(c.DeleteListRowWithResponse(ctx, id, items[2].Id)); r.StatusCode() != 204 {
		t.Fatalf("remove: %d", r.StatusCode())
	}
	if got := titles(); got != "Milk,Rye bread" {
		t.Fatalf("after changes: %s", got)
	}
	// Clear what's done.
	must(c.UpdateListItemWithResponse(ctx, id, items[1].Id, api.ListItemPatch{Done: new(true)}))
	if r := must(c.ClearDoneItemsWithResponse(ctx, id)); r.StatusCode() != 204 {
		t.Fatalf("clear: %d", r.StatusCode())
	}
	if got := titles(); got != "Milk" {
		t.Fatalf("after clearing: %s", got)
	}

	// The share link shows the ticks; someone else can't touch the list.
	tok := must(c.ShareListWithResponse(ctx, id)).JSON200.ShareToken
	must(c.UpdateListItemWithResponse(ctx, id, items[0].Id, api.ListItemPatch{Done: new(true)}))
	shared := must(e.client(t, "").GetSharedListWithResponse(ctx, *tok)).JSON200
	if shared.Kind != api.Checklist || len(shared.Rows) != 1 || shared.Rows[0].Done == nil {
		t.Fatalf("shared: %+v", shared)
	}
	if r := must(e.client(t, "ben").AddListItemWithResponse(ctx, id, api.NewListItem{Title: "Beer"})); r.StatusCode() != 404 {
		t.Fatalf("a stranger added an item: %d", r.StatusCode())
	}

	// A table list has no items to tick.
	table := must(c.CreateListWithResponse(ctx, wsID(ws.ID), api.NewList{Name: "Leads"})).JSON201
	if table.Kind != api.Table || table.Open != nil {
		t.Fatalf("table: %+v", table)
	}
	if r := must(c.AddListItemWithResponse(ctx, table.Id, api.NewListItem{Title: "x"})); r.StatusCode() != 400 {
		t.Fatalf("item on a table: %d", r.StatusCode())
	}
}
