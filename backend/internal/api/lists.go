package api

import (
	"archive/zip"
	"bytes"
	"cmp"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"maps"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	"github.com/STGime/laamo/backend/internal/bricks/do"
	"github.com/STGime/laamo/backend/internal/holidu"
	"github.com/STGime/laamo/backend/internal/osm"
	"github.com/STGime/laamo/backend/internal/store"
)

// Lists (#47): rows that Save to a list put there. Members can read, search,
// export and delete rows; the owner deletes lists and shares them.

const (
	maxListRowsShown  = 500  // getList
	maxSharedRows     = 2000 // getSharedList
	maxListsPerSpace  = 50
	shareTokenBytes   = 24 // 32 characters
	maxListNameRunes  = 80
	maxChecklistItems = do.MaxChecklistItems
	maxItemRunes      = 300
	itemTitle         = "title" // the field a checklist item's text is in
	listNameRuleShort = "a list name is 1 to 80 characters"
)

var listNotFound = apiErr(ErrorCodeNotFound, "list not found")

// list loads a list the signed-in user may see, with their membership.
func (s *Server) list(ctx context.Context, id string) (store.List, store.Member, bool, error) {
	l, err := s.store.GetList(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return l, store.Member{}, false, nil
	}
	if err != nil {
		return l, store.Member{}, false, err
	}
	_, m, ok, err := s.member(ctx, l.WorkspaceID)
	return l, m, ok, err
}

func (s *Server) listOut(ctx context.Context, l store.List) (ListSummary, error) {
	out := ListSummary{Id: uuid(l.ID), Name: l.Name, Kind: listKind(l), ShareToken: l.ShareToken,
		CreatedAt: l.CreatedAt, UpdatedAt: l.UpdatedAt}
	if l.Kind != store.ListChecklist {
		n, err := s.store.CountListRows(ctx, l.ID)
		out.Rows = n
		return out, err
	}
	// A checklist says how much is still to do.
	rows, err := s.store.ListRows(ctx, l.ID, 0)
	open := 0
	for _, r := range rows {
		if r.DoneAt == nil {
			open++
		}
	}
	out.Rows, out.Open = len(rows), &open
	return out, err
}

func listKind(l store.List) ListKind {
	if l.Kind == store.ListChecklist {
		return Checklist
	}
	return Table
}

func (s *Server) ListLists(ctx context.Context, req ListListsRequestObject) (ListListsResponseObject, error) {
	_, m, ok, err := s.member(ctx, req.WorkspaceId.String())
	if err != nil {
		return nil, err
	}
	if !ok {
		return ListLists404JSONResponse{NotFoundJSONResponse(notFound)}, nil
	}
	ls, err := s.store.ListLists(ctx, m.WorkspaceID)
	if err != nil {
		return nil, err
	}
	out := ListLists200JSONResponse{}
	for _, l := range ls {
		lo, err := s.listOut(ctx, l)
		if err != nil {
			return nil, err
		}
		out = append(out, lo)
	}
	return out, nil
}

func listName(name string) (string, bool) {
	name = strings.TrimSpace(name)
	n := utf8.RuneCountInString(name)
	return name, n >= 1 && n <= maxListNameRunes
}

func (s *Server) CreateList(ctx context.Context, req CreateListRequestObject) (CreateListResponseObject, error) {
	_, m, ok, err := s.member(ctx, req.WorkspaceId.String())
	if err != nil {
		return nil, err
	}
	if !ok {
		return CreateList404JSONResponse{NotFoundJSONResponse(notFound)}, nil
	}
	name, ok := listName(req.Body.Name)
	if !ok {
		return CreateList400JSONResponse{BadRequestJSONResponse(apiErr(ErrorCodeBadRequest, listNameRuleShort))}, nil
	}
	if ls, err := s.store.ListLists(ctx, m.WorkspaceID); err != nil {
		return nil, err
	} else if len(ls) >= maxListsPerSpace {
		return CreateList400JSONResponse{BadRequestJSONResponse(apiErr(ErrorCodeBadRequest,
			fmt.Sprintf("a workspace has at most %d lists", maxListsPerSpace)))}, nil
	}
	w, err := s.store.GetWorkspace(ctx, m.WorkspaceID)
	if err != nil {
		return nil, err
	}
	l := store.List{WorkspaceID: m.WorkspaceID, UserID: w.UserID, Name: name}
	if req.Body.Kind != nil && *req.Body.Kind == Checklist {
		l.Kind = store.ListChecklist
		l.Columns = []map[string]any{{"key": itemTitle}}
	}
	if err := s.store.CreateList(ctx, &l); errors.Is(err, store.ErrConflict) {
		return CreateList409JSONResponse{ConflictJSONResponse(apiErr(ErrorCodeConflict, "you have a list with that name"))}, nil
	} else if err != nil {
		return nil, err
	}
	lo, err := s.listOut(ctx, l)
	if err != nil {
		return nil, err
	}
	return CreateList201JSONResponse(lo), nil
}

