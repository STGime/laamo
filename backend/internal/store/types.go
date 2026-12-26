package store

import (
	"encoding/json"
	"slices"
	"time"
)

// Rows mirror the tables in migrations/. JSON names are the column names.
// omitzero leaves zero values out of inserts so the database defaults apply.

type Workspace struct {
	ID       string `json:"id"`
	UserID   string `json:"user_id"` // owner
	Name     string `json:"name"`
	Timezone string `json:"timezone"`
	Locale   string `json:"locale"`
	// TimeFormat: "24h" (default) or "12h" (AM/PM), for showing times.
	TimeFormat string `json:"time_format,omitempty"`
	Plan       string `json:"plan"`
	// OwnerEmail: the address the owner signs in with, kept so a helper can
	// email its owner (a calendar invite). Nothing else is ever sent to.
	OwnerEmail string         `json:"owner_email,omitempty"`
	Profile    map[string]any `json:"profile"` // About me facts
	Needs      []string       `json:"needs"`   // onboarding chips (template categories), at most 3
	CreatedAt  time.Time      `json:"created_at,omitzero"`
	UpdatedAt  time.Time      `json:"updated_at,omitzero"`
}

// NewWorkspace is the input to CreateWorkspace.
type NewWorkspace struct {
	OwnerID  string
	Name     string
	Timezone string // IANA name; "" = Europe/Berlin
	Locale   string // en or de; "" = en
}

type WorkspacePatch struct {
	Name       *string        `json:"name,omitempty"`
	Timezone   *string        `json:"timezone,omitempty"`
	Locale     *string        `json:"locale,omitempty"`
	TimeFormat *string        `json:"time_format,omitempty"`
	Profile    map[string]any `json:"profile,omitempty"` // replaces the whole profile
	Needs      *[]string      `json:"needs,omitempty"`   // replaces the list
	OwnerEmail *string        `json:"owner_email,omitempty"`
}

// Member roles.
const (
	RoleOwner  = "owner"
	RoleMember = "member"
)

type Member struct {
	ID          string    `json:"id"`
	WorkspaceID string    `json:"workspace_id"`
	UserID      string    `json:"user_id"`
	Role        string    `json:"role"`
	DisplayName *string   `json:"display_name,omitempty"`
	AboutMe     *string   `json:"about_me,omitempty"`
	Signature   *string   `json:"signature,omitempty"`
	CreatedAt   time.Time `json:"created_at,omitzero"`
}

type Helper struct {
	ID               string    `json:"id"`
	WorkspaceID      string    `json:"workspace_id"`
	UserID           string    `json:"user_id"`
	Name             string    `json:"name"`
	Avatar           *string   `json:"avatar,omitempty"`
	Color            *string   `json:"color,omitempty"`
	Status           string    `json:"status,omitzero"` // draft, active, paused
	CurrentVersionID *string   `json:"current_version_id,omitempty"`
	TemplateID       *string   `json:"template_id,omitempty"`
	CreatedVia       string    `json:"created_via,omitzero"`
	CreatedAt        time.Time `json:"created_at,omitzero"`
	UpdatedAt        time.Time `json:"updated_at,omitzero"`
}

type HelperPatch struct {
	Name   *string `json:"name,omitempty"`
	Status *string `json:"status,omitempty"` // active, paused
}

type HelperVersion struct {
	ID           string          `json:"id"`
	WorkspaceID  string          `json:"workspace_id"`
	UserID       string          `json:"user_id"`
	HelperID     string          `json:"helper_id"`
	Version      int             `json:"version"`
	Stack        json.RawMessage `json:"stack"`
	SourcePrompt *string         `json:"source_prompt,omitempty"`
	CreatedBy    *string         `json:"created_by,omitempty"`
	CreatedAt    time.Time       `json:"created_at,omitzero"`
}

// Trigger types.
const (
	TriggerSchedule = "schedule"
	TriggerManual   = "manual"
	TriggerEmail    = "email"
	TriggerWatch    = "watch"
	TriggerWebhook  = "webhook"
)

