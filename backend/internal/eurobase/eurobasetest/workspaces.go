package eurobasetest

import (
	"cmp"
	"encoding/json"
	"strings"
	"unicode/utf8"

	"github.com/STGime/laamo/backend/internal/store"
)

// createWorkspace mirrors create_workspace (migrations/0008). It runs with
// f.mu held. The owner foreign key isn't checked (the fake has no users).
func createWorkspace(f *Fake, args map[string]json.RawMessage) (any, error) {
	owner := argString(args, "owner")
	name := strings.TrimSpace(argString(args, "name"))
	tz, locale := "Europe/Berlin", "en"
	if _, ok := args["timezone"]; ok {
		tz = argString(args, "timezone")
	}
	if _, ok := args["locale"]; ok {
		locale = argString(args, "locale")
	}
	bad := func(code, msg string) (any, error) { return nil, &PGError{Code: code, Message: msg} }
	if n := utf8.RuneCountInString(name); n < 1 || n > 80 {
		return bad("22023", "name must be 1 to 80 characters")
	}
	if locale != "en" && locale != "de" {
		return bad("22023", "locale must be en or de")
	}
	if !store.ValidTimezone(tz) {
		return bad("22023", "unknown timezone "+tz)
	}
	owned := 0
	for _, w := range f.rows["workspaces"] {
		if w["user_id"] == owner {
			owned++
		}
	}
	if owned >= 5 {
		return bad("23514", "you already have 5 workspaces")
	}
	ws, err := f.insert("workspaces", Row{"user_id": owner, "name": name, "timezone": tz, "locale": locale})
	if err != nil {
		return nil, err
	}
	if _, err := f.insert("members", Row{"workspace_id": ws["id"], "user_id": owner, "role": "owner"}); err != nil {
		return nil, err
	}
	if _, err := f.insert("brains", Row{"workspace_id": ws["id"], "user_id": owner}); err != nil {
		return nil, err
	}
	return ws, nil
}

// brainOf reads a workspace's brain row and its credit packs as the store
// types, so the fake can use the same arithmetic as the memory store.
func brainOf(f *Fake, ws string) (Row, store.Brain, []Row, []*store.CreditPack, bool) {
	for _, row := range f.rows["brains"] {
		if row["workspace_id"] != ws {
			continue
		}
		var b store.Brain
		raw, _ := json.Marshal(row)
		_ = json.Unmarshal(raw, &b)
		var rows []Row
		var packs []*store.CreditPack
		for _, pr := range f.rows["credit_packs"] {
			if pr["workspace_id"] != ws {
				continue
			}
			var p store.CreditPack
			raw, _ := json.Marshal(pr)
			_ = json.Unmarshal(raw, &p)
			rows, packs = append(rows, pr), append(packs, &p)
		}
		return row, b, rows, packs, true
	}
	return nil, store.Brain{}, nil, nil, false
}

func putBrain(row Row, b store.Brain) Row {
	row["used_credits_this_period"] = float64(b.UsedCreditsThisPeriod)
	row["period_start"] = ts(b.PeriodStart)
	row["bought_credits"] = float64(b.BoughtCredits)
	row["warned"] = float64(b.Warned)
	row["status"] = b.Status
	return copyRow(row)
}

// spendCredits mirrors spend_credits (migrations/0022).
func spendCredits(f *Fake, args map[string]json.RawMessage) (any, error) {
	ws := argString(args, "ws")
	var credits float64
	_ = json.Unmarshal(args["credits"], &credits)
	if credits < 0 {
		return nil, &PGError{Code: "22023", Message: "credits must be zero or more"}
	}
	row, b, packRows, packs, ok := brainOf(f, ws)
	if !ok {
		return nil, &PGError{Code: "P0002", Message: "workspace " + ws + " has no brain"}
	}
	store.Spend(&b, packs, credits, f.at())
	for i, p := range packs {
		packRows[i]["credits_left"] = float64(p.CreditsLeft)
	}
	out := putBrain(row, b)
	out["warn"] = float64(b.Warn)
	return out, nil
}

// addCreditPack mirrors add_credit_pack (migrations/0022).
func addCreditPack(f *Fake, args map[string]json.RawMessage) (any, error) {
	ws := argString(args, "ws")
	var credits float64
	var months int
	_ = json.Unmarshal(args["credits"], &credits)
	_ = json.Unmarshal(args["months"], &months)
	if credits <= 0 || months < 1 || months > 60 {
		return nil, &PGError{Code: "22023", Message: "credits must be above zero and months between 1 and 60"}
	}
	row, b, _, _, ok := brainOf(f, ws)
	if !ok {
		return nil, &PGError{Code: "P0002", Message: "workspace " + ws + " has no brain"}
	}
	ref := argString(args, "reference")
	taken := false
	for _, pr := range f.rows["credit_packs"] {
		taken = taken || (ref != "" && pr["reference"] == ref)
	}
	if !taken {
		pack := Row{"workspace_id": ws, "user_id": row["user_id"], "credits": credits, "credits_left": credits,
			"source": cmp.Or(argString(args, "source"), "purchase"), "expires_at": ts(f.at().AddDate(0, months, 0))}
		if ref != "" {
			pack["reference"] = ref
		}
		if _, err := f.insert("credit_packs", pack); err != nil {
			return nil, err
		}
	}
	_, _, _, packs, _ := brainOf(f, ws)
	b.BoughtCredits = store.BoughtLeft(packs, f.at())
	b.Status = store.CreditState(b)
	return putBrain(row, b), nil
}