func (s *Server) GetList(ctx context.Context, req GetListRequestObject) (GetListResponseObject, error) {
	l, _, ok, err := s.list(ctx, req.ListId.String())
	if err != nil {
		return nil, err
	}
	if !ok {
		return GetList404JSONResponse{NotFoundJSONResponse(listNotFound)}, nil
	}
	rows, err := s.store.ListRows(ctx, l.ID, 0)
	if err != nil {
		return nil, err
	}
	if q := strings.ToLower(strings.TrimSpace(deref(req.Params.Q))); q != "" {
		rows = slices.DeleteFunc(rows, func(r store.ListRow) bool { return !rowHas(r, q) })
	}
	if l.Kind == store.ListChecklist && req.Params.Sort == nil {
		sortItems(rows)
	} else {
		sortRows(rows, deref(req.Params.Sort), req.Params.Order == nil || *req.Params.Order == Desc)
	}
	lo, err := s.listOut(ctx, l)
	if err != nil {
		return nil, err
	}
	out := ListDetail{List: lo, Columns: columnsOut(l), Matching: len(rows)}
	out.Rows = rowsOut(rows[:min(len(rows), maxListRowsShown)])
	return GetList200JSONResponse(out), nil
}

func (s *Server) UpdateList(ctx context.Context, req UpdateListRequestObject) (UpdateListResponseObject, error) {
	l, _, ok, err := s.list(ctx, req.ListId.String())
	if err != nil {
		return nil, err
	}
	if !ok {
		return UpdateList404JSONResponse{NotFoundJSONResponse(listNotFound)}, nil
	}
	name, ok := listName(req.Body.Name)
	if !ok {
		return UpdateList400JSONResponse{BadRequestJSONResponse(apiErr(ErrorCodeBadRequest, listNameRuleShort))}, nil
	}
	l, err = s.store.UpdateList(ctx, l.ID, store.ListPatch{Name: &name})
	if errors.Is(err, store.ErrConflict) {
		return UpdateList409JSONResponse{ConflictJSONResponse(apiErr(ErrorCodeConflict, "you have a list with that name"))}, nil
	}
	if err != nil {
		return nil, err
	}
	lo, err := s.listOut(ctx, l)
	if err != nil {
		return nil, err
	}
	return UpdateList200JSONResponse(lo), nil
}

func (s *Server) DeleteList(ctx context.Context, req DeleteListRequestObject) (DeleteListResponseObject, error) {
	l, m, ok, err := s.list(ctx, req.ListId.String())
	if err != nil {
		return nil, err
	}
	if !ok {
		return DeleteList404JSONResponse{NotFoundJSONResponse(listNotFound)}, nil
	}
	if m.Role != store.RoleOwner {
		return DeleteList403JSONResponse{ForbiddenJSONResponse(apiErr(ErrorCodeForbidden, "only the owner can delete lists"))}, nil
	}
	if err := s.store.DeleteList(ctx, l.ID); err != nil {
		return nil, err
	}
	s.log.Info("list deleted", "list", l.ID, "workspace", l.WorkspaceID)
	return DeleteList204Response{}, nil
}

// pickForList: the rows "Add to list" would add, from what the run stored:
// chosen cards, chosen source links, or everything. false when something
// asked for isn't on the Feed card.
func (s *Server) pickForList(ctx context.Context, fc store.FeedCard, body *AddListRowsJSONRequestBody) ([]map[string]any, bool, error) {
	shown, err := s.shownCards(ctx, fc)
	if err != nil {
		return nil, false, err
	}
	links := payloadLinks(fc)
	if body.Links != nil || len(shown) == 0 {
		want := map[string]bool{}
		for _, u := range deref(body.Links) {
			want[u] = true
		}
		var out []map[string]any
		found := map[string]bool{}
		for _, l := range links {
			if u := l["url"].(string); len(want) == 0 || (want[u] && !found[u]) {
				out = append(out, l)
				found[u] = true
			}
		}
		return out, len(out) > 0 && (len(want) == 0 || len(found) == len(want)), nil
	}
	want := map[string]bool{}
	for _, id := range deref(body.CardIds) {
		want[id.String()] = true
	}
	var out []map[string]any
	matched := 0
	for _, c := range shown {
		if len(want) > 0 && !want[c.CardID] {
			continue
		}
		// A summary (Sum it all up) is worth keeping for its sources:
		// one row per link, not one row of text.
		if src := sourceLinks(c.Data["sources"]); c.Kind == "summary" && len(src) > 0 {
			out = append(out, src...)
			matched++
			continue
		}
		out = append(out, do.RowData(c.Data, deref(c.SourceURL)))
		matched++
	}
	return out, len(out) > 0 && (len(want) == 0 || matched == len(want)), nil
}

// payloadLinks: a result's source links (title and url), as the engine put
// them on the Feed card.
func payloadLinks(fc store.FeedCard) []map[string]any {
	return sourceLinks(fc.Payload["links"])
}

// sourceLinks turns [{title, url}] into rows, http(s) links only.
func sourceLinks(v any) []map[string]any {
	raw, _ := v.([]any)
	var out []map[string]any
	for _, x := range raw {
		m, _ := x.(map[string]any)
		u, _ := m["url"].(string)
		if !strings.HasPrefix(u, "https://") && !strings.HasPrefix(u, "http://") {
			continue
		}
		row := map[string]any{"url": u}
		if t, _ := m["title"].(string); strings.TrimSpace(t) != "" {
			row["title"] = strings.TrimSpace(t)
		}
		out = append(out, row)
	}
	return out
}

