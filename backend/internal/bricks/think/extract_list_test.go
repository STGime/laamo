package think

import "testing"

// The model often answers a listing detail with a JSON list instead of
// text: the entries must not be lost.
func TestDetailTextFromAList(t *testing.T) {
	for _, tc := range []struct {
		in   any
		want string
	}{
		{"  2 cups flour ", "2 cups flour"},
		{[]any{"2 cups flour", "- 1/2 tsp salt", "", "  eggs "}, "- 2 cups flour\n- 1/2 tsp salt\n- eggs"},
		{[]any{map[string]any{"amount": "2 cups", "name": "flour"}}, "- 2 cups flour"},
		{nil, ""},
		{map[string]any{"a": "b"}, ""},
		{float64(19), "19"},
	} {
		if got := detailText(tc.in); got != tc.want {
			t.Errorf("detailText(%v) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
