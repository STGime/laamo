package look

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// What people type for Find homes together: who comes along and when.

// party is one family: it gets a house of its own.
type party struct {
	Adults int
	Ages   []int // children
}

func (p party) size() int { return p.Adults + len(p.Ages) }

const (
	maxParties   = 6
	maxPartySize = 30
	// childAge stands in when only the number of children is known.
	childAge = 10
)

var (
	countRe   = regexp.MustCompile(`(\d+)\s*([\p{L}]*)\s*(?:\(([^)]*)\))?`)
	numberRe  = regexp.MustCompile(`\d+`)
	leadRe    = regexp.MustCompile(`(?i)^\s*\d+\s*(?:families|familien|households|haushalte)\s*[:,–-]?\s*`)
	childRe   = regexp.MustCompile(`(?i)^(?:child|children|kid|kids|kind|kinder|kindern|baby|babies|babys|toddlers?)$`)
	andWordRe = regexp.MustCompile(`(?i)\s+(?:and|und)\s+`)
)

// parseParties reads "2, 4 and 5", "2 adults; 2 adults + 2 children (6, 9)"
// or "4 (6, 9)" (four people, two of them children of 6 and 9).
func parseParties(s string) ([]party, error) {
	var out []party
	for _, part := range splitOutside(leadRe.ReplaceAllString(s, "")) {
		var p party
		found := countRe.FindAllStringSubmatch(part, -1)
		if len(found) == 0 {
			continue
		}
		onlyChildren := true
		for i, m := range found {
			n, err := strconv.Atoi(m[1])
			if err != nil || n > maxPartySize {
				return nil, fmt.Errorf("“%s” is too many people for one home", strings.TrimSpace(part))
			}
			var ages []int
			for _, a := range numberRe.FindAllString(m[3], -1) {
				if v, err := strconv.Atoi(a); err == nil && v <= 17 {
					ages = append(ages, v)
				}
			}
			// "2+2" is two adults and two children.
			if childRe.MatchString(m[2]) || (i > 0 && m[2] == "") {
				for len(ages) < n {
					ages = append(ages, childAge)
				}
				p.Ages = append(p.Ages, ages[:n]...)
				continue
			}
			onlyChildren = false
			if len(ages) >= n {
				return nil, fmt.Errorf("“%s” leaves no adult", strings.TrimSpace(part))
			}
			p.Adults += n - len(ages)
			p.Ages = append(p.Ages, ages...)
		}
		if p.size() == 0 {
			continue
		}
		// "2 adults and 2 children": the children belong to the adults
		// before them.
		if onlyChildren {
			if len(out) == 0 {
				return nil, fmt.Errorf("“%s” leaves no adult", strings.TrimSpace(part))
			}
			last := &out[len(out)-1]
			last.Ages = append(last.Ages, p.Ages...)
			continue
		}
		out = append(out, p)
	}
	switch {
	case len(out) < 2:
		return nil, fmt.Errorf("say how many people each family is, for example “2, 4 and 5”")
	case len(out) > maxParties:
		return nil, fmt.Errorf("at most %d families at once", maxParties)
	}
	for _, p := range out {
		if p.size() > maxPartySize {
			return nil, fmt.Errorf("at most %d people in one home", maxPartySize)
		}
		if p.Adults == 0 {
			return nil, fmt.Errorf("every family needs at least one adult")
		}
	}
	return out, nil
}

// splitOutside splits at commas, semicolons, lines, "and" and "und", but
// not inside brackets ("(6, 9)", "(6 and 9)").
func splitOutside(s string) []string {
	depth := 0
	flat := strings.Map(func(r rune) rune {
		switch {
		case r == '(':
			depth++
		case r == ')':
			depth = max(0, depth-1)
		case depth == 0 && (r == ',' || r == ';' || r == '\n'):
			return '\x00'
		}
		return r
	}, s)
	var out []string
	for p := range strings.SplitSeq(flat, "\x00") {
		from := 0
		for _, at := range andWordRe.FindAllStringIndex(p, -1) {
			if strings.Count(p[:at[0]], "(") > strings.Count(p[:at[0]], ")") {
				continue
			}
			out = append(out, p[from:at[0]])
			from = at[1]
		}
		out = append(out, p[from:])
	}
	return out
}

var months = map[string]time.Month{
	"jan": 1, "feb": 2, "mar": 3, "mär": 3, "mrz": 3, "apr": 4, "may": 5, "mai": 5, "jun": 6, "jul": 7,
	"aug": 8, "sep": 9, "oct": 10, "okt": 10, "nov": 11, "dec": 12, "dez": 12,
}

var (
	isoDateRe = regexp.MustCompile(`\b(\d{4})-(\d{1,2})-(\d{1,2})\b`)
	// 10.7.2027, 10/7/2027, 10.7. (day first, as everywhere in Europe)
	numDateRe = regexp.MustCompile(`\b(\d{1,2})[./](\d{1,2})(?:[./](\d{4}|\d{2})?)?`)
	// 10 July 2027, 10. Juli, 10th of July
	dayMonthRe = regexp.MustCompile(`(?i)\b(\d{1,2})(?:st|nd|rd|th)?\.?\s*(?:of\s+)?(jan|feb|mar|mär|mrz|apr|may|mai|jun|jul|aug|sep|oct|okt|nov|dec|dez)\p{L}*\.?,?(?:\s+(\d{4}))?`)
	// July 10, 2027
	monthDayRe = regexp.MustCompile(`(?i)\b(jan|feb|mar|mär|mrz|apr|may|mai|jun|jul|aug|sep|oct|okt|nov|dec|dez)\p{L}*\.?\s+(\d{1,2})(?:st|nd|rd|th)?\b(?:,?\s+(\d{4}))?`)
	// The first day of "10–17 July 2027" and "10.-17.7.2027"
	leadDayRe = regexp.MustCompile(`(?i)(\d{1,2})(?:st|nd|rd|th)?\.?\s*(?:-|–|—|to|bis|until)\s*$`)
	nightsRe  = regexp.MustCompile(`(?i)\b(\d{1,2})\s*(nights?|nächte|days?|tage|weeks?|wochen?)\b`)
)

