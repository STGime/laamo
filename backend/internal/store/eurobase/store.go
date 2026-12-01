// Package eurobase implements store.Store over the Eurobase data API.
//
// Single rows (runs, steps, feed cards, …) are written one per REST call, so
// the app gets realtime events for them. Card piles go through the
// insert_cards RPC in chunks under the 1 MB request limit.
package eurobase

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"time"

	eb "github.com/STGime/laamo/backend/internal/eurobase"
	"github.com/STGime/laamo/backend/internal/store"
)

type Store struct {
	c *eb.Client
	// chunk limits for insert_cards (tests lower them)
	maxChunkBytes int
	maxChunkRows  int
}

var _ store.Store = (*Store)(nil)

func New(c *eb.Client) *Store {
	return &Store{c: c, maxChunkBytes: eb.MaxBody - 1024, maxChunkRows: 500}
}

// SetChunkLimits overrides the insert_cards chunk size (tests).
func (s *Store) SetChunkLimits(maxBytes, maxRows int) {
	s.maxChunkBytes, s.maxChunkRows = maxBytes, maxRows
}

// ---- workspaces, helpers ----

func (s *Store) GetWorkspace(ctx context.Context, id string) (store.Workspace, error) {
	return getRow[store.Workspace](ctx, s, "workspaces", id)
}

func (s *Store) GetWorkspaces(ctx context.Context, ids []string) ([]store.Workspace, error) {
	var out []store.Workspace
	for chunk := range slices.Chunk(ids, 100) {
		rows, err := listRows[store.Workspace](ctx, s, "workspaces", eb.NewQuery().In("id", chunk...), 0)
		if err != nil {
			return nil, err
		}
		out = append(out, rows...)
	}
	return out, nil
}

// CreateWorkspace calls create_workspace (migrations/0008): workspace,
// owner membership and included brain in one transaction.
func (s *Store) CreateWorkspace(ctx context.Context, w store.NewWorkspace) (store.Workspace, error) {
	args := map[string]any{"owner": w.OwnerID, "name": w.Name}
	if w.Timezone != "" {
		args["timezone"] = w.Timezone
	}
	if w.Locale != "" {
		args["locale"] = w.Locale
	}
	var out store.Workspace
	if err := s.c.RPC(ctx, "create_workspace", args, &out); err != nil {
		return store.Workspace{}, mapErr(err)
	}
	return out, nil
}

func (s *Store) UpdateWorkspace(ctx context.Context, id string, p store.WorkspacePatch) (store.Workspace, error) {
	return updateRow[store.Workspace](ctx, s, "workspaces", id, p)
}

func (s *Store) Memberships(ctx context.Context, userID string) ([]store.Member, error) {
	q := eb.NewQuery().Eq("user_id", userID).Order("created_at", false).Order("id", false)
	return listRows[store.Member](ctx, s, "members", q, 0)
}

func (s *Store) Membership(ctx context.Context, workspaceID, userID string) (store.Member, error) {
	q := eb.NewQuery().Eq("workspace_id", workspaceID).Eq("user_id", userID)
	rows, err := listRows[store.Member](ctx, s, "members", q, 1)
	if err != nil {
		return store.Member{}, err
	}
	if len(rows) == 0 {
		return store.Member{}, store.ErrNotFound
	}
	return rows[0], nil
}

func (s *Store) GetHelper(ctx context.Context, id string) (store.Helper, error) {
	return getRow[store.Helper](ctx, s, "helpers", id)
}

func (s *Store) GetHelperVersion(ctx context.Context, id string) (store.HelperVersion, error) {
	return getRow[store.HelperVersion](ctx, s, "helper_versions", id)
}

