package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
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
