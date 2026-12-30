package cards

import (
	"testing"

	"go.klarlabs.de/tokenops/internal/contexts/spend/plans"
)

// Nothing spent yet is shown as nothing spent, and a window share of 0
// with no list of windows still has its bar (#1131).
func TestCardShowsZeros(t *testing.T) {
	spent := details(plans.HeadroomReport{SpendSource: "estimate", ConsumedTokens: 5}, nil, false, nil)
	if len(spent) != 1 || spent[0].value != money(0)+", no limit" {
		t.Errorf("details = %+v, want nothing spent", spent)
	}
	bars := metrics(plans.HeadroomReport{WindowDuration: "5h0m0s", WindowPctSource: plans.PctSourceVendor})
	if len(bars) != 1 || bars[0].pct != 0 {
		t.Errorf("metrics = %+v, want one bar at 0", bars)
	}
	if got := metrics(plans.HeadroomReport{WindowDuration: "5h0m0s"}); len(got) != 0 {
		t.Errorf("metrics = %+v, want none without a reading", got)
	}
}

// An account-wide figure names whose it is, at 0 too; and a spend whose
// limit could not be read says so.
func TestCardSpendKeepsItsLabels(t *testing.T) {
	zero := details(plans.HeadroomReport{SpendSource: "vendor", SpendScope: "account", SpendScopeLabel: "account a, all members"}, nil, false, nil)
	if len(zero) != 2 || zero[1].label != "Covers" {
		t.Errorf("details = %+v, want the scope beside nothing spent", zero)
	}
	unread := details(plans.HeadroomReport{SpendUSD: 3, SpendLimitUnknown: true}, nil, false, nil)
	if len(unread) != 1 || unread[0].value != money(3)+", limit not read" {
		t.Errorf("details = %+v, want the limit not read", unread)
	}
}
