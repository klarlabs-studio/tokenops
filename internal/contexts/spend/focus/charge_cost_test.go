package focus_test

import (
	"math"
	"testing"
	"time"

	"go.klarlabs.de/tokenops/internal/contexts/spend/focus"
)

// The rows of one charge add up to its cost exactly once, also when none
// of them has a price to split it by.
func TestRowsOfAChargeAddUpToItsCostOnce(t *testing.T) {
	unknown := func(kind string, tokens int64) focus.TokenPrice {
		return focus.TokenPrice{Kind: kind, Tokens: tokens, LengthUnknown: true}
	}
	priced := focus.TokenPrice{Kind: focus.TokensInput, Tokens: 1_000, PerMillion: 0.1}
	for name, prices := range map[string][]focus.TokenPrice{
		"all unknown":           {unknown(focus.TokensInput, 1_000), unknown(focus.TokensCacheRead, 500), unknown(focus.TokensOutput, 10)},
		"priced then unknown":   {priced, unknown(focus.TokensInput, 1_000), unknown(focus.TokensOutput, 10)},
		"one row without price": {unknown(focus.TokensInput, 1_000)},
	} {
		for _, spec := range []focus.Spec{focus.V1_4, focus.V1_5} {
			u := focus.Usage{Day: time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC), Provider: "anthropic",
				Model: "claude-haiku-5-5", Requests: 1, Tokens: 1_510, BilledUSD: 2, LengthUnknown: true, Priced: prices}
			var sum float64
			for _, r := range spec.Build([]focus.Usage{u}, nil) {
				sum += r.EstimatedCost
			}
			if math.Abs(sum-2) > 1e-12 {
				t.Errorf("%s: rows add up to %v, want 2", name, sum)
			}
		}
	}
}
