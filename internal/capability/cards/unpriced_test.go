package cards

import (
	"slices"
	"strings"
	"testing"

	"go.klarlabs.de/tokenops/internal/capability/spending"
)

// Even a small share without a price is named, and marks the figure as
// short of the total.
func TestCostNamesModelsWithoutAPrice(t *testing.T) {
	u := spending.Usage{Tokens: 1000, CostUSD: 10, Requests: 1000, UnpricedRequests: 1, UnpricedModels: []string{"claude-next"}}
	if got := usage(u); !strings.HasPrefix(got, "$10.00+") {
		t.Errorf("usage = %q, want $10.00+", got)
	}
	notes := costNotes(&spending.ProviderCost{Last30: u})
	if want := "No price for claude-next: the total is an estimate without it."; !slices.Contains(notes, want) {
		t.Errorf("notes = %q, want %q", notes, want)
	}
	// A model used today only is named too.
	notes = costNotes(&spending.ProviderCost{Today: u})
	if len(notes) == 0 || !strings.Contains(notes[0], "claude-next") {
		t.Errorf("notes = %q", notes)
	}
}
