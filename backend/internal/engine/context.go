package engine

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"strconv"
	"sync"
	"time"

	"github.com/STGime/laamo/backend/internal/catalog"
	"github.com/STGime/laamo/backend/internal/llm"
	"github.com/STGime/laamo/backend/internal/store"
)

// Brick executes one brick type. It gets the pile from the brick above and
// returns its own pile, following its catalog shape:
//
//	start   nothing → 0 or 1 card       expand  → new cards
//	enrich  same cards, more fields     filter  → a subset of the cards
//	combine → at most 1 new card        act     → the same cards
//
// The engine checks the shape and fills in IDs of new cards. Return
// queue.Permanent(err) for errors a retry won't fix.
type Brick interface {
	Run(ctx context.Context, rc *RunContext, in []Card, cfg Config) ([]Card, error)
}

// BrickFunc adapts a function to Brick.
type BrickFunc func(ctx context.Context, rc *RunContext, in []Card, cfg Config) ([]Card, error)

func (f BrickFunc) Run(ctx context.Context, rc *RunContext, in []Card, cfg Config) ([]Card, error) {
	return f(ctx, rc, in, cfg)
}

// Blobs stores large card content (full page text, attachments) outside
// the cards table; the card keeps a reference. The Eurobase storage
// implementation comes with Read a webpage (#26).
type Blobs interface {
	Put(ctx context.Context, path string, data []byte) error
	Get(ctx context.Context, path string) ([]byte, error)
}

// Limits for one run. Safety stop is always on: these apply even when the
// stack has no Safety stop brick.
type Limits struct {
	MaxCards          int
	MaxExternalEmails int
	MaxCostEUR        float64
}

// DefaultLimits apply when the stack sets none.
var DefaultLimits = Limits{MaxCards: 50, MaxExternalEmails: 10, MaxCostEUR: 0.5}

// MaxRunTokens caps the AI tokens one run may use, on top of the cost limit.
const MaxRunTokens = 200_000

// TestModeMaxCards: in a test run, at most this many cards reach an Ask me
// brick, a Do brick and the run's result. Look and Think bricks before them
// still see the whole pile.
const TestModeMaxCards = 3

// ErrLimit is wrapped by errors that stop a run because a limit was hit.
var ErrLimit = errors.New("limit reached")

// LimitError is a Safety stop: why the run stopped, in the user's words.
// errors.Is(err, ErrLimit) holds for it.
type LimitError struct{ EN, DE string }

func (e *LimitError) Error() string { return ErrLimit.Error() + ": " + e.EN }

func (e *LimitError) Is(target error) bool { return target == ErrLimit }

// In returns the reason in the workspace language.
func (e *LimitError) In(lang string) string {
	if lang == "de" && e.DE != "" {
		return e.DE
	}
	return e.EN
}

func limitErr(en, de string, a ...any) error {
	return &LimitError{EN: fmt.Sprintf(en, a...), DE: fmt.Sprintf(de, a...)}
}

// ErrMissingValue is wrapped by errors for a pill without a value ({email}
// on a card that has none, an unset {my city}). The run fails with a Problem
// card saying what's missing; retrying wouldn't help.
var ErrMissingValue = errors.New("missing value")

// RunContext is everything a brick needs that isn't a card.
type RunContext struct {
	Run       store.Run
	Helper    store.Helper
	Workspace store.Workspace
	StepID    string         // the current step (run_steps.id)
	BrickID   string         // the current brick's id in the stack, e.g. "b3"
	Brick     *catalog.Brick // the current brick's catalog entry

	// TestMode: at most 3 cards, and Do bricks send to the user instead of
	// anyone else (each Do brick checks this).
	TestMode bool
	// lastBrick is the stack index of the last brick (test-mode result cap).
	lastBrick int
	Limits    Limits
	Blobs     Blobs
	Brain     *llm.Brain // the AI for Think bricks: rc.Brain.Ask(ctx, rc, req)
	// Learned: what the user kept or skipped on this helper's Let me pick
	// cards, newest first (#76). Only set when a Keep the good ones brick
	// comes before a Let me pick that learns.
	Learned []store.PickExample
	// Written gives what this brick wrote on the helper's earlier runs,
	// newest first, so Write it doesn't say the same thing again. Nil when
	// there's no history to ask (tests).
	Written func(ctx context.Context) []Written
	// TextLimit: the longest text a brick further down takes, and what sets
	// that limit ("Bluesky"). 0 means no limit. Nil when nobody asks (tests).
	TextLimit func(ctx context.Context) (max int, who string)
	Log       *slog.Logger
	Now       func() time.Time

	usage store.UsageStore
	// settles: the engine charges this run's credits itself, in whole
	// credits for everything it used (llm.Settler).
	settles bool

	mu        sync.Mutex
	values    map[string]string // run values: answer, trigger.subject, …
	costEUR   float64           // this run so far (including earlier jobs)
	extEmails int
	tokensIn  int
	tokensOut int
}