func (s *Store) CreateHelper(ctx context.Context, h *store.Helper, v *store.HelperVersion) error {
	if h.ID == "" {
		h.ID = store.NewID()
	}
	if err := insertRow(ctx, s, "helpers", &h.ID, h); err != nil {
		return err
	}
	v.HelperID, v.WorkspaceID, v.UserID = h.ID, h.WorkspaceID, h.UserID
	if v.Version == 0 {
		v.Version = 1
	}
	err := insertRow(ctx, s, "helper_versions", &v.ID, v)
	if err == nil {
		var updated store.Helper
		updated, err = updateRow[store.Helper](ctx, s, "helpers", h.ID, map[string]string{"current_version_id": v.ID})
		if err == nil {
			*h = updated
			return nil
		}
	}
	// No half-made helpers: deleting it cascades to the version.
	_ = s.c.Delete(context.WithoutCancel(ctx), "helpers", h.ID)
	return err
}

func (s *Store) AddHelperVersion(ctx context.Context, v *store.HelperVersion, current bool) error {
	h, err := s.GetHelper(ctx, v.HelperID)
	if err != nil {
		return err
	}
	q := eb.NewQuery().Eq("helper_id", h.ID).Order("version", true)
	last, err := listRows[store.HelperVersion](ctx, s, "helper_versions", q, 1)
	if err != nil {
		return err
	}
	v.WorkspaceID, v.UserID, v.Version = h.WorkspaceID, h.UserID, 1
	if len(last) > 0 {
		v.Version = last[0].Version + 1
	}
	v.ID = ""
	if err := insertRow(ctx, s, "helper_versions", &v.ID, v); err != nil {
		return err // ErrConflict: (helper_id, version) is taken
	}
	if !current {
		return nil
	}
	_, err = updateRow[store.Helper](ctx, s, "helpers", h.ID, map[string]string{"current_version_id": v.ID})
	return err
}

func (s *Store) UpdateHelper(ctx context.Context, id string, p store.HelperPatch) (store.Helper, error) {
	return updateRow[store.Helper](ctx, s, "helpers", id, p)
}

func (s *Store) DeleteHelper(ctx context.Context, id string) error {
	return mapErr(s.c.Delete(ctx, "helpers", id)) // the database cascades the rest
}

func (s *Store) ListHelpers(ctx context.Context, workspaceID string) ([]store.Helper, error) {
	q := eb.NewQuery().Eq("workspace_id", workspaceID).Order("created_at", true).Order("id", true)
	return listRows[store.Helper](ctx, s, "helpers", q, 0)
}

// ---- runs and steps ----

func (s *Store) CreateRun(ctx context.Context, r *store.Run) error {
	return insertRow(ctx, s, "runs", &r.ID, r)
}

func (s *Store) GetRun(ctx context.Context, id string) (store.Run, error) {
	return getRow[store.Run](ctx, s, "runs", id)
}

func (s *Store) UpdateRun(ctx context.Context, id string, p store.RunPatch) (store.Run, error) {
	return updateRow[store.Run](ctx, s, "runs", id, p)
}

func (s *Store) ListRuns(ctx context.Context, f store.RunFilter) ([]store.Run, error) {
	q := eb.NewQuery().Order("created_at", true).Order("id", true)
	if f.WorkspaceID != "" {
		q.Eq("workspace_id", f.WorkspaceID)
	}
	if f.HelperID != "" {
		q.Eq("helper_id", f.HelperID)
	}
	if f.Status != "" {
		q.Eq("status", f.Status)
	}
	return listRows[store.Run](ctx, s, "runs", q, f.Limit)
}

func (s *Store) CreateStep(ctx context.Context, st *store.Step) error {
	return insertRow(ctx, s, "run_steps", &st.ID, st)
}

func (s *Store) UpdateStep(ctx context.Context, id string, p store.StepPatch) (store.Step, error) {
	return updateRow[store.Step](ctx, s, "run_steps", id, p)
}

func (s *Store) ListSteps(ctx context.Context, runID string) ([]store.Step, error) {
	q := eb.NewQuery().Eq("run_id", runID).Order("position", false).Order("attempt", false)
	return listRows[store.Step](ctx, s, "run_steps", q, 0)
}