// Trigger is what starts a helper's runs (scheduler, inbound email, …).
type Trigger struct {
	ID             string         `json:"id"`
	WorkspaceID    string         `json:"workspace_id"`
	UserID         string         `json:"user_id"`
	HelperID       string         `json:"helper_id"`
	Type           string         `json:"type"`
	Config         map[string]any `json:"config,omitzero"`
	NextRunAt      *time.Time     `json:"next_run_at,omitempty"`
	InboundAddress *string        `json:"inbound_address,omitempty"`
	WebhookToken   *string        `json:"webhook_token,omitempty"`
	CreatedAt      time.Time      `json:"created_at,omitzero"`
	UpdatedAt      time.Time      `json:"updated_at,omitzero"`
}

type TriggerPatch struct {
	Config    map[string]any       `json:"config,omitempty"`
	NextRunAt *Nullable[time.Time] `json:"next_run_at,omitempty"`
}

// Run statuses.
const (
	RunQueued  = "queued"
	RunRunning = "running"
	RunWaiting = "waiting"
	RunDone    = "done"
	RunFailed  = "failed"
	RunStopped = "stopped"
)

type Run struct {
	ID              string         `json:"id"`
	WorkspaceID     string         `json:"workspace_id"`
	UserID          string         `json:"user_id"`
	HelperID        string         `json:"helper_id"`
	VersionID       string         `json:"version_id"`
	TriggerType     string         `json:"trigger_type"` // schedule, manual, email, watch, webhook, test
	TriggerData     map[string]any `json:"trigger_data,omitzero"`
	TestMode        bool           `json:"test_mode,omitzero"`
	Status          string         `json:"status,omitzero"`
	NextBrickIndex  int            `json:"next_brick_index,omitzero"`
	WaitingOnCardID *string        `json:"waiting_on_card_id,omitempty"`
	StartedAt       *time.Time     `json:"started_at,omitempty"`
	FinishedAt      *time.Time     `json:"finished_at,omitempty"`
	CostEUR         Num            `json:"cost_eur,omitzero"`
	// Credits: whole credits the run has been charged so far.
	Credits   int       `json:"credits,omitzero"`
	TokensIn  int       `json:"tokens_in,omitzero"`
	TokensOut int       `json:"tokens_out,omitzero"`
	Error     *string   `json:"error,omitempty"`
	CreatedAt time.Time `json:"created_at,omitzero"`
}

type RunPatch struct {
	Status          *string           `json:"status,omitempty"`
	NextBrickIndex  *int              `json:"next_brick_index,omitempty"`
	WaitingOnCardID *Nullable[string] `json:"waiting_on_card_id,omitempty"`
	StartedAt       *time.Time        `json:"started_at,omitempty"`
	FinishedAt      *time.Time        `json:"finished_at,omitempty"`
	CostEUR         *Num              `json:"cost_eur,omitempty"`
	Credits         *int              `json:"credits,omitempty"`
	TokensIn        *int              `json:"tokens_in,omitempty"`
	TokensOut       *int              `json:"tokens_out,omitempty"`
	Error           *Nullable[string] `json:"error,omitempty"`
}

type RunFilter struct {
	WorkspaceID string
	HelperID    string
	Status      string
	Limit       int // 0 = all
}

type Step struct {
	ID          string           `json:"id"`
	WorkspaceID string           `json:"workspace_id"`
	UserID      string           `json:"user_id"`
	RunID       string           `json:"run_id"`
	BrickID     string           `json:"brick_id"`   // id inside the stack, e.g. "b3"
	BrickType   string           `json:"brick_type"` // catalog id, e.g. "look.read_page"
	Position    int              `json:"position"`
	Attempt     int              `json:"attempt,omitzero"` // default 1
	Status      string           `json:"status,omitzero"`  // default running
	CardsIn     int              `json:"cards_in,omitzero"`
	CardsOut    int              `json:"cards_out,omitzero"`
	StartedAt   time.Time        `json:"started_at,omitzero"`
	FinishedAt  *time.Time       `json:"finished_at,omitempty"`
	CostEUR     Num              `json:"cost_eur,omitzero"`
	Log         []map[string]any `json:"log,omitzero"`
}