// AddListRows: "Add to list" from the Feed (#47). The cards come from the
// run as stored, never from the request, and duplicates are skipped like
// Save to a list does: same website, else email, else link, else name.
func (s *Server) AddListRows(ctx context.Context, req AddListRowsRequestObject) (AddListRowsResponseObject, error) {
	l, _, ok, err := s.list(ctx, req.ListId.String())
	if err != nil {
		return nil, err
	}
	if !ok {
		return AddListRows404JSONResponse{NotFoundJSONResponse(listNotFound)}, nil
	}
	fc, _, ok, err := s.feedCard(ctx, req.Body.FeedCardId.String())
	if err != nil {
		return nil, err
	}
	if !ok || fc.WorkspaceID != l.WorkspaceID {
		return AddListRows404JSONResponse{NotFoundJSONResponse(feedNotFound)}, nil
	}
	picked, ok, err := s.pickForList(ctx, fc, req.Body)
	if err != nil {
		return nil, err
	}
	if !ok {
		return AddListRows400JSONResponse{BadRequestJSONResponse(apiErr(ErrorCodeBadRequest, "those cards or links aren't on this Feed card"))}, nil
	}
	// To a checklist every card adds its items (a recipe's ingredients),
	// one to tick off each; what is on it and not ticked isn't added again.
	if l.Kind == store.ListChecklist {
		open, count, err := do.OpenItems(ctx, s.store, l.ID)
		if err != nil {
			return nil, err
		}
		var rows []store.ListRow
		before := 0
		for _, data := range picked {
			before += len(do.Items(data))
			src, _ := data["url"].(string)
			rows = append(rows, do.ItemRows(l, data, src, "", fc.RunID, open)...)
		}
		if count+len(rows) > do.MaxChecklistItems {
			return AddListRows400JSONResponse{BadRequestJSONResponse(apiErr(ErrorCodeBadRequest,
				fmt.Sprintf("the checklist is full (%d items); remove the ticked ones first", do.MaxChecklistItems)))}, nil
		}
		var saved []map[string]any
		for i := range rows {
			if err := s.store.AddListRow(ctx, &rows[i]); err != nil {
				return nil, err
			}
			saved = append(saved, rows[i].Data)
		}
		if err := do.AddColumns(ctx, s.store, l, saved...); err != nil {
			return nil, err
		}
		lo, err := s.listOut(ctx, l)
		if err != nil {
			return nil, err
		}
		return AddListRows200JSONResponse{Added: len(rows), Duplicates: before - len(rows), List: lo}, nil
	}
	count, err := s.store.CountListRows(ctx, l.ID)
	if err != nil {
		return nil, err
	}
	if count+len(picked) > do.MaxListRows {
		return AddListRows400JSONResponse{BadRequestJSONResponse(apiErr(ErrorCodeBadRequest,
			fmt.Sprintf("the list is full (%d rows); delete some rows first", do.MaxListRows)))}, nil
	}
	added, dups := 0, 0
	var saved []map[string]any
	for _, data := range picked {
		row := store.ListRow{WorkspaceID: l.WorkspaceID, UserID: l.UserID, ListID: l.ID, Data: data, SourceRunID: fc.RunID}
		for _, f := range []string{"website", "email", "url", "name"} {
			if v, _ := data[f].(string); v != "" {
				if key := do.DedupeKey(f, v); key != "" {
					row.DedupeKey = &key
					break
				}
			}
		}
		if row.DedupeKey != nil {
			if _, err := s.store.GetListRowByKey(ctx, l.ID, *row.DedupeKey); err == nil {
				dups++
				continue
			} else if !errors.Is(err, store.ErrNotFound) {
				return nil, err
			}
		}
		if err := s.store.AddListRow(ctx, &row); errors.Is(err, store.ErrConflict) {
			dups++
			continue
		} else if err != nil {
			return nil, err
		}
		added++
		saved = append(saved, data)
	}
	if err := do.AddColumns(ctx, s.store, l, saved...); err != nil {
		return nil, err
	}
	if l, err = s.store.GetList(ctx, l.ID); err != nil {
		return nil, err
	}
	lo, err := s.listOut(ctx, l)
	if err != nil {
		return nil, err
	}
	return AddListRows200JSONResponse{Added: added, Duplicates: dups, List: lo}, nil
}

func (s *Server) EmptyList(ctx context.Context, req EmptyListRequestObject) (EmptyListResponseObject, error) {
	l, m, ok, err := s.list(ctx, req.ListId.String())
	if err != nil {
		return nil, err
	}
	if !ok {
		return EmptyList404JSONResponse{NotFoundJSONResponse(listNotFound)}, nil
	}
	if m.Role != store.RoleOwner {
		return EmptyList403JSONResponse{ForbiddenJSONResponse(apiErr(ErrorCodeForbidden, "only the owner can empty lists"))}, nil
	}
	if err := s.store.EmptyList(ctx, l.ID); err != nil {
		return nil, err
	}
	s.log.Info("list emptied", "list", l.ID, "workspace", l.WorkspaceID)
	return EmptyList204Response{}, nil
}

