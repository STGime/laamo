package do_test

import (
	"context"
	"strings"
	"testing"

	"github.com/STGime/laamo/backend/internal/bricks/brickstest"
	"github.com/STGime/laamo/backend/internal/bricks/do"
	"github.com/STGime/laamo/backend/internal/engine"
	"github.com/STGime/laamo/backend/internal/mail"
)

type outbox struct{ sent []mail.Outgoing }

func (o *outbox) Send(_ context.Context, m mail.Outgoing) error {
	o.sent = append(o.sent, m)
	return nil
}

// ics is an invite with its folded lines joined again.
func ics(m mail.Outgoing) string {
	return strings.ReplaceAll(string(m.Attachments[0].Content), "\r\n ", "")
}

func event(id, title, date, clock string) engine.Card {
	c := engine.Card{ID: id, Kind: "event"}
	c.Set("title", title, engine.TrustExtracted)
	c.Set("date", date, engine.TrustExtracted)
	if clock != "" {
		c.Set("time", clock, engine.TrustExtracted)
	}
	return c
}

func TestCalendarInvitesTheOwnerOnly(t *testing.T) {
	box := &outbox{}
	rc := brickstest.RunContext("do.calendar")
	rc.Workspace.OwnerEmail = "me@example.com"
	in := []engine.Card{
		event("e1", "Parents' evening", "2026-11-12", "18:00"),
		event("e2", "Buy snacks", "10.11.2026", ""), // as a person types it in Check first
		event("e3", "No date", "soon", ""),
	}
	in[0].Set("end_time", "19:30", engine.TrustExtracted)
	in[0].Set("place", "Room 12", engine.TrustExtracted)
	in[0].Set("email", "teacher@school.example", engine.TrustUntrusted) // never written to
	out, err := brickstest.Contract(t, "do.calendar", do.Calendar{Mail: box, From: "Laamo <hello@notify.laamo.app>"}, rc, in, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(box.sent) != 2 || !out[0].Has("event_uid") || !out[1].Has("event_uid") || out[2].Has("event_uid") {
		t.Fatalf("sent %d, cards %+v", len(box.sent), out)
	}
	for _, m := range box.sent {
		if m.To != "me@example.com" || m.IdempotencyKey == "" || len(m.Attachments) != 1 {
			t.Fatalf("mail %+v", m)
		}
		if inv := ics(m); strings.Contains(inv, "teacher@school.example") || !strings.Contains(inv, "mailto:me@example.com") {
			t.Fatalf("invite goes to someone else:\n%s", inv)
		}
	}
	// 18:00 in Berlin in November is 17:00 UTC.
	timed := ics(box.sent[0])
	if !strings.Contains(timed, "DTSTART:20261112T170000Z") || !strings.Contains(timed, "DTEND:20261112T183000Z") || !strings.Contains(timed, "LOCATION:Room 12") {
		t.Errorf("timed event:\n%s", timed)
	}
	if day := ics(box.sent[1]); !strings.Contains(day, "DTSTART;VALUE=DATE:20261110") {
		t.Errorf("all-day entry:\n%s", day)
	}
	// A retry sends with the same key and the same event id.
	box2 := &outbox{}
	again, _ := brickstest.Contract(t, "do.calendar", do.Calendar{Mail: box2}, rc, in, nil)
	if box2.sent[0].IdempotencyKey != box.sent[0].IdempotencyKey || again[0].Text("event_uid") != out[0].Text("event_uid") {
		t.Error("a retry would make a second entry")
	}
}

func TestCalendarNeedsAnAddressAndADate(t *testing.T) {
	box := &outbox{}
	rc := brickstest.RunContext("do.calendar")
	in := []engine.Card{event("e1", "Evening", "2026-11-12", "")}
	if _, err := brickstest.Contract(t, "do.calendar", do.Calendar{Mail: box}, rc, in, nil); err == nil || len(box.sent) != 0 {
		t.Fatalf("sent without knowing the owner's address: %v", err)
	}
	rc.Workspace.OwnerEmail = "me@example.com"
	if _, err := brickstest.Contract(t, "do.calendar", do.Calendar{Mail: box}, rc, []engine.Card{event("e1", "Evening", "next week", "")}, nil); err == nil {
		t.Fatal("no usable date should be an error")
	}
}