type StepPatch struct {
	Status     *string          `json:"status,omitempty"`
	CardsIn    *int             `json:"cards_in,omitempty"`
	CardsOut   *int             `json:"cards_out,omitempty"`
	FinishedAt *time.Time       `json:"finished_at,omitempty"`
	CostEUR    *Num             `json:"cost_eur,omitempty"`
	Log        []map[string]any `json:"log,omitempty"`
}

// Card is one snapshot of a logical card (CardID) in one step's pile.
type Card struct {
	ID          string            `json:"id"`
	WorkspaceID string            `json:"workspace_id"`
	UserID      string            `json:"user_id"`
	RunID       string            `json:"run_id"`
	StepID      string            `json:"step_id"`
	CardID      string            `json:"card_id"`
	ParentID    *string           `json:"parent_id,omitempty"`
	Position    int               `json:"position"` // always sent; insert_cards would otherwise use input order
	Kind        string            `json:"kind"`
	Data        map[string]any    `json:"data,omitzero"`
	Trust       map[string]string `json:"trust,omitzero"` // field → user_entered | extracted | untrusted
	SourceURL   *string           `json:"source_url,omitempty"`
	Kept        *bool             `json:"kept,omitempty"`
	Score       *Num              `json:"score,omitempty"`
	Reason      *string           `json:"reason,omitempty"`
	CreatedAt   time.Time         `json:"created_at,omitzero"`
}

type FeedCard struct {
	ID          string         `json:"id"`
	WorkspaceID string         `json:"workspace_id"`
	UserID      string         `json:"user_id"`
	HelperID    *string        `json:"helper_id,omitempty"`
	RunID       *string        `json:"run_id,omitempty"`
	StepID      *string        `json:"step_id,omitempty"`
	Type        string         `json:"type"` // result, approval, pick, question, problem
	Title       string         `json:"title"`
	Body        *string        `json:"body,omitempty"`
	Payload     map[string]any `json:"payload,omitzero"`
	State       string         `json:"state,omitzero"` // default open
	Decision    map[string]any `json:"decision,omitzero"`
	ExpiresAt   *time.Time     `json:"expires_at,omitempty"`
	DecidedBy   *string        `json:"decided_by,omitempty"`
	DecidedAt   *time.Time     `json:"decided_at,omitempty"`
	CreatedAt   time.Time      `json:"created_at,omitzero"`
}

// FeedFilter selects Feed cards. Empty Types/States mean any.
type FeedFilter struct {
	WorkspaceID string
	Types       []string
	States      []string
	NotStates   []string
	Before      *time.Time // created_at before (paging)
	Limit       int        // 0 = all
}

type FeedCardPatch struct {
	State     *string        `json:"state,omitempty"`
	Decision  map[string]any `json:"decision,omitempty"`
	DecidedBy *string        `json:"decided_by,omitempty"`
	DecidedAt *time.Time     `json:"decided_at,omitempty"`
	ExpiresAt *time.Time     `json:"expires_at,omitempty"`
}

type List struct {
	ID          string `json:"id"`
	WorkspaceID string `json:"workspace_id"`
	UserID      string `json:"user_id"`
	Name        string `json:"name"`
	// Kind: "table" (rows with columns, what helpers save to) or
	// "checklist" (items you tick off). Empty means table.
	Kind        string           `json:"kind,omitzero"`
	Columns     []map[string]any `json:"columns,omitzero"`
	DedupeField *string          `json:"dedupe_field,omitempty"`
	ShareToken  *string          `json:"share_token,omitempty"`
	CreatedAt   time.Time        `json:"created_at,omitzero"`
	UpdatedAt   time.Time        `json:"updated_at,omitzero"`
}

type ListPatch struct {
	Name       *string           `json:"name,omitempty"`
	Columns    *[]map[string]any `json:"columns,omitempty"`
	ShareToken *Nullable[string] `json:"share_token,omitempty"`
}

type ListRow struct {
	ID          string         `json:"id"`
	WorkspaceID string         `json:"workspace_id"`
	UserID      string         `json:"user_id"`
	ListID      string         `json:"list_id"`
	Data        map[string]any `json:"data,omitzero"`
	DedupeKey   *string        `json:"dedupe_key,omitempty"`
	SourceRunID *string        `json:"source_run_id,omitempty"`
	// DoneAt: when a checklist item was ticked; nil = still to do.
	DoneAt    *time.Time `json:"done_at,omitempty"`
	CreatedAt time.Time  `json:"created_at,omitzero"`
}

