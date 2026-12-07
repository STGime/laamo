package engine_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/STGime/laamo/backend/internal/catalog"
	"github.com/STGime/laamo/backend/internal/engine"
	"github.com/STGime/laamo/backend/internal/engine/tmpl"
	"github.com/STGime/laamo/backend/internal/store"
)

func checkStack(onTimeout string) []sb {
	return []sb{
		{ID: "b1", Type: "when.tap"},
		{ID: "b2", Type: "look.search", Config: cfg{"query": "bakery news"}},
		{ID: "b3", Type: "ask.check", Config: cfg{"on_timeout": onTimeout}},
		{ID: "b4", Type: "do.chat", Config: cfg{"place": "p1"}},
	}
}

// chatSeen records the pile Post to chat gets.
func chatSeen(e *env) *[]engine.Card {
	var seen []engine.Card
	e.eng.Bricks["do.chat"] = engine.BrickFunc(func(_ context.Context, _ *engine.RunContext, in []engine.Card, _ engine.Config) ([]engine.Card, error) {
		seen = append(seen, in...)
		return in, nil
	})
	return &seen
}

// Pause → skip and edit → resume gives the expected pile; nothing stays in
// memory between the two jobs.
func TestPauseCheckSkipEdit(t *testing.T) {
	e := newEnv(t, checkStack("skip"))
	seen := chatSeen(e)
	r := e.run(e.start("manual", false))
	if r.Status != store.RunWaiting || r.NextBrickIndex != 2 {
		t.Fatalf("run %s at %d", r.Status, r.NextBrickIndex)
	}
	fc := e.waiting(r)
	if fc.ID != *fc.StepID || fc.Type != engine.FeedApproval || fc.State != engine.StateOpen || fc.ExpiresAt == nil ||
		fc.Body == nil || *fc.Body != "Please check 5 before they go on." || fc.Payload["brick_id"] != "b3" {
		t.Fatalf("feed card %+v", fc)
	}
	if d := time.Until(*fc.ExpiresAt); d < 47*time.Hour || d > 49*time.Hour {
		t.Fatalf("expires in %v, want 48h", d)
	}
	shown := e.cards(fc.ID)
	if len(shown) != 5 {
		t.Fatalf("%d cards shown", len(shown))
	}

	// Another job for the waiting run (the sweep, a retry) changes nothing.
	r = e.run(r)
	if r.Status != store.RunWaiting || len(e.steps(r.ID)) != 3 || len(e.feed(r.ID)) != 1 || len(*seen) != 0 {
		t.Fatalf("second job: %s, %d steps, %d feed cards", r.Status, len(e.steps(r.ID)), len(e.feed(r.ID)))
	}

	ids := cardIDs(shown)
	r = e.decide(r, engine.StateEdited, engine.Decision{
		Skip:  []string{ids[1], ids[3]},
		Edits: map[string]map[string]any{ids[2]: {"title": "Flour prices (checked)"}},
	})
	if r.Status != store.RunDone {
		t.Fatalf("status %s", r.Status)
	}
	got := *seen
	if len(got) != 3 || got[0].ID != ids[0] || got[1].ID != ids[2] || got[2].ID != ids[4] {
		t.Fatalf("pile after Check first: %+v", got)
	}
	if got[1].Text("title") != "Flour prices (checked)" || got[1].TrustOf("title") != engine.TrustUser {
		t.Fatalf("edit: %+v", got[1])
	}
	if got[0].TrustOf("title") != engine.TrustUntrusted { // raw search text stays untrusted
		t.Fatalf("approval must not upgrade untrusted fields: %v", got[0].Trust)
	}
	var check store.Step
	for _, s := range e.steps(r.ID) {
		if s.BrickID == "b3" {
			check = s
		}
	}
	if check.Status != "done" || check.CardsIn != 5 || check.CardsOut != 3 || len(check.Log) != 1 || check.Log[0]["code"] != "decision" {
		t.Fatalf("check step %+v", check)
	}
	if res := e.feed(r.ID); len(res) != 2 || res[1].Type != "result" {
		t.Fatalf("feed: %+v", res)
	}
}

func TestPauseSkipAllEndsQuietly(t *testing.T) {
	e := newEnv(t, checkStack("skip"))
	seen := chatSeen(e)
	r := e.run(e.start("manual", false))
	r = e.decide(r, engine.StateSkipped, engine.Decision{Skip: cardIDs(e.cards(e.waiting(r).ID))})
	if r.Status != store.RunDone || len(*seen) != 0 {
		t.Fatalf("status %s, chat got %d", r.Status, len(*seen))
	}
	// The user said no themselves: no card telling them nothing came of it.
	for _, f := range e.feed(r.ID) {
		if f.Type == "result" {
			t.Fatalf("a result card after skipping all: %+v", f)
		}
	}
}