// ---- cards ----

func (s *Store) InsertCards(ctx context.Context, cards []store.Card) error {
	if len(cards) == 0 {
		return nil
	}
	for i := range cards {
		if cards[i].ID == "" {
			cards[i].ID = store.NewID()
		}
	}
	// Encode each card once, then pack them into chunks.
	encoded := make([]json.RawMessage, len(cards))
	for i := range cards {
		b, err := json.Marshal(cards[i])
		if err != nil {
			return fmt.Errorf("store: encode card %d: %w", i, err)
		}
		if len(b) > s.maxChunkBytes {
			return fmt.Errorf("store: card %d is %d bytes: %w", i, len(b), store.ErrTooLarge)
		}
		encoded[i] = b
	}
	start, size := 0, 0
	for i, b := range encoded {
		if i > start && (size+len(b)+1 > s.maxChunkBytes || i-start >= s.maxChunkRows) {
			if err := s.insertChunk(ctx, cards[start].ID, encoded[start:i]); err != nil {
				return err
			}
			start, size = i, 0
		}
		size += len(b) + 1
	}
	return s.insertChunk(ctx, cards[start].ID, encoded[start:])
}

// insertChunk calls insert_cards for one chunk. If the outcome is unknown
// (timeout, 502), the chunk's first card tells: insert_cards is one
// transaction, so either all cards of the chunk exist or none do.
func (s *Store) insertChunk(ctx context.Context, firstID string, rows []json.RawMessage) error {
	const tries = 3
	var err error
	for range tries {
		err = s.c.RPC(ctx, "insert_cards", map[string]any{"rows": rows}, nil)
		if err == nil || !errors.Is(err, eb.ErrUncertain) {
			return mapErr(err)
		}
		var probe struct {
			ID string `json:"id"`
		}
		switch getErr := s.c.Get(ctx, "cards", firstID, &probe); {
		case getErr == nil:
			return nil // the uncertain call went through
		case errors.Is(getErr, eb.ErrNotFound):
			continue // it didn't; try again
		default:
			return fmt.Errorf("store: insert_cards outcome unknown: %w (check failed: %w)", err, getErr)
		}
	}
	return mapErr(err)
}

func (s *Store) ListCards(ctx context.Context, stepID string) ([]store.Card, error) {
	q := eb.NewQuery().Eq("step_id", stepID).Order("position", false).Order("id", false)
	return listRows[store.Card](ctx, s, "cards", q, 0)
}

// ---- feed ----

func (s *Store) CreateFeedCard(ctx context.Context, c *store.FeedCard) error {
	return insertRow(ctx, s, "feed_cards", &c.ID, c)
}

func (s *Store) GetFeedCard(ctx context.Context, id string) (store.FeedCard, error) {
	return getRow[store.FeedCard](ctx, s, "feed_cards", id)
}

func (s *Store) ListFeedCards(ctx context.Context, f store.FeedFilter) ([]store.FeedCard, error) {
	q := eb.NewQuery().Eq("workspace_id", f.WorkspaceID).Order("created_at", true).Order("id", true)
	if len(f.Types) > 0 {
		q.In("type", f.Types...)
	}
	if len(f.States) > 0 {
		q.In("state", f.States...)
	}
	for _, st := range f.NotStates {
		q.Neq("state", st)
	}
	if f.Before != nil {
		q.Lt("created_at", f.Before.UTC().Format(time.RFC3339Nano))
	}
	return listRows[store.FeedCard](ctx, s, "feed_cards", q, f.Limit)
}

func (s *Store) UpdateFeedCard(ctx context.Context, id string, p store.FeedCardPatch) (store.FeedCard, error) {
	return updateRow[store.FeedCard](ctx, s, "feed_cards", id, p)
}

// ---- lists ----