// ListChecklist is the kind of a list whose rows are items to tick off.
const ListChecklist = "checklist"

// ListRowPatch changes a row: a checklist item's text, or whether it's done.
type ListRowPatch struct {
	Data   *map[string]any      `json:"data,omitempty"`
	DoneAt *Nullable[time.Time] `json:"done_at,omitempty"`
}

type UsageEntry struct {
	ID           string    `json:"id"`
	WorkspaceID  string    `json:"workspace_id"`
	UserID       string    `json:"user_id"`
	RunID        *string   `json:"run_id,omitempty"`
	Kind         string    `json:"kind"`                 // llm, search, fetch, email, places
	BrainMode    *string   `json:"brain_mode,omitempty"` // included, byok
	Model        *string   `json:"model,omitempty"`
	Units        Num       `json:"units,omitzero"`
	BrainCredits Num       `json:"brain_credits,omitzero"`
	EstCostEUR   Num       `json:"est_cost_eur,omitzero"`
	CreatedAt    time.Time `json:"created_at,omitzero"`
}

// Place is where helpers tell the user things (a Discord or Slack webhook,
// a Telegram chat, Email me, Posta).
type Place struct {
	ID          string `json:"id"`
	WorkspaceID string `json:"workspace_id"`
	UserID      string `json:"user_id"`
	Type        string `json:"type"` // discord, slack, teams, telegram, email, posta
	Label       string `json:"label"`
	// SecretCiphertext: base64 of an internal/crypto envelope sealed for
	// crypto.AAD("places", id, "secret"). Never returned to the app.
	SecretCiphertext *string        `json:"secret_ciphertext,omitempty"`
	SecretLast4      *string        `json:"secret_last4,omitempty"`
	Meta             map[string]any `json:"meta,omitzero"`
	VerifiedAt       *time.Time     `json:"verified_at,omitempty"`
	CreatedAt        time.Time      `json:"created_at,omitzero"`
}

type PlacePatch struct {
	Label      *string    `json:"label,omitempty"`
	VerifiedAt *time.Time `json:"verified_at,omitempty"`
	// Meta replaces the whole of meta: send what was there plus the change.
	Meta map[string]any `json:"meta,omitempty"`
}

// Brain is a workspace's AI: the included model with a monthly allowance,
// or (post-MVP) the user's own key.
type Brain struct {
	ID          string `json:"id"`
	WorkspaceID string `json:"workspace_id"`
	UserID      string `json:"user_id"`
	Mode        string `json:"mode"`   // included, byok
	Status      string `json:"status"` // ok, invalid, over_budget, overrun, allowance_used
	// AllowanceCredits: the plan's credits per period. They are reset when
	// a new period starts.
	AllowanceCredits      Num `json:"allowance_credits"`
	UsedCreditsThisPeriod Num `json:"used_credits_this_period"`
	// OverrunCredits: how far past the plan credits helpers may keep
	// running (Pro). No new helper can be added in the overrun.
	OverrunCredits Num `json:"overrun_credits"`
	// BoughtCredits: what is left of the packs bought once. They stay from
	// period to period until used or expired.
	BoughtCredits Num `json:"bought_credits"`
	// Warned: the highest "running low" notice sent this period (0, 80, 100).
	Warned int `json:"warned"`
	// Warn is set on the result of SpendCredits only: 80 or 100 the first
	// time this period that so much of the plan credits is used.
	Warn        int       `json:"warn,omitzero"`
	PeriodStart time.Time `json:"period_start"`
	CreatedAt   time.Time `json:"created_at,omitzero"`
}

// used is what counts against the plan credits now (a new month is a fresh
// period even before the first spending resets the row).
func (b Brain) used(now time.Time) float64 {
	if b.PeriodStart.Before(monthStart(now)) {
		return 0
	}
	return float64(b.UsedCreditsThisPeriod)
}

