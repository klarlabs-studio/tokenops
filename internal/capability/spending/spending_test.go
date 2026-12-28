package spending

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"go.klarlabs.de/tokenops/internal/contexts/observability/analytics"
)

type fakeAgg struct {
	rows []analytics.Row
	got  analytics.Filter
}

func (f *fakeAgg) AggregateBy(_ context.Context, flt analytics.Filter, _ analytics.Bucket, _ analytics.Group) ([]analytics.Row, error) {
	f.got = flt
	return f.rows, nil
}

// On a flat-rate plan every group costs $0, so the list is ranked on the
// API equivalent, then tokens, then the key.
func TestTopRanksOnTheAPIEquivalent(t *testing.T) {
	now := time.Date(2026, 10, 3, 12, 0, 0, 0, time.UTC)
	agg := &fakeAgg{rows: []analytics.Row{
		{GroupKey: "haiku", TotalTokens: 900, APIEquivalentUSD: 1},
		{GroupKey: "opus", TotalTokens: 100, APIEquivalentUSD: 40},
		{GroupKey: "opus", TotalTokens: 50, APIEquivalentUSD: 10},
		{GroupKey: "sonnet", TotalTokens: 900, APIEquivalentUSD: 1},
		{GroupKey: "metered", TotalTokens: 10, CostUSD: 0.5, APIEquivalentUSD: 0.5},
	}}
	got, err := Top(context.Background(), agg, TopQuery{Top: 3, IncludeSources: []string{" a ", "a", ""}}, "EUR", now)
	if err != nil {
		t.Fatal(err)
	}
	if got.By != "model" || got.Currency != "EUR" || len(got.Top) != 3 {
		t.Fatalf("got %+v", got)
	}
	if got.Top[0].Key != "opus" || got.Top[0].APIEquivalentUSD != 50 || got.Top[1].Key != "haiku" || got.Top[2].Key != "sonnet" {
		t.Errorf("order %+v", got.Top)
	}
	if !agg.got.Since.Equal(now.Add(-7*24*time.Hour)) || len(agg.got.IncludeSources) != 1 {
		t.Errorf("filter %+v", agg.got)
	}
	if _, err := Top(context.Background(), agg, TopQuery{By: "colour"}, "EUR", now); !errors.Is(err, ErrUnknownGrouping) {
		t.Errorf("unknown grouping err = %v", err)
	}
}

