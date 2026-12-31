package spending

import (
	"math"
	"testing"

	"go.klarlabs.de/tokenops/internal/contexts/observability/analytics"
	"go.klarlabs.de/tokenops/internal/contexts/spend/focus"
	"go.klarlabs.de/tokenops/internal/contexts/spend/spend"
)

// A day's charge mixes short and long prompts of one model. Each kind of
// token is listed at its own price for each, so a row of short requests
// carries none of the long requests' cost, and the rows add up.
func TestTokenPricesListLongPromptsAtTheirOwnPrice(t *testing.T) {
	rate := spend.Rate{
		InputPerMillion: 0.10, OutputPerMillion: 0.50, CachedInputPerMillion: 0.01,
		CacheWritePerMillion: 0.125, CacheWrite1hPerMillion: 0.20, LongPromptTimes: 5,
	}
	// Short: 1000 plain, 500,000 read. Long: 200,000 plain, 100 written
	// for five minutes, 100 for an hour.
	c := analytics.Charge{
		InputTokens: 701_200, CacheReadTokens: 500_000, CacheWriteTokens: 200, CacheWrite1hTokens: 100,
		OutputTokens: 30,
		Long:         analytics.TokenSplit{Input: 200_200, CacheWrite: 200, CacheWrite1h: 100, Output: 20},
	}
	type row struct {
		kind   string
		long   bool
		tokens int64
		price  float64
	}
	want := []row{
		{focus.TokensInput, false, 1_000, 0.10},
		{focus.TokensCacheRead, false, 500_000, 0.01},
		{focus.TokensOutput, false, 10, 0.50},
		{focus.TokensInput, true, 200_000, 0.50},
		{focus.TokensCacheWrite, true, 100, 0.625},
		{focus.TokensCacheWrite1h, true, 100, 1.0},
		{focus.TokensOutput, true, 20, 2.5},
	}
	var got []row
	for _, p := range tokenPrices(c, rate) {
		if p.Tokens > 0 {
			got = append(got, row{p.Kind, p.LongPrompt, p.Tokens, p.PerMillion})
		}
	}
	if len(got) != len(want) {
		t.Fatalf("rows = %+v, want %+v", got, want)
	}
	for i, g := range got {
		w := want[i]
		if g.kind != w.kind || g.long != w.long || g.tokens != w.tokens || math.Abs(g.price-w.price) > 1e-12 {
			t.Errorf("row %d = %+v, want %+v", i, g, w)
		}
	}
}

// Tokens of unknown prompt length carry no price.
func TestTokenPricesLeaveUnknownLengthsUnpriced(t *testing.T) {
	rate := spend.Rate{InputPerMillion: 0.10, OutputPerMillion: 0.50, LongPromptTimes: 5}
	c := analytics.Charge{
		InputTokens: 300_000, OutputTokens: 100,
		UnknownLength: analytics.TokenSplit{Input: 200_000, Output: 60},
	}
	var priced, unknown int64
	var list float64
	for _, p := range tokenPrices(c, rate) {
		list += float64(p.Tokens) * p.PerMillion / 1e6
		if p.LengthUnknown {
			unknown += p.Tokens
			if p.PerMillion != 0 {
				t.Errorf("unknown length priced: %+v", p)
			}
		} else {
			priced += p.Tokens
		}
	}
	if want := (100_000*0.10 + 40*0.50) / 1e6; priced != 100_040 || unknown != 200_060 || math.Abs(list-want) > 1e-12 {
		t.Errorf("priced %d, unknown %d, list %v; want 100040, 200060, %v", priced, unknown, list, want)
	}
	// A model with one price is listed whatever the lengths were.
	rate.LongPromptTimes = 0
	for _, p := range tokenPrices(c, rate) {
		if p.LengthUnknown || p.LongPrompt {
			t.Errorf("one-price model split: %+v", p)
		}
	}
}
