package cli

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"go.klarlabs.de/tokenops/internal/capability/connections"
	"go.klarlabs.de/tokenops/internal/infra/menubarapp"
	"go.klarlabs.de/tokenops/internal/mcp"
)

// Status notes the menu bar app enabled but not running, and nothing for
// one that runs or that the person quit (#1094).
func TestMenubarNotes(t *testing.T) {
	tests := []struct {
		name  string
		state menubarapp.State
		want  bool
	}{
		{"enabled, not running", menubarapp.State{Installed: true, Enabled: true}, true},
		{"enabled, running", menubarapp.State{Installed: true, Enabled: true, Running: true}, false},
		{"disabled", menubarapp.State{Installed: true}, false},
		{"not installed", menubarapp.State{}, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := menubarNotes(func() menubarapp.State { return tc.state })
			if (len(got) == 1) != tc.want || len(got) > 1 {
				t.Errorf("menubarNotes = %q, want note %v", got, tc.want)
			}
		})
	}
	if got := menubarNotes(nil); got != nil {
		t.Errorf("no inspector: %q", got)
	}
}

// enabledNotRunning makes status see an enabled menu bar app that is not
// running, and counts how often it was asked.
func enabledNotRunning(t *testing.T) *int {
	t.Helper()
	asked := 0
	prev := statusMenubar
	t.Cleanup(func() { statusMenubar = prev })
	statusMenubar = func(context.Context) menubarapp.State {
		asked++
		return menubarapp.State{Installed: true, Enabled: true}
	}
	return &asked
}

// readyDaemon answers status for a ready, healthy daemon; the config
// listens where it answers.
func readyDaemon(t *testing.T) string {
	t.Helper()
	cfgPath := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(cfgPath, []byte("listen: 127.0.0.1:7878\nstorage:\n  enabled: false\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	prev, prevSources, prevConns := statusClient, statusSourcesFetch, statusConnectionsFetch
	t.Cleanup(func() {
		SetStatusClient(prev)
		statusSourcesFetch, statusConnectionsFetch = prevSources, prevConns
	})
	statusSourcesFetch = func(string) (mcp.DaemonSources, error) { return mcp.DaemonSources{}, errors.New("not asked") }
	statusConnectionsFetch = func(string) ([]connections.Connection, error) { return nil, nil }
	SetStatusClient(&fakeDoer{responses: map[string]fakeResponse{
		"/healthz": {status: 200, body: `{"status":"ok"}`},
		"/readyz":  {status: 200, body: `{"status":"ready"}`},
		"/version": {status: 200, body: `{"version":"dev"}`},
	}})
	return cfgPath
}

// `tokenops status` against the configured, ready daemon notes the menu
// bar app, and the note leaves the daemon's status as it is: a closed menu
// bar is not a degraded daemon.
func TestStatusNotesMenubarEnabledButNotRunning(t *testing.T) {
	cfgPath := readyDaemon(t)
	enabledNotRunning(t)
	out, err := executeRoot(t, "--config", cfgPath, "status", "--json")
	if err != nil {
		t.Fatalf("status: %v", err)
	}
	var got daemonProbe
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("decode %q: %v", out, err)
	}
	if len(got.Notes) != 1 || !strings.Contains(got.Notes[0], "menu bar app is enabled but not running") {
		t.Errorf("notes = %q, want the menu bar note", got.Notes)
	}
	for _, w := range got.Warnings {
		if strings.Contains(w, "menu bar") {
			t.Errorf("menu bar reported as a warning: %q", w)
		}
	}
	if got.Insight.Level == "" || strings.Contains(strings.ToLower(got.Insight.Summary+got.Insight.Level), "degraded") || statusState(got) == "degraded" {
		t.Errorf("status is degraded by the menu bar note: %+v state=%s", got.Insight, statusState(got))
	}
}

// --addr can name another machine's daemon: this machine's menu bar is
// neither asked about nor reported.
func TestStatusWithAddrSkipsTheMenubar(t *testing.T) {
	cfgPath := readyDaemon(t)
	asked := enabledNotRunning(t)
	out, err := executeRoot(t, "--config", cfgPath, "status", "--addr", "127.0.0.1:7878")
	if err != nil {
		t.Fatalf("status: %v", err)
	}
	if strings.Contains(out, "menu bar") || *asked != 0 {
		t.Errorf("asked=%d, output mentions the menu bar:\n%s", *asked, out)
	}
}

// With no daemon answering, status still notes the menu bar app, in text
// and in --json.
func TestOfflineStatusNotesMenubarEnabledButNotRunning(t *testing.T) {
	isolateStatusHome(t)
	cfgPath := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(cfgPath, []byte("listen: 127.0.0.1:7878\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	prev := statusClient
	t.Cleanup(func() { SetStatusClient(prev) })
	SetStatusClient(&fakeDoer{netErr: dialFailure(syscall.ECONNREFUSED)})
	enabledNotRunning(t)

	text, err := executeRoot(t, "--config", cfgPath, "status")
	if err != nil {
		t.Fatalf("status: %v", err)
	}
	if !strings.Contains(text, "  · the menu bar app is enabled but not running") {
		t.Errorf("offline text has no menu bar note:\n%s", text)
	}
	raw, err := executeRoot(t, "--config", cfgPath, "status", "--json")
	if err != nil {
		t.Fatalf("status --json: %v", err)
	}
	var payload struct {
		Notes    []string `json:"notes"`
		Warnings []string `json:"warnings"`
	}
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		t.Fatalf("decode %q: %v", raw, err)
	}
	if len(payload.Notes) != 1 || len(payload.Warnings) != 0 {
		t.Errorf("offline json notes=%q warnings=%q, want one note and no warning", payload.Notes, payload.Warnings)
	}
}
