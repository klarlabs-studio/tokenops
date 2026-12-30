package cli

import (
	"strings"
	"testing"

	"go.klarlabs.de/tokenops/internal/capability/headroom"
	"go.klarlabs.de/tokenops/internal/contexts/spend/plans"
)

// A window with nothing used reads as full, one with no reading says
// nothing, and neither leaves "resets in" hanging (#1131).
func TestPlanWindowLinesTellZeroFromUnknown(t *testing.T) {
	for _, tt := range []struct {
		name string
		r    headroom.Report
		want string
	}{
		{"share of 0, no reset", headroom.Report{WindowDuration: "5h0m0s", WindowPctSource: plans.PctSourceVendor},
			"  window:  100.0% of the 5h left"},
		{"nothing counted", headroom.Report{WindowDuration: "5h0m0s", WindowCap: 100, WindowUnit: "messages", WindowPctSource: plans.PctSourceEstimate},
			"  window:  0 / 100 messages per 5h (100.0% left)"},
		{"no reading", headroom.Report{WindowDuration: "5h0m0s"}, ""},
	} {
		if got := strings.Join(planWindowLines(tt.r), "\n"); got != tt.want {
			t.Errorf("%s: %q, want %q", tt.name, got, tt.want)
		}
	}
}
