package anomaly

import "testing"

// Usage without a price is not usage at no price: counted into the
// history's price per token it made every priced model look pricier.
func TestUnpricedHistoryDoesNotMakeAModelLookPricier(t *testing.T) {
	items := steady(20)
	for n := 2; n <= 21; n++ {
		items = append(items, Item{Day: day(n), Provider: "anthropic", Model: "unlisted", Session: "u", PlanCovered: true, Tokens: 5e6, Unpriced: true})
	}
	// Yesterday a model new to the history, at the history's own price.
	items = append(items, Item{Day: day(1), Provider: "anthropic", Model: "opus", Session: "y1", PlanCovered: true, Tokens: 5e6, ValueUSD: 50})
	got := Detect(items, now, Config{})
	if len(got) != 1 {
		t.Fatalf("got %d anomalies, want 1: %+v", len(got), got)
	}
	if got[0].Cause.Kind == CausePricierModel {
		t.Errorf("cause = %+v: its price matches the history's priced usage", got[0].Cause)
	}
}
