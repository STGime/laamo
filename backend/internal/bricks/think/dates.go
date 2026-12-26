package think

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/STGime/laamo/backend/internal/engine"
	"github.com/STGime/laamo/backend/internal/llm"
	"github.com/STGime/laamo/backend/internal/queue"
)

// Dates is the Find the dates brick (think.dates): it reads each card (an
// email from school, an invitation) and proposes what belongs in the
// calendar. Every proposal is a new card with a date: an appointment or
// deadline the text names, or a reminder for something to prepare before
// one ("Buy snacks" two days before the parents' evening).
//
// The AI only proposes. A date that isn't a real day, or that has passed,
// is dropped; nothing reaches a calendar before Check first.
var Dates = engine.BrickFunc(func(ctx context.Context, rc *engine.RunContext, in []engine.Card, cfg engine.Config) ([]engine.Card, error) {
	if len(in) == 0 {
		return nil, nil
	}
	if rc.Brain == nil {
		return nil, queue.Permanent(errors.New("the AI isn't set up"))
	}
	maxEntries := cfg.Int("max")
	if maxEntries < 1 {
		maxEntries = 6
	}
	reminders := cfg.Bool("reminders")
	lang := language(rc, "auto")
	loc, err := time.LoadLocation(rc.Workspace.Timezone)
	if err != nil || rc.Workspace.Timezone == "" {
		loc, _ = time.LoadLocation("Europe/Berlin")
	}
	now := time.Now()
	if rc.Now != nil {
		now = rc.Now()
	}
	now = now.In(loc)
	today := now.Format("2006-01-02")

	prepare := `Propose no reminders.`
	example := ""
	if reminders {
		prepare = `- a "reminder" for each thing the reader has to buy, prepare, pack, bring, fill in, sign or pay for one of those events: snacks or a cake to bring, a picnic or packed lunch for a trip, a signed form, money. Go through the events one by one and ask: does the message say to bring or prepare something for it? If yes, that is a reminder of its own, also when the event's note already mentions it. Its title says what to do, e.g. "Buy snacks for the parents' evening". Its date is 1 or 2 days before the event: 2 days if something has to be bought, and never a Sunday. If that would be before today, use today. A reminder has no time. Never invent things to prepare that the message doesn't ask for.`
		example = `
Example: "Parents' evening on Thursday 12 March at 19:00, please bring a snack. School trip on Friday 20 March, give your child a picnic. Return the signed form by Monday 16 March." gives five entries: the event "Parents' evening" (12 March, 19:00), the reminder "Buy a snack for the parents' evening" (10 March), the event "Hand in the signed form" (16 March), the event "School trip" (20 March) and the reminder "Buy food for the school trip picnic" (18 March).`
	}
	system := fmt.Sprintf(`You read messages for a busy person and propose what to put in their calendar. Today is %s, %s. Write titles and notes in %s.
Propose:
- an "event" for every appointment, meeting, trip or other dated thing in the message that the reader or their family takes part in, and for every deadline (something to hand in, sign, pay or answer by a day: the event is on that day and its title says what is due). Give the time and end_time only if the message states them, and the place if it is given.
%s
Rules:
- Read the whole message: do not stop after the first date.
- Use only dates the message states or clearly implies. "On Friday" or "this Friday" means the first Friday after the day the message was written (its "date" field, or today if it has none). If you cannot tell the date, leave the entry out.
- Leave out anything that is already over.
- "note" holds what the reader should know for it, taken from the message: what to bring, who it is with, how much it costs. null if there is nothing.
- At most %d entries for each card. If there are more, keep the events and the reminders that need shopping.%s
%s Format: {"entries":[{"card": card id, "kind": "event" or "reminder", "title": at most 8 words, "date": "YYYY-MM-DD", "time": "HH:MM" (24h) or null, "end_time": "HH:MM" or null, "place": string or null, "note": string or null}]}. If a card has nothing for the calendar, give no entries for it.`,
		now.Weekday(), today, lang, prepare, maxEntries, example, guard)

	type entry struct {
		Card    string `json:"card"`
		Kind    string `json:"kind"`
		Title   string `json:"title"`
		Date    string `json:"date"`
		Time    any    `json:"time"`
		EndTime any    `json:"end_time"`
		Place   any    `json:"place"`
		Note    any    `json:"note"`
	}
	var cards []engine.Card
	for _, real := range batches(in, 3) {
		batch, back := shortIDs(real)
		var out struct {
			Entries []entry `json:"entries"`
		}
		err := rc.Brain.AskJSON(ctx, rc, llm.Request{System: system, Messages: []llm.Message{{Role: "user", Content: fullJSON(batch)}}}, &out,
			func() error {
				for _, e := range out.Entries {
					if back[e.Card] == "" {
						return fmt.Errorf("card %q isn't one of the cards", e.Card)
					}
				}
				return nil
			})
		if err != nil {
			return nil, err
		}
		for i := range real {
			src := &real[i]
			seen := map[string]bool{}
			n := 0
			for _, e := range out.Entries {
				if back[e.Card] != src.ID || n >= maxEntries {
					continue
				}
				title := cut(oneLine(e.Title), 120)
				day, err := time.ParseInLocation("2006-01-02", strings.TrimSpace(e.Date), loc)
				if title == "" || err != nil || day.Format("2006-01-02") < today {
					continue
				}
				reminder := e.Kind == "reminder"
				if reminder && !reminders {
					continue
				}
				key := day.Format("2006-01-02") + "|" + strings.ToLower(title)
				if seen[key] {
					continue
				}
				seen[key] = true
				n++
				c := engine.Card{Kind: "event", Parent: src.ID}
				c.Set("title", title, engine.TrustExtracted)
				c.Set("date", day.Format("2006-01-02"), engine.TrustExtracted)
				// A reminder is for the day; an event keeps the time it was given.
				if start := clock(e.Time); start != "" && !reminder {
					c.Set("time", start, engine.TrustExtracted)
					if end := clock(e.EndTime); end > start {
						c.Set("end_time", end, engine.TrustExtracted)
					}
				}
				if place := cut(oneLine(detailText(e.Place)), 200); place != "" && !reminder {
					c.Set("place", place, engine.TrustExtracted)
				}
				if note := cut(strings.TrimSpace(detailText(e.Note)), 400); note != "" && !strings.EqualFold(note, "null") {
					c.Set("summary", note, engine.TrustExtracted)
				}
				// Which message it came from, so two school emails stay apart.
				if from := firstText(*src, "title", "subject", "name"); from != "" {
					c.Set("for", cut(oneLine(from), 120), engine.LowestTrust(src.TrustOf("title"), src.TrustOf("subject"), src.TrustOf("name")))
				}
				cards = append(cards, c)
			}
		}
	}
	// Earliest first, whatever card they came from.
	slices.SortStableFunc(cards, func(a, b engine.Card) int {
		return strings.Compare(a.Text("date")+" "+a.Text("time"), b.Text("date")+" "+b.Text("time"))
	})
	return cards, nil
})

// clock returns v as HH:MM, or "" when it isn't a time of day.
func clock(v any) string {
	s := strings.TrimSpace(detailText(v))
	if len(s) == 4 && s[1] == ':' { // 9:30
		s = "0" + s
	}
	if !timeRe.MatchString(s) {
		return ""
	}
	return s
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

func firstText(c engine.Card, fields ...string) string {
	for _, f := range fields {
		if s := strings.TrimSpace(c.Text(f)); s != "" {
			return s
		}
	}
	return ""
}
