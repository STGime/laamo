package api_test

import (
	"context"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/STGime/laamo/backend/internal/api"
	"github.com/STGime/laamo/backend/internal/store"
	"github.com/STGime/laamo/backend/internal/store/memory"
)

// Without credits no helper can be added, also in the overrun where the
// ones there keep running. Bought credits lift the block, and the Feed's
// meter says which state it is.
func TestNoNewHelperWithoutCredits(t *testing.T) {
	st := memory.New()
	srv := httptest.NewServer(api.NewServer(api.Deps{Store: st, Auth: fakeAuth{"anna": anna, "ben": ben}}).Handler())
	t.Cleanup(srv.Close)
	e := env{url: srv.URL, store: st}
	ctx := context.Background()
	ws := st.PutWorkspace(store.Workspace{UserID: anna.ID, Name: "Bäckerei", Locale: "en", Timezone: "Europe/Berlin"})
	st.PutMember(store.Member{WorkspaceID: ws.ID, UserID: anna.ID, Role: store.RoleOwner})
	c := e.client(t, "anna")
	create := func() int {
		return must(c.CreateHelperWithResponse(ctx, wsID(ws.ID), api.NewHelper{Template: "morning-briefing",
			Answers: map[string]string{"chat": "feed", "business": "Bakery", "city": "Leipzig"}})).StatusCode()
	}
	state := func() api.BrainMeter {
		return must(c.ListFeedWithResponse(ctx, wsID(ws.ID), &api.ListFeedParams{})).JSON200.Brain
	}
	brain := store.Brain{WorkspaceID: ws.ID, UserID: anna.ID, Mode: "included", AllowanceCredits: 1500, OverrunCredits: 300,
		UsedCreditsThisPeriod: 1499.5, PeriodStart: time.Now()}

	st.PutBrain(brain)
	if m := state(); create() != 201 || m.State != api.Ok || m.CreditsLeft != 0 {
		t.Fatalf("with half a credit left: %+v", m)
	}
	brain.UsedCreditsThisPeriod = 1600 // in the overrun
	st.PutBrain(brain)
	if got := create(); got != 402 {
		t.Fatalf("in the overrun: %d", got)
	}
	if m := state(); m.State != api.Overrun || m.CreditsLeft != 0 {
		t.Fatalf("meter in the overrun: %+v", m)
	}
	if _, err := st.AddCreditPack(ctx, ws.ID, 50, 12, "purchase", ""); err != nil {
		t.Fatal(err)
	}
	if m := state(); create() != 201 || m.State != api.Ok || m.BoughtCredits != 50 {
		t.Fatalf("with bought credits: %+v", m)
	}
	free := store.Brain{WorkspaceID: ws.ID, UserID: anna.ID, Mode: "included", AllowanceCredits: 200,
		UsedCreditsThisPeriod: 200, PeriodStart: time.Now()}
	st.PutBrain(free) // PutBrain keeps the pack: use it up
	if _, err := st.SpendCredits(ctx, ws.ID, 50); err != nil {
		t.Fatal(err)
	}
	if m := state(); create() != 402 || m.State != api.UsedUp {
		t.Fatalf("free, used up: %+v", m)
	}
}
