package hookconfig

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// A bare entry runs tokenops with no subcommand: what is left of a TokenOps
// hook once another program has rewritten the settings file and dropped its
// args. It runs no guard.

// IsBare reports whether one hook entry is a bare entry.
func IsBare(h any) bool {
	entry, ok := h.(map[string]any)
	if !ok {
		return false
	}
	if t, _ := entry["type"].(string); t != "" && t != "command" {
		return false
	}
	if args, _ := entry["args"].([]any); len(args) > 0 {
		return false
	}
	cmd, _ := entry["command"].(string)
	return isProgramAlone(cmd)
}

// isProgramAlone reports whether cmd is the tokenops program and nothing
// else. A command line ending in a folder or file of that name is not.
func isProgramAlone(cmd string) bool {
	path := cmd
	if n := len(cmd); n >= 2 && (cmd[0] == '"' || cmd[0] == '\'') && cmd[n-1] == cmd[0] {
		path = cmd[1 : n-1]
	} else if strings.ContainsAny(cmd, " \t") {
		// Unquoted words are one path only when such a file exists, as for
		// a folder name with a space.
		if st, err := os.Stat(cmd); err != nil || !st.Mode().IsRegular() {
			return false
		}
	}
	// A quote left inside means several quoted words, not one path.
	if strings.ContainsAny(path, `"'`) {
		return false
	}
	base := filepath.Base(path)
	return base == "tokenops" || base == "tokenops.exe"
}

// Bare lists the bare entries of a hooks map that sit where TokenOps
// installs a hook, in a stable order.
func Bare(hooks map[string]any) []Location {
	var out []Location
	events := make([]string, 0, len(hooks))
	for event := range hooks {
		events = append(events, event)
	}
	slices.Sort(events)
	for _, event := range events {
		list, _ := hooks[event].([]any)
		for _, elem := range list {
			_, matcher, entries := EventEntries(elem)
			for _, h := range entries {
				if IsBare(h) && InstalledAt(event, matcher) {
					cmd, _ := h.(map[string]any)["command"].(string)
					out = append(out, Location{Event: event, Matcher: matcher, Command: cmd})
				}
			}
		}
	}
	return out
}

// The matchers of the read guard's second entry, without and with Bash.
const (
	LoopMatcherBeforeBash = "Grep|Glob|Edit|MultiEdit|Write|NotebookEdit"
	LoopMatcher           = LoopMatcherBeforeBash + "|Bash"
)

// InstalledAt reports whether TokenOps installs a Claude Code hook at this
// event and matcher. A bare call elsewhere may be the operator's own.
func InstalledAt(event, matcher string) bool {
	switch event {
	case "Stop", "UserPromptSubmit":
		return matcher == ""
	case "PreToolUse":
		return slices.Contains([]string{"Read", "Agent", "*", LoopMatcher, LoopMatcherBeforeBash}, matcher)
	}
	return false
}
