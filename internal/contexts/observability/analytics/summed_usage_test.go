package analytics_test

import (
	"context"
	"math"
	"testing"
	"time"

	"go.klarlabs.de/tokenops/internal/contexts/observability/analytics"
	"go.klarlabs.de/tokenops/internal/contexts/spend/spend"
	"go.klarlabs.de/tokenops/pkg/eventschema"
)

// summed is a usage report's bucket: the sum of however many requests
// ran in it.
func summed(id string, at time.Time, model string, in, read, written, out int64) *eventschema.Envelope {
	e := mkPrompt(id, at, model, in, out, 0)
	e.Source = spend.SummedUsageSource
	e.Attributes = map[string]string{"granularity": "bucket"}
	p := e.Payload.(*eventschema.PromptEvent)
	p.Provider = eventschema.ProviderAnthropic
	p.CachedInputTokens, p.CacheWriteInputTokens = read, written
	p.CostSource = eventschema.CostSourceMetered
	return e
}

// A bucket within the long-prompt limit holds only short requests. Above
// it nothing says whether any one request was long, so no price is
// claimed for it and it is reported as unpriced, with the reason.
func TestSummedUsageClaimsNoLongPromptPrice(t *testing.T) {
	at := time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC)
	for name, tc := range map[string]struct {
		in, read, written int64
		cost              float64
		unpriced          int64
	}{
		"below the limit": {99_999, 0, 0, 99_999 * 0.10 / 1e6, 0},
		"at the limit":    {100_000, 0, 0, 0.010, 0},
		"above the limit": {100_001, 0, 0, 0, 1},
		// 40k plain, 40k read, 20k written: at the limit, each at its price.
		"cache at the limit": {100_000, 40_000, 20_000, (40_000*0.10 + 40_000*0.01 + 20_000*0.125) / 1e6, 0},
		"cache over it":      {100_001, 40_000, 20_000, 0, 1},
	} {
		t.Run(name, func(t *testing.T) {
			store := newStore(t)
			ctx := context.Background()
			if err := store.AppendBatch(ctx, []*eventschema.Envelope{
				summed("s", at, "claude-haiku-5-5", tc.in, tc.read, tc.written, 0),
			}); err != nil {
				t.Fatal(err)
			}
			agg := analytics.New(store, spend.NewEngine(spend.DefaultTable()))

			sum, err := agg.Summarize(ctx, analytics.Filter{})
			if err != nil || math.Abs(sum.CostUSD-tc.cost) > 1e-12 {
				t.Errorf("summary cost = %v, %v; want %v", sum.CostUSD, err, tc.cost)
			}
			var unpriced int64
			for _, u := range sum.Unpriced {
				unpriced += u.Requests
				if u.Reason != analytics.ReasonPromptLengthUnknown {
					t.Errorf("reason = %q", u.Reason)
				}
			}
			if unpriced != tc.unpriced {
				t.Errorf("unpriced = %d, want %d", unpriced, tc.unpriced)
			}
			rows, err := agg.AggregateBy(ctx, analytics.Filter{}, analytics.BucketHour, analytics.GroupNone)
			if err != nil || len(rows) != 1 || math.Abs(rows[0].CostUSD-tc.cost) > 1e-12 {
				t.Fatalf("rows: %+v, %v; want cost %v", rows, err, tc.cost)
			}
			if got := rows[0].Cost.Coverage().Excluded; got != tc.unpriced {
				t.Errorf("excluded = %d, want %d", got, tc.unpriced)
			}
		})
	}
}

// Each bucket is judged by its own sum: two short ones in the same hour
// stay priced, and a model with one price is priced at any size.
func TestSummedUsageIsJudgedBucketByBucket(t *testing.T) {
	store := newStore(t)
	ctx := context.Background()
	at := time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC)
	if err := store.AppendBatch(ctx, []*eventschema.Envelope{
		summed("a", at, "claude-haiku-5-5", 60_000, 0, 0, 0),
		summed("b", at.Add(time.Minute), "claude-haiku-5-5", 60_000, 0, 0, 0),
		summed("c", at, "claude-haiku-4-5", 1_000_000, 0, 0, 0),
	}); err != nil {
		t.Fatal(err)
	}
	agg := analytics.New(store, spend.NewEngine(spend.DefaultTable()))
	sum, err := agg.Summarize(ctx, analytics.Filter{})
	if want := 0.012 + 1.0; err != nil || math.Abs(sum.CostUSD-want) > 1e-12 || len(sum.Unpriced) != 0 {
		t.Errorf("cost = %v, unpriced = %v, %v; want %v and none", sum.CostUSD, sum.Unpriced, err, want)
	}
}

// A day's charge keeps its long requests' tokens apart from the rest, and
// the tokens whose prompts' length is unknown apart from both.
func TestDailyChargesSplitTokensByPromptLength(t *testing.T) {
	store := newStore(t)
	ctx := context.Background()
	at := time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC)
	one := func(id string, in, out int64, cost float64) *eventschema.Envelope {
		e := mkPrompt(id, at, "claude-haiku-5-5", in, out, cost)
		e.Payload.(*eventschema.PromptEvent).Provider = eventschema.ProviderAnthropic
		return e
	}
	plan := one("p", 300_000, 30, 0)
	plan.Payload.(*eventschema.PromptEvent).CostSource = eventschema.CostSourcePlanIncluded
	if err := store.AppendBatch(ctx, []*eventschema.Envelope{
		one("short", 100_000, 10, 0),
		one("long", 200_000, 20, 0),
		one("stored", 150_000, 15, 0.5),
		plan,
		summed("sum", at, "claude-haiku-5-5", 500_000, 0, 0, 50),
	}); err != nil {
		t.Fatal(err)
	}
	charges, err := analytics.New(store, spend.NewEngine(spend.DefaultTable())).DailyCharges(ctx, analytics.Filter{})
	if err != nil || len(charges) != 2 {
		t.Fatalf("charges: %+v, %v", charges, err)
	}
	for _, c := range charges {
		long, unknown := analytics.TokenSplit{Input: 350_000, Output: 35}, analytics.TokenSplit{Input: 500_000, Output: 50}
		if c.PlanCovered {
			long, unknown = analytics.TokenSplit{Input: 300_000, Output: 30}, analytics.TokenSplit{}
		}
		if c.Long != long || c.UnknownLength != unknown {
			t.Errorf("plan=%v: long = %+v, unknown = %+v; want %+v, %+v", c.PlanCovered, c.Long, c.UnknownLength, long, unknown)
		}
		if !c.PlanCovered && !c.Unpriced {
			t.Error("the metered charge holds usage with no price and does not say so")
		}
	}
}
