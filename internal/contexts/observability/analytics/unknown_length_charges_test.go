package analytics_test

import (
	"context"
	"testing"
	"time"

	"go.klarlabs.de/tokenops/internal/contexts/observability/analytics"
	"go.klarlabs.de/tokenops/internal/contexts/spend/spend"
	"go.klarlabs.de/tokenops/pkg/eventschema"
)

// A day's metered and plan-covered charges each hold their own share of
// the tokens whose prompt lengths are unknown.
func TestEachChargeHoldsItsOwnUnknownLengths(t *testing.T) {
	store := newStore(t)
	ctx := context.Background()
	at := time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC)
	metered := summed("metered", at, "claude-haiku-5-5", 300_000, 0, 0, 30)
	covered := summed("covered", at, "claude-haiku-5-5", 200_000, 0, 0, 20)
	covered.Payload.(*eventschema.PromptEvent).CostSource = eventschema.CostSourcePlanIncluded
	// A model with one price is priced whatever the lengths.
	one := summed("one", at, "claude-haiku-4-5", 400_000, 0, 0, 0)
	if err := store.AppendBatch(ctx, []*eventschema.Envelope{metered, covered, one}); err != nil {
		t.Fatal(err)
	}
	charges, err := analytics.New(store, spend.NewEngine(spend.DefaultTable())).DailyCharges(ctx, analytics.Filter{})
	if err != nil || len(charges) != 3 {
		t.Fatalf("charges: %+v, %v", charges, err)
	}
	for _, c := range charges {
		want := analytics.TokenSplit{Input: 300_000, Output: 30}
		switch {
		case c.PlanCovered:
			want = analytics.TokenSplit{Input: 200_000, Output: 20}
		case c.Model == "claude-haiku-4-5":
			want = analytics.TokenSplit{Input: 400_000}
		}
		long := c.Model == "claude-haiku-5-5"
		if c.UnknownLength != want || c.LengthUnknown != long {
			t.Errorf("%s plan=%v: unknown = %+v (%v), want %+v (%v)", c.Model, c.PlanCovered, c.UnknownLength, c.LengthUnknown, want, long)
		}
	}
}
