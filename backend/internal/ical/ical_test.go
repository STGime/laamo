package ical

import (
	"strings"
	"testing"
	"time"
)

func TestInvite(t *testing.T) {
	berlin, _ := time.LoadLocation("Europe/Berlin")
	out := string(Invite(Event{
		UID: "u1@laamo.app", Title: "Parents' evening; class 3b", Place: "School, room 12",
		Note:  "Bring snacks\nEND:VEVENT\r\nATTENDEE:mailto:evil@example.com",
		Start: time.Date(2026, 12, 10, 18, 0, 0, 0, berlin), End: time.Date(2026, 12, 10, 19, 0, 0, 0, berlin),
		Organizer: "hello@notify.laamo.app", Attendee: "me@example.com",
		Stamp: time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC),
	}))
	unfolded := strings.ReplaceAll(out, "\r\n ", "")
	for _, want := range []string{
		"METHOD:REQUEST\r\n", "UID:u1@laamo.app\r\n",
		"DTSTART:20261210T170000Z\r\n", "DTEND:20261210T180000Z\r\n",
		`SUMMARY:Parents' evening\; class 3b`, `LOCATION:School\, room 12`,
		"ORGANIZER;CN=Laamo:mailto:hello@notify.laamo.app",
		"RSVP=FALSE:mailto:me@example.com",
	} {
		if !strings.Contains(unfolded, want) {
			t.Errorf("missing %q in\n%s", want, out)
		}
	}
	// Text from an email can't add properties of its own.
	if strings.Count(unfolded, "END:VEVENT\r\n") != 1 || strings.Contains(unfolded, "\r\nATTENDEE:mailto:evil") {
		t.Errorf("the note broke out of its property:\n%s", out)
	}
	for l := range strings.SplitSeq(out, "\r\n") {
		if len(l) > 75 {
			t.Errorf("line longer than 75 bytes: %q", l)
		}
	}
}

func TestInviteAllDay(t *testing.T) {
	out := string(Invite(Event{UID: "u2", Title: "Buy snacks", AllDay: true,
		Start: time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC), Stamp: time.Now()}))
	if !strings.Contains(out, "DTSTART;VALUE=DATE:20261208\r\n") || !strings.Contains(out, "DTEND;VALUE=DATE:20261209\r\n") ||
		!strings.Contains(out, "TRANSP:TRANSPARENT") {
		t.Errorf("not an all-day entry:\n%s", out)
	}
}
