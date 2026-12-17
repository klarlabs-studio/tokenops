package cli

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.klarlabs.de/tokenops/internal/capability/connections"
	"go.klarlabs.de/tokenops/internal/infra/menubarapp"
	"go.klarlabs.de/tokenops/internal/mcp"
)

// Status says the menu bar app is enabled but not running, and nothing
// for one that runs or that the person quit (#1094).
func TestMenubarWarnings(t *testing.T) {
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
			got := menubarWarnings(func() menubarapp.State { return tc.state })
			if (len(got) == 1) != tc.want || len(got) > 1 {
				t.Errorf("menubarWarnings = %q, want warning %v", got, tc.want)
			}
		})
	}
	if got := menubarWarnings(nil); got != nil {
		t.Errorf("no inspector: %q", got)
	}
}

// `tokenops status` against a ready daemon lists the warning.
func TestStatusReportsMenubarEnabledButNotRunning(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(cfgPath, []byte("storage:\n  enabled: false\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	prev, prevSources, prevConns, prevMenubar := statusClient, statusSourcesFetch, statusConnectionsFetch, statusMenubar
	t.Cleanup(func() {
		SetStatusClient(prev)
		statusSourcesFetch, statusConnectionsFetch, statusMenubar = prevSources, prevConns, prevMenubar
	})
	statusSourcesFetch = func(string) (mcp.DaemonSources, error) { return mcp.DaemonSources{}, errors.New("not asked") }
	statusConnectionsFetch = func(string) ([]connections.Connection, error) { return nil, nil }
	statusMenubar = func() menubarapp.State { return menubarapp.State{Installed: true, Enabled: true} }
	SetStatusClient(&fakeDoer{responses: map[string]fakeResponse{
		"/healthz": {status: 200, body: `{"status":"ok"}`},
		"/readyz":  {status: 200, body: `{"status":"ready"}`},
		"/version": {status: 200, body: `{"version":"dev"}`},
	}})
	out, err := executeRoot(t, "--config", cfgPath, "status", "--addr", "127.0.0.1:7878")
	if err != nil {
		t.Fatalf("status: %v", err)
	}
	if !strings.Contains(out, "menu bar app is enabled but not running") {
		t.Errorf("status does not report the menu bar app:\n%s", out)
	}
}
