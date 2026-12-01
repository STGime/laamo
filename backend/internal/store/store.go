// Package store is Laamo's data access layer. The engine, bricks, API and
// workers only see these interfaces.
//
// Implementations:
//   - store/eurobase: the Eurobase REST API (MVP)
//   - store/memory:   in-memory fake for unit tests
//   - direct Postgres (sqlc) later, once Laamo has a dedicated instance
//
// Realtime rule: runs, run_steps and feed_cards are watched live by the app,
// so implementations write them one row at a time through REST (which fires
// realtime events). Card piles go through the insert_cards RPC (no events).
package store

import (
	"context"
	"errors"
)

var (
	// ErrNotFound: no row with that id (or matching the lookup).
	ErrNotFound = errors.New("store: not found")
	// ErrConflict: a unique constraint was hit, e.g. an outbound idempotency
	// key or a list row dedupe key that already exists.
	ErrConflict = errors.New("store: conflict")
	// ErrTooLarge: a single row is over the request size limit. Put large
	// content in storage and keep a reference on the card.
	ErrTooLarge = errors.New("store: row too large")
	// ErrInvalid: the database refused a value (bad timezone, too many
	// workspaces, …). The error text says why and is safe to show.
	ErrInvalid = errors.New("store: invalid")
)

// Store is everything the services need.
type Store interface {
	WorkspaceStore
	HelperStore
	RunStore
	CardStore
	FeedStore
	ListStore
	UsageStore
	BrainStore
	TriggerStore
	PlaceStore
	OutboundStore
	LearnStore
	WaitlistStore
	PushStore
}

// Create* methods fill in a missing ID and copy back server defaults
// (status, created_at, …) into the passed row. Every non-zero field is
// written, created_at included, so build new rows fresh rather than copying
// a stored one.
// Update* methods apply only the non-nil fields of the patch and return the new row.

type WorkspaceStore interface {
	GetWorkspace(ctx context.Context, id string) (Workspace, error)
	// GetWorkspaces returns the workspaces with these ids (missing ones are
	// left out), in no particular order.
	GetWorkspaces(ctx context.Context, ids []string) ([]Workspace, error)
	// CreateWorkspace creates a workspace with owner as its owner member and
	// the included brain, in one transaction. ErrInvalid for a bad name,
	// timezone or locale, or when the owner has 5 workspaces.
	CreateWorkspace(ctx context.Context, w NewWorkspace) (Workspace, error)
	UpdateWorkspace(ctx context.Context, id string, p WorkspacePatch) (Workspace, error)
	// Memberships returns the user's memberships, oldest first.
	Memberships(ctx context.Context, userID string) ([]Member, error)
	// Membership returns the user's membership in a workspace, or ErrNotFound.
	Membership(ctx context.Context, workspaceID, userID string) (Member, error)
}

type HelperStore interface {
	GetHelper(ctx context.Context, id string) (Helper, error)
	GetHelperVersion(ctx context.Context, id string) (HelperVersion, error)
	// CreateHelper stores a helper with its first version and points the
	// helper at it. IDs are filled in.
	CreateHelper(ctx context.Context, h *Helper, v *HelperVersion) error
	// AddHelperVersion stores the next version of a helper's stack (number =
	// latest + 1) and, if current, makes it the one runs use. A version that
	// isn't current is a builder test. ErrConflict when another save won.
	AddHelperVersion(ctx context.Context, v *HelperVersion, current bool) error
	// ListHelpers returns a workspace's helpers, newest first.
	ListHelpers(ctx context.Context, workspaceID string) ([]Helper, error)
	UpdateHelper(ctx context.Context, id string, p HelperPatch) (Helper, error)
	// DeleteHelper removes a helper with its versions, triggers, runs and
	// Feed cards.
	DeleteHelper(ctx context.Context, id string) error
}

