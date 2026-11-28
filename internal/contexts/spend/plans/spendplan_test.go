package plans

import (
	"testing"
	"time"
)

// spNow is two-thirds of the way through November 2026 (UTC).
var spNow = time.Date(2026, 11, 21, 0, 0, 0, 0, time.UTC)

// A spend-denominated plan's limit is the plan's whole allowance: it is
// marked as such, resets with its period and is paced like a window. A
// usage-based Enterprise seat with a $500 limit has nothing on top of it.
func TestSpendLimitIsThePlansAllowance(t *testing.T) {
	cases := []struct {
		name      string
		plan      string
		in        HeadroomInputs
		wantPct   float64
		wantPace  string
		wantReset bool
	}{
		{"enterprise under the limit (vendor)", "claude-enterprise",
			HeadroomInputs{VendorSpend: &VendorSpend{UsedUSD: 125, LimitUSD: 500}, Now: spNow}, 25, PaceBehind, true},
		{"enterprise at the limit (vendor)", "claude-enterprise",
			HeadroomInputs{VendorSpend: &VendorSpend{UsedUSD: 500, LimitUSD: 500, LimitReached: true}, Now: spNow}, 100, PaceUsedUp, true},
		{"enterprise with a configured limit", "claude-enterprise",
			HeadroomInputs{SpendUSD: 400, SpendLimitUSD: 500, Now: spNow}, 80, PaceAhead, true},
		{"enterprise with no limit reported", "claude-enterprise",
			HeadroomInputs{VendorSpend: &VendorSpend{UsedUSD: 125, LimitUnknown: true}, Now: spNow}, 0, "", false},
		{"pay as you go", PayAsYouGo,
			HeadroomInputs{SpendUSD: 50, SpendLimitUSD: 100, Now: spNow}, 50, PaceBehind, true},
		{"a trailing vendor period has no reset", "claude-enterprise",
			HeadroomInputs{VendorSpend: &VendorSpend{UsedUSD: 125, LimitUSD: 500, UsedPeriod: 30 * 24 * time.Hour}, Now: spNow}, 25, "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r, err := ComputeHeadroom(tc.plan, tc.in)
			if err != nil {
				t.Fatal(err)
			}
			if !r.SpendIsPlan {
				t.Error("spend_is_plan unset: the limit would read as extra usage on top of a plan")
			}
			if r.SpendPct != tc.wantPct {
				t.Errorf("spend_pct = %v, want %v", r.SpendPct, tc.wantPct)
			}
			wantReset := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
			switch {
			case tc.wantReset && (r.SpendResetsAt == nil || !r.SpendResetsAt.Equal(wantReset)):
				t.Errorf("spend_resets_at = %v, want %v", r.SpendResetsAt, wantReset)
			case !tc.wantReset && r.SpendResetsAt != nil:
				t.Errorf("spend_resets_at = %v, want none", r.SpendResetsAt)
			}
			switch {
			case tc.wantPace == "" && r.SpendPace != nil:
				t.Errorf("spend_pace = %+v, want none", r.SpendPace)
			case tc.wantPace != "" && (r.SpendPace == nil || r.SpendPace.Status != tc.wantPace):
				t.Errorf("spend_pace = %+v, want %s", r.SpendPace, tc.wantPace)
			}
		})
	}
}

// A plan with windows has no spend allowance of its own: whatever spend
// it reports is bought on top.
func TestWindowPlanSpendIsNotThePlan(t *testing.T) {
	r, err := ComputeHeadroom("claude-max", HeadroomInputs{Now: spNow})
	if err != nil {
		t.Fatal(err)
	}
	if r.SpendIsPlan || r.SpendResetsAt != nil || r.SpendPace != nil {
		t.Errorf("a window plan's report claims a spend allowance: %+v", r)
	}
}

// On a plan whose allowance is money, usage within the limit is covered
// by the plan: it is not billed on top of anything. Usage past the limit
// is overage only where the vendor bills past it; Claude blocks there.
func TestCoverageWithinASpendLimit(t *testing.T) {
	zero := 0.0
	cases := []struct {
		name      string
		report    HeadroomReport
		plan      int64
		billed    int64
		want      *float64
		wantLimit float64
	}{
		{"enterprise under the limit", HeadroomReport{Provider: "anthropic", PlanName: "claude-enterprise", SpendIsPlan: true,
			SpendUSD: 125, SpendLimitUSD: 500}, 0, 1000, ptr(100), 500},
		{"enterprise at the limit", HeadroomReport{Provider: "anthropic", PlanName: "claude-enterprise", SpendIsPlan: true,
			SpendUSD: 500, SpendLimitUSD: 500, LimitReached: true}, 0, 1000, ptr(100), 500},
		{"billed past the limit", HeadroomReport{Provider: "anthropic", PlanName: "claude-enterprise", SpendIsPlan: true,
			SpendUSD: 625, SpendLimitUSD: 500}, 0, 1000, ptr(80), 500},
		{"no limit reported", HeadroomReport{Provider: "anthropic", PlanName: "claude-enterprise", SpendIsPlan: true,
			SpendUSD: 125, SpendLimitUnknown: true}, 0, 1000, nil, 0},
		{"a window plan keeps its token share", HeadroomReport{Provider: "anthropic", PlanName: "claude-max",
			SpendUSD: 40, SpendLimitUSD: 100}, 0, 1000, &zero, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			use := useOf(nil, map[string]int64{"anthropic": tc.plan}, map[string]int64{"anthropic": tc.billed}, spNow.Add(-7*24*time.Hour), spNow)
			use.CoverWithinSpendLimits([]HeadroomReport{tc.report})
			u, ok := use.For("anthropic")
			if !ok {
				t.Fatal("anthropic dropped from plan use")
			}
			switch {
			case tc.want == nil && u.CoveragePct != nil:
				t.Errorf("coverage = %v, want none: with no limit, nothing says what is within it", *u.CoveragePct)
			case tc.want != nil && (u.CoveragePct == nil || *u.CoveragePct != *tc.want):
				t.Errorf("coverage = %v, want %v", u.CoveragePct, *tc.want)
			}
			if u.CoverageLimitUSD != tc.wantLimit {
				t.Errorf("coverage_limit_usd = %v, want %v", u.CoverageLimitUSD, tc.wantLimit)
			}
			if u.PlanTokens+u.BilledTokens != tc.plan+tc.billed {
				t.Errorf("tokens %d+%d, want %d in all", u.PlanTokens, u.BilledTokens, tc.plan+tc.billed)
			}
			if tc.want != nil && use.CoveragePct != nil && *use.CoveragePct != *tc.want {
				t.Errorf("all providers' coverage = %v, want %v", *use.CoveragePct, *tc.want)
			}
		})
	}
}

func ptr(f float64) *float64 { return &f }
