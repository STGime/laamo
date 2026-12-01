package do

import (
	"context"
	"regexp"
	"strings"

	"github.com/google/uuid"

	"github.com/STGime/laamo/backend/internal/store"
)

// Items. A card can hold a list of things to tick off in its "items" field
// (a recipe's ingredients, things to buy), one per line. Saved to a
// checklist, or with "One row per item", every line becomes its own row.

// MaxChecklistItems is how many items a checklist holds.
const MaxChecklistItems = 500

const (
	maxItemsPerCard = 60
	maxItemRunes    = 300
)

// bulletRe: what a line may start with before the item itself.
var bulletRe = regexp.MustCompile(`^\s*(?:[-*•–·]|\d{1,2}[.)]|\[[ xX]?\])\s+`)

// Items are the lines of a card's "items" field, without their bullets.
// A card without that field is one item: its title, name or subject.
func Items(fields map[string]any) []string {
	var out []string
	seen := map[string]bool{}
	add := func(line string) {
		line = strings.Join(strings.Fields(bulletRe.ReplaceAllString(line, "")), " ")
		if key := strings.ToLower(line); line != "" && !seen[key] && len(out) < maxItemsPerCard {
			seen[key] = true
			out = append(out, cut(line, maxItemRunes))
		}
	}
	if s, _ := fields["items"].(string); strings.TrimSpace(s) != "" {
		for line := range strings.SplitSeq(s, "\n") {
			add(line)
		}
		return out
	}
	add(heading(fields))
	return out
}

func heading(fields map[string]any) string {
	for _, k := range []string{"title", "name", "subject", "vendor"} {
		if s, _ := fields[k].(string); strings.TrimSpace(s) != "" {
			return s
		}
	}
	return ""
}

// ItemRows are the rows a card's items make. An item that is on the list
// already and not ticked (open holds those, lower case) is left out: the
// same recipe twice doesn't double the shopping. idSeed makes the row ids
// repeatable ("" for random ones); added items are put into open.
func ItemRows(list store.List, fields map[string]any, source, idSeed string, runID *string, open map[string]bool) []store.ListRow {
	items := Items(fields)
	// What the items are for (the recipe), unless the card is one item.
	what := ""
	if s, _ := fields["items"].(string); strings.TrimSpace(s) != "" {
		what = cut(strings.TrimSpace(heading(fields)), maxItemRunes)
	}
	var rows []store.ListRow
	for _, item := range items {
		key := strings.ToLower(item)
		if open[key] {
			continue
		}
		open[key] = true
		data := map[string]any{"title": item}
		if what != "" && !strings.EqualFold(what, item) {
			data["for"] = what
		}
		if source != "" {
			data["url"] = source
		}
		row := store.ListRow{WorkspaceID: list.WorkspaceID, UserID: list.UserID, ListID: list.ID, Data: data, SourceRunID: runID}
		if idSeed != "" {
			row.ID = uuid.NewSHA1(uuid.NameSpaceOID, []byte(idSeed+"/"+key)).String()
		}
		rows = append(rows, row)
	}
	return rows
}

// OpenItems are the texts of a list's rows that aren't ticked, lower case.
func OpenItems(ctx context.Context, st store.ListStore, listID string) (map[string]bool, int, error) {
	rows, err := st.ListRows(ctx, listID, 0)
	if err != nil {
		return nil, 0, err
	}
	open := map[string]bool{}
	for _, r := range rows {
		if t, _ := r.Data["title"].(string); r.DoneAt == nil && t != "" {
			open[strings.ToLower(t)] = true
		}
	}
	return open, len(rows), nil
}
