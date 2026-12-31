package spending

import (
	"context"
	"strings"
	"testing"
	"time"

	"go.klarlabs.de/tokenops/internal/contexts/observability/analytics"
)

// The export's note gives the reason a charge has no price: a model whose
// long prompts cannot be told apart has a rate.
func TestFocusNoteSaysWhyUsageHasNoPrice(t *testing.T) {
	day := time.Date(2026, 9, 3, 0, 0, 0, 0, time.UTC)
	length := analytics.Charge{Day: day, Provider: "anthropic", Model: "claude-haiku-5-5", Requests: 1,
		InputTokens: 200_000, UnknownLength: analytics.TokenSplit{Input: 200_000}, LengthUnknown: true, Unpriced: true}
	noRate := analytics.Charge{Day: day, Provider: "openai", Model: "no-such", Requests: 1, InputTokens: 10, Unpriced: true}
	for name, tc := range map[string]struct {
		charges     []analytics.Charge
		rate, sizes bool
	}{
		"lengths": {[]analytics.Charge{length}, false, true},
		"no rate": {[]analytics.Charge{noRate}, true, false},
		"both":    {[]analytics.Charge{length, noRate}, true, true},
	} {
		got, err := FocusExport(context.Background(), &chargesStub{charges: tc.charges},
			FocusQuery{Now: time.Date(2026, 9, 11, 0, 0, 0, 0, time.UTC), Version: "1.4"})
		if err != nil {
			t.Fatal(err)
		}
		notes := strings.Join(got.Notes, "\n")
		if strings.Contains(notes, "no API rate") != tc.rate || strings.Contains(notes, "long prompt") != tc.sizes {
			t.Errorf("%s: notes = %q", name, notes)
		}
	}
}
