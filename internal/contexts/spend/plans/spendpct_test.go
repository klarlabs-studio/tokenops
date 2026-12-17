package plans

import (
	"encoding/json"
	"testing"
)

// A known spend limit always carries its share, 0 included: spend_pct
// was omitempty, so a pay-as-you-go account with nothing spent against a
// $100 limit sent no share at all, and the menu bar drew "NaN% left"
// (#1100). Without a limit there is no share to send.
func TestSpendShareIsSentWheneverTheLimitIsKnown(t *testing.T) {
	tests := []struct {
		name    string
		in      HeadroomInputs
		wantPct bool
	}{
		{"vendor limit, nothing spent", HeadroomInputs{VendorSpend: &VendorSpend{UsedUSD: 0, LimitUSD: 100}, Now: spNow}, true},
		{"configured limit, nothing spent", HeadroomInputs{SpendLimitUSD: 100, Now: spNow}, true},
		{"vendor limit, some spent", HeadroomInputs{VendorSpend: &VendorSpend{UsedUSD: 12.5, LimitUSD: 100}, Now: spNow}, true},
		{"limit of 0", HeadroomInputs{VendorSpend: &VendorSpend{UsedUSD: 0, LimitUSD: 0}, Now: spNow}, false},
		{"limit not read", HeadroomInputs{VendorSpend: &VendorSpend{UsedUSD: 3, LimitUnknown: true}, Now: spNow}, false},
		{"no limit configured", HeadroomInputs{SpendUSD: 3, Now: spNow}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			report, err := ComputeHeadroom(PayAsYouGo, tt.in)
			if err != nil {
				t.Fatal(err)
			}
			b, err := json.Marshal(report)
			if err != nil {
				t.Fatal(err)
			}
			var wire map[string]any
			if err := json.Unmarshal(b, &wire); err != nil {
				t.Fatal(err)
			}
			pct, ok := wire["spend_pct"]
			if ok != tt.wantPct {
				t.Fatalf("spend_pct sent = %v, want %v: %s", ok, tt.wantPct, b)
			}
			if ok && pct != report.SpendPct {
				t.Errorf("spend_pct = %v, want %v", pct, report.SpendPct)
			}
			var back HeadroomReport
			if err := json.Unmarshal(b, &back); err != nil || back.SpendPct != report.SpendPct || back.SpendLimitUSD != report.SpendLimitUSD {
				t.Errorf("round trip: %+v %v", back, err)
			}
		})
	}
}

// Nothing spent against a known limit is a reading: low risk, not unknown.
func TestNothingSpentAgainstALimitIsLowRisk(t *testing.T) {
	for name, in := range map[string]HeadroomInputs{
		"vendor":     {VendorSpend: &VendorSpend{UsedUSD: 0, LimitUSD: 100}, Now: spNow},
		"configured": {SpendLimitUSD: 100, Now: spNow},
	} {
		report, err := ComputeHeadroom(PayAsYouGo, in)
		if err != nil {
			t.Fatal(err)
		}
		if report.OverageRisk != RiskLow {
			t.Errorf("%s: risk %q, want %q", name, report.OverageRisk, RiskLow)
		}
	}
}
