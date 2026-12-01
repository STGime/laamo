package think_test

import (
	"strings"
	"testing"

	"github.com/STGime/laamo/backend/internal/bricks/brickstest"
	"github.com/STGime/laamo/backend/internal/bricks/think"
	"github.com/STGime/laamo/backend/internal/engine"
)

func schoolMail() []engine.Card {
	c := engine.Card{ID: "m1", Kind: "email"}
	c.Set("subject", "Parents' evening class 3b", engine.TrustUntrusted)
	c.Set("text", "Parents' evening on 12 November at 18:00 in room 12. Please bring snacks.", engine.TrustUntrusted)
	return []engine.Card{c}
}

// The run context's "today" is 2026-11-10.
func TestDatesProposesEventsAndReminders(t *testing.T) {
	m := &model{f: func(string, []string, int) string {
		return `{"entries":[
			{"card":"c0","kind":"event","title":"Parents' evening 3b","date":"2026-11-12","time":"18:00","end_time":"19:30","place":"Room 12","note":"Bring snacks"},
			{"card":"c0","kind":"reminder","title":"Buy snacks for the parents' evening","date":"2026-11-10","time":"09:00","end_time":null,"place":"Supermarket","note":null},
			{"card":"c0","kind":"event","title":"Last year's fair","date":"2025-11-12","time":null,"end_time":null,"place":null,"note":null},
			{"card":"c0","kind":"event","title":"No real day","date":"2026-02-30","time":null,"end_time":null,"place":null,"note":null},
			{"card":"c0","kind":"event","title":"Parents' evening 3b","date":"2026-11-12","time":"18:00","end_time":null,"place":null,"note":null},
			{"card":"c0","kind":"event","title":"Trip","date":"2026-11-13","time":"25:00","end_time":null,"place":null,"note":"null"}
		]}`
	}}
	rc := runCtx(t, "think.dates", m)
	out, err := brickstest.Contract(t, "think.dates", think.Dates, rc, schoolMail(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 3 {
		t.Fatalf("want the reminder, the evening and the trip, got %d: %+v", len(out), out)
	}
	// Earliest first: the reminder (today), then the evening, then the trip.
	rem, ev, trip := out[0], out[1], out[2]
	if rem.Text("title") != "Buy snacks for the parents' evening" || rem.Text("date") != "2026-11-10" || rem.Has("time") || rem.Has("place") {
		t.Errorf("reminder: %+v", rem.Fields)
	}
	if ev.Text("time") != "18:00" || ev.Text("end_time") != "19:30" || ev.Text("place") != "Room 12" || ev.Text("summary") != "Bring snacks" ||
		ev.Text("for") != "Parents' evening class 3b" || ev.Kind != "event" || ev.Parent != "m1" {
		t.Errorf("event: %+v", ev)
	}
	if trip.Has("time") || trip.Has("summary") {
		t.Errorf("a time that isn't one, or a note \"null\", was kept: %+v", trip.Fields)
	}
	if ev.TrustOf("date") != engine.TrustExtracted || ev.TrustOf("for") != engine.TrustUntrusted {
		t.Errorf("trust: %+v", ev.Trust)
	}
	sys := m.reqs[0].System
	if !strings.Contains(sys, "Today is Tuesday, 2026-11-10") || !strings.Contains(sys, `a "reminder" for each thing`) {
		t.Errorf("the request doesn't say what day it is or ask for reminders:\n%s", sys)
	}
}

func TestDatesWithoutReminders(t *testing.T) {
	m := &model{f: func(string, []string, int) string {
		return `{"entries":[{"card":"c0","kind":"reminder","title":"Buy snacks","date":"2026-11-11"},{"card":"c0","kind":"event","title":"Evening","date":"2026-11-12","time":"18:00","end_time":"19:00","place":"Room 12","note":"Bring snacks"}]}`
	}}
	out, err := brickstest.Contract(t, "think.dates", think.Dates, runCtx(t, "think.dates", m), schoolMail(), map[string]any{"reminders": false})
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].Text("title") != "Evening" {
		t.Fatalf("got %+v", out)
	}
	if strings.Contains(m.reqs[0].System, `a "reminder" for each thing`) {
		t.Error("asked for reminders although they are off")
	}
}

// Nothing for the calendar is an answer, not a failure.
func TestDatesNothingFound(t *testing.T) {
	m := &model{f: func(string, []string, int) string { return `{"entries":[]}` }}
	out, err := brickstest.Contract(t, "think.dates", think.Dates, runCtx(t, "think.dates", m), schoolMail(), nil)
	if err != nil || len(out) != 0 {
		t.Fatalf("got %v, %v", out, err)
	}
}
