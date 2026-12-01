package do_test

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/STGime/laamo/backend/internal/bricks/brickstest"
	"github.com/STGime/laamo/backend/internal/bricks/do"
	"github.com/STGime/laamo/backend/internal/engine"
	"github.com/STGime/laamo/backend/internal/store"
	"github.com/STGime/laamo/backend/internal/store/memory"
)

func TestItems(t *testing.T) {
	got := do.Items(map[string]any{"title": "Lasagne", "items": "- 500 g minced beef\n• 2 onions\n\n3. 1 l  milk\n[ ] Butter\n- 2 Onions\n"})
	if want := []string{"500 g minced beef", "2 onions", "1 l milk", "Butter"}; !slices.Equal(got, want) {
		t.Fatalf("items %q", got)
	}
	// No list in the card: the card itself is the item.
	if got := do.Items(map[string]any{"name": "Call the plumber"}); !slices.Equal(got, []string{"Call the plumber"}) {
		t.Fatalf("one item %q", got)
	}
	if got := do.Items(map[string]any{"summary": "nothing to tick"}); len(got) != 0 {
		t.Fatalf("no item %q", got)
	}
}

// A recipe saved to a checklist: every ingredient is an item to tick off,
// and what is on the list already and not ticked isn't added again.
func TestSaveRecipeToChecklist(t *testing.T) {
	ctx := context.Background()
	st := memory.New()
	rc := brickstest.RunContext("do.list")
	l := store.List{WorkspaceID: rc.Run.WorkspaceID, UserID: rc.Run.UserID, Name: "Shopping", Kind: store.ListChecklist}
	if err := st.CreateList(ctx, &l); err != nil {
		t.Fatal(err)
	}
	have := store.ListRow{WorkspaceID: l.WorkspaceID, UserID: l.UserID, ListID: l.ID, Data: map[string]any{"title": "2 Onions"}}
	bought := store.ListRow{WorkspaceID: l.WorkspaceID, UserID: l.UserID, ListID: l.ID, Data: map[string]any{"title": "Butter"},
		DoneAt: new(time.Now())}
	for _, r := range []*store.ListRow{&have, &bought} {
		if err := st.AddListRow(ctx, r); err != nil {
			t.Fatal(err)
		}
	}
	recipe := engine.Card{ID: "c1", Kind: "email"}
	recipe.Set("title", "Lasagne", engine.TrustExtracted)
	recipe.Set("items", "- 500 g minced beef\n- 2 onions\n- Butter", engine.TrustExtracted)
	b := do.List{Store: st}
	cfg := engine.Config{"list": l.ID, "dedupe": "none"}
	out, err := b.Run(ctx, rc, []engine.Card{recipe}, cfg)
	if err != nil || len(out) != 1 || out[0].Text("list_row_id") == "" {
		t.Fatalf("run: %v %+v", err, out)
	}
	titles := func() string {
		rows, _ := st.ListRows(ctx, l.ID, 0)
		var s []string
		for _, r := range rows {
			x, _ := r.Data["title"].(string)
			if r.Data["for"] == "Lasagne" {
				x += "*"
			}
			s = append(s, x)
		}
		slices.Sort(s)
		return strings.Join(s, ",")
	}
	// Onions were on the list; butter was ticked, so it is needed again.
	if got := titles(); got != "2 Onions,500 g minced beef*,Butter,Butter*" {
		t.Fatalf("items: %s", got)
	}
	// The job again (a retry): nothing is added twice.
	if _, err := b.Run(ctx, rc, []engine.Card{recipe}, cfg); err != nil {
		t.Fatal(err)
	}
	if got := titles(); got != "2 Onions,500 g minced beef*,Butter,Butter*" {
		t.Fatalf("after a retry: %s", got)
	}
	// A test run saves nothing.
	rc.TestMode = true
	other := engine.Card{ID: "c2", Kind: "email"}
	other.Set("items", "- Flour", engine.TrustExtracted)
	if _, err := b.Run(ctx, rc, []engine.Card{other}, cfg); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(titles(), "Flour") {
		t.Fatal("a test run saved an item")
	}
}
