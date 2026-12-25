package friction

import (
	"regexp"
	"strings"
	"testing"
)

func TestEveryReportableClassHasOneFix(t *testing.T) {
	ids := map[string]bool{}
	for c := None; c < numClasses; c++ {
		f := c.Fix()
		if c.Reportable() != (f.Text != "") {
			t.Errorf("%s: fix %+v", c, f)
		}
		if f.Text == "" {
			continue
		}
		if ids[f.ID] || f.ID == "" || f.Kind != FixInstruction && f.Kind != FixSetup {
			t.Errorf("%s: fix %+v", c, f)
		}
		ids[f.ID] = true
	}
}

// The fix for a denial names the allowed way. It never suggests changing
// the rule.
func TestADenialsFixKeepsTheRule(t *testing.T) {
	text := DeniedByRule.Fix().Text
	if !strings.Contains(text, "what to use instead") || !strings.Contains(text, "The rule stays as it is.") {
		t.Errorf("fix = %q", text)
	}
	if m := regexp.MustCompile(`(?i)\b(loosen|relax|remove|allow(list)?|permit|exception|bypass|disable|settings)\b`).FindString(text); m != "" {
		t.Errorf("the fix suggests %q: %s", m, text)
	}
}

// A class that is only counted can never be promoted by mistake.
func TestOnlyReportableClassesArePromoted(t *testing.T) {
	for c := range promoted {
		if !c.Reportable() {
			t.Errorf("%s is promoted", c)
		}
	}
}
