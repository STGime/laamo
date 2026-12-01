package engine

import (
	"context"
	"fmt"

	"github.com/STGime/laamo/backend/internal/catalog"
	"github.com/STGime/laamo/backend/internal/llm"
	"github.com/STGime/laamo/backend/internal/store"
)

// Credits. A run is charged in whole credits for everything it used: AI,
// searches, pictures, places. One credit is the smallest amount, so a run
// that used anything is charged at least one. The charge follows the run's
// cost as it goes (after every brick, when it waits, when it ends), so a
// run that stops halfway has paid for what it did.
//
// The workspace pays with plan credits first, then bought ones; a plan with
// an overrun (Pro) lets helpers keep running past that for a while. See
// migrations/0022.

// charge takes what the run has used since the last charge off the
// workspace's credits. It returns the run's new total for the run row, or
// nil when there is nothing new. A failed charge is logged and tried again
// with the next one: the run goes on.
func (e *Engine) charge(ctx context.Context, rc *RunContext) *int {
	total := llm.Credits(rc.Cost())
	due := total - rc.Run.Credits
	if due <= 0 {
		return nil
	}
	b, err := e.Store.SpendCredits(ctx, rc.Run.WorkspaceID, float64(due))
	if err != nil {
		rc.Log.Warn("couldn't charge credits", "credits", due, "err", err)
		return nil
	}
	rc.Run.Credits = total
	if b.Warn > 0 {
		e.warnCredits(ctx, rc, b)
	}
	return &total
}

// spends reports whether a stack has a brick that costs credits.
func (e *Engine) spends(stack catalog.Stack) bool {
	for _, sb := range stack.Bricks {
		if b, ok := e.Catalog.Brick(sb.Type); ok && ((b.Requires != nil && b.Requires.Brain) || b.Group == "look") {
			return true
		}
	}
	return false
}

func noCredits(de bool) string {
	return pick(de,
		"You have no credits left. Your plan's credits come back with the next period; until then you can upgrade or buy credits.",
		"Du hast keine Credits mehr. Die Credits deines Tarifs kommen mit dem nächsten Zeitraum zurück; bis dahin kannst du den Tarif wechseln oder Credits kaufen.")
}

// warnCredits puts a card in the Feed the first time this period that 80%
// or all of the plan credits are used.
func (e *Engine) warnCredits(ctx context.Context, rc *RunContext, b store.Brain) {
	de := rc.Workspace.Locale == "de"
	now := e.now()
	card := store.FeedCard{WorkspaceID: rc.Run.WorkspaceID, UserID: rc.Run.UserID, Type: "result",
		Payload: map[string]any{"credits": b.Warn}}
	var body string
	switch {
	case b.Warn < 100:
		card.Title = pick(de, "Most of this period's credits are used", "Die meisten Credits dieses Zeitraums sind verbraucht")
		body = pick(de,
			fmt.Sprintf("%d of your plan's %d credits are left.", int(b.PlanLeft(now)), int(b.AllowanceCredits)),
			fmt.Sprintf("Von den %d Credits deines Tarifs sind noch %d übrig.", int(b.AllowanceCredits), int(b.PlanLeft(now))))
	case b.BoughtCredits > 0:
		card.Title = pick(de, "Your plan's credits are used up", "Die Credits deines Tarifs sind verbraucht")
		body = pick(de,
			fmt.Sprintf("Your helpers now use the %d credits you bought.", int(b.BoughtCredits)),
			fmt.Sprintf("Deine Helfer nutzen jetzt die %d Credits, die du gekauft hast.", int(b.BoughtCredits)))
	case b.CanRun(now):
		card.Type = "problem"
		card.Title = pick(de, "Your plan's credits are used up", "Die Credits deines Tarifs sind verbraucht")
		body = pick(de,
			"Your helpers keep running for now, but you can't add a new one. Buy credits, or wait for the next period.",
			"Deine Helfer laufen vorerst weiter, aber du kannst keinen neuen anlegen. Kaufe Credits oder warte auf den nächsten Zeitraum.")
	default:
		card.Type = "problem"
		card.Title = pick(de, "You have no credits left", "Du hast keine Credits mehr")
		body = noCredits(de)
	}
	card.Body = &body
	if err := e.Store.CreateFeedCard(ctx, &card); err != nil {
		rc.Log.Warn("couldn't say that credits are low", "err", err)
	}
}