func (s *Server) DeleteListRow(ctx context.Context, req DeleteListRowRequestObject) (DeleteListRowResponseObject, error) {
	l, _, ok, err := s.list(ctx, req.ListId.String())
	if err != nil {
		return nil, err
	}
	if !ok {
		return DeleteListRow404JSONResponse{NotFoundJSONResponse(listNotFound)}, nil
	}
	r, err := s.store.GetListRow(ctx, req.RowId.String())
	if errors.Is(err, store.ErrNotFound) || (err == nil && r.ListID != l.ID) {
		return DeleteListRow404JSONResponse{NotFoundJSONResponse(apiErr(ErrorCodeNotFound, "row not found"))}, nil
	}
	if err != nil {
		return nil, err
	}
	if err := s.store.DeleteListRow(ctx, r.ID); err != nil {
		return nil, err
	}
	return DeleteListRow204Response{}, nil
}

func (s *Server) ExportList(ctx context.Context, req ExportListRequestObject) (ExportListResponseObject, error) {
	l, _, ok, err := s.list(ctx, req.ListId.String())
	if err != nil {
		return nil, err
	}
	if !ok {
		return ExportList404JSONResponse{NotFoundJSONResponse(listNotFound)}, nil
	}
	rows, err := s.store.ListRows(ctx, l.ID, 0)
	if err != nil {
		return nil, err
	}
	b, err := listCSV(columnKeys(l), rows)
	if err != nil {
		return nil, err
	}
	return ExportList200TextcsvResponse{Body: bytes.NewReader(b), ContentLength: int64(len(b))}, nil
}

// MaxZipPictures: a ZIP export holds at most this many pictures (the
// newest rows' first); the CSV in it always has every row.
const MaxZipPictures = 500

// ExportListZip is the export for bookkeeping: the list as CSV plus the
// rows' pictures (receipt photos), so each row can be matched to its slip.
// It's written while it downloads, so a big list doesn't sit in memory.
func (s *Server) ExportListZip(ctx context.Context, req ExportListZipRequestObject) (ExportListZipResponseObject, error) {
	l, _, ok, err := s.list(ctx, req.ListId.String())
	if err != nil {
		return nil, err
	}
	if !ok {
		return ExportListZip404JSONResponse{NotFoundJSONResponse(listNotFound)}, nil
	}
	rows, err := s.store.ListRows(ctx, l.ID, 0)
	if err != nil {
		return nil, err
	}
	rows, pictures := zipPictures(l.WorkspaceID, rows)
	csvFile, err := listCSV(columnKeys(l), rows)
	if err != nil {
		return nil, err
	}
	pr, pw := io.Pipe()
	go func() {
		zw := zip.NewWriter(pw)
		err := func() error {
			f, err := zw.Create(fileSlug(l.Name, "list") + ".csv")
			if err != nil {
				return err
			}
			if _, err := f.Write(csvFile); err != nil {
				return err
			}
			for _, p := range pictures {
				if s.blobs == nil {
					break
				}
				data, err := s.blobs.Get(ctx, p.path)
				if err != nil {
					s.log.Warn("list zip: a picture is missing", "list", l.ID, "path", p.path, "err", err)
					continue
				}
				// Stored, not deflated: a JPEG doesn't get smaller.
				f, err := zw.CreateHeader(&zip.FileHeader{Name: p.name, Method: zip.Store, Modified: p.saved})
				if err != nil {
					return err
				}
				if _, err := f.Write(data); err != nil {
					return err
				}
			}
			return zw.Close()
		}()
		_ = pw.CloseWithError(err)
	}()
	return ExportListZip200ApplicationzipResponse{Body: pr}, nil
}

type zipPicture struct {
	path, name string
	saved      time.Time
}

// zipPictures names the files each row's pictures get in the ZIP
// ("pictures/0007-cafe-sonne-2026-11-14.jpg"; a receipt taken in several
// photos also has "…-part2.jpg", "…-part3.jpg") and returns the rows with
// those names in place of the storage paths, so the CSV points at the
// files. Only this workspace's pictures count; past MaxZipPictures a row
// keeps empty picture cells.
func zipPictures(workspaceID string, rows []store.ListRow) ([]store.ListRow, []zipPicture) {
	out := make([]store.ListRow, len(rows))
	var pics []zipPicture
	mine := func(path string) bool { return strings.HasPrefix(path, "images/"+workspaceID+"/") }
	for i, r := range rows {
		out[i] = r
		first, _ := r.Data["image"].(string)
		more, _ := r.Data["more_images"].(string)
		if first == "" && more == "" {
			continue
		}
		data := maps.Clone(r.Data)
		data["image"] = ""
		if more != "" {
			data["more_images"] = ""
		}
		what := ""
		for _, k := range []string{"vendor", "name", "title"} {
			if v, _ := r.Data[k].(string); strings.TrimSpace(v) != "" {
				what = v
				break
			}
		}
		base := fmt.Sprintf("pictures/%04d", i+1)
		if slug := fileSlug(what, ""); slug != "" {
			base += "-" + slug
		}
		if d, _ := r.Data["date"].(string); dateOnly.MatchString(d) {
			base += "-" + d
		}
		if mine(first) && len(pics) < MaxZipPictures {
			data["image"] = base + ".jpg"
			pics = append(pics, zipPicture{path: first, name: base + ".jpg", saved: r.CreatedAt})
		}
		var parts []string
		n := 1
		for p := range strings.SplitSeq(more, ",") {
			n++
			if p = strings.TrimSpace(p); mine(p) && len(pics) < MaxZipPictures {
				name := fmt.Sprintf("%s-part%d.jpg", base, n)
				parts = append(parts, name)
				pics = append(pics, zipPicture{path: p, name: name, saved: r.CreatedAt})
			}
		}
		if len(parts) > 0 {
			data["more_images"] = strings.Join(parts, ", ")
		}
		out[i].Data = data
	}
	return out, pics
}