const maxNights = 60

type foundDate struct {
	at, end          int
	year, month, day int // year 0 = not said
}

// parseStay reads when the trip is: two dates ("10–17 July 2027",
// "10.7.2027 - 17.7.2027"), or one and a length ("10 July, 2 weeks";
// a week when nothing is said). Without a year it's the next time that
// date comes.
func parseStay(s string, today time.Time) (from, to time.Time, err error) {
	bad := func(format string, a ...any) (time.Time, time.Time, error) {
		return time.Time{}, time.Time{}, fmt.Errorf(format, a...)
	}
	dates := findDates(s)
	if len(dates) == 0 {
		return bad("couldn't read the dates “%s”; write them like 10.7.2027 – 17.7.2027", s)
	}
	if len(dates) > 2 {
		return bad("“%s” has more than two dates; give the first and the last day", s)
	}
	first := dates[0]
	if len(dates) == 1 {
		// "10–17 July": the date found is the last day.
		if m := leadDayRe.FindStringSubmatch(s[:first.at]); m != nil {
			d := first
			d.day, _ = strconv.Atoi(m[1])
			dates = []foundDate{d, first}
			first = d
		}
	}
	if len(dates) == 2 && first.year == 0 {
		first.year = dates[1].year
		if first.year != 0 && first.month > dates[1].month { // 28 December – 4 January 2028
			first.year--
		}
	}
	today = time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, time.UTC)
	if first.year == 0 {
		first.year = today.Year()
		if d, ok := first.date(); ok && !d.After(today) {
			first.year++
		}
	}
	from, ok := first.date()
	if !ok {
		return bad("“%s” isn't a date that exists", s)
	}
	if len(dates) == 2 {
		last := dates[1]
		if last.year == 0 {
			last.year = first.year
			if last.month < first.month {
				last.year++
			}
		}
		if to, ok = last.date(); !ok {
			return bad("“%s” isn't a date that exists", s)
		}
	} else {
		nights := 7
		if m := nightsRe.FindStringSubmatch(s); m != nil {
			nights, _ = strconv.Atoi(m[1])
			if strings.HasPrefix(strings.ToLower(m[2]), "w") {
				nights *= 7
			}
		}
		to = from.AddDate(0, 0, nights)
	}
	switch {
	case !from.After(today):
		return bad("%s is already over; give dates to come", from.Format("2 January 2006"))
	case !to.After(from):
		return bad("the last day has to be after the first (“%s”)", s)
	case nightsBetween(from, to) > maxNights:
		return bad("at most %d nights", maxNights)
	}
	return from, to, nil
}

func nightsBetween(from, to time.Time) int { return int(to.Sub(from).Hours()/24 + 0.5) }

func (d foundDate) date() (time.Time, bool) {
	t := time.Date(d.year, time.Month(d.month), d.day, 0, 0, 0, 0, time.UTC)
	return t, t.Day() == d.day && int(t.Month()) == d.month
}

// findDates finds the dates in s, in order. A stretch of text counts once.
func findDates(s string) []foundDate {
	var out []foundDate
	add := func(d foundDate) {
		if d.month < 1 || d.month > 12 || d.day < 1 || d.day > 31 {
			return
		}
		for _, o := range out {
			if d.at < o.end && o.at < d.end {
				return
			}
		}
		out = append(out, d)
	}
	num := func(m []int, i int) int {
		if m[2*i] < 0 {
			return 0
		}
		n, _ := strconv.Atoi(s[m[2*i]:m[2*i+1]])
		return n
	}
	month := func(m []int, i int) int {
		w := strings.ToLower(s[m[2*i]:m[2*i+1]])
		return int(months[w])
	}
	for _, m := range isoDateRe.FindAllStringSubmatchIndex(s, -1) {
		add(foundDate{m[0], m[1], num(m, 1), num(m, 2), num(m, 3)})
	}
	for _, m := range dayMonthRe.FindAllStringSubmatchIndex(s, -1) {
		add(foundDate{m[0], m[1], num(m, 3), month(m, 2), num(m, 1)})
	}
	for _, m := range monthDayRe.FindAllStringSubmatchIndex(s, -1) {
		add(foundDate{m[0], m[1], num(m, 3), month(m, 1), num(m, 2)})
	}
	for _, m := range numDateRe.FindAllStringSubmatchIndex(s, -1) {
		y := num(m, 3)
		if y > 0 && y < 100 {
			y += 2000
		}
		add(foundDate{m[0], m[1], y, num(m, 2), num(m, 1)})
	}
	slices.SortFunc(out, func(a, b foundDate) int { return a.at - b.at })
	return out
}