func monthStart(t time.Time) time.Time {
	t = t.UTC()
	return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
}

// PlanLeft is what's left of this period's plan credits, never below zero.
func (b Brain) PlanLeft(now time.Time) float64 {
	return max(float64(b.AllowanceCredits)-b.used(now), 0)
}

// CreditsLeft is what the workspace has: plan credits left plus bought ones.
func (b Brain) CreditsLeft(now time.Time) float64 {
	return b.PlanLeft(now) + float64(b.BoughtCredits)
}

// CanRun reports whether helpers may spend: there are credits, or the plan
// lets them run over and the overrun isn't used up.
func (b Brain) CanRun(now time.Time) bool {
	return b.Mode != "included" || b.CreditsLeft(now) > 0 ||
		b.used(now) < float64(b.AllowanceCredits)+float64(b.OverrunCredits)
}

// CanAdd reports whether a new helper may be added: only with credits, not
// in the overrun.
func (b Brain) CanAdd(now time.Time) bool {
	return b.Mode != "included" || b.CreditsLeft(now) > 0
}

// CreditPack is credits bought once (or given): kept until used or expired.
type CreditPack struct {
	ID          string    `json:"id"`
	WorkspaceID string    `json:"workspace_id"`
	UserID      string    `json:"user_id"`
	Credits     Num       `json:"credits"`
	CreditsLeft Num       `json:"credits_left"`
	Source      string    `json:"source,omitzero"` // purchase, gift
	Reference   *string   `json:"reference,omitempty"`
	ExpiresAt   time.Time `json:"expires_at"`
	CreatedAt   time.Time `json:"created_at,omitzero"`
}

// Spend takes credits off a brain the way spend_credits (migrations/0022)
// does: plan credits first, then the packs (soonest expiry first), the rest
// past the plan. It changes b and packs in place and sets b.Warn. The
// stores that keep no SQL (memory, the Eurobase fake) use it.
func Spend(b *Brain, packs []*CreditPack, credits float64, now time.Time) {
	if month := monthStart(now); b.PeriodStart.Before(month) {
		b.UsedCreditsThisPeriod, b.PeriodStart, b.Warned = 0, month, 0
	}
	need := credits
	take := min(need, max(float64(b.AllowanceCredits-b.UsedCreditsThisPeriod), 0))
	b.UsedCreditsThisPeriod += Num(take)
	need -= take

	live := make([]*CreditPack, 0, len(packs))
	for _, p := range packs {
		if p.CreditsLeft > 0 && p.ExpiresAt.After(now) {
			live = append(live, p)
		}
	}
	slices.SortStableFunc(live, func(x, y *CreditPack) int { return x.ExpiresAt.Compare(y.ExpiresAt) })
	for _, p := range live {
		if need <= 0 {
			break
		}
		take = min(need, float64(p.CreditsLeft))
		p.CreditsLeft -= Num(take)
		need -= take
	}
	b.UsedCreditsThisPeriod += Num(need)
	b.BoughtCredits = BoughtLeft(packs, now)

	b.Warn = 0
	if b.Mode == "included" && b.AllowanceCredits > 0 {
		switch {
		case b.UsedCreditsThisPeriod >= b.AllowanceCredits && b.Warned < 100:
			b.Warn = 100
		case float64(b.UsedCreditsThisPeriod) >= float64(b.AllowanceCredits)*0.8 && b.Warned < 80:
			b.Warn = 80
		}
	}
	b.Warned = max(b.Warned, b.Warn)
	b.Status = CreditState(*b)
}

// BoughtLeft sums what packs that haven't expired still hold.
func BoughtLeft(packs []*CreditPack, now time.Time) Num {
	var n Num
	for _, p := range packs {
		if p.ExpiresAt.After(now) {
			n += p.CreditsLeft
		}
	}
	return n
}

// CreditState is the brain's status from its numbers (credit_state, 0022).
func CreditState(b Brain) string {
	switch {
	case b.Mode != "included":
		return b.Status
	case b.UsedCreditsThisPeriod < b.AllowanceCredits || b.BoughtCredits > 0:
		if b.Status == "allowance_used" || b.Status == "overrun" {
			return "ok"
		}
		return b.Status
	case b.UsedCreditsThisPeriod < b.AllowanceCredits+b.OverrunCredits:
		return "overrun"
	}
	return "allowance_used"
}

