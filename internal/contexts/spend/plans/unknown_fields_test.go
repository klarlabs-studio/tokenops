package plans

import (
	"encoding/json"
	"slices"
	"testing"
	"time"
)

// A vendor that reports its windows as shares publishes no absolute
// limit. The zeros in quota_tokens, consumed_pct, headroom_days,
// window_cap and headroom_until_cap are then unknowns, and the payload
// says so, while window_pct is the vendor's own share. The zeros stay for
// compatibility.
func TestVendorShareMarksAbsoluteFiguresUnknown(t *testing.T) {
	now := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)
	windows := []VendorWindow{{Name: "5h", UsedPct: 0, Duration: 5 * time.Hour, ResetsAt: now.Add(2 * time.Hour), ObservedAt: now.Add(-time.Minute)}}

	// The meter's share of the plan's window comes with the list, as the
	// assembled inputs carry it: window_pct is the vendor's only then.
	h, err := ComputeHeadroom("claude-max", HeadroomInputs{Now: now, VendorWindows: windows,
		Authoritative: &AuthoritativeWindow{ResetsIn: 2 * time.Hour, Duration: 5 * time.Hour}})
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"quota_tokens", "consumed_pct", "headroom_days"} {
		if !slices.Contains(h.Unknown, f) {
			t.Errorf("headroom unknown = %v; want %s named", h.Unknown, f)
		}
	}
	if h.WindowPctSource != PctSourceVendor || h.ConsumedPctSource != "" {
		t.Errorf("window_pct_source %q consumed_pct_source %q; want vendor and empty", h.WindowPctSource, h.ConsumedPctSource)
	}
	// The legacy zeros are still on the wire.
	raw, err := json.Marshal(h)
	if err != nil {
		t.Fatal(err)
	}
	var wire map[string]any
	if err := json.Unmarshal(raw, &wire); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"quota_tokens", "consumed_pct", "headroom_days"} {
		if v, ok := wire[f]; !ok || v != float64(0) {
			t.Errorf("%s = %v (present %v); want a compatible 0", f, v, ok)
		}
	}

	b, err := ComputeSessionBudget("claude-max", SessionBudgetInputs{Now: now, VendorWindows: windows})
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"window_cap", "window_consumed", "headroom_until_cap", "recent_rate_per_hour"} {
		if !slices.Contains(b.Unknown, f) {
			t.Errorf("budget unknown = %v; want %s named", b.Unknown, f)
		}
	}
	// 0% used is a real reading of the vendor's meter, not an unknown.
	if slices.Contains(b.Unknown, "window_pct") || b.WindowPctSource != PctSourceVendor {
		t.Errorf("window_pct unknown %v source %q; want a vendor share", b.Unknown, b.WindowPctSource)
	}
}

// No current window reading leaves the share unknown too.
func TestStaleVendorWindowLeavesShareUnknown(t *testing.T) {
	now := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)
	gone := []VendorWindow{{Name: "5h", UsedPct: 40, Duration: 5 * time.Hour, ResetsAt: now.Add(-time.Hour), ObservedAt: now.Add(-6 * time.Hour)}}
	b, err := ComputeSessionBudget("claude-max", SessionBudgetInputs{Now: now, VendorWindows: gone})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(b.Unknown, "window_pct") || b.WindowPctSource != "" {
		t.Errorf("unknown %v source %q; want window_pct unknown", b.Unknown, b.WindowPctSource)
	}
}

// A plan with a published token cap and a week of history measures
// everything: nothing is unknown and its zero would be a real zero.
func TestPublishedCapMeasuresEverything(t *testing.T) {
	p := Plan{Name: "capped", Provider: "x", InputTokensPerMonth: 1_000_000, RateLimitWindow: 5 * time.Hour, MessagesPerWindow: 100}
	r := computeHeadroomFor(p, HeadroomInputs{Now: time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC), ConsumedTokens: 0, Last7DayTokens: 7_000, WindowMessages: 0})
	if len(r.Unknown) != 0 {
		t.Errorf("unknown = %v; want none", r.Unknown)
	}
	if r.ConsumedPctSource != PctSourceEstimate || r.WindowPctSource != PctSourceEstimate {
		t.Errorf("sources %q %q; want estimate", r.ConsumedPctSource, r.WindowPctSource)
	}
	// Without history the projection is unknown, not zero days.
	r = computeHeadroomFor(p, HeadroomInputs{Now: time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)})
	if !slices.Equal(r.Unknown, []string{"headroom_days"}) {
		t.Errorf("unknown = %v; want headroom_days only", r.Unknown)
	}
}
