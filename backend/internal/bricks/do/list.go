package do

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/STGime/laamo/backend/internal/engine"
	"github.com/STGime/laamo/backend/internal/queue"
	"github.com/STGime/laamo/backend/internal/store"
)

// MaxListRows: a list holds at most this many rows.
const MaxListRows = 5000

// maxListValue caps one value in a row.
const maxListValue = 1000

// Fields that don't go into a row: whole pages, internal ones, and
// distances from a search.
var skipFields = map[string]bool{"page_text": true, "sources": true, "list_row_id": true,
	"distance_km": true, "distance_from": true, // how far from where a search started: means nothing later
	"photo_text": true, // everything printed on a photo: the row keeps the picture and the details pulled out
	"mail":       true} // where an email's file is kept: of no use to a person

// columnOrder: the usual columns come first, in this order.
var columnOrder = []string{"result", "name", "title", "subject", "summary", "category", "todo", "dates", "amounts", "people", "from", "from_name", "email", "phone", "website", "address", "url", "date", "time", "place", "price",
	"vendor", "total", "net", "vat_rate", "vat_amount", "currency", "invoice_number"}

// List is the Save to a list brick (do.list): every card becomes a row in
// one of the user's Lists, unless a row with the same email, website or
// name is there already. Every card goes on with list_row_id: its new row,
// or the one it duplicates; with "only new ones go on", only cards that
// got a new row.
type List struct {
	Store store.ListStore
}

func (l List) Run(ctx context.Context, rc *engine.RunContext, in []engine.Card, cfg engine.Config) ([]engine.Card, error) {
	if len(in) == 0 {
		return nil, nil
	}
	list, err := l.Store.GetList(ctx, cfg.String("list"))
	if errors.Is(err, store.ErrNotFound) || (err == nil && list.WorkspaceID != rc.Run.WorkspaceID) {
		return nil, queue.Permanent(errors.New("this list doesn't exist anymore; pick another in the brick"))
	}
	if err != nil {
		return nil, err
	}
	// A checklist is made of items: every line of a card's Items becomes
	// one to tick off. "One row per item" does the same for a table.
	if list.Kind == store.ListChecklist || cfg.Bool("items") {
		return l.saveItems(ctx, rc, in, list, cfg.Bool("only_new"))
	}
	count, err := l.Store.CountListRows(ctx, list.ID)
	if err != nil {
		return nil, err
	}
	dedupe := cfg.String("dedupe")
	var saved []map[string]any
	added := 0
	fresh := map[string]bool{} // card id → it got a new row
	for i := range in {
		c := &in[i]
		data := RowData(c.Fields, c.Source)
		row := store.ListRow{
			// The same card in the same run always gets the same row id, so
			// a retried job finds its own rows instead of seeing duplicates.
			ID:          uuid.NewSHA1(uuid.NameSpaceOID, []byte(rc.Run.ID+"/"+rc.BrickID+"/"+c.ID)).String(),
			WorkspaceID: rc.Run.WorkspaceID, UserID: rc.Run.UserID, ListID: list.ID, Data: data,
			SourceRunID: &rc.Run.ID,
		}
		if key := DedupeKey(dedupe, c.Text(dedupe)); key != "" {
			row.DedupeKey = &key
		}
		if existing, own, ok, err := l.known(ctx, row); err != nil {
			return nil, err
		} else if ok {
			c.Set("list_row_id", existing, engine.TrustUser)
			fresh[c.ID] = own // this run's own row (a retry) still counts as new
			continue
		}
		// A test run checks for duplicates like a real one, but saves
		// nothing: testing mustn't use up a lead list.
		if rc.TestMode {
			fresh[c.ID] = true
			continue
		}
		if count >= MaxListRows {
			return nil, queue.Permanent(fmt.Errorf("the list “%s” is full (%d rows); delete some rows or use another list", list.Name, MaxListRows))
		}
		err := l.Store.AddListRow(ctx, &row)
		if errors.Is(err, store.ErrConflict) {
			// Saved meanwhile (by an earlier try or another run): look again.
			existing, own, ok, err := l.known(ctx, row)
			if err != nil || !ok {
				return nil, cmpErr(err, fmt.Errorf("row %s: conflict, but no row found", row.ID))
			}
			c.Set("list_row_id", existing, engine.TrustUser)
			fresh[c.ID] = own
			continue
		}
		if err != nil {
			return nil, err
		}
		count++
		added++
		fresh[c.ID] = true
		c.Set("list_row_id", row.ID, engine.TrustUser)
		saved = append(saved, data)
	}
	if rc.TestMode {
		rc.Log.Info("test run: nothing saved to the list", "list", list.ID, "would_add", len(fresh))
	}
	if err := AddColumns(ctx, l.Store, list, saved...); err != nil {
		return nil, err
	}
	rc.Log.Info("saved to list", "list", list.ID, "added", added, "duplicates", len(in)-added)
	// Only new ones go on: cards that were in the list already stop here.
	if cfg.Bool("only_new") {
		out := in[:0:0]
		for _, c := range in {
			if fresh[c.ID] {
				out = append(out, c)
			}
		}
		return out, nil
	}
	return in, nil
}