func TestBurnRateTotalsTheWindow(t *testing.T) {
	agg := &fakeAgg{rows: []analytics.Row{{TotalTokens: 10, CostUSD: 1, APIEquivalentUSD: 2}, {TotalTokens: 5, APIEquivalentUSD: 3}}}
	got, err := BurnRate(context.Background(), agg, 0, nil, "USD", time.Now())
	if err != nil || got.Hours != 24 || got.Tokens != 15 || got.Cost != 1 || got.APIEquivalentUSD != 5 || len(got.Hourly) != 2 {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestRateCardFilters(t *testing.T) {
	all := RateCard(t.TempDir(), RateQuery{Limit: 1000})
	if all.Models == 0 || len(all.Rates) == 0 {
		t.Fatalf("baseline card empty: %+v", all)
	}
	none := RateCard(t.TempDir(), RateQuery{Model: "no-such-model"})
	if len(none.Rates) != 0 || none.Note == "" {
		t.Errorf("filtered card %+v", none)
	}
}

type fakeSummarizer map[time.Duration]analytics.Summary

func (f fakeSummarizer) Summarize(_ context.Context, flt analytics.Filter) (analytics.Summary, error) {
	return f[time.Date(2026, 10, 4, 0, 0, 0, 0, time.UTC).Sub(flt.Since)], nil
}

func TestCostOf(t *testing.T) {
	now := time.Date(2026, 10, 4, 0, 0, 0, 0, time.UTC)
	f := fakeSummarizer{
		24 * time.Hour:      {Requests: 10, TotalTokens: 100, APIEquivalentUSD: 4},
		30 * 24 * time.Hour: {Requests: 100, TotalTokens: 900, APIEquivalentUSD: 50, Unpriced: []analytics.UnpricedModel{{Requests: 15}, {Requests: 5}}},
	}
	c, err := CostOf(context.Background(), f, "openai", now)
	if err != nil {
		t.Fatal(err)
	}
	if c.Today.Tokens != 100 || c.Last30.UnpricedRequests != 20 || c.Last30.UnpricedShare() != 0.2 || !c.Last30.Covered() {
		t.Errorf("cost = %+v", c)
	}
	if (Usage{}).UnpricedShare() != 0 || (Usage{CostUSD: 3, APIEquivalentUSD: 3}).Covered() {
		t.Error("empty or billed usage misread")
	}
}

// slowSummarizer answers the last day at once and holds the 30 days until
// ctx ends, as a busy machine's store does.
type slowSummarizer struct{ today analytics.Summary }

func (s slowSummarizer) Summarize(ctx context.Context, flt analytics.Filter) (analytics.Summary, error) {
	if time.Date(2026, 10, 4, 0, 0, 0, 0, time.UTC).Sub(flt.Since) <= 24*time.Hour {
		return s.today, nil
	}
	<-ctx.Done()
	return analytics.Summary{}, ctx.Err()
}

// When the 30 days are not read in time, today's figure, which was, is
// kept and the 30 days are named as missing: dropping both left the card
// unable to say what today cost.
func TestCostOfKeepsTodayWhenThe30DaysAreLate(t *testing.T) {
	now := time.Date(2026, 10, 4, 0, 0, 0, 0, time.UTC)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	c, err := CostOf(ctx, slowSummarizer{today: analytics.Summary{Requests: 10, TotalTokens: 100, APIEquivalentUSD: 4}}, "openai", now)
	if !errors.Is(err, ErrLast30Unread) {
		t.Fatalf("err = %v, want ErrLast30Unread", err)
	}
	if !c.Last30Unread || c.Today.Tokens != 100 || c.Today.APIEquivalentUSD != 4 || !reflect.DeepEqual(c.Last30, Usage{}) {
		t.Errorf("cost = %+v, want today's figure and the 30 days marked unread", c)
	}
}

// Grouped by session, each consumer carries the share of its input read
// from the cache, summed over the days it spans; a session with no input
// has none rather than 0%.
func TestTopCarriesEachSessionsCacheReadShare(t *testing.T) {
	now := time.Date(2026, 10, 3, 12, 0, 0, 0, time.UTC)
	agg := &fakeAgg{rows: []analytics.Row{
		{GroupKey: "s-warm", InputTokens: 600, CacheReadTokens: 500, CacheWriteTokens: 50, TotalTokens: 700, APIEquivalentUSD: 3},
		{GroupKey: "s-warm", InputTokens: 400, CacheReadTokens: 400, TotalTokens: 450, APIEquivalentUSD: 2},
		{GroupKey: "s-cold", InputTokens: 1000, CacheWriteTokens: 1000, TotalTokens: 1100, APIEquivalentUSD: 4},
		{GroupKey: "s-empty", TotalTokens: 10, APIEquivalentUSD: 0.1},
	}}
	got, err := Top(context.Background(), agg, TopQuery{By: "session", Top: 10}, "USD", now)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]*float64{"s-warm": ptr(0.9), "s-cold": ptr(0), "s-empty": nil}
	for _, c := range got.Top {
		w := want[c.Key]
		switch {
		case w == nil && c.CacheReadShare != nil:
			t.Errorf("%s share = %v, want absent", c.Key, *c.CacheReadShare)
		case w != nil && (c.CacheReadShare == nil || *c.CacheReadShare != *w):
			t.Errorf("%s share = %v, want %v", c.Key, c.CacheReadShare, *w)
		}
	}
}

func ptr(v float64) *float64 { return &v }