// When all that follows is Save to a list, Check first is an offer to keep
// the cards: it names the list and shows the summary and the details
// pulled out, and the result says where they went.
func TestCheckOffersToSave(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t, []sb{{ID: "b1", Type: "when.tap"}})
	l := store.List{WorkspaceID: e.ws.ID, UserID: e.ws.UserID, Name: "Important emails"}
	if err := e.store.CreateList(ctx, &l); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(catalog.Stack{Schema: 1, Bricks: []catalog.StackBrick{
		{ID: "b1", Type: "when.tap"}, {ID: "b2", Type: "look.search", Config: map[string]any{"query": "events"}},
		{ID: "b3", Type: "think.extract", Config: map[string]any{"fields": []any{"todo", "dates", "amounts"}}},
		{ID: "b4", Type: "ask.check", Config: map[string]any{"on_timeout": "skip"}},
		{ID: "b5", Type: "do.list", Config: map[string]any{"list": l.ID, "dedupe": "none"}},
	}})
	v := e.store.PutHelperVersion(store.HelperVersion{WorkspaceID: e.ws.ID, UserID: e.ws.UserID, HelperID: e.helper.ID, Version: 2, Stack: raw})
	e.helper.CurrentVersionID = &v.ID
	e.helper = e.store.PutHelper(e.helper)
	e.eng.Bricks["think.extract"] = engine.BrickFunc(func(_ context.Context, _ *engine.RunContext, in []engine.Card, _ engine.Config) ([]engine.Card, error) {
		for i := range in {
			in[i].Set("summary", "Minutes of the meeting.", engine.TrustExtracted)
			in[i].Set("dates", "- 30.11.2026 19:00: get-together", engine.TrustExtracted)
			in[i].Set("todo", "- register by 9 December", engine.TrustExtracted)
		}
		return in, nil
	})
	e.eng.Bricks["do.list"] = engine.BrickFunc(func(_ context.Context, _ *engine.RunContext, in []engine.Card, _ engine.Config) ([]engine.Card, error) {
		return in, nil
	})
	fc := e.waiting(e.run(e.start("manual", false)))
	preview, _ := fc.Payload["preview"].([]any)
	first, _ := preview[0].(map[string]any)
	details, _ := first["details"].([]any)
	if fc.Payload["list"] != "Important emails" || fc.Payload["sends"] != false || first["summary"] != "Minutes of the meeting." || len(details) != 2 {
		t.Fatalf("payload %+v", fc.Payload)
	}
	// In the order the helper was told to pull them out; nothing for what wasn't found.
	if d, _ := details[0].(map[string]any); d["key"] != "todo" || d["value"] != "- register by 9 December" {
		t.Fatalf("details %+v", details)
	}
	r := e.decide(e.get(*fc.RunID), engine.StateApproved, engine.Decision{})
	for _, f := range e.feed(r.ID) {
		if f.Type == "result" {
			if f.Title != "5 saved to “Important emails”" {
				t.Fatalf("result title %q", f.Title)
			}
			return
		}
	}
	t.Fatal("no result card")
}

// An unanswered Check first expires: "skip" drops everything, "go" goes
// on without approving anything.
func TestPauseExpires(t *testing.T) {
	for _, onTimeout := range []string{"skip", "go"} {
		t.Run(onTimeout, func(t *testing.T) {
			e := newEnv(t, checkStack(onTimeout))
			seen := chatSeen(e)
			r := e.run(e.start("manual", false))
			e.eng.Now = func() time.Time { return time.Now().Add(47 * time.Hour) }
			if r = e.run(r); r.Status != store.RunWaiting {
				t.Fatalf("before expiry: %s", r.Status)
			}
			fcID := e.waiting(r).ID
			e.eng.Now = func() time.Time { return time.Now().Add(49 * time.Hour) }
			r = e.run(r)
			fc, _ := e.store.GetFeedCard(context.Background(), fcID)
			if r.Status != store.RunDone || fc.State != engine.StateExpired {
				t.Fatalf("run %s, card %s", r.Status, fc.State)
			}
			want := map[string]int{"skip": 0, "go": 5}[onTimeout]
			if len(*seen) != want {
				t.Fatalf("chat got %d cards, want %d", len(*seen), want)
			}
			for _, c := range *seen {
				if c.TrustOf("title") == engine.TrustApproved || c.TrustOf("title") == engine.TrustUser {
					t.Fatal("an unanswered check must not approve anything")
				}
			}
		})
	}
}

