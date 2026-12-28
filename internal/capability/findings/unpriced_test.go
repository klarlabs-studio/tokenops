package findings

import (
	"strings"
	"testing"
)

func TestModelsWithoutAPriceAreNamed(t *testing.T) {
	r := Compute(Inputs{Unpriced: []string{"claude-next", "gpt-next"}})
	if len(r.Findings) != 1 {
		t.Fatalf("findings = %+v", r.Findings)
	}
	f := r.Findings[0]
	for _, want := range []string{"claude-next", "gpt-next"} {
		if !strings.Contains(f.Title, want) {
			t.Errorf("title %q lacks %q", f.Title, want)
		}
	}
	if !strings.Contains(f.Evidence, "estimate") {
		t.Errorf("evidence = %q, want it to call the totals an estimate", f.Evidence)
	}
	if len(Compute(Inputs{}).Findings) != 0 {
		t.Error("a finding without any unpriced model")
	}
}
