package anomalies

import (
	"context"
	"slices"
	"testing"
	"time"

	"go.klarlabs.de/tokenops/internal/contexts/observability/analytics"
)

func TestRunNamesTheModelsWithoutAPrice(t *testing.T) {
	d := Deps{
		Turns: func(context.Context, time.Time) ([]analytics.SessionTurn, error) {
			return []analytics.SessionTurn{
				{SessionID: "s", At: midnightAgo(1), Provider: "anthropic", Model: "claude-next", Tokens: 100},
				{SessionID: "s", At: midnightAgo(1), Provider: "anthropic", Model: "sonnet", Tokens: 100, APIEquivalentUSD: 1, Priced: true},
			}, nil
		},
		// Usage outside any session, without a price either.
		Charges: func(context.Context, time.Time, time.Time) ([]analytics.Charge, error) {
			return []analytics.Charge{{Day: midnightAgo(2), Provider: "openai", Model: "gpt-next", InputTokens: 10, Unpriced: true},
				// A rate exists; the summed report cannot say which price
				// applies, so there is no rate to fetch.
				{Day: midnightAgo(2), Provider: "anthropic", Model: "haiku", InputTokens: 200_000, Unpriced: true, LengthUnknown: true}}, nil
		},
	}
	s, err := Run(context.Background(), d, t.TempDir(), now)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"claude-next", "gpt-next"}; !slices.Equal(s.Unpriced, want) {
		t.Errorf("unpriced = %v, want %v", s.Unpriced, want)
	}
}
