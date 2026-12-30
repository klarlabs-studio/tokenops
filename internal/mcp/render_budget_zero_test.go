package mcp

import (
	"strings"
	"testing"

	"go.klarlabs.de/tokenops/internal/contexts/spend/plans"
)

// A share that is not known is not shown as 100% left, and a share of 0
// is shown though no reset came with it (#1131).
func TestBudgetSummaryTellsZeroFromUnknown(t *testing.T) {
	unknown := renderBudgetSummary(budgetSummaryRow{Display: "P", WindowResetsIn: "3h", WindowPctUnknown: true, Note: "no reading"})
	if strings.Contains(unknown, "left") || !strings.Contains(unknown, "no reading") {
		t.Errorf("unknown share:\n%s", unknown)
	}
	zero := renderBudgetSummary(budgetSummaryRow{Display: "P", WindowPctSource: plans.PctSourceVendor})
	if !strings.Contains(zero, "100.0% left") || strings.Contains(zero, "Resets in") {
		t.Errorf("share of 0:\n%s", zero)
	}
}
