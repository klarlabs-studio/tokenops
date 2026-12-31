package plans

import (
	"context"
	"strings"
	"testing"
	"time"

	"go.klarlabs.de/tokenops/internal/contexts/spend/spend"
	"go.klarlabs.de/tokenops/pkg/eventschema"
)

// Spend estimated from requests that have no price is unknown, not zero.
func TestSpendFromUnpricedRequestsIsNotZero(t *testing.T) {
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	price := spend.NewEngine(spend.DefaultTable()).ComputeAt
	event := func(model string) *eventschema.Envelope {
		return &eventschema.Envelope{
			Timestamp: now.Add(-time.Hour),
			Payload: &eventschema.PromptEvent{
				Provider: eventschema.ProviderAnthropic, RequestModel: model,
				InputTokens: 1_000_000, CostSource: eventschema.CostSourceMetered,
			},
		}
	}
	for name, tc := range map[string]struct {
		models []string
		read   bool
		note   string
	}{
		"none priced": {[]string{"no-such-model"}, false, "unknown: 1 request"},
		"some priced": {[]string{"claude-haiku-4-5", "no-such-model"}, true, "1 request"},
		"all priced":  {[]string{"claude-haiku-4-5"}, true, ""},
	} {
		var r fakeReader
		for _, m := range tc.models {
			r.envs = append(r.envs, event(m))
		}
		usd, unpriced, err := spendInWindow(context.Background(), r, "anthropic", now, "monthly", price, false)
		if err != nil {
			t.Fatal(err)
		}
		report, err := ComputeHeadroom(PayAsYouGo, HeadroomInputs{Now: now, SpendUSD: usd, SpendUnpriced: unpriced, SpendLimitUSD: 200})
		if err != nil {
			t.Fatal(err)
		}
		if report.SpendRead() != tc.read {
			t.Errorf("%s: spend read = %v (%v USD), want %v", name, report.SpendRead(), report.SpendUSD, tc.read)
		}
		if tc.note == "" && strings.Contains(report.Note, "no price") || tc.note != "" && !strings.Contains(report.Note, tc.note) {
			t.Errorf("%s: note = %q, want it to hold %q", name, report.Note, tc.note)
		}
	}
}

// TokenOps records a ping for each of its own tool calls. It is not a
// model call, so it is no request without a price.
func TestOwnPingsAreNotUnpricedRequests(t *testing.T) {
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	price := spend.NewEngine(spend.DefaultTable()).ComputeAt
	event := func(model string, source eventschema.CostSource) *eventschema.Envelope {
		return &eventschema.Envelope{
			Timestamp: now.Add(-time.Hour),
			Payload: &eventschema.PromptEvent{
				Provider: eventschema.ProviderAnthropic, RequestModel: model,
				InputTokens: 500, OutputTokens: 200, CostSource: source,
			},
		}
	}
	ping := event("mcp-session", eventschema.CostSourcePlanIncluded)
	for name, tc := range map[string]struct {
		envs     []*eventschema.Envelope
		unpriced int
		read     bool
	}{
		"pings only":          {[]*eventschema.Envelope{ping, ping}, 0, true},
		"pings and a request": {[]*eventschema.Envelope{ping, event("no-such-model", eventschema.CostSourceMetered), ping}, 1, false},
	} {
		usd, unpriced, err := spendInWindow(context.Background(), fakeReader{envs: tc.envs}, "anthropic", now, "monthly", price, false)
		if err != nil {
			t.Fatal(err)
		}
		if usd != 0 || unpriced != tc.unpriced {
			t.Errorf("%s: %v USD, %d unpriced; want 0 and %d", name, usd, unpriced, tc.unpriced)
		}
		report, err := ComputeHeadroom(PayAsYouGo, HeadroomInputs{Now: now, SpendUSD: usd, SpendUnpriced: unpriced, SpendLimitUSD: 200})
		if err != nil {
			t.Fatal(err)
		}
		if report.SpendRead() != tc.read {
			t.Errorf("%s: spend read = %v, want %v (note %q)", name, report.SpendRead(), tc.read, report.Note)
		}
	}
}
