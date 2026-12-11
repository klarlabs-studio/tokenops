package plans

import (
	"context"
	"strings"
	"testing"
	"time"

	"go.klarlabs.de/tokenops/pkg/eventschema"
)

// A pay-as-you-go plan whose own reader has read nothing this month has
// no spend and no limit. The report says why there is no figure and what
// connects that provider's reader. The note named Claude's usage meter for
// every provider, so a Fireworks plan was told to set up Claude telemetry.
func TestPayAsYouGoWithoutAReadingSaysWhatConnectsItsReader(t *testing.T) {
	in, err := AssembleHeadroomInputs(context.Background(), staticReader{}, nil, "fireworks", PayAsYouGo, SpendLimit{}, vsNow)
	if err != nil {
		t.Fatal(err)
	}
	report, err := ComputeHeadroom(PayAsYouGo, in)
	if err != nil {
		t.Fatal(err)
	}
	if report.SpendUSD != 0 || report.SpendLimitUSD != 0 || report.SpendSource != "estimate" {
		t.Fatalf("report %+v, want no spend and no limit, estimated", report)
	}
	for _, want := range []string{"Fireworks", "tokenops vendor-usage enable fireworks", "plan_limits.fireworks.spend_limit_usd"} {
		if !strings.Contains(report.Note, want) {
			t.Errorf("note lacks %q: %q", want, report.Note)
		}
	}
	if strings.Contains(report.Note, "Claude") || strings.Contains(report.Note, "<provider>") {
		t.Errorf("note points at another provider's reader: %q", report.Note)
	}
}

// An Enterprise plan with no limit keeps pointing at the Claude meter,
// which reads Anthropic's limit.
func TestEnterpriseWithoutALimitPointsAtTheClaudeMeter(t *testing.T) {
	in, err := AssembleHeadroomInputs(context.Background(), staticReader{}, nil, "anthropic", "claude-enterprise", SpendLimit{}, vsNow)
	if err != nil {
		t.Fatal(err)
	}
	report, _ := ComputeHeadroom("claude-enterprise", in)
	if !strings.Contains(report.Note, "tokenops vendor-usage setup claude-subscription") ||
		!strings.Contains(report.Note, "plan_limits.anthropic.spend_limit_usd") {
		t.Errorf("note = %q", report.Note)
	}
}

// A Fireworks reading of $0.00 spent with the limit unread is the
// vendor's figure: spend known to be nothing, the limit not, and a note
// that says so. The panel draws this state; it was blank.
func TestFireworksNothingSpentWithTheLimitUnread(t *testing.T) {
	e := &eventschema.Envelope{
		Type: eventschema.EventTypePrompt, Timestamp: vsNow.Add(-time.Minute), Source: "fireworks-usage",
		Attributes: map[string]string{
			"billing": "per_token", "scope": "user", "extra_usage_used": "0.00",
			"extra_usage_limit": "0.00", "extra_usage_limit_unknown": "true",
			"extra_usage_currency": "USD", "extra_usage_limit_reached": "false",
		},
		Payload: &eventschema.PromptEvent{Provider: eventschema.ProviderFireworks},
	}
	in, err := AssembleHeadroomInputs(context.Background(), staticReader{e}, nil, "fireworks", PayAsYouGo, SpendLimit{}, vsNow)
	if err != nil {
		t.Fatal(err)
	}
	report, _ := ComputeHeadroom(PayAsYouGo, in)
	if report.SpendSource != "vendor" || !report.SpendLimitUnknown || report.SpendUSD != 0 || report.Note == "" {
		t.Errorf("report %+v", report)
	}
}