func (s *Store) CreateList(ctx context.Context, l *store.List) error {
	return insertRow(ctx, s, "lists", &l.ID, l)
}

func (s *Store) GetList(ctx context.Context, id string) (store.List, error) {
	return getRow[store.List](ctx, s, "lists", id)
}

func (s *Store) GetListByShareToken(ctx context.Context, token string) (store.List, error) {
	rows, err := listRows[store.List](ctx, s, "lists", eb.NewQuery().Eq("share_token", token), 1)
	if err != nil {
		return store.List{}, err
	}
	if len(rows) == 0 {
		return store.List{}, store.ErrNotFound
	}
	return rows[0], nil
}

func (s *Store) ListLists(ctx context.Context, workspaceID string) ([]store.List, error) {
	q := eb.NewQuery().Eq("workspace_id", workspaceID).Order("created_at", true).Order("id", true)
	return listRows[store.List](ctx, s, "lists", q, 0)
}

func (s *Store) UpdateList(ctx context.Context, id string, p store.ListPatch) (store.List, error) {
	return updateRow[store.List](ctx, s, "lists", id, p)
}

func (s *Store) DeleteList(ctx context.Context, id string) error {
	return mapErr(s.c.Delete(ctx, "lists", id)) // rows cascade
}

func (s *Store) GetListRow(ctx context.Context, id string) (store.ListRow, error) {
	return getRow[store.ListRow](ctx, s, "list_rows", id)
}

func (s *Store) GetListRowByKey(ctx context.Context, listID, key string) (store.ListRow, error) {
	rows, err := listRows[store.ListRow](ctx, s, "list_rows", eb.NewQuery().Eq("list_id", listID).Eq("dedupe_key", key), 1)
	if err != nil {
		return store.ListRow{}, err
	}
	if len(rows) == 0 {
		return store.ListRow{}, store.ErrNotFound
	}
	return rows[0], nil
}

func (s *Store) TakeListRows(ctx context.Context, listID, helperID, runID string, limit int, mark bool) ([]store.ListRow, error) {
	var rows []store.ListRow
	err := s.c.RPC(ctx, "take_list_rows", map[string]any{"p_list": listID, "p_helper": helperID, "p_run": runID,
		"p_limit": limit, "p_mark": mark}, &rows)
	return rows, mapErr(err)
}

func (s *Store) CountListRows(ctx context.Context, listID string) (int, error) {
	n, err := s.c.List(ctx, "list_rows", eb.NewQuery().Eq("list_id", listID).Select("id").Limit(1), nil)
	return n, mapErr(err)
}

func (s *Store) EmptyList(ctx context.Context, listID string) error {
	return mapErr(s.c.RPC(ctx, "empty_list", map[string]any{"p_list": listID}, nil))
}

func (s *Store) UpdateListRow(ctx context.Context, id string, p store.ListRowPatch) (store.ListRow, error) {
	return updateRow[store.ListRow](ctx, s, "list_rows", id, p)
}

func (s *Store) DeleteListRow(ctx context.Context, id string) error {
	return mapErr(s.c.Delete(ctx, "list_rows", id))
}

func (s *Store) GetListByName(ctx context.Context, workspaceID, name string) (store.List, error) {
	q := eb.NewQuery().Eq("workspace_id", workspaceID).Eq("name", name)
	rows, err := listRows[store.List](ctx, s, "lists", q, 1)
	if err != nil {
		return store.List{}, err
	}
	if len(rows) == 0 {
		return store.List{}, store.ErrNotFound
	}
	return rows[0], nil
}

func (s *Store) AddListRow(ctx context.Context, r *store.ListRow) error {
	return insertRow(ctx, s, "list_rows", &r.ID, r)
}

func (s *Store) ListRows(ctx context.Context, listID string, limit int) ([]store.ListRow, error) {
	q := eb.NewQuery().Eq("list_id", listID).Order("created_at", true).Order("id", true)
	return listRows[store.ListRow](ctx, s, "list_rows", q, limit)
}