var dateOnly = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

// fileSlug makes a file name part of s: lower case, a to z, digits and
// dashes, at most 40 characters ("Café Sonne" → "cafe-sonne").
func fileSlug(s, empty string) string {
	var b strings.Builder
	dash := false
	for _, r := range norm.NFKD.String(strings.ToLower(s)) {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9'):
			if dash && b.Len() > 0 {
				b.WriteByte('-')
			}
			dash = false
			b.WriteRune(r)
		case unicode.Is(unicode.Mn, r): // the accent of a letter: drop it
		default:
			dash = true
		}
		if b.Len() >= 40 {
			break
		}
	}
	if b.Len() == 0 {
		return empty
	}
	return b.String()
}

func (s *Server) ShareList(ctx context.Context, req ShareListRequestObject) (ShareListResponseObject, error) {
	l, m, ok, err := s.list(ctx, req.ListId.String())
	if err != nil {
		return nil, err
	}
	if !ok {
		return ShareList404JSONResponse{NotFoundJSONResponse(listNotFound)}, nil
	}
	if m.Role != store.RoleOwner {
		return ShareList403JSONResponse{ForbiddenJSONResponse(apiErr(ErrorCodeForbidden, "only the owner can share lists"))}, nil
	}
	if l.ShareToken == nil {
		b := make([]byte, shareTokenBytes)
		_, _ = rand.Read(b)
		if l, err = s.store.UpdateList(ctx, l.ID, store.ListPatch{ShareToken: store.Set(base64.RawURLEncoding.EncodeToString(b))}); err != nil {
			return nil, err
		}
		s.log.Info("list shared", "list", l.ID)
	}
	lo, err := s.listOut(ctx, l)
	if err != nil {
		return nil, err
	}
	return ShareList200JSONResponse(lo), nil
}

func (s *Server) UnshareList(ctx context.Context, req UnshareListRequestObject) (UnshareListResponseObject, error) {
	l, m, ok, err := s.list(ctx, req.ListId.String())
	if err != nil {
		return nil, err
	}
	if !ok {
		return UnshareList404JSONResponse{NotFoundJSONResponse(listNotFound)}, nil
	}
	if m.Role != store.RoleOwner {
		return UnshareList403JSONResponse{ForbiddenJSONResponse(apiErr(ErrorCodeForbidden, "only the owner can share lists"))}, nil
	}
	if _, err := s.store.UpdateList(ctx, l.ID, store.ListPatch{ShareToken: store.Null[string]()}); err != nil {
		return nil, err
	}
	return UnshareList204Response{}, nil
}

// GetSharedList is public: the token is the only key.
func (s *Server) GetSharedList(ctx context.Context, req GetSharedListRequestObject) (GetSharedListResponseObject, error) {
	l, err := s.store.GetListByShareToken(ctx, req.Token)
	if errors.Is(err, store.ErrNotFound) {
		return GetSharedList404JSONResponse{NotFoundJSONResponse(listNotFound)}, nil
	}
	if err != nil {
		return nil, err
	}
	rows, err := s.store.ListRows(ctx, l.ID, maxSharedRows)
	if err != nil {
		return nil, err
	}
	if l.Kind == store.ListChecklist {
		sortItems(rows)
	}
	return GetSharedList200JSONResponse{Name: l.Name, Kind: listKind(l), Columns: columnsOut(l), Rows: rowsOut(rows)}, nil
}

func columnKeys(l store.List) []string {
	var out []string
	for _, c := range l.Columns {
		if k, ok := c["key"].(string); ok {
			out = append(out, k)
		}
	}
	return out
}

func columnsOut(l store.List) []ListColumn {
	keys := columnKeys(l)
	out := make([]ListColumn, len(keys))
	for i, k := range keys {
		out[i] = ListColumn{Key: k}
	}
	return out
}

func rowsOut(rows []store.ListRow) []ListRow {
	out := make([]ListRow, len(rows))
	for i, r := range rows {
		data := r.Data
		if data == nil {
			data = map[string]any{}
		}
		out[i] = ListRow{Id: uuid(r.ID), Data: data, CreatedAt: r.CreatedAt}
		if r.DoneAt != nil {
			out[i].Done = new(true)
		}
	}
	return out
}

func cellText(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	default:
		return fmt.Sprint(x)
	}
}

func rowHas(r store.ListRow, q string) bool {
	for _, v := range r.Data {
		if strings.Contains(strings.ToLower(cellText(v)), q) {
			return true
		}
	}
	return false
}

