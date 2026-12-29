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

// Rollups price summed tokens. Whether the long-prompt price applies is a
// property of each request, so two short ones that add up to a long prompt
// stay at the short price, and a long one pays the long price beside them.
func TestRollupsPriceLongPromptsPerRequest(t *testing.T) {
	store := newStore(t)
	ctx := context.Background()
	at := time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC)
	envs := make([]*eventschema.Envelope, 0, 3)
	for id, in := range map[string]int64{"a": 60_000, "b": 60_000, "c": 200_000} {
		e := mkPrompt(id, at, "claude-haiku-5-5", in, 0, 0)
		e.Payload.(*eventschema.PromptEvent).Provider = eventschema.ProviderAnthropic
		envs = append(envs, e)
	}
	if err := store.AppendBatch(ctx, envs); err != nil {
		t.Fatal(err)
	}
	agg := analytics.New(store, spend.NewEngine(spend.DefaultTable()))
	// 120,000 tokens at $0.10 and 200,000 at $0.50 per million.
	const want = 0.012 + 0.10

	sum, err := agg.Summarize(ctx, analytics.Filter{})
	if err != nil || math.Abs(sum.CostUSD-want) > 1e-12 {
		t.Errorf("summary: %v, %v; want %v", sum.CostUSD, err, want)
	}
	rows, err := agg.AggregateBy(ctx, analytics.Filter{}, analytics.BucketHour, analytics.GroupNone)
	if err != nil || len(rows) != 1 || math.Abs(rows[0].CostUSD-want) > 1e-12 {
		t.Errorf("rows: %+v, %v; want one of %v", rows, err, want)
	}
}
