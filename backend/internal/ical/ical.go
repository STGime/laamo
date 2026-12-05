// Package ical writes calendar invites (RFC 5545) that Google, Outlook and
// Apple calendars add with one tap.
package ical

import (
	"strings"
	"time"
)

// Event is one calendar entry. With AllDay, Start's date is the day and End
// is ignored; otherwise Start and End are moments in time.
type Event struct {
	UID    string
	Title  string
	Start  time.Time
	End    time.Time
	AllDay bool
	Place  string
	Note   string
	// Organizer sends the invite; Attendee gets it. Both are email addresses.
	Organizer, OrganizerName string
	Attendee                 string
	// Stamp is when the invite was made.
	Stamp time.Time
}

// Invite returns the event as a text/calendar invitation (METHOD:REQUEST).
func Invite(e Event) []byte {
	const utc = "20060102T150405Z"
	var b strings.Builder
	line := func(s string) {
		// Lines are folded at 75 bytes; a continuation starts with a space.
		for len(s) > 75 {
			cut := 75
			for cut > 0 && s[cut]&0xC0 == 0x80 { // not inside a UTF-8 character
				cut--
			}
			b.WriteString(s[:cut] + "\r\n")
			s = " " + s[cut:]
		}
		b.WriteString(s + "\r\n")
	}
	line("BEGIN:VCALENDAR")
	line("VERSION:2.0")
	line("PRODID:-//Laamo//Helper//EN")
	line("CALSCALE:GREGORIAN")
	line("METHOD:REQUEST")
	line("BEGIN:VEVENT")
	line("UID:" + e.UID)
	line("DTSTAMP:" + e.Stamp.UTC().Format(utc))
	if e.AllDay {
		line("DTSTART;VALUE=DATE:" + e.Start.Format("20060102"))
		line("DTEND;VALUE=DATE:" + e.Start.AddDate(0, 0, 1).Format("20060102"))
		// A reminder for the day doesn't make the person look busy.
		line("TRANSP:TRANSPARENT")
	} else {
		line("DTSTART:" + e.Start.UTC().Format(utc))
		line("DTEND:" + e.End.UTC().Format(utc))
	}
	line("SUMMARY:" + escape(e.Title))
	if e.Place != "" {
		line("LOCATION:" + escape(e.Place))
	}
	if e.Note != "" {
		line("DESCRIPTION:" + escape(e.Note))
	}
	if e.Organizer != "" {
		name := e.OrganizerName
		if name == "" {
			name = "Laamo"
		}
		line("ORGANIZER;CN=" + param(name) + ":mailto:" + e.Organizer)
	}
	if e.Attendee != "" {
		line("ATTENDEE;ROLE=REQ-PARTICIPANT;PARTSTAT=NEEDS-ACTION;RSVP=FALSE:mailto:" + e.Attendee)
	}
	line("SEQUENCE:0")
	line("STATUS:CONFIRMED")
	line("END:VEVENT")
	line("END:VCALENDAR")
	return []byte(b.String())
}

// escape makes text safe as a property value. Control characters are
// dropped, so what a helper read in an email can't start a new property.
func escape(s string) string {
	var b strings.Builder
	for _, r := range strings.ReplaceAll(s, "\r\n", "\n") {
		switch {
		case r == '\\' || r == ';' || r == ',':
			b.WriteRune('\\')
			b.WriteRune(r)
		case r == '\n':
			b.WriteString(`\n`)
		case r < 0x20 || r == 0x7f:
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// param makes text safe as a parameter value (a name).
func param(s string) string {
	return strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f || strings.ContainsRune(`";:,`, r) {
			return -1
		}
		return r
	}, s)
}
