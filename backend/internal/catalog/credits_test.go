package catalog

import (
	"encoding/json"
	"strings"
	"testing"
)

// A stack saved before credits had its run limit in euros. It reads as
// credits, and goes out again without a euro key.
func TestStackLimitsBecomeCredits(t *testing.T) {
	old := `{"schema":1,"bricks":[{"id":"b1","type":"when.tap"},
		{"id":"b2","type":"ask.stop","config":{"max_cards":5,"max_cost_eur":0.25}}],
		"limits":{"max_cards":5,"max_cost_eur":0.2}}`
	var s Stack
	if err := json.Unmarshal([]byte(old), &s); err != nil {
		t.Fatal(err)
	}
	if s.Limits == nil || s.Limits.MaxCredits == nil || *s.Limits.MaxCredits != 200 || *s.Limits.MaxCards != 5 {
		t.Fatalf("limits %+v", s.Limits)
	}
	if c := s.Bricks[1].Config; c["max_credits"] != 250.0 || c["max_cards"] != 5.0 {
		t.Fatalf("safety stop %+v", c)
	}
	out, _ := json.Marshal(s)
	if strings.Contains(string(out), "eur") {
		t.Fatalf("still in euros: %s", out)
	}
	if errs := Errors(Default().Validate(s, Options{})); len(errs) > 0 {
		t.Fatalf("not valid: %+v", errs)
	}
	// A new stack is read as it is.
	var n Stack
	if err := json.Unmarshal([]byte(`{"schema":1,"bricks":[],"limits":{"max_credits":300}}`), &n); err != nil || *n.Limits.MaxCredits != 300 {
		t.Fatalf("new stack %v %+v", err, n.Limits)
	}
}
