package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.klarlabs.de/tokenops/internal/hookconfig"
)

// bareSettings is a Claude Code settings file after another program rewrote
// it and dropped every hook's args: TokenOps' entries run the bare binary.
const bareSettings = `{
  "hooks": {
    "PreToolUse": [
      {"matcher": "Read",  "hooks": [{"type": "command", "command": "/opt/homebrew/bin/tokenops", "timeout": 10}]},
      {"matcher": "Agent", "hooks": [{"type": "command", "command": "/opt/homebrew/bin/tokenops", "timeout": 10}]},
      {"matcher": "*",     "hooks": [{"type": "command", "command": "/opt/homebrew/bin/tokenops", "timeout": 10}]}
    ],
    "Stop": [
      {"hooks": [{"type": "command", "command": "/opt/homebrew/bin/tokenops", "timeout": 10}]},
      {"hooks": [{"type": "command", "command": "/usr/local/bin/other stop", "timeout": 5}]}
    ],
    "UserPromptSubmit": [
      {"hooks": [{"type": "command", "command": "/opt/homebrew/bin/tokenops", "timeout": 10}]}
    ]
  }
}`

func bareFile(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	for _, k := range []string{"HOME", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_CACHE_HOME", "CLAUDE_CONFIG_DIR"} {
		t.Setenv(k, home)
	}
	path := filepath.Join(home, "settings.json")
	if err := os.WriteFile(path, []byte(bareSettings), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func runWithStdin(t *testing.T, stdin string, args ...string) string {
	t.Helper()
	root := NewRoot()
	var out bytes.Buffer
	root.SetArgs(args)
	root.SetIn(strings.NewReader(stdin))
	root.SetOut(&out)
	root.SetErr(&out)
	if err := root.Execute(); err != nil {
		t.Fatalf("%v: %v\n%s", args, err, out.String())
	}
	return out.String()
}

// bareLeft counts the entries that still run tokenops with no subcommand.
func bareLeft(t *testing.T, path string) int {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	hooks := hooksMap(readJSON(t, path))
	for _, raw := range hooks {
		list, _ := raw.([]any)
		for _, elem := range list {
			_, _, entries := eventEntries(elem)
			for _, h := range entries {
				m, _ := h.(map[string]any)
				args, _ := m["args"].([]any)
				if m["command"] == "/opt/homebrew/bin/tokenops" && len(args) == 0 {
					n++
				}
			}
		}
	}
	if !strings.Contains(string(b), "/usr/local/bin/other stop") {
		t.Errorf("another program's hook was removed:\n%s", b)
	}
	return n
}

func TestHooksStatusNamesEntriesThatLostTheirArgs(t *testing.T) {
	path := bareFile(t)

	text := runWithStdin(t, "", "hooks", "status", "--settings", path)
	if strings.Contains(text, "No tokenops hooks wired") {
		t.Errorf("status says nothing is wired over entries that call tokenops:\n%s", text)
	}
	for _, want := range []string{
		`event=PreToolUse matcher="Read"`, `event=UserPromptSubmit matcher=""`, "no subcommand",
		"tokenops hooks install --coach --read-guard --route-guard --boundary",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("status lacks %q:\n%s", want, text)
		}
	}

	js := runWithStdin(t, "", "hooks", "status", "--json", "--settings", path)
	if !strings.Contains(js, `"broken"`) || !strings.Contains(js, `"Agent"`) {
		t.Errorf("json does not report the broken entries:\n%s", js)
	}
}

func TestHooksInstallReplacesEntriesThatLostTheirArgs(t *testing.T) {
	path := bareFile(t)
	args := []string{"hooks", "install", "--coach", "--read-guard", "--route-guard", "--boundary", "--settings", path}

	runWithStdin(t, "", args...)
	if n := bareLeft(t, path); n != 0 {
		t.Errorf("%d bare entries left after install", n)
	}
	if again := runWithStdin(t, "", args...); !strings.Contains(again, "Already up to date") {
		t.Errorf("second install changed something:\n%s", again)
	}
}

// An install of some hooks repairs those places and leaves the rest, which
// status goes on naming.
func TestHooksInstallRepairsOnlyWhatItInstalls(t *testing.T) {
	path := bareFile(t)
	runWithStdin(t, "", "hooks", "install", "--coach", "--settings", path)
	if n := bareLeft(t, path); n != 4 {
		t.Errorf("bare entries left = %d, want the 4 that are not the coach's", n)
	}
}

func TestHooksUninstallRemovesEntriesThatLostTheirArgs(t *testing.T) {
	path := bareFile(t)
	runWithStdin(t, "", "hooks", "uninstall", "--settings", path)
	if n := bareLeft(t, path); n != 0 {
		t.Errorf("%d bare entries left after uninstall", n)
	}
}

// Bare tokenops run by a hook prints no usage screen: on a prompt hook that
// screen goes into the model's context. It tells the operator once per
// prompt what is wrong, and says nothing on the other events.
func TestBareTokenOpsRunByAHookPrintsNoUsageScreen(t *testing.T) {
	bareFile(t)
	got := runWithStdin(t, `{"hook_event_name":"UserPromptSubmit","session_id":"s","prompt":"p"}`)
	if !strings.HasPrefix(got, `{"systemMessage":`) || !strings.Contains(got, "tokenops hooks status") {
		t.Errorf("prompt hook output = %q", got)
	}
	for _, event := range []string{"PreToolUse", "Stop"} {
		if got := runWithStdin(t, `{"hook_event_name":"`+event+`","session_id":"s"}`); got != "" {
			t.Errorf("%s hook output = %q, want none", event, got)
		}
	}
	for _, stdin := range []string{"", "not json", `{"other":1}`} {
		if got := runWithStdin(t, stdin); got == "" || strings.HasPrefix(got, `{"systemMessage"`) {
			t.Errorf("stdin %q: bare tokenops printed %q", stdin, got)
		}
	}
}

// Only a command that is the tokenops program alone is a broken entry. A
// command line that merely ends in a folder or a file of that name is the
// operator's own.
func TestBareEntryIsTheProgramAlone(t *testing.T) {
	spaced := filepath.Join(t.TempDir(), "My Tools", "tokenops")
	if err := os.MkdirAll(filepath.Dir(spaced), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(spaced, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	for cmd, want := range map[string]bool{
		"/opt/homebrew/bin/tokenops":                 true,
		"tokenops":                                   true,
		"'/Applications/My Tools/tokenops'":          true,
		spaced:                                       true,
		"cd /Users/me/src/tokenops":                  false,
		"/usr/local/bin/notify /Users/me/tokenops":   false,
		"/opt/homebrew/bin/tokenops read-guard":      false,
		"make -C /Users/me/src/tokenops":             false,
		"/usr/bin/open /Applications/Other/tokenops": false,
		`"/opt/homebrew/bin/tokenops"`:               true,
		`"/usr/bin/notify" "/Users/me/tokenops"`:     false,
		`'/usr/bin/notify' '/Users/me/tokenops'`:     false,
		`/usr/bin/notify "/Users/me/tokenops"`:       false,
		`"/usr/bin/notify" /Users/me/tokenops`:       false,
		`sh -c 'tokenops'`:                           false,
	} {
		if got := hookconfig.IsBare(map[string]any{"type": "command", "command": cmd}); got != want {
			t.Errorf("isBareEntry(%q) = %v, want %v", cmd, got, want)
		}
	}
}

// The repair command acts on the file status read.
func TestHooksStatusRepairCommandNamesTheSameFile(t *testing.T) {
	path := bareFile(t)
	got := runWithStdin(t, "", "hooks", "status", "--settings", path)
	if !strings.Contains(got, "--boundary --settings "+shellQuote(path)) {
		t.Errorf("repair command drops --settings:\n%s", got)
	}
	got = runWithStdin(t, "", "hooks", "status", "--client", "codex", "--settings", path)
	if !strings.Contains(got, "hooks install --coach") || !strings.Contains(got, "--client codex --settings ") {
		t.Errorf("repair command drops --client:\n%s", got)
	}
}

// Cursor's hooks are installed another way, which replaces no such entry, so
// status promises no repair there.
func TestHooksStatusOffersNoRepairForCursor(t *testing.T) {
	path := bareFile(t)
	if got := runWithStdin(t, "", "hooks", "status", "--client", "cursor", "--settings", path); strings.Contains(got, "broken") {
		t.Errorf("cursor status offers a repair its install cannot do:\n%s", got)
	}
}

// Every place the warning counts is a place the repair reaches: an older
// install had the read guard's second entry under another matcher, and a
// bare entry there was warned about and never repaired or removed.
func TestEveryCountedPlaceIsRepaired(t *testing.T) {
	places := []struct{ event, matcher string }{
		{"Stop", ""}, {"UserPromptSubmit", ""},
		{"PreToolUse", "Read"}, {"PreToolUse", "Agent"}, {"PreToolUse", "*"},
		{"PreToolUse", hookconfig.LoopMatcher}, {"PreToolUse", hookconfig.LoopMatcherBeforeBash},
	}
	for _, p := range places {
		if !hookconfig.InstalledAt(p.event, p.matcher) {
			t.Errorf("%s %q is not counted", p.event, p.matcher)
		}
		for _, verb := range []string{"install", "uninstall"} {
			path := bareFile(t)
			body := `{"hooks":{"` + p.event + `":[{"matcher":"` + p.matcher + `","hooks":[{"type":"command","command":"/opt/homebrew/bin/tokenops"}]}],` +
				`"SessionEnd":[{"hooks":[{"type":"command","command":"/usr/local/bin/other stop"}]}]}}`
			if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
				t.Fatal(err)
			}
			status := runWithStdin(t, "", "hooks", "status", "--settings", path)
			if !strings.Contains(status, "tokenops hooks install --") {
				t.Errorf("%s %q: status offers no repair:\n%s", p.event, p.matcher, status)
			}
			args := []string{"hooks", verb, "--settings", path}
			if verb == "install" {
				args = append(args, "--coach", "--read-guard", "--route-guard", "--boundary")
			}
			runWithStdin(t, "", args...)
			if n := bareLeft(t, path); n != 0 {
				t.Errorf("%s %q: %s left %d bare entries", p.event, p.matcher, verb, n)
			}
		}
	}
}

// The operator's own bare call, where TokenOps installs nothing, is not a
// broken guard: status lists it neither in text nor in JSON.
func TestHooksStatusLeavesTheOperatorsOwnBareCallAlone(t *testing.T) {
	path := bareFile(t)
	body := `{"hooks":{"SessionStart":[{"hooks":[{"type":"command","command":"/opt/homebrew/bin/tokenops"}]}],
		"Stop":[{"hooks":[{"type":"command","command":"/opt/homebrew/bin/tokenops"}]}]}}`
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"hooks", "status"}, {"hooks", "status", "--json"}} {
		got := runWithStdin(t, "", append(args, "--settings", path)...)
		if strings.Contains(got, "SessionStart") || !strings.Contains(got, "Stop") {
			t.Errorf("%v:\n%s", args, got)
		}
	}
}