func TestPausePick(t *testing.T) {
	e := newEnv(t, []sb{
		{ID: "b1", Type: "when.tap"},
		{ID: "b2", Type: "look.search", Config: cfg{"query": "bakery news"}},
		{ID: "b3", Type: "ask.pick"},
		{ID: "b4", Type: "do.chat", Config: cfg{"place": "p1"}},
	})
	seen := chatSeen(e)
	r := e.run(e.start("manual", false))
	fc := e.waiting(r)
	if fc.Type != engine.FeedPick || fmt.Sprint(fc.Payload["max_show"]) != "10" {
		t.Fatalf("feed card %+v", fc)
	}
	ids := cardIDs(e.cards(fc.ID))
	r = e.decide(r, engine.StateAnswered, engine.Decision{Picked: []string{ids[3], ids[0]}})
	if r.Status != store.RunDone || len(*seen) != 2 || (*seen)[0].ID != ids[0] || (*seen)[1].ID != ids[3] {
		t.Fatalf("status %s, picked pile %+v", r.Status, *seen)
	}
}

// Let me pick as the last brick (Weekend Scout): the result card counts
// what was picked, not everything shown.
func TestPickLastResult(t *testing.T) {
	e := newEnv(t, []sb{
		{ID: "b1", Type: "when.tap"},
		{ID: "b2", Type: "look.search", Config: cfg{"query": "events"}},
		{ID: "b3", Type: "ask.pick"},
	})
	r := e.run(e.start("manual", false))
	fc := e.waiting(r)
	ids := cardIDs(e.cards(fc.ID))
	r = e.decide(r, engine.StateAnswered, engine.Decision{Picked: []string{ids[1], ids[2]}})
	var result *store.FeedCard
	for _, f := range e.feed(r.ID) {
		if f.Type == "result" {
			result = &f
		}
	}
	if result == nil || result.Title != "2 new cards" || fmt.Sprint(result.Payload["cards"]) != "2" {
		t.Fatalf("result %+v", result)
	}
}

// Let me pick shows at most max_show cards; the rest don't go on.
func TestPausePickMaxShow(t *testing.T) {
	e := newEnv(t, []sb{
		{ID: "b1", Type: "when.tap"},
		{ID: "b2", Type: "look.search", Config: cfg{"query": "bakery news"}},
		{ID: "b3", Type: "ask.pick", Config: cfg{"max_show": 2}},
		{ID: "b4", Type: "do.chat", Config: cfg{"place": "p1"}},
	})
	r := e.run(e.start("manual", false))
	fc := e.waiting(r)
	if n := len(e.cards(fc.ID)); n != 2 || fmt.Sprint(fc.Payload["cards"]) != "2" {
		t.Fatalf("shown %d, payload %v", n, fc.Payload)
	}
}

// Ask me something at the top: the answer fills {answer} further down.
func TestPauseQuestion(t *testing.T) {
	e := newEnv(t, []sb{
		{ID: "b1", Type: "when.tap"},
		{ID: "b2", Type: "ask.question", Config: cfg{"question": "Which city near {my city}?", "answers": []any{"Leipzig", "Dresden"}, "free_text": false}},
		{ID: "b3", Type: "look.search", Config: cfg{"query": "bakery news {answer}"}},
		{ID: "b4", Type: "do.chat", Config: cfg{"place": "p1"}},
	})
	e.eng.Resolve = tmpl.Config
	var asked string
	e.eng.Bricks["look.search"] = engine.BrickFunc(func(_ context.Context, rc *engine.RunContext, _ []engine.Card, _ engine.Config) ([]engine.Card, error) {
		asked, _ = rc.Value("answer")
		var c engine.Card
		c.Set("title", "news for "+asked, engine.TrustUntrusted)
		return []engine.Card{c}, nil
	})
	r := e.run(e.start("manual", false))
	fc := e.waiting(r)
	if fc.Type != engine.FeedQuestion || *fc.Body != "Which city near Leipzig?" || fc.Payload["question"] != "Which city near Leipzig?" {
		t.Fatalf("feed card %+v", fc)
	}
	err := engine.CheckDecision(fc, nil, engine.StateAnswered, engine.Decision{Answer: "Berlin"})
	if !errors.Is(err, engine.ErrBadDecision) {
		t.Fatalf("an answer that isn't offered: %v", err)
	}
	r = e.decide(r, engine.StateAnswered, engine.Decision{Answer: "Dresden"})
	if r.Status != store.RunDone || asked != "Dresden" {
		t.Fatalf("status %s, search got %q", r.Status, asked)
	}
}

