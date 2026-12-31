package spending

import (
	"testing"
	"time"

	"go.klarlabs.de/tokenops/internal/capability/allocation"
	"go.klarlabs.de/tokenops/internal/contexts/observability/analytics"
)

// A tagged part is made of single turns, so none of it is summed usage of
// unknown length, whatever the charge it was cut from holds. The summed
// usage stays in the rest, which keeps saying so.
func TestTagSplitKeepsUnknownLengthsOnTheRest(t *testing.T) {
	day := time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC)
	charge := analytics.Charge{Day: day, Provider: "anthropic", Model: "claude-haiku-5-5", Requests: 3,
		InputTokens: 500_300, UnknownLength: analytics.TokenSplit{Input: 500_000}, LengthUnknown: true, Unpriced: true}
	turn := func(client string, priced bool) allocation.TaggedTurn {
		return allocation.TaggedTurn{
			SessionTurn: analytics.SessionTurn{SessionID: client, At: day.Add(time.Hour), Provider: "anthropic",
				Model: "claude-haiku-5-5", InputTokens: 100, Priced: priced},
			Tags: allocation.Tags{Client: client},
		}
	}
	got := splitByTags([]analytics.Charge{charge}, []allocation.TaggedTurn{turn("priced", true), turn("unpriced", false)})
	if len(got) != 3 {
		t.Fatalf("parts = %+v", got)
	}
	for _, c := range got {
		isRest := c.Tags == nil
		unpriced := isRest || c.Tags["client"] == "unpriced"
		if c.LengthUnknown != isRest || (c.UnknownLength.Input > 0) != isRest || c.Unpriced != unpriced {
			t.Errorf("tags %v: length unknown %v, unknown tokens %d, unpriced %v", c.Tags, c.LengthUnknown, c.UnknownLength.Input, c.Unpriced)
		}
	}
}
