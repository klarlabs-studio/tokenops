package focus_test

import (
	"strings"
	"testing"
	"time"

	"go.klarlabs.de/tokenops/internal/contexts/spend/focus"
)

// Long prompts and unknown lengths are SKUs of their own that still say
// what kind of token they meter.
func TestLongPromptRowsKeepTheirTokenKind(t *testing.T) {
	u := focus.Usage{
		Day: time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC), Provider: "anthropic", Model: "claude-haiku-5-5",
		Requests: 3, Tokens: 3_000, BilledUSD: 0.0006, ListUSD: 0.0006, LengthUnknown: true,
		Priced: []focus.TokenPrice{
			{Kind: focus.TokensInput, Tokens: 1_000, PerMillion: 0.1},
			{Kind: focus.TokensInput, Tokens: 1_000, PerMillion: 0.5, LongPrompt: true},
			{Kind: focus.TokensInput, Tokens: 1_000, LengthUnknown: true},
		},
	}
	rows := focus.V1_5.Build([]focus.Usage{u}, nil)
	want := []struct{ suffix, details string }{
		{"/input", `"TokenDirection":"Input"`},
		{"/input/long-prompt", `"x_PromptLength":"Long"`},
		{"/input/unknown-prompt-length", `"x_PromptLength":"Unknown"`},
	}
	if len(rows) != len(want) {
		t.Fatalf("rows = %d, want %d", len(rows), len(want))
	}
	var sum float64
	for i, r := range rows {
		sum += r.ListCost
		if !strings.HasSuffix(r.SkuPriceID, want[i].suffix) || r.SkuMeter != "Input Tokens" ||
			!strings.Contains(r.SkuPriceDetails, want[i].details) || !strings.Contains(r.SkuPriceDetails, `"TokenCacheAction":"Uncached"`) {
			t.Errorf("row %d: price %q meter %q details %s", i, r.SkuPriceID, r.SkuMeter, r.SkuPriceDetails)
		}
	}
	if sum < 0.0006-1e-12 || sum > 0.0006+1e-12 {
		t.Errorf("rows add up to %v, want 0.0006", sum)
	}
	if !strings.Contains(rows[0].ChargeDescription, "long prompts") && !strings.Contains(rows[1].ChargeDescription, "(long prompts)") {
		t.Errorf("long row is not described: %q", rows[1].ChargeDescription)
	}
}