func TestCheckDecision(t *testing.T) {
	fc := store.FeedCard{Type: engine.FeedApproval}
	shown := []store.Card{{CardID: "a"}, {CardID: "b"}}
	for _, c := range []struct {
		state string
		d     engine.Decision
		ok    bool
	}{
		{engine.StateApproved, engine.Decision{}, true},
		{engine.StateApproved, engine.Decision{Skip: []string{"b"}}, true},
		{engine.StateEdited, engine.Decision{Edits: map[string]map[string]any{"a": {"email": "x@y.example"}}}, true},
		{engine.StateApproved, engine.Decision{Edits: map[string]map[string]any{"a": {"email": "x@y.example"}}}, false},
		{engine.StateApproved, engine.Decision{Skip: []string{"zzz"}}, false},
		{engine.StateApproved, engine.Decision{Skip: []string{"a", "a"}}, false},
		{engine.StateEdited, engine.Decision{Skip: []string{"a"}, Edits: map[string]map[string]any{"a": {"t": "x"}}}, false},
		{engine.StateEdited, engine.Decision{Edits: map[string]map[string]any{"a": {"$blob": "x"}}}, false},
		{engine.StateEdited, engine.Decision{Edits: map[string]map[string]any{"a": {"n": 3.0}}}, false},
		{engine.StateAnswered, engine.Decision{Answer: "yes"}, false},
	} {
		if err := engine.CheckDecision(fc, shown, c.state, c.d); (err == nil) != c.ok {
			t.Errorf("%s %+v: %v", c.state, c.d, err)
		}
	}
}

// A Check first card says what it holds: drafts (cards with a body), and
// whether anything after it sends them.
func TestCheckDescribesDrafts(t *testing.T) {
	e := newEnv(t, []sb{
		{ID: "b1", Type: "when.tap"},
		{ID: "b2", Type: "look.search", Config: cfg{"query": "bakery news"}},
		{ID: "b3", Type: "think.write", Config: cfg{"what": "a short email", "tone": 0.5, "mode": "each"}},
		{ID: "b4", Type: "ask.check", Config: cfg{"on_timeout": "skip"}},
	})
	e.eng.Bricks["think.write"] = engine.BrickFunc(func(_ context.Context, _ *engine.RunContext, in []engine.Card, _ engine.Config) ([]engine.Card, error) {
		for i := range in {
			in[i].Set("subject", "Hello", engine.TrustExtracted)
			in[i].Set("body", "Dear team…", engine.TrustExtracted)
			in[i].Set("email", fmt.Sprintf("info%d@example.com", i), engine.TrustExtracted)
		}
		return in, nil
	})
	fc := e.waiting(e.run(e.start("manual", false)))
	preview, _ := fc.Payload["preview"].([]any)
	first, _ := preview[0].(map[string]any)
	if fc.Payload["drafts"] != true || fc.Payload["sends"] != false || len(preview) != 3 || first["to"] != "info0@example.com" || first["subject"] != "Hello" {
		t.Fatalf("payload %+v", fc.Payload)
	}
	// Approved: the result says they're drafts and how they go out.
	r := e.decide(e.get(*fc.RunID), engine.StateApproved, engine.Decision{})
	var result *store.FeedCard
	for _, f := range e.feed(r.ID) {
		if f.Type == "result" {
			result = &f
		}
	}
	if result == nil || result.Title != "5 drafts ready to send" || result.Body == nil || !strings.Contains(*result.Body, "in your email") {
		t.Fatalf("result %+v", result)
	}

	// With Post to chat after it, the cards do go out.
	e2 := newEnv(t, checkStack("skip"))
	if fc := e2.waiting(e2.run(e2.start("manual", false))); fc.Payload["sends"] != true || fc.Payload["drafts"] != false {
		t.Fatalf("chat payload %+v", fc.Payload)
	}
}

