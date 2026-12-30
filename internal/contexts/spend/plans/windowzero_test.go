package plans

import (
	"encoding/json"
	"testing"
	"time"
)

var zeroNow = time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)

func wireOf(t *testing.T, v any) map[string]any {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var wire map[string]any
	if err := json.Unmarshal(raw, &wire); err != nil {
		t.Fatal(err)
	}
	return wire
}

// A figure that is known is sent, 0 included; one that is not is left
// out. A window that has just started read as unreadable otherwise
// (#1131).
func TestJustStartedWindowSendsItsZeros(t *testing.T) {
	capped := Plan{Name: "capped", Provider: "x", RateLimitWindow: 5 * time.Hour, MessagesPerWindow: 100}
	capless := Plan{Name: "capless", Provider: "x", RateLimitWindow: 5 * time.Hour}
	fresh := []VendorWindow{{Name: "5h", Duration: 5 * time.Hour, ResetsAt: zeroNow.Add(5 * time.Hour), ObservedAt: zeroNow}}
	gone := []VendorWindow{{Name: "5h", UsedPct: 40, Duration: 5 * time.Hour, Lapsed: true, ObservedAt: zeroNow.Add(-6 * time.Hour)}}
	weeklyOnly := []VendorWindow{{Name: "week", Duration: 168 * time.Hour, ResetsAt: zeroNow.Add(time.Hour), ObservedAt: zeroNow}}

	for _, tt := range []struct {
		name   string
		plan   Plan
		in     HeadroomInputs
		source string
		sent   map[string]bool
	}{
		{"vendor share of 0", capless,
			HeadroomInputs{Authoritative: &AuthoritativeWindow{ResetsIn: 5 * time.Hour}, VendorWindows: fresh},
			PctSourceVendor, map[string]bool{"window_pct": true, "window_consumed": false}},
		{"no message counted yet", capped, HeadroomInputs{},
			PctSourceEstimate, map[string]bool{"window_pct": true, "window_consumed": true}},
		{"every reading has reset", capless, HeadroomInputs{VendorWindows: gone},
			"", map[string]bool{"window_pct": false, "window_consumed": false}},
		{"no reading of the plan's window", capless, HeadroomInputs{VendorWindows: weeklyOnly},
			"", map[string]bool{"window_pct": false}},
		{"a reset reading leaves the count", capped, HeadroomInputs{VendorWindows: gone},
			PctSourceEstimate, map[string]bool{"window_pct": true, "window_consumed": true}},
		{"nothing to read", capless, HeadroomInputs{},
			"", map[string]bool{"window_pct": false, "window_consumed": false}},
	} {
		tt.in.Now = zeroNow
		r := computeHeadroomFor(tt.plan, tt.in)
		if r.WindowPctSource != tt.source {
			t.Errorf("%s: window_pct_source %q, want %q", tt.name, r.WindowPctSource, tt.source)
		}
		wire := wireOf(t, r)
		for field, want := range tt.sent {
			if v, ok := wire[field]; ok != want || (ok && v != float64(0)) {
				t.Errorf("%s: %s = %v (sent %v), want sent %v", tt.name, field, v, ok, want)
			}
		}
		// The answer survives the trip from the daemon to the CLI.
		var back HeadroomReport
		raw, err := json.Marshal(r)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(raw, &back); err != nil {
			t.Fatal(err)
		}
		if _, ok := wireOf(t, back)["window_pct"]; ok != tt.sent["window_pct"] {
			t.Errorf("%s: window_pct sent %v after a round trip", tt.name, ok)
		}
	}
}

// Nothing spent yet this month is a figure too.
func TestNothingSpentIsSent(t *testing.T) {
	wire := wireOf(t, HeadroomReport{SpendLimitUSD: 100, SpendSource: PctSourceVendor})
	if v, ok := wire["spend_usd"]; !ok || v != float64(0) {
		t.Errorf("spend_usd = %v (sent %v), want 0", v, ok)
	}
	if _, ok := wireOf(t, HeadroomReport{})["spend_usd"]; ok {
		t.Error("spend_usd sent with no spend read")
	}
}

// An older daemon named a source for a window it had not read; it sent no
// window then, and none is made up on the way through the CLI.
func TestSourceWithoutAWindowSendsNoShare(t *testing.T) {
	wire := wireOf(t, HeadroomReport{WindowPctSource: PctSourceVendor, Windows: []VendorWindow{{Name: "5h", Lapsed: true}}})
	if v, ok := wire["window_pct"]; ok {
		t.Errorf("window_pct = %v for a window that was never read", v)
	}
	// The source goes with it: a source means the share is there.
	if v, ok := wire["window_pct_source"]; ok {
		t.Errorf("window_pct_source = %v with no share", v)
	}
}