type OutboundMessage struct {
	ID                string     `json:"id"`
	WorkspaceID       string     `json:"workspace_id"`
	UserID            string     `json:"user_id"`
	RunID             *string    `json:"run_id,omitempty"`
	IdempotencyKey    string     `json:"idempotency_key"` // run_id + brick_id + card_id
	Channel           string     `json:"channel"`
	Lane              *int       `json:"lane,omitempty"` // email only: 1, 2 or 3
	Recipient         string     `json:"recipient"`
	Subject           *string    `json:"subject,omitempty"`
	Body              *string    `json:"body,omitempty"`
	MediaFileIDs      []string   `json:"media_file_ids,omitzero"`
	ScheduledFor      *time.Time `json:"scheduled_for,omitempty"`
	Status            string     `json:"status,omitzero"` // default pending
	ProviderMessageID *string    `json:"provider_message_id,omitempty"`
	Error             *string    `json:"error,omitempty"`
	SentAt            *time.Time `json:"sent_at,omitempty"`
	CreatedAt         time.Time  `json:"created_at,omitzero"`
}

type OutboundPatch struct {
	Status            *string    `json:"status,omitempty"`
	ProviderMessageID *string    `json:"provider_message_id,omitempty"`
	Error             *string    `json:"error,omitempty"`
	SentAt            *time.Time `json:"sent_at,omitempty"`
}

// PickExample is one card the user kept or skipped on a Let me pick card:
// a short copy of what it said (web content, so untrusted) and the user's
// choice.
type PickExample struct {
	ID          string    `json:"id"`
	WorkspaceID string    `json:"workspace_id"`
	UserID      string    `json:"user_id"`
	HelperID    string    `json:"helper_id"`
	StepID      string    `json:"step_id"`
	CardID      string    `json:"card_id"`
	Kept        bool      `json:"kept"`
	Title       string    `json:"title"`
	Site        string    `json:"site"`
	Text        string    `json:"text"`
	CreatedAt   time.Time `json:"created_at,omitzero"`
}

// WaitlistEntry is one person on the waiting list. It counts once confirmed
// (double opt-in); TokenHash is the sha256 of the link we emailed them.
type WaitlistEntry struct {
	ID          string     `json:"id"`
	Email       string     `json:"email"`
	Locale      string     `json:"locale"`
	Interests   []string   `json:"interests"`
	Wish        *string    `json:"wish,omitempty"`
	Source      *string    `json:"source,omitempty"`
	RefCode     string     `json:"ref_code"`
	ReferredBy  *string    `json:"referred_by,omitempty"`
	Consent     string     `json:"consent"`
	TokenHash   *string    `json:"token_hash,omitempty"`
	TokenSentAt *time.Time `json:"token_sent_at,omitempty"`
	ConfirmedAt *time.Time `json:"confirmed_at,omitempty"`
	InvitedAt   *time.Time `json:"invited_at,omitempty"`
	CreatedAt   time.Time  `json:"created_at,omitzero"`
}

type WaitlistPatch struct {
	Locale      *string              `json:"locale,omitempty"`
	Interests   []string             `json:"interests,omitempty"`
	Wish        *string              `json:"wish,omitempty"`
	TokenHash   *Nullable[string]    `json:"token_hash,omitempty"`
	TokenSentAt *Nullable[time.Time] `json:"token_sent_at,omitempty"`
	ConfirmedAt *Nullable[time.Time] `json:"confirmed_at,omitempty"`
	InvitedAt   *Nullable[time.Time] `json:"invited_at,omitempty"`
}

// PushSubscription is one browser that gets notifications (Web Push): where
// to send them and the keys to encrypt them with.
type PushSubscription struct {
	ID        string    `json:"id"`
	UserID    string    `json:"user_id"`
	Endpoint  string    `json:"endpoint"`
	P256dh    string    `json:"p256dh"`
	Auth      string    `json:"auth"`
	CreatedAt time.Time `json:"created_at,omitzero"`
}