// saveItems puts every card's items on the list, one row each. An item
// that is on the list already and not ticked isn't added again.
func (l List) saveItems(ctx context.Context, rc *engine.RunContext, in []engine.Card, list store.List, onlyNew bool) ([]engine.Card, error) {
	open, count, err := OpenItems(ctx, l.Store, list.ID)
	if err != nil {
		return nil, err
	}
	limit := MaxListRows
	if list.Kind == store.ListChecklist {
		limit = MaxChecklistItems
	}
	added := 0
	var saved []map[string]any
	out := in[:0:0]
	for i := range in {
		c := &in[i]
		// The same card in the same run gets the same row ids, so a retried
		// job doesn't add its items twice.
		rows := ItemRows(list, c.Fields, c.Source, rc.Run.ID+"/"+rc.BrickID+"/"+c.ID, &rc.Run.ID, open)
		fresh := false
		for _, row := range rows {
			fresh = true
			if rc.TestMode { // a test run saves nothing
				continue
			}
			if count >= limit {
				return nil, queue.Permanent(fmt.Errorf("the list “%s” is full (%d rows); remove some or use another list", list.Name, limit))
			}
			if err := l.Store.AddListRow(ctx, &row); errors.Is(err, store.ErrConflict) {
				continue // an earlier try of this job saved it
			} else if err != nil {
				return nil, err
			}
			count++
			added++
			saved = append(saved, row.Data)
			if c.Text("list_row_id") == "" {
				c.Set("list_row_id", row.ID, engine.TrustUser)
			}
		}
		if fresh || !onlyNew {
			out = append(out, *c)
		}
	}
	if err := AddColumns(ctx, l.Store, list, saved...); err != nil {
		return nil, err
	}
	rc.Log.Info("saved items to list", "list", list.ID, "added", added)
	return out, nil
}

// known finds the row a card already has: this run's own (a retry: own),
// or another one with the same dedupe key.
func (l List) known(ctx context.Context, row store.ListRow) (id string, own, ok bool, err error) {
	if r, err := l.Store.GetListRow(ctx, row.ID); err == nil {
		return r.ID, true, true, nil
	} else if !errors.Is(err, store.ErrNotFound) {
		return "", false, false, err
	}
	if row.DedupeKey == nil {
		return "", false, false, nil
	}
	r, err := l.Store.GetListRowByKey(ctx, row.ListID, *row.DedupeKey)
	if errors.Is(err, store.ErrNotFound) {
		return "", false, false, nil
	}
	return r.ID, false, err == nil, err
}

func cmpErr(err, fallback error) error {
	if err != nil {
		return err
	}
	return fallback
}

