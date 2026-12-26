package do

import "testing"

// A card's holiday homes stay in its row (the list shows them like the
// card did), but they are not a column of the list.
func TestRowKeepsHomes(t *testing.T) {
	homes := []any{
		map[string]any{"for": "2 adults", "name": " Hus ", "price": "€780", "url": "https://www.holidu.de/d/1", "lat": 54.69, "guests": float64(4), "odd": []any{"x"}},
		"not a home",
		map[string]any{},
	}
	data := RowData(map[string]any{"title": "3 homes", "homes": homes, "page_text": "long"}, "")
	got, _ := data["homes"].([]any)
	if len(got) != 1 {
		t.Fatalf("homes = %v", data["homes"])
	}
	h := got[0].(map[string]any)
	if h["name"] != "Hus" || h["lat"] != 54.69 || h["guests"] != float64(4) || h["odd"] != nil {
		t.Errorf("home = %v", h)
	}
	if _, ok := RowData(map[string]any{"title": "x", "homes": []any{}}, "")["homes"]; ok {
		t.Error("an empty set was kept")
	}
	if !notColumns["homes"] {
		t.Error("homes became a column")
	}
}
