package pricing

import (
	"testing"
	"time"
)

// A refresh must keep a new version under its own name, not fold it into
// the older model's row.
func TestParseLiteLLM_NewVersionKeepsItsOwnRow(t *testing.T) {
	body := []byte(`{
	  "claude-opus-5": {"litellm_provider": "anthropic", "input_cost_per_token": 0.000005, "output_cost_per_token": 0.000025},
	  "claude-opus-5-7": {"litellm_provider": "anthropic", "input_cost_per_token": 0.000003, "output_cost_per_token": 0.000015}
	}`)
	snap, err := ParseLiteLLM(body, fixtureURL, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	for key, input := range map[string]float64{"anthropic/claude-opus-5": 5, "anthropic/claude-opus-5-7": 3} {
		if got := snap.Rates[key].InputPerMillion; got != input {
			t.Errorf("%s input = %v, want %v", key, got, input)
		}
	}
}