// A test run asks about at most 3 cards, and its question is marked a test.
func TestTestRunPick(t *testing.T) {
	e := newEnv(t, []sb{
		{ID: "b1", Type: "when.tap"},
		{ID: "b2", Type: "look.search", Config: cfg{"query": "bakery news"}},
		{ID: "b3", Type: "ask.pick", Config: cfg{"max_show": 8}},
	})
	fc := e.waiting(e.run(e.start("test", true)))
	if n := len(e.cards(fc.ID)); n != engine.TestModeMaxCards || fc.Payload["test"] != true || fmt.Sprint(fc.Payload["cards"]) != "3" {
		t.Fatalf("test pick: %d cards, payload %v", n, fc.Payload)
	}
	// A real run shows them all and isn't marked.
	e2 := newEnv(t, []sb{
		{ID: "b1", Type: "when.tap"},
		{ID: "b2", Type: "look.search", Config: cfg{"query": "bakery news"}},
		{ID: "b3", Type: "ask.pick", Config: cfg{"max_show": 8}},
	})
	fc2 := e2.waiting(e2.run(e2.start("manual", false)))
	if n := len(e2.cards(fc2.ID)); n != 5 || fc2.Payload["test"] != false {
		t.Fatalf("real pick: %d cards, payload %v", n, fc2.Payload)
	}
}

// limited is a Do brick that takes short texts only, like Post to social
// with a Bluesky account.
type limited struct{ max int }

func (limited) Run(_ context.Context, _ *engine.RunContext, in []engine.Card, _ engine.Config) ([]engine.Card, error) {
	return in, nil
}
func (l limited) TextLimit(context.Context, *engine.RunContext, engine.Config) (int, string) {
	return l.max, "Bluesky"
}

// What follows takes short texts only: the brick above is told, the card
// says so, and a text that is too long can't be approved.
func TestCheckKeepsToTheTextLimit(t *testing.T) {
	stack := []sb{
		{ID: "b1", Type: "when.tap"},
		{ID: "b2", Type: "look.search", Config: cfg{"query": "bakery news"}},
		{ID: "b3", Type: "think.write", Config: cfg{"what": "a post", "tone": 0.5, "mode": "each"}},
		{ID: "b4", Type: "ask.check", Config: cfg{"on_timeout": "skip"}},
		{ID: "b5", Type: "do.chat", Config: cfg{"place": "p1"}},
	}
	write := func(told *int, body string) engine.Brick {
		return engine.BrickFunc(func(ctx context.Context, rc *engine.RunContext, in []engine.Card, _ engine.Config) ([]engine.Card, error) {
			*told, _ = rc.TextLimit(ctx)
			for i := range in {
				in[i].Set("body", body, engine.TrustExtracted)
			}
			return in, nil
		})
	}
	e := newEnv(t, stack)
	var told int
	e.eng.Bricks["think.write"] = write(&told, "Fresh bread today.")
	e.eng.Bricks["do.chat"] = limited{max: 30}
	r := e.run(e.start("manual", false))
	fc := e.waiting(r)
	if told != 30 || fc.Payload["max_chars_for"] != "Bluesky" || fc.Payload["too_long"] != nil {
		t.Fatalf("told %d, payload %+v", told, fc.Payload)
	}
	shown := e.cards(fc.ID)
	long := map[string]map[string]any{shown[0].CardID: {"body": strings.Repeat("ä", 31)}}
	var tooLong *engine.TooLongError
	if err := engine.CheckDecision(fc, shown, engine.StateEdited, engine.Decision{Edits: long}); !errors.As(err, &tooLong) || tooLong.Chars != 31 || tooLong.Max != 30 {
		t.Fatalf("31 characters: %v", err)
	}
	// Skipped, it doesn't matter; and 30 characters fit.
	if err := engine.CheckDecision(fc, shown, engine.StateApproved, engine.Decision{Skip: []string{shown[0].CardID}}); err != nil {
		t.Fatal(err)
	}
	fits := map[string]map[string]any{shown[0].CardID: {"body": strings.Repeat("ä", 30)}}
	if err := engine.CheckDecision(fc, shown, engine.StateEdited, engine.Decision{Edits: fits}); err != nil {
		t.Fatal(err)
	}

	// A text that arrives too long: the card says so, and approving all is refused.
	e2 := newEnv(t, stack)
	e2.eng.Bricks["think.write"] = write(&told, strings.Repeat("Fresh bread today. ", 3))
	e2.eng.Bricks["do.chat"] = limited{max: 30}
	fc = e2.waiting(e2.run(e2.start("manual", false)))
	if fc.Payload["too_long"] != true {
		t.Fatalf("payload %+v", fc.Payload)
	}
	if err := engine.CheckDecision(fc, e2.cards(fc.ID), engine.StateApproved, engine.Decision{}); !errors.Is(err, engine.ErrBadDecision) {
		t.Fatalf("approve all: %v", err)
	}
}