// AddColumns adds the columns new rows brought to the list (the usual ones
// first).
func AddColumns(ctx context.Context, st store.ListStore, list store.List, rows ...map[string]any) error {
	columns := columnKeys(list.Columns)
	for _, data := range rows {
		for k := range data {
			if !notColumns[k] && !slices.Contains(columns, k) {
				columns = append(columns, k)
			}
		}
	}
	cols := sortColumns(columns)
	if slices.Equal(cols, columnKeys(list.Columns)) {
		return nil
	}
	out := make([]map[string]any, len(cols))
	for i, k := range cols {
		out[i] = map[string]any{"key": k}
	}
	_, err := st.UpdateList(ctx, list.ID, store.ListPatch{Columns: &out})
	return err
}

// RowData is what a card puts in its row: its text, numbers and yes/no
// fields, shortened, and where it came from.
func RowData(fields map[string]any, source string) map[string]any {
	data := map[string]any{}
	for k, v := range fields {
		if skipFields[k] {
			continue
		}
		if k == "homes" {
			if homes := rowHomes(v); len(homes) > 0 {
				data[k] = homes
			}
			continue
		}
		switch x := v.(type) {
		case string:
			if x = strings.TrimSpace(x); x != "" {
				data[k] = cut(x, maxListValue)
			}
		case float64, bool, int:
			data[k] = x
		}
	}
	if _, ok := data["url"]; !ok && source != "" {
		data["url"] = source
	}
	return data
}

// maxRowHomes: as many homes as Find homes together puts on one card.
const maxRowHomes = 6

// rowHomes keeps a card's holiday homes (Find homes together) in its row,
// each with its link, price and photo, so the row reads like the card did.
// Only text and numbers, shortened: a row is shown to whoever the list is
// shared with.
func rowHomes(v any) []any {
	raw, _ := v.([]any)
	var out []any
	for _, x := range raw {
		m, _ := x.(map[string]any)
		home := map[string]any{}
		for k, val := range m {
			switch t := val.(type) {
			case string:
				if t = strings.TrimSpace(t); t != "" {
					home[k] = cut(t, maxListValue)
				}
			case float64:
				home[k] = t
			case int:
				home[k] = float64(t)
			}
		}
		if len(home) > 0 && len(out) < maxRowHomes {
			out = append(out, home)
		}
	}
	return out
}

// notColumns are kept in a row without being a column of the list: the
// row shows them its own way (a set of homes), and a table or a CSV file
// has no cell for them.
var notColumns = map[string]bool{"homes": true}

// DedupeKey is what makes two cards the same row, e.g. "website:baeckerei-klein.de".
// Empty when the card doesn't have that detail (it's saved anyway).
func DedupeKey(field, value string) string {
	v := strings.ToLower(strings.TrimSpace(value))
	switch field {
	case "email":
		v = strings.TrimPrefix(v, "mailto:")
	case "website":
		u := v
		if !strings.Contains(u, "://") {
			u = "https://" + u
		}
		if p, err := url.Parse(u); err == nil && p.Hostname() != "" {
			v = strings.TrimPrefix(p.Hostname(), "www.")
		}
	case "url":
		// The same page: no www., no trailing slash, no #part.
		p, err := url.Parse(strings.TrimSpace(value))
		if err != nil || p.Hostname() == "" {
			return ""
		}
		p.Host = strings.TrimPrefix(strings.ToLower(p.Host), "www.")
		p.Scheme, p.Fragment, p.RawFragment = "https", "", ""
		p.Path = strings.TrimRight(p.Path, "/")
		v = p.String()
	case "name":
		v = strings.Join(strings.Fields(v), " ")
	default:
		return ""
	}
	if v == "" {
		return ""
	}
	return field + ":" + cut(v, 300)
}

func columnKeys(cols []map[string]any) []string {
	var out []string
	for _, c := range cols {
		if k, ok := c["key"].(string); ok {
			out = append(out, k)
		}
	}
	return out
}

// sortColumns puts the usual columns first; the rest stay in the order they came.
func sortColumns(keys []string) []string {
	var out []string
	for _, k := range columnOrder {
		if slices.Contains(keys, k) {
			out = append(out, k)
		}
	}
	for _, k := range keys {
		if !slices.Contains(columnOrder, k) {
			out = append(out, k)
		}
	}
	return out
}
