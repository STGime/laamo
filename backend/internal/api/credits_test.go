package api

import (
	"testing"

	"github.com/STGime/laamo/backend/internal/llm"
)

// A run's credits are whole: nothing used is 0, anything used is at least
// 1, and a part of a credit counts as a whole one.
func TestRunCredits(t *testing.T) {
	for eur, want := range map[float64]int{0: 0, 0.0000004: 0, 0.0006: 1, 0.0009: 1, 0.001: 1, 0.0010004: 1, 0.0011: 2, 0.003: 3, 0.25: 250} {
		if got := llm.Credits(eur); got != want {
			t.Errorf("%v: %d credits, want %d", eur, got, want)
		}
	}
}
