package coachhook

import (
	"math"
	"testing"

	"go.klarlabs.de/tokenops/internal/contexts/spend/spend"
	"go.klarlabs.de/tokenops/internal/contexts/spend/vendorusage/opencode"
	"go.klarlabs.de/tokenops/pkg/eventschema"
)

// Cache reads and writes are parts of opencode's input count, each with
// its own price; a prompt over the limit pays five times each.
func TestOpencodeCardCostPricesCacheWrites(t *testing.T) {
	for name, tc := range map[string]struct {
		input int
		times float64
	}{
		"below the limit": {99_999, 1},
		"at the limit":    {100_000, 1},
		"above the limit": {100_001, 5},
	} {
		got, ok := opencodeCardCost(spend.DefaultTable(), opencode.Turn{
			Provider: eventschema.ProviderAnthropic, Model: "claude-haiku-5-5",
			InputTokens: tc.input, CachedTokens: 40_000, CacheWrites: 20_000, OutputTokens: 1_000,
		})
		want := tc.times * (float64(tc.input-60_000)*0.10 + 40_000*0.01 + 20_000*0.125 + 1_000*0.50) / 1e6
		if !ok || math.Abs(got-want) > 1e-12 {
			t.Errorf("%s: cost = %v, %v; want %v", name, got, ok, want)
		}
	}
}
