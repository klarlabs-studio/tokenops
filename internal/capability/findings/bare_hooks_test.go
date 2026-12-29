package findings

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A hook that runs tokenops with no subcommand runs no guard. The glance,
// the menu bar and the API say so, as a warning.
func TestGuardsThatDoNotRunAreAFinding(t *testing.T) {
	home := t.TempDir()
	for _, k := range []string{"HOME", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "CLAUDE_CONFIG_DIR"} {
		t.Setenv(k, home)
	}
	write := func(body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(home, "settings.json"), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	found := func() (Finding, bool) {
		for _, f := range Compute(Gather(nil, nil, nil, home)).Findings {
			if f.Key == "coach:hooks:bare" {
				return f, true
			}
		}
		return Finding{}, false
	}

	write(`{"hooks":{"PreToolUse":[{"matcher":"Read","hooks":[{"type":"command","command":"/opt/homebrew/bin/tokenops"}]}],
		"Stop":[{"hooks":[{"type":"command","command":"/opt/homebrew/bin/tokenops"}]}]}}`)
	f, ok := found()
	if !ok || f.Level != LevelWarn {
		t.Fatalf("finding = %+v, present %v", f, ok)
	}
	if !strings.Contains(f.Title, "guards do not run") || !strings.Contains(f.Evidence, "2 hooks") ||
		!strings.Contains(f.Action, "tokenops hooks status") {
		t.Errorf("finding = %+v", f)
	}

	write(`{"hooks":{"Stop":[{"hooks":[{"type":"command","command":"/opt/homebrew/bin/tokenops","args":["coach-hook"]}]}],
		"SessionStart":[{"hooks":[{"type":"command","command":"/opt/homebrew/bin/tokenops"}]}]}}`)
	if f, ok := found(); ok {
		t.Errorf("warned over working hooks: %+v", f)
	}
}
