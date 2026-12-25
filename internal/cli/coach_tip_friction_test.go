package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.klarlabs.de/tokenops/internal/capability/findings"
)

// A repeated mistake is answered by its id, fixed included; the word means
// nothing for a tip.
func TestCoachTipAnswersARepeatedMistake(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	const id = "friction:blocked_wait"
	dir := findings.DefaultDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(map[string]any{"format": 1, "days": []any{map[string]any{"date": time.Now().UTC().Format(time.DateOnly),
		"revisions": map[string]int{"blocked_wait": 1},
		"rows":      []any{map[string]any{"session": "s", "calls": 9, "bash": 9, "failures": map[string]int{"blocked_wait": 1}}}}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "friction-days.json"), b, 0o600); err != nil {
		t.Fatal(err)
	}
	for word, want := range map[string]string{"fixed": "as fixed today", "expected": "not shown again", "ack": "not shown until", "snooze": "not shown until"} {
		out, err := runCoachCmd(t, "tip", word, "--id", id)
		if err != nil || !strings.Contains(out, want) {
			t.Errorf("%s: %q, %v", word, out, err)
		}
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(dir), "friction-answers.json")); err != nil {
		t.Error(err)
	}
	for _, args := range [][]string{{"fixed"}, {"fixed", "--id", "anomaly-x"}, {"fixed", "--id", "friction:missing_gnu_tool"}, {"maybe", "--id", id}} {
		if out, err := runCoachCmd(t, append([]string{"tip"}, args...)...); err == nil {
			t.Errorf("%v was accepted: %q", args, out)
		}
	}
}