// sortRows sorts by a column (numbers as numbers, text ignoring case;
// empty cells last) or by when the row was saved.
func sortRows(rows []store.ListRow, col string, desc bool) {
	slices.SortStableFunc(rows, func(a, b store.ListRow) int {
		var c int
		if col == "" || col == "created_at" {
			c = a.CreatedAt.Compare(b.CreatedAt)
		} else {
			av, bv := a.Data[col], b.Data[col]
			if (av == nil) != (bv == nil) { // empty last, either way
				if av == nil {
					return 1
				}
				return -1
			}
			an, aNum := av.(float64)
			bn, bNum := bv.(float64)
			if aNum && bNum {
				c = cmp.Compare(an, bn)
			} else {
				c = strings.Compare(strings.ToLower(cellText(av)), strings.ToLower(cellText(bv)))
			}
		}
		if desc {
			c = -c
		}
		return cmp.Or(c, strings.Compare(a.ID, b.ID))
	})
}

// listCSV writes rows as CSV for spreadsheets: a byte-order mark so Excel
// reads umlauts, and cells that start like a formula are quoted with '
// so opening the file can't run anything.
func listCSV(cols []string, rows []store.ListRow) ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteString("\ufeff")
	w := csv.NewWriter(&buf)
	header := append(slices.Clone(cols), "saved_at")
	if err := w.Write(header); err != nil {
		return nil, err
	}
	for _, r := range rows {
		rec := make([]string, 0, len(header))
		for _, c := range cols {
			rec = append(rec, safeCell(cellText(r.Data[c])))
		}
		rec = append(rec, r.CreatedAt.UTC().Format("2006-01-02 15:04"))
		if err := w.Write(rec); err != nil {
			return nil, err
		}
	}
	w.Flush()
	return buf.Bytes(), w.Error()
}

