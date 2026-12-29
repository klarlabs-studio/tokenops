package spending

import (
	"math"
	"testing"

	"go.klarlabs.de/tokenops/internal/contexts/observability/analytics"
	"go.klarlabs.de/tokenops/internal/contexts/spend/spend"
)

// A day's charge mixes short and long prompts of one model. Its per-kind
// rows must still add up to its list price, at a price between the two.
func TestTokenPricesAddUpWithLongPrompts(t *testing.T) {
	rate := spend.Rate{InputPerMillion: 0.10, OutputPerMillion: 0.50, LongPromptTimes: 5}
	c := analytics.Charge{InputTokens: 1_000_000, OutputTokens: 100_000}
	for list, factor := range map[float64]float64{0.15: 1, 0.45: 3, 0.75: 5} {
		c.ListUSD = list
		prices := tokenPrices(c, rate)
		var sum float64
		for _, p := range prices {
			sum += float64(p.Tokens) * p.PerMillion / 1e6
		}
		if math.Abs(sum-list) > 1e-12 || math.Abs(prices[0].PerMillion-0.10*factor) > 1e-12 {
			t.Errorf("list %v: rows add up to %v at %v per million input, want factor %v", list, sum, prices[0].PerMillion, factor)
		}
	}
}