// ---- places ----

func (s *Store) CreatePlace(ctx context.Context, p *store.Place) error {
	return insertRow(ctx, s, "places", &p.ID, p)
}

func (s *Store) GetPlace(ctx context.Context, id string) (store.Place, error) {
	return getRow[store.Place](ctx, s, "places", id)
}

func (s *Store) ListPlaces(ctx context.Context, workspaceID string) ([]store.Place, error) {
	q := eb.NewQuery().Eq("workspace_id", workspaceID).Order("created_at", true).Order("id", true)
	return listRows[store.Place](ctx, s, "places", q, 0)
}

func (s *Store) UpdatePlace(ctx context.Context, id string, p store.PlacePatch) (store.Place, error) {
	return updateRow[store.Place](ctx, s, "places", id, p)
}

func (s *Store) DeletePlace(ctx context.Context, id string) error {
	return mapErr(s.c.Delete(ctx, "places", id))
}

// ---- triggers ----

func (s *Store) HelperTriggers(ctx context.Context, helperID string) ([]store.Trigger, error) {
	q := eb.NewQuery().Eq("helper_id", helperID).Order("created_at", false).Order("id", false)
	return listRows[store.Trigger](ctx, s, "triggers", q, 0)
}

func (s *Store) CreateTrigger(ctx context.Context, t *store.Trigger) error {
	return insertRow(ctx, s, "triggers", &t.ID, t)
}

func (s *Store) TriggerByAddress(ctx context.Context, address string) (store.Trigger, error) {
	rows, err := listRows[store.Trigger](ctx, s, "triggers", eb.NewQuery().Eq("inbound_address", address), 1)
	if err != nil {
		return store.Trigger{}, err
	}
	if len(rows) == 0 {
		return store.Trigger{}, store.ErrNotFound
	}
	return rows[0], nil
}

func (s *Store) UpdateTrigger(ctx context.Context, id string, p store.TriggerPatch) (store.Trigger, error) {
	return updateRow[store.Trigger](ctx, s, "triggers", id, p)
}

func (s *Store) DeleteTrigger(ctx context.Context, id string) error {
	return mapErr(s.c.Delete(ctx, "triggers", id))
}

// ---- learning from swipes ----

func (s *Store) AddPickExamples(ctx context.Context, ex []store.PickExample) error {
	if len(ex) == 0 {
		return nil
	}
	for i := range ex {
		if ex[i].ID == "" {
			ex[i].ID = store.NewID()
		}
	}
	// One transaction, and safe to retry: recorded swipes are skipped.
	return mapErr(s.c.RPC(ctx, "add_pick_examples", map[string]any{"rows": ex}, nil))
}

func (s *Store) PickExamples(ctx context.Context, helperID string, kept bool, limit int) ([]store.PickExample, error) {
	q := eb.NewQuery().Eq("helper_id", helperID).Eq("kept", strconv.FormatBool(kept)).
		Order("created_at", true).Order("id", true)
	return listRows[store.PickExample](ctx, s, "pick_examples", q, limit)
}

func (s *Store) CountPickExamples(ctx context.Context, helperID string) (int, error) {
	n, err := s.c.List(ctx, "pick_examples", eb.NewQuery().Eq("helper_id", helperID).Select("id").Limit(1), nil)
	return n, mapErr(err)
}

func (s *Store) ForgetPickExamples(ctx context.Context, helperID string) error {
	return mapErr(s.c.RPC(ctx, "forget_pick_examples", map[string]any{"helper": helperID}, nil))
}

// ---- brains ----

func (s *Store) GetBrain(ctx context.Context, workspaceID string) (store.Brain, error) {
	rows, err := listRows[store.Brain](ctx, s, "brains", eb.NewQuery().Eq("workspace_id", workspaceID), 1)
	if err != nil {
		return store.Brain{}, err
	}
	if len(rows) == 0 {
		return store.Brain{}, store.ErrNotFound
	}
	return rows[0], nil
}

