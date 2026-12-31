package pricing

import "testing"

// The rate card states the long-prompt price, not only the short one.
func TestSnapshotRatesCarryTheLongPromptPrice(t *testing.T) {
	r, ok := BaselineSnapshot().Rates["anthropic/claude-haiku-5-5"]
	if !ok || r.LongPromptTimes != 5 {
		t.Fatalf("rate = %+v, %v; want a long-prompt multiplier of 5", r, ok)
	}
	if got := r.ToSpendRate().LongPromptTimes; got != 5 {
		t.Errorf("back as a spend rate: %v, want 5", got)
	}
}
