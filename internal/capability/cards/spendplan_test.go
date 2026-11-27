package cards

import (
	"os"
	"strings"
	"testing"
	"time"

	"go.klarlabs.de/tokenops/internal/capability/headroom"
	"go.klarlabs.de/tokenops/internal/contexts/spend/plans"
)

// enterpriseNow is two-thirds of the way through November 2026.
var enterpriseNow = time.Date(2026, 11, 21, 0, 0, 0, 0, time.UTC)

// enterprise is a usage-based Claude Enterprise seat with a $500 limit, as
// the glance reports it: the domain decides the limit is the plan, its
// reset and pace, and the coverage within it.
func enterprise(t *testing.T, in plans.HeadroomInputs, billed int64) headroom.Glance {
	t.Helper()
	in.Now = enterpriseNow
	r, err := plans.ComputeHeadroom("claude-enterprise", in)
	if err != nil {
		t.Fatal(err)
	}
	r.Provider = "anthropic"
	zero := 0.0
	use := &plans.PlanUseReport{Providers: []plans.PlanUse{{Provider: "anthropic", CoveragePct: &zero, BilledTokens: billed}}}
	use.CoverWithinSpendLimits([]plans.HeadroomReport{r})
	var g headroom.Glance
	g.Headroom.Reports = []plans.HeadroomReport{r}
	g.PlanUse = use
	return g
}

// A usage-based Enterprise seat's spend limit is its plan, so its card
// never calls it extra usage, and coverage is of the money within the
// limit, not of tokens a subscription carried: it said "Extra usage" and
// "Covered by plan: 0% of tokens" for a seat with no other plan.
func TestEnterpriseSpendLimitIsThePlan(t *testing.T) {
	reset := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC).Local().Format("2 Jan")
	cases := []struct {
		name string
		in   plans.HeadroomInputs
		want []string
		gone []string
	}{
		{"under the limit", plans.HeadroomInputs{VendorSpend: &plans.VendorSpend{UsedUSD: 125, LimitUSD: 500}},
			[]string{"Monthly spend limit", "75% left", "$125 of $500 used · resets " + reset, "Pace: 42 pts slow · lasts to reset",
				"Covered by plan:", "all within limit"},
			[]string{"Extra usage", "of tokens", "This month:"}},
		{"at the limit", plans.HeadroomInputs{VendorSpend: &plans.VendorSpend{UsedUSD: 500, LimitUSD: 500, LimitReached: true}},
			[]string{"Monthly spend limit", "0% left", "$500 of $500 used · resets " + reset, "Blocked at the limit",
				"all within limit"},
			[]string{"Extra usage", "of tokens"}},
		{"no limit reported", plans.HeadroomInputs{VendorSpend: &plans.VendorSpend{UsedUSD: 125, LimitUnknown: true}},
			[]string{"This month:", "$125, limit not read"},
			[]string{"Extra usage", "Covered by plan", "of tokens"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out := Render(enterprise(t, tc.in, 1000), Options{Width: 60})
			if os.Getenv("CARDS_SHOW") != "" {
				t.Log("\n" + out)
			}
			for _, want := range tc.want {
				if !strings.Contains(out, want) {
					t.Errorf("card lacks %q:\n%s", want, out)
				}
			}
			for _, gone := range tc.gone {
				if strings.Contains(out, gone) {
					t.Errorf("card says %q:\n%s", gone, out)
				}
			}
		})
	}
}

// Extra usage bought on top of a plan's windows stays extra usage, and an
// account-wide figure stays the account's.
func TestSpendOnTopOfWindowsIsStillExtraUsage(t *testing.T) {
	cases := []struct {
		name   string
		report plans.HeadroomReport
		want   string
	}{
		{"Max with extra usage", plans.HeadroomReport{Provider: "anthropic", PlanName: "claude-max", Display: "Claude Max",
			Windows:  []plans.VendorWindow{{Name: "5h", UsedPct: 20, ResetsIn: "2h0m0s"}},
			SpendUSD: 40, SpendLimitUSD: 100, SpendPct: 40}, "Extra usage"},
		{"account-wide spend", plans.HeadroomReport{Provider: "anthropic", PlanName: "claude-enterprise", SpendIsPlan: true,
			SpendUSD: 4000, SpendLimitUSD: 10000, SpendPct: 40, SpendScope: "account"}, "Account spend"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var g headroom.Glance
			g.Headroom.Reports = []plans.HeadroomReport{tc.report}
			out := Render(g, Options{Width: 60})
			if !strings.Contains(out, tc.want) || !strings.Contains(out, "This month:") {
				t.Errorf("card lacks %q and its month line:\n%s", tc.want, out)
			}
			if tc.want != "Extra usage" && strings.Contains(out, "Extra usage") {
				t.Errorf("card says extra usage:\n%s", out)
			}
		})
	}
}

// Pay as you go keeps its title and shows no plan coverage: no plan
// carries its tokens, whatever the share within its limit.
func TestPayAsYouGoKeepsItsCard(t *testing.T) {
	r, err := plans.ComputeHeadroom(plans.PayAsYouGo, plans.HeadroomInputs{SpendUSD: 50, SpendLimitUSD: 100, Now: enterpriseNow})
	if err != nil {
		t.Fatal(err)
	}
	r.Provider = "fireworks"
	zero := 0.0
	use := &plans.PlanUseReport{Providers: []plans.PlanUse{{Provider: "fireworks", CoveragePct: &zero, BilledTokens: 1000}}}
	use.CoverWithinSpendLimits([]plans.HeadroomReport{r})
	var g headroom.Glance
	g.Headroom.Reports = []plans.HeadroomReport{r}
	g.PlanUse = use
	out := Render(g, Options{Width: 60})
	if !strings.Contains(out, "Monthly spend limit") || strings.Contains(out, "Extra usage") {
		t.Errorf("the limit is not titled as the plan's:\n%s", out)
	}
	if strings.Contains(out, "Covered by plan") {
		t.Errorf("pay as you go shows a share on a plan it does not have:\n%s", out)
	}
}