func safeCell(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

func deref[T any](p *T) T {
	var zero T
	if p == nil {
		return zero
	}
	return *p
}

// GetMap: the small map on a business card, or (big) the bigger one to
// look around on. The map service's key stays here; the app only gets the
// picture.
func (s *Server) GetMap(ctx context.Context, req GetMapRequestObject) (GetMapResponseObject, error) {
	if s.maps == nil {
		return GetMap503JSONResponse{UnavailableJSONResponse(apiErr(ErrorCodeUnavailable, "maps are off: the server has no GEOAPIFY_API_KEY"))}, nil
	}
	bad := func(msg string) (GetMapResponseObject, error) {
		return GetMap400JSONResponse{BadRequestJSONResponse(apiErr(ErrorCodeBadRequest, msg))}, nil
	}
	busy := func(err error) (GetMapResponseObject, error) {
		s.log.Warn("map", "err", err)
		return GetMap503JSONResponse{UnavailableJSONResponse(apiErr(ErrorCodeUnavailable, "the map service didn't answer"))}, nil
	}
	var pins [][2]float64
	several := false
	switch address := strings.TrimSpace(deref(req.Params.Address)); {
	case deref(req.Params.Pins) != "":
		several = true
		for p := range strings.SplitSeq(*req.Params.Pins, ";") {
			at, ok := latLon(p)
			if !ok || len(pins) == maxPins {
				return bad("pins are up to 6 places on Earth: lat,lon;lat,lon")
			}
			pins = append(pins, at)
		}
	case req.Params.Lat != nil && req.Params.Lon != nil:
		pins = [][2]float64{{float64(*req.Params.Lat), float64(*req.Params.Lon)}}
	case address != "":
		// A card with an address but no coordinates (a price found on the
		// web): look the address up. Only a street address gives a useful pin.
		place, err := s.maps.Geocode(ctx, address, "")
		if errors.Is(err, osm.ErrNoPlace) {
			return GetMap404JSONResponse{NotFoundJSONResponse(apiErr(ErrorCodeNotFound, "that address isn't on the map"))}, nil
		}
		if err != nil {
			return busy(err)
		}
		pins = [][2]float64{{place.Lat, place.Lon}}
	default:
		return bad("give lat and lon, or an address")
	}
	if p := pins[0]; !(math.Abs(p[0]) <= 90 && math.Abs(p[1]) <= 180) {
		return bad("that isn't a place on Earth")
	}

	var img []byte
	var err error
	if several {
		var labels []string
		if l := deref(req.Params.Labels); l != "" {
			// One or two letters or digits each: they go into the map
			// service's request as they are.
			labels = strings.Split(l, ",")
			if len(labels) != len(pins) || slices.ContainsFunc(labels, func(s string) bool { return !pinLabelRe.MatchString(s) }) {
				return bad("labels are one for each pin, one or two letters or digits: 1,2,3")
			}
		}
		img, err = s.maps.PinMap(ctx, pins, labels)
	} else {
		img, err = s.maps.StaticMap(ctx, pins[0][0], pins[0][1])
	}
	if err != nil {
		return busy(err)
	}
	return GetMap200ImagejpegResponse{Body: bytes.NewReader(img), ContentLength: int64(len(img)),
		Headers: GetMap200ResponseHeaders{CacheControl: new("private, max-age=604800")}}, nil
}

// GetMapTile: one square of the map to look around on. The app puts them
// side by side and moves them itself, so only new ground needs a request.
// Signed in only, like the small map: tiles cost credits at the map service.
func (s *Server) GetMapTile(ctx context.Context, req GetMapTileRequestObject) (GetMapTileResponseObject, error) {
	if s.maps == nil {
		return GetMapTile503JSONResponse{UnavailableJSONResponse(apiErr(ErrorCodeUnavailable, "maps are off: the server has no GEOAPIFY_API_KEY"))}, nil
	}
	z, x, y := req.Z, req.X, req.Y
	if z < osm.MinTileZoom || z > osm.MaxTileZoom || x < 0 || y < 0 || x >= 1<<z || y >= 1<<z {
		return GetMapTile400JSONResponse{BadRequestJSONResponse(apiErr(ErrorCodeBadRequest, "there is no such tile"))}, nil
	}
	img, err := s.maps.Tile(ctx, z, x, y)
	if err != nil {
		s.log.Warn("map tile", "err", err)
		return GetMapTile503JSONResponse{UnavailableJSONResponse(apiErr(ErrorCodeUnavailable, "the map service didn't answer"))}, nil
	}
	// The ground doesn't change by the hour: the browser keeps a tile a week.
	return GetMapTile200ImagepngResponse{Body: bytes.NewReader(img), ContentLength: int64(len(img)),
		Headers: GetMapTile200ResponseHeaders{CacheControl: new("private, max-age=604800, immutable")}}, nil
}

// GetMapPin: where an address is, so the map to look around on can put a
// pin there (a card with an address but no coordinates).
func (s *Server) GetMapPin(ctx context.Context, req GetMapPinRequestObject) (GetMapPinResponseObject, error) {
	if s.maps == nil {
		return GetMapPin503JSONResponse{UnavailableJSONResponse(apiErr(ErrorCodeUnavailable, "maps are off: the server has no GEOAPIFY_API_KEY"))}, nil
	}
	address := strings.TrimSpace(req.Params.Address)
	if address == "" {
		return GetMapPin400JSONResponse{BadRequestJSONResponse(apiErr(ErrorCodeBadRequest, "give an address"))}, nil
	}
	place, err := s.maps.Geocode(ctx, address, "")
	if errors.Is(err, osm.ErrNoPlace) {
		return GetMapPin404JSONResponse{NotFoundJSONResponse(apiErr(ErrorCodeNotFound, "that address isn't on the map"))}, nil
	}
	if err != nil {
		s.log.Warn("map pin", "err", err)
		return GetMapPin503JSONResponse{UnavailableJSONResponse(apiErr(ErrorCodeUnavailable, "the map service didn't answer"))}, nil
	}
	return GetMapPin200JSONResponse{Lat: float32(place.Lat), Lon: float32(place.Lon)}, nil
}

var pinLabelRe = regexp.MustCompile(`^[0-9A-Za-z]{1,2}$`)

// maxPins on one map: as many homes as Find homes together puts in a set.
const maxPins = 6

// latLon reads "lat,lon", a place on Earth. Written so that NaN is refused.
func latLon(s string) ([2]float64, bool) {
	a, b, _ := strings.Cut(s, ",")
	lat, err1 := strconv.ParseFloat(strings.TrimSpace(a), 64)
	lon, err2 := strconv.ParseFloat(strings.TrimSpace(b), 64)
	return [2]float64{lat, lon}, err1 == nil && err2 == nil && math.Abs(lat) <= 90 && math.Abs(lon) <= 180
}

// GetHomePhoto passes on a holiday home's photo.
func (s *Server) GetHomePhoto(ctx context.Context, req GetHomePhotoRequestObject) (GetHomePhotoResponseObject, error) {
	if s.photos == nil {
		return GetHomePhoto503JSONResponse{UnavailableJSONResponse(apiErr(ErrorCodeUnavailable, "home photos are off"))}, nil
	}
	img, err := s.photos.Photo(ctx, req.Params.Id.String())
	if errors.Is(err, holidu.ErrNoPhoto) {
		return GetHomePhoto404JSONResponse{NotFoundJSONResponse(apiErr(ErrorCodeNotFound, "photo not found"))}, nil
	}
	if err != nil {
		s.log.Warn("home photo", "err", err)
		return GetHomePhoto503JSONResponse{UnavailableJSONResponse(apiErr(ErrorCodeUnavailable, "Holidu didn't answer"))}, nil
	}
	return GetHomePhoto200ImagejpegResponse{Body: bytes.NewReader(img), ContentLength: int64(len(img)),
		Headers: GetHomePhoto200ResponseHeaders{CacheControl: new("private, max-age=604800")}}, nil
}

// GetImage serves a picture from Draw a picture, to members of the
// workspace it belongs to (the path starts with its id).
func (s *Server) GetImage(ctx context.Context, req GetImageRequestObject) (GetImageResponseObject, error) {
	parts := strings.Split(req.Params.Path, "/")
	if s.blobs == nil || len(parts) != 4 || parts[0] != "images" {
		return GetImage404JSONResponse{NotFoundJSONResponse(apiErr(ErrorCodeNotFound, "picture not found"))}, nil
	}
	if _, _, ok, err := s.member(ctx, parts[1]); err != nil {
		return nil, err
	} else if !ok {
		return GetImage404JSONResponse{NotFoundJSONResponse(apiErr(ErrorCodeNotFound, "picture not found"))}, nil
	}
	data, err := s.blobs.Get(ctx, req.Params.Path)
	if err != nil {
		return GetImage404JSONResponse{NotFoundJSONResponse(apiErr(ErrorCodeNotFound, "picture not found"))}, nil
	}
	return GetImage200ImagejpegResponse{Body: bytes.NewReader(data), ContentLength: int64(len(data)),
		Headers: GetImage200ResponseHeaders{CacheControl: new("private, max-age=86400")}}, nil
}

// ---- checklists ----
//
// A checklist is a list whose rows are items: a text in data.title, ticked
// when done_at is set. Members add, tick, change and remove items. Helpers
// can save to one like to any list (the card's title becomes the item) and
// read from one.

// sortItems puts what's still to do first, in the order it was added, then
// the ticked items, the last ticked first.
func sortItems(rows []store.ListRow) {
	slices.SortStableFunc(rows, func(a, b store.ListRow) int {
		switch {
		case a.DoneAt == nil && b.DoneAt == nil:
			return a.CreatedAt.Compare(b.CreatedAt)
		case a.DoneAt == nil:
			return -1
		case b.DoneAt == nil:
			return 1
		}
		return b.DoneAt.Compare(*a.DoneAt)
	})
}

func itemText(t string) (string, bool) {
	t = strings.Join(strings.Fields(t), " ")
	n := utf8.RuneCountInString(t)
	return t, n >= 1 && n <= maxItemRunes
}

var notAChecklist = apiErr(ErrorCodeBadRequest, "this list is not a checklist")

func (s *Server) AddListItem(ctx context.Context, req AddListItemRequestObject) (AddListItemResponseObject, error) {
	l, _, ok, err := s.list(ctx, req.ListId.String())
	if err != nil {
		return nil, err
	}
	if !ok {
		return AddListItem404JSONResponse{NotFoundJSONResponse(listNotFound)}, nil
	}
	bad := func(msg string) (AddListItemResponseObject, error) {
		return AddListItem400JSONResponse{BadRequestJSONResponse(apiErr(ErrorCodeBadRequest, msg))}, nil
	}
	if l.Kind != store.ListChecklist {
		return AddListItem400JSONResponse{BadRequestJSONResponse(notAChecklist)}, nil
	}
	title, ok := itemText(req.Body.Title)
	if !ok {
		return bad(fmt.Sprintf("an item is 1 to %d characters", maxItemRunes))
	}
	if n, err := s.store.CountListRows(ctx, l.ID); err != nil {
		return nil, err
	} else if n >= maxChecklistItems {
		return bad(fmt.Sprintf("a checklist has at most %d items; remove the ticked ones", maxChecklistItems))
	}
	r := store.ListRow{WorkspaceID: l.WorkspaceID, UserID: l.UserID, ListID: l.ID, Data: map[string]any{itemTitle: title}}
	if err := s.store.AddListRow(ctx, &r); err != nil {
		return nil, err
	}
	return AddListItem201JSONResponse(rowsOut([]store.ListRow{r})[0]), nil
}

func (s *Server) UpdateListItem(ctx context.Context, req UpdateListItemRequestObject) (UpdateListItemResponseObject, error) {
	l, _, ok, err := s.list(ctx, req.ListId.String())
	if err != nil {
		return nil, err
	}
	if !ok {
		return UpdateListItem404JSONResponse{NotFoundJSONResponse(listNotFound)}, nil
	}
	if l.Kind != store.ListChecklist {
		return UpdateListItem400JSONResponse{BadRequestJSONResponse(notAChecklist)}, nil
	}
	r, err := s.store.GetListRow(ctx, req.RowId.String())
	if errors.Is(err, store.ErrNotFound) || (err == nil && r.ListID != l.ID) {
		return UpdateListItem404JSONResponse{NotFoundJSONResponse(apiErr(ErrorCodeNotFound, "item not found"))}, nil
	}
	if err != nil {
		return nil, err
	}
	var p store.ListRowPatch
	if req.Body.Title != nil {
		title, ok := itemText(*req.Body.Title)
		if !ok {
			return UpdateListItem400JSONResponse{BadRequestJSONResponse(apiErr(ErrorCodeBadRequest,
				fmt.Sprintf("an item is 1 to %d characters", maxItemRunes)))}, nil
		}
		// Keep what else the row holds (a helper may have saved more).
		data := maps.Clone(r.Data)
		if data == nil {
			data = map[string]any{}
		}
		data[itemTitle] = title
		p.Data = &data
	}
	switch {
	case req.Body.Done == nil:
	case *req.Body.Done && r.DoneAt == nil:
		p.DoneAt = store.Set(time.Now().UTC())
	case !*req.Body.Done && r.DoneAt != nil:
		p.DoneAt = store.Null[time.Time]()
	}
	if p.Data != nil || p.DoneAt != nil {
		if r, err = s.store.UpdateListRow(ctx, r.ID, p); err != nil {
			return nil, err
		}
	}
	return UpdateListItem200JSONResponse(rowsOut([]store.ListRow{r})[0]), nil
}

func (s *Server) ClearDoneItems(ctx context.Context, req ClearDoneItemsRequestObject) (ClearDoneItemsResponseObject, error) {
	l, _, ok, err := s.list(ctx, req.ListId.String())
	if err != nil {
		return nil, err
	}
	if !ok || l.Kind != store.ListChecklist {
		return ClearDoneItems404JSONResponse{NotFoundJSONResponse(listNotFound)}, nil
	}
	rows, err := s.store.ListRows(ctx, l.ID, 0)
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		if r.DoneAt == nil {
			continue
		}
		if err := s.store.DeleteListRow(ctx, r.ID); err != nil && !errors.Is(err, store.ErrNotFound) {
			return nil, err
		}
	}
	return ClearDoneItems204Response{}, nil
}