// SpendCredits calls spend_credits (migrations/0022). It is not retried
// after an uncertain failure (it would count twice).
func (s *Store) SpendCredits(ctx context.Context, workspaceID string, credits float64) (store.Brain, error) {
	var b store.Brain
	err := s.c.RPC(ctx, "spend_credits", map[string]any{"ws": workspaceID, "credits": credits}, &b)
	return b, brainErr(err)
}

// AddCreditPack calls add_credit_pack (migrations/0022).
func (s *Store) AddCreditPack(ctx context.Context, workspaceID string, credits float64, months int, source, reference string) (store.Brain, error) {
	var b store.Brain
	args := map[string]any{"ws": workspaceID, "credits": credits, "months": months, "source": source, "reference": nil}
	if reference != "" {
		args["reference"] = reference
	}
	err := s.c.RPC(ctx, "add_credit_pack", args, &b)
	return b, brainErr(err)
}

func brainErr(err error) error {
	var apiErr *eb.APIError
	if errors.As(err, &apiErr) && apiErr.Code == "P0002" { // no_data_found: no brain
		return fmt.Errorf("%w: %s", store.ErrNotFound, apiErr.Message)
	}
	return mapErr(err)
}

// ---- usage, outbound ----

func (s *Store) AddUsage(ctx context.Context, u *store.UsageEntry) error {
	return insertRow(ctx, s, "usage_ledger", &u.ID, u)
}

func (s *Store) CreateOutbound(ctx context.Context, m *store.OutboundMessage) error {
	return insertRow(ctx, s, "outbound_messages", &m.ID, m)
}

func (s *Store) GetOutboundByKey(ctx context.Context, key string) (store.OutboundMessage, error) {
	q := eb.NewQuery().Eq("idempotency_key", key)
	rows, err := listRows[store.OutboundMessage](ctx, s, "outbound_messages", q, 1)
	if err != nil {
		return store.OutboundMessage{}, err
	}
	if len(rows) == 0 {
		return store.OutboundMessage{}, store.ErrNotFound
	}
	return rows[0], nil
}

func (s *Store) GetOutboundByProviderID(ctx context.Context, workspaceID, channel, providerID string) (store.OutboundMessage, error) {
	q := eb.NewQuery().Eq("workspace_id", workspaceID).Eq("channel", channel).Eq("provider_message_id", providerID)
	rows, err := listRows[store.OutboundMessage](ctx, s, "outbound_messages", q, 1)
	if err != nil {
		return store.OutboundMessage{}, err
	}
	if len(rows) == 0 {
		return store.OutboundMessage{}, store.ErrNotFound
	}
	return rows[0], nil
}

func (s *Store) UpdateOutbound(ctx context.Context, id string, p store.OutboundPatch) (store.OutboundMessage, error) {
	return updateRow[store.OutboundMessage](ctx, s, "outbound_messages", id, p)
}

// ---- helpers ----

func getRow[T any](ctx context.Context, s *Store, table, id string) (T, error) {
	var row T
	err := s.c.Get(ctx, table, id, &row)
	return row, mapErr(err)
}

// insertRow fills a missing id, inserts row and copies the stored row
// (with database defaults) back into it.
func insertRow[T any](ctx context.Context, s *Store, table string, id *string, row *T) error {
	if *id == "" {
		*id = store.NewID()
	}
	var out T
	if err := s.c.Insert(ctx, table, *id, row, &out); err != nil {
		return mapErr(err)
	}
	*row = out
	return nil
}

func updateRow[T any](ctx context.Context, s *Store, table, id string, patch any) (T, error) {
	var row T
	err := s.c.Update(ctx, table, id, patch, &row)
	return row, mapErr(err)
}