type RunStore interface {
	CreateRun(ctx context.Context, r *Run) error
	GetRun(ctx context.Context, id string) (Run, error)
	UpdateRun(ctx context.Context, id string, p RunPatch) (Run, error)
	// ListRuns returns newest first.
	ListRuns(ctx context.Context, f RunFilter) ([]Run, error)

	CreateStep(ctx context.Context, s *Step) error
	UpdateStep(ctx context.Context, id string, p StepPatch) (Step, error)
	// ListSteps returns a run's steps by position, then attempt.
	ListSteps(ctx context.Context, runID string) ([]Step, error)
}

type CardStore interface {
	// InsertCards writes a pile. Missing IDs are filled in. The pile is split
	// into chunks under the request limit; each chunk is all-or-nothing.
	InsertCards(ctx context.Context, cards []Card) error
	// ListCards returns a step's pile by position.
	ListCards(ctx context.Context, stepID string) ([]Card, error)
}

type FeedStore interface {
	CreateFeedCard(ctx context.Context, c *FeedCard) error
	GetFeedCard(ctx context.Context, id string) (FeedCard, error)
	UpdateFeedCard(ctx context.Context, id string, p FeedCardPatch) (FeedCard, error)
	// ListFeedCards returns a workspace's Feed, newest first.
	ListFeedCards(ctx context.Context, f FeedFilter) ([]FeedCard, error)
}

type ListStore interface {
	// CreateList returns ErrConflict when the workspace has a list with that name.
	CreateList(ctx context.Context, l *List) error
	GetList(ctx context.Context, id string) (List, error)
	GetListByName(ctx context.Context, workspaceID, name string) (List, error)
	// GetListByShareToken finds a shared list, or ErrNotFound.
	GetListByShareToken(ctx context.Context, token string) (List, error)
	// ListLists returns a workspace's lists, newest first.
	ListLists(ctx context.Context, workspaceID string) ([]List, error)
	// UpdateList returns ErrConflict for a name another list has.
	UpdateList(ctx context.Context, id string, p ListPatch) (List, error)
	// DeleteList removes a list with its rows.
	DeleteList(ctx context.Context, id string) error

	// AddListRow returns ErrConflict when a row with the same id or dedupe key exists.
	AddListRow(ctx context.Context, r *ListRow) error
	GetListRow(ctx context.Context, id string) (ListRow, error)
	// GetListRowByKey finds the row with that dedupe key, or ErrNotFound.
	GetListRowByKey(ctx context.Context, listID, key string) (ListRow, error)
	// ListRows returns newest first, at most limit rows (0 = all).
	ListRows(ctx context.Context, listID string, limit int) ([]ListRow, error)
	CountListRows(ctx context.Context, listID string) (int, error)
	// TakeListRows returns up to limit rows of a list the helper hasn't
	// used yet, oldest first (rows this run took already come back first),
	// and with mark records them as used by the run.
	TakeListRows(ctx context.Context, listID, helperID, runID string, limit int, mark bool) ([]ListRow, error)
	// UpdateListRow changes a row's data or ticks it (checklists).
	UpdateListRow(ctx context.Context, id string, p ListRowPatch) (ListRow, error)
	DeleteListRow(ctx context.Context, id string) error
	// EmptyList deletes all rows of a list (and what helpers read of them);
	// the list stays.
	EmptyList(ctx context.Context, listID string) error
}

type UsageStore interface {
	AddUsage(ctx context.Context, u *UsageEntry) error
}

type TriggerStore interface {
	// HelperTriggers returns a helper's triggers, oldest first.
	HelperTriggers(ctx context.Context, helperID string) ([]Trigger, error)
	CreateTrigger(ctx context.Context, t *Trigger) error
	// TriggerByAddress finds the email trigger with this inbound address
	// (ErrNotFound if none).
	TriggerByAddress(ctx context.Context, address string) (Trigger, error)
	UpdateTrigger(ctx context.Context, id string, p TriggerPatch) (Trigger, error)
	// DeleteTrigger removes a trigger; a missing one is not an error.
	DeleteTrigger(ctx context.Context, id string) error
}