// TextLimiter is a brick that takes texts up to a length only, like Post
// to social (Bluesky: 300 characters). The bricks above it ask before they
// write or show a text, so it fits. max 0 means it takes any length.
type TextLimiter interface {
	TextLimit(ctx context.Context, rc *RunContext, cfg Config) (max int, who string)
}

// textLimit is the tightest limit of the bricks in rest.
func (e *Engine) textLimit(ctx context.Context, rc *RunContext, rest []catalog.StackBrick) (int, string) {
	best, who := 0, ""
	for _, sb := range rest {
		tl, ok := e.Bricks[sb.Type].(TextLimiter)
		b, known := e.Catalog.Brick(sb.Type)
		if !ok || !known {
			continue
		}
		if n, w := tl.TextLimit(ctx, rc, Config(b.Config(sb.Config))); n > 0 && (best == 0 || n < best) {
			best, who = n, w
		}
	}
	return best, who
}

// Written is a text a brick wrote on an earlier run, and the topic it took
// (empty when the brick has no topics that take turns).
type Written struct{ Text, Topic string }

// creditsOf says a cost as credits: users see credits, never money.
func creditsOf(eur float64) string {
	return strconv.FormatFloat(math.Round(eur/llm.CreditEUR*10)/10, 'f', -1, 64)
}

// Profile returns an About me fact ("city", "business", …).
func (rc *RunContext) Profile(key string) (string, bool) {
	v, ok := rc.Workspace.Profile[key]
	if !ok {
		return "", false
	}
	s, ok := v.(string)
	return s, ok && s != ""
}

// Value returns a run value such as "answer" or "trigger.subject".
func (rc *RunContext) Value(key string) (string, bool) {
	rc.mu.Lock()
	defer rc.mu.Unlock()
	v, ok := rc.values[key]
	return v, ok
}

// SetValue stores a run value for later bricks (e.g. Ask me something's
// answer).
func (rc *RunContext) SetValue(key, v string) {
	rc.mu.Lock()
	defer rc.mu.Unlock()
	if rc.values == nil {
		rc.values = map[string]string{}
	}
	rc.values[key] = v
}

// AddCost records money spent (model, search, …) and fails with ErrLimit
// once the run is over its cost limit. Bricks call it after each paid call.
func (rc *RunContext) AddCost(eur float64) error {
	rc.mu.Lock()
	defer rc.mu.Unlock()
	rc.costEUR += eur
	if rc.Limits.MaxCostEUR > 0 && rc.costEUR > rc.Limits.MaxCostEUR {
		return limitErr("this run used more than %s credits", "dieser Lauf hat mehr als %s Credits verbraucht", creditsOf(rc.Limits.MaxCostEUR))
	}
	return nil
}

// Cost is what the run has spent so far.
func (rc *RunContext) Cost() float64 {
	rc.mu.Lock()
	defer rc.mu.Unlock()
	return rc.costEUR
}

// UseExternalEmail reserves one email to someone other than the user. Do
// bricks call it before each such email; ErrLimit means stop sending.
func (rc *RunContext) UseExternalEmail() error {
	rc.mu.Lock()
	defer rc.mu.Unlock()
	if rc.extEmails >= rc.Limits.MaxExternalEmails {
		return limitErr("at most %d emails to other people per run", "höchstens %d E-Mails an andere pro Lauf", rc.Limits.MaxExternalEmails)
	}
	rc.extEmails++
	return nil
}

// SettlesCredits tells the AI not to take credits call by call: the engine
// charges the run (llm.Settler).
func (rc *RunContext) SettlesCredits() bool { return rc.settles }

// WorkspaceID is the run's workspace (llm.Meter).
func (rc *RunContext) WorkspaceID() string { return rc.Run.WorkspaceID }

// Record writes a usage_ledger row for this run (every AI, search, fetch,
// email and places call) and adds its cost; ErrLimit once the run is over
// its cost limit (the row is written either way).
func (rc *RunContext) Record(ctx context.Context, u store.UsageEntry) error {
	u.WorkspaceID, u.UserID = rc.Run.WorkspaceID, rc.Run.UserID
	if rc.Run.ID != "" {
		u.RunID = &rc.Run.ID
	}
	if rc.usage != nil {
		if err := rc.usage.AddUsage(ctx, &u); err != nil {
			return fmt.Errorf("usage ledger: %w", err)
		}
	}
	return rc.AddCost(float64(u.EstCostEUR))
}

// AddTokens counts AI tokens; ErrLimit past MaxRunTokens.
func (rc *RunContext) AddTokens(in, out int) error {
	rc.mu.Lock()
	defer rc.mu.Unlock()
	rc.tokensIn += in
	rc.tokensOut += out
	if rc.tokensIn+rc.tokensOut > MaxRunTokens {
		return limitErr("this run used more than %d AI tokens", "dieser Lauf hat mehr als %d KI-Tokens verbraucht", MaxRunTokens)
	}
	return nil
}

// Tokens returns the AI tokens used so far.
func (rc *RunContext) Tokens() (in, out int) {
	rc.mu.Lock()
	defer rc.mu.Unlock()
	return rc.tokensIn, rc.tokensOut
}