func listRows[T any](ctx context.Context, s *Store, table string, q *eb.Query, limit int) ([]T, error) {
	rows, err := eb.ListAll[T](ctx, s.c, table, q, limit)
	return rows, mapErr(err)
}

// mapErr turns client errors into store errors, keeping the details.
func mapErr(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, eb.ErrNotFound):
		return fmt.Errorf("%w: %w", store.ErrNotFound, err)
	case errors.Is(err, eb.ErrConflict):
		return fmt.Errorf("%w: %w", store.ErrConflict, err)
	case errors.Is(err, eb.ErrTooLarge):
		return fmt.Errorf("%w: %w", store.ErrTooLarge, err)
	}
	var apiErr *eb.APIError
	if errors.As(err, &apiErr) && apiErr.Status == http.StatusBadRequest {
		// The database refused a value; its message says why.
		return fmt.Errorf("%w: %s", store.ErrInvalid, apiErr.Message)
	}
	return err
}

// ---- waiting list ----

func (s *Store) AddWaitlist(ctx context.Context, e *store.WaitlistEntry) error {
	if e.Interests == nil {
		e.Interests = []string{}
	}
	return insertRow(ctx, s, "waitlist", &e.ID, e)
}

func (s *Store) WaitlistByEmail(ctx context.Context, email string) (store.WaitlistEntry, error) {
	return s.waitlistBy(ctx, "email", email)
}

func (s *Store) WaitlistByToken(ctx context.Context, tokenHash string) (store.WaitlistEntry, error) {
	return s.waitlistBy(ctx, "token_hash", tokenHash)
}

func (s *Store) waitlistBy(ctx context.Context, col, val string) (store.WaitlistEntry, error) {
	rows, err := listRows[store.WaitlistEntry](ctx, s, "waitlist", eb.NewQuery().Eq(col, val), 1)
	if err != nil {
		return store.WaitlistEntry{}, err
	}
	if len(rows) == 0 {
		return store.WaitlistEntry{}, store.ErrNotFound
	}
	return rows[0], nil
}

func (s *Store) UpdateWaitlist(ctx context.Context, id string, p store.WaitlistPatch) (store.WaitlistEntry, error) {
	return updateRow[store.WaitlistEntry](ctx, s, "waitlist", id, p)
}

func (s *Store) WaitlistToInvite(ctx context.Context, limit int) ([]store.WaitlistEntry, error) {
	// gt on a timestamp never matches NULL: "confirmed".
	q := eb.NewQuery().Gt("confirmed_at", "2000-01-01T00:00:00Z").IsNull("invited_at").
		Order("confirmed_at", false).Order("id", false)
	return listRows[store.WaitlistEntry](ctx, s, "waitlist", q, limit)
}

// ---- push subscriptions ----

func (s *Store) SavePushSubscription(ctx context.Context, p *store.PushSubscription) error {
	p.ID = store.PushID(p.Endpoint)
	err := insertRow(ctx, s, "push_subscriptions", &p.ID, p)
	if !errors.Is(err, store.ErrConflict) {
		return err
	}
	// This browser is known: its keys (and maybe its user) changed.
	got, err := updateRow[store.PushSubscription](ctx, s, "push_subscriptions", p.ID,
		map[string]string{"user_id": p.UserID, "p256dh": p.P256dh, "auth": p.Auth})
	if err != nil {
		return err
	}
	*p = got
	return nil
}

func (s *Store) PushSubscriptions(ctx context.Context, userID string) ([]store.PushSubscription, error) {
	q := eb.NewQuery().Eq("user_id", userID).Order("created_at", false).Order("id", false)
	return listRows[store.PushSubscription](ctx, s, "push_subscriptions", q, 0)
}

func (s *Store) DeletePushSubscription(ctx context.Context, id string) error {
	if err := mapErr(s.c.Delete(ctx, "push_subscriptions", id)); err != nil && !errors.Is(err, store.ErrNotFound) {
		return err
	}
	return nil
}
