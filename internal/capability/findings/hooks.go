package findings

import (
	"fmt"

	"go.klarlabs.de/tokenops/internal/claudehome"
	"go.klarlabs.de/tokenops/internal/hookconfig"
)

// bareHooks counts the Claude Code hooks that call tokenops with no
// subcommand, in the operator's settings file; 0 when it cannot be read.
func bareHooks() int {
	settings, err := hookconfig.Load(claudehome.Join("settings.json"))
	if err != nil {
		return 0
	}
	n := 0
	for _, loc := range hookconfig.Bare(hookconfig.Hooks(settings)) {
		if hookconfig.InstalledAt(loc.Event, loc.Matcher) {
			n++
		}
	}
	return n
}

// bareHookFindings warns that guards the operator set up do not run.
func bareHookFindings(n int) []Finding {
	if n == 0 {
		return nil
	}
	return []Finding{{
		Key:      key(KindCoach, "hooks", "bare"),
		Kind:     KindCoach,
		Level:    LevelWarn,
		Title:    "Claude Code's TokenOps guards do not run",
		Evidence: fmt.Sprintf("%d hooks call tokenops with no subcommand: another program dropped their args", n),
		Action:   "`tokenops hooks status` shows which, and the command that repairs them.",
	}}
}
