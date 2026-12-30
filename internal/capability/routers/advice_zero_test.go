package routers

import (
	"encoding/json"
	"strings"
	"testing"
)

// A window read as empty sends its 0; an unread one sends no share (#1131).
func TestAdviceSendsAMeasuredZero(t *testing.T) {
	for known, want := range map[bool]bool{true: true, false: false} {
		raw, err := json.Marshal(Advice{WindowKnown: known})
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Contains(string(raw), `"window_pct":0`); got != want {
			t.Errorf("known %v: %s", known, raw)
		}
	}
}