type PlaceStore interface {
	CreatePlace(ctx context.Context, p *Place) error
	GetPlace(ctx context.Context, id string) (Place, error)
	// ListPlaces returns a workspace's places, newest first.
	ListPlaces(ctx context.Context, workspaceID string) ([]Place, error)
	UpdatePlace(ctx context.Context, id string, p PlacePatch) (Place, error)
	DeletePlace(ctx context.Context, id string) error
}

type BrainStore interface {
	// GetBrain returns a workspace's brain, or ErrNotFound.
	GetBrain(ctx context.Context, workspaceID string) (Brain, error)
	// SpendCredits takes credits off a workspace: plan credits first, then
	// bought ones, the rest past the plan (a new month starts a fresh
	// period). The result's Warn says when to tell the user.
	SpendCredits(ctx context.Context, workspaceID string, credits float64) (Brain, error)
	// AddCreditPack adds bought (or given) credits that stay for months.
	// A reference is taken once: the same one again adds nothing.
	AddCreditPack(ctx context.Context, workspaceID string, credits float64, months int, source, reference string) (Brain, error)
}

type OutboundStore interface {
	// CreateOutbound returns ErrConflict when the idempotency key exists:
	// the message was already recorded (and maybe sent) by an earlier attempt.
	CreateOutbound(ctx context.Context, m *OutboundMessage) error
	GetOutboundByKey(ctx context.Context, key string) (OutboundMessage, error)
	// GetOutboundByProviderID finds a workspace's message by the id its
	// provider gave it (e.g. a Posta post id).
	GetOutboundByProviderID(ctx context.Context, workspaceID, channel, providerID string) (OutboundMessage, error)
	UpdateOutbound(ctx context.Context, id string, p OutboundPatch) (OutboundMessage, error)
}

// LearnStore keeps what users kept or skipped on Let me pick cards (#76).
type LearnStore interface {
	// AddPickExamples records swipes. Ones already recorded (same step and
	// card) are skipped; a helper keeps its newest 200.
	AddPickExamples(ctx context.Context, ex []PickExample) error
	// PickExamples returns a helper's newest kept (or skipped) examples, at
	// most limit.
	PickExamples(ctx context.Context, helperID string, kept bool, limit int) ([]PickExample, error)
	// CountPickExamples returns how many swipes a helper has learned from.
	CountPickExamples(ctx context.Context, helperID string) (int, error)
	// ForgetPickExamples deletes everything a helper learned from swipes.
	ForgetPickExamples(ctx context.Context, helperID string) error
}

// WaitlistStore is the marketing site's waiting list (service only).
type WaitlistStore interface {
	// AddWaitlist adds a person. ErrConflict when the email, ref code or
	// token hash is taken.
	AddWaitlist(ctx context.Context, e *WaitlistEntry) error
	// WaitlistByEmail finds an entry by its (lower-case) email, or ErrNotFound.
	WaitlistByEmail(ctx context.Context, email string) (WaitlistEntry, error)
	// WaitlistByToken finds an entry by its confirmation token hash, or ErrNotFound.
	WaitlistByToken(ctx context.Context, tokenHash string) (WaitlistEntry, error)
	UpdateWaitlist(ctx context.Context, id string, p WaitlistPatch) (WaitlistEntry, error)
	// WaitlistToInvite returns up to limit confirmed, not yet invited
	// entries, the ones who confirmed first first.
	WaitlistToInvite(ctx context.Context, limit int) ([]WaitlistEntry, error)
}

// PushStore keeps the browsers that turned notifications on (Web Push).
type PushStore interface {
	// SavePushSubscription stores a browser's subscription, replacing the one
	// with the same endpoint (also when it belonged to someone else: the
	// browser is theirs now). The id is PushID(endpoint).
	SavePushSubscription(ctx context.Context, p *PushSubscription) error
	// PushSubscriptions returns a user's subscriptions, oldest first.
	PushSubscriptions(ctx context.Context, userID string) ([]PushSubscription, error)
	// DeletePushSubscription removes one; a missing one is not an error.
	DeletePushSubscription(ctx context.Context, id string) error
}
