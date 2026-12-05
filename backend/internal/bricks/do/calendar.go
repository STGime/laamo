package do

import (
	"context"
	"errors"
	"fmt"
	netmail "net/mail"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/STGime/laamo/backend/internal/engine"
	"github.com/STGime/laamo/backend/internal/engine/tmpl"
	"github.com/STGime/laamo/backend/internal/ical"
	"github.com/STGime/laamo/backend/internal/mail"
	"github.com/STGime/laamo/backend/internal/queue"
)

// MaxCalendarEntries: one run puts at most this many entries in a calendar.
const MaxCalendarEntries = 12

var clockRe = regexp.MustCompile(`^([01]?\d|2[0-3])[:.]([0-5]\d)$`)

// Calendar is the Put in my calendar brick (do.calendar): every card with
// a date becomes a calendar invite, emailed to the workspace's owner and
// to nobody else. A card with a time is an event of that length; without
// one it is an entry for the whole day (a reminder).
//
// A card without a usable date is left out and goes on without event_uid.
type Calendar struct {
	Mail mail.Sender
	// From is the address invites come from, e.g. "Laamo <hello@notify.laamo.app>".
	From string
}

func (c Calendar) Run(ctx context.Context, rc *engine.RunContext, in []engine.Card, cfg engine.Config) ([]engine.Card, error) {
	if len(in) == 0 {
		return nil, nil
	}
	to := strings.TrimSpace(rc.Workspace.OwnerEmail)
	if to == "" {
		return nil, queue.Permanent(errors.New("no email address to send the invite to yet: open Laamo once, then try again"))
	}
	organizer := "hello@notify.laamo.app"
	if a, err := netmail.ParseAddress(c.From); err == nil {
		organizer = a.Address
	}
	loc, err := time.LoadLocation(rc.Workspace.Timezone)
	if err != nil || rc.Workspace.Timezone == "" {
		loc, _ = time.LoadLocation("Europe/Berlin")
	}
	now := time.Now()
	if rc.Now != nil {
		now = rc.Now()
	}
	length := time.Duration(cfg.Int("duration_min")) * time.Minute
	if length <= 0 {
		length = time.Hour
	}
	de := rc.Workspace.Locale == "de"

	sent := 0
	for i := range in {
		card := &in[i]
		day, ok := parseDay(card.Text("date"), loc)
		if !ok {
			continue
		}
		if sent >= MaxCalendarEntries {
			break
		}
		title := firstField(*card, "title", "name", "subject")
		if cfg.String("title") != "" {
			resolved, err := tmpl.Config(rc, rc.Brick, cfg, card)
			if err != nil {
				return nil, err
			}
			title = strings.TrimSpace(resolved.String("title"))
		}
		if title == "" {
			title = pick(de, "Entry from Laamo", "Eintrag von Laamo")
		}
		// The same card in the same run is the same event, so a retried job
		// neither sends twice nor makes a second entry.
		uid := uuid.NewSHA1(uuid.NameSpaceOID, []byte(rc.Run.ID+"/"+rc.BrickID+"/"+card.ID)).String()
		ev := ical.Event{UID: uid + "@laamo.app", Title: cutText(title, 200), Place: cutText(card.Text("place"), 200),
			Organizer: organizer, Attendee: to, Stamp: now, Start: day, AllDay: true}
		when := day.Format("02.01.2006")
		if h, m, ok := parseClock(card.Text("time")); ok {
			ev.AllDay = false
			ev.Start = time.Date(day.Year(), day.Month(), day.Day(), h, m, 0, 0, loc)
			ev.End = ev.Start.Add(length)
			if eh, em, ok := parseClock(card.Text("end_time")); ok {
				if end := time.Date(day.Year(), day.Month(), day.Day(), eh, em, 0, 0, loc); end.After(ev.Start) {
					ev.End = end
				}
			}
			when += ", " + ev.Start.Format("15:04") + "–" + ev.End.Format("15:04")
		}
		var note []string
		if s := strings.TrimSpace(card.Text("summary")); s != "" {
			note = append(note, cutText(s, 1000))
		}
		if s := strings.TrimSpace(card.Text("for")); s != "" {
			note = append(note, pick(de, "From: ", "Aus: ")+cutText(s, 200))
		}
		if name := strings.TrimSpace(rc.Helper.Name); name != "" {
			note = append(note, pick(de, "Made by your Laamo helper “"+name+"”.", "Erstellt von deinem Laamo-Helfer „"+name+"“."))
		}
		ev.Note = strings.Join(note, "\n\n")

		lines := []string{ev.Title, when}
		if ev.Place != "" {
			lines = append(lines, ev.Place)
		}
		lines = append(lines, "", ev.Note, "",
			pick(de, "Open the attached invite to add it to your calendar.", "Öffne die angehängte Einladung, um den Termin in deinen Kalender einzutragen."))
		err := c.Mail.Send(ctx, mail.Outgoing{
			To: to, Subject: ev.Title + " · " + when, Text: strings.Join(lines, "\n"),
			IdempotencyKey: "cal-" + uid,
			Attachments: []mail.OutFile{{Filename: "invite.ics",
				ContentType: "text/calendar; charset=utf-8; method=REQUEST", Content: ical.Invite(ev)}},
		})
		if err != nil {
			return nil, fmt.Errorf("send the calendar invite: %w", err)
		}
		card.Set("event_uid", ev.UID, engine.TrustExtracted)
		sent++
	}
	if sent == 0 {
		return nil, queue.Permanent(errors.New("none of the cards has a date I can use (it should look like 2026-12-24 or 24.12.2026)"))
	}
	return in, nil
}

// parseDay reads a date as written by Pull out details (2026-12-24) or by
// a person correcting it in Check first (24.12.2026).
func parseDay(s string, loc *time.Location) (time.Time, bool) {
	s = strings.TrimSpace(s)
	for _, layout := range []string{"2006-01-02", "2.1.2006", "02.01.2006", "2006-01-02T15:04:05Z07:00"} {
		if t, err := time.ParseInLocation(layout, s, loc); err == nil {
			return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, loc), true
		}
	}
	return time.Time{}, false
}

func parseClock(s string) (h, m int, ok bool) {
	p := clockRe.FindStringSubmatch(strings.TrimSpace(s))
	if p == nil {
		return 0, 0, false
	}
	_, _ = fmt.Sscan(p[1], &h)
	_, _ = fmt.Sscan(p[2], &m)
	return h, m, true
}

func firstField(c engine.Card, fields ...string) string {
	for _, f := range fields {
		if s := strings.TrimSpace(c.Text(f)); s != "" {
			return s
		}
	}
	return ""
}

func cutText(s string, n int) string {
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}

func pick(de bool, en, german string) string {
	if de {
		return german
	}
	return en
}
