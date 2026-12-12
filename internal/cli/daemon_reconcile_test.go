package cli

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"go.klarlabs.de/tokenops/internal/capability/connections"
	"go.klarlabs.de/tokenops/internal/daemon"
	"go.klarlabs.de/tokenops/internal/infra/versionskew"
	"go.klarlabs.de/tokenops/internal/mcp"
	"go.klarlabs.de/tokenops/internal/version"
)

// versionDaemon is a fake daemon whose /version answer a restart changes.
type versionDaemon struct {
	mu      sync.Mutex
	running string
	extra   string // more /version fields, e.g. `,"updating":true`
}

func (d *versionDaemon) set(v string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.running = v
}

func (d *versionDaemon) Do(req *http.Request) (*http.Response, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	var body string
	switch req.URL.Path {
	case "/healthz":
		body = `{"status":"ok"}`
	case "/readyz":
		body = `{"status":"ready"}`
	case "/version":
		body = `{"version":"` + d.running + `"` + d.extra + `}`
	default:
		return nil, errors.New("no fake response for " + req.URL.Path)
	}
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body)),
		Header: http.Header{"Content-Type": []string{"application/json"}}, Request: req}, nil
}

// reconcileFixture isolates HOME, installs a fake daemon behind the status
// client, a unit file in the temp home, and stubs every supervisor call:
// no test restarts or probes the operator's real daemon.
type reconcileFixture struct {
	daemon   *versionDaemon
	unit     string
	restarts int
	// onRestart is the version the next restart comes back on; restartErr
	// fails it instead.
	onRestart  string
	restartErr error
}

func newReconcileFixture(t *testing.T, client, running string) *reconcileFixture {
	t.Helper()
	isolateStatusHome(t)
	home, _ := os.UserHomeDir()
	f := &reconcileFixture{daemon: &versionDaemon{running: running}, onRestart: client}
	f.unit = filepath.Join(home, "unit.plist")
	if err := os.WriteFile(f.unit, []byte("<plist/>"), 0o600); err != nil {
		t.Fatal(err)
	}

	// The status command also asks the daemon for its sources and
	// connections through its own client: answered here, so no test
	// reaches a daemon on this machine or the network.
	prevSources, prevConns := statusSourcesFetch, statusConnectionsFetch
	statusSourcesFetch = func(string) (mcp.DaemonSources, error) { return mcp.DaemonSources{}, errors.New("not asked") }
	statusConnectionsFetch = func(string) ([]connections.Connection, error) { return nil, nil }
	t.Cleanup(func() { statusSourcesFetch, statusConnectionsFetch = prevSources, prevConns })

	prevClient, prevRestart, prevAwait := statusClient, restartUnit, awaitDaemonHealth
	prevPolicy, prevVersion, prevGuard := reconcilePolicy, version.Version, newReconcileGuard
	t.Cleanup(func() {
		SetStatusClient(prevClient)
		restartUnit, awaitDaemonHealth = prevRestart, prevAwait
		reconcilePolicy, version.Version, newReconcileGuard = prevPolicy, prevVersion, prevGuard
	})
	version.Version = client
	SetStatusClient(f.daemon)
	reconcilePolicy = versionskew.Policy{MaxAttempts: 2, Backoff: time.Millisecond, Cooldown: time.Hour}
	guardPath := filepath.Join(home, ".tokenops", "reconcile.json")
	newReconcileGuard = func() (versionskew.Guard, error) { return versionskew.FileGuard{Path: guardPath}, nil }
	restartUnit = func(_ daemon.UnitKind, path string) error {
		if path != f.unit {
			t.Errorf("restarted unit %q, want %q", path, f.unit)
		}
		f.restarts++
		if f.restartErr != nil {
			return f.restartErr
		}
		f.daemon.set(f.onRestart)
		return nil
	}
	awaitDaemonHealth = func(context.Context, string, time.Duration) (bool, error) { return false, nil }
	return f
}

func TestDaemonReconcileCommand(t *testing.T) {
	tests := []struct {
		name         string
		client       string
		running      string
		onRestart    string
		restartErr   error
		wantOutcome  versionskew.Outcome
		wantRestarts int
		wantErr      bool
	}{
		{name: "equal versions", client: "0.129.0", running: "0.129.0",
			wantOutcome: versionskew.Unchanged},
		{name: "older daemon is restarted and verified", client: "0.129.0", running: "0.128.2", onRestart: "0.129.0",
			wantOutcome: versionskew.Reconciled, wantRestarts: 1},
		{name: "newer daemon is left alone", client: "0.128.2", running: "0.129.0", onRestart: "0.128.2",
			wantOutcome: versionskew.Refused, wantErr: true},
		{name: "failed restart is bounded and reported", client: "0.129.0", running: "0.128.2",
			restartErr: errors.New("launchctl: exit status 5"), wantOutcome: versionskew.Failed, wantRestarts: 2, wantErr: true},
		{name: "unit starting another binary is reported", client: "0.129.0", running: "0.128.2", onRestart: "0.128.2",
			wantOutcome: versionskew.Failed, wantRestarts: 1, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newReconcileFixture(t, tt.client, tt.running)
			f.restartErr = tt.restartErr
			if tt.onRestart != "" {
				f.onRestart = tt.onRestart
			}
			out, err := executeRoot(t, "daemon", "reconcile", "--path", f.unit, "--json")
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v\n%s", err, tt.wantErr, out)
			}
			var got versionskew.Result
			if jerr := json.Unmarshal([]byte(out), &got); jerr != nil {
				t.Fatalf("not json: %v\n%s", jerr, out)
			}
			if got.Outcome != tt.wantOutcome || f.restarts != tt.wantRestarts {
				t.Fatalf("outcome %s after %d restarts, want %s after %d: %+v", got.Outcome, f.restarts, tt.wantOutcome, tt.wantRestarts, got)
			}
		})
	}
}

func TestDaemonReconcileWithoutUnitDoesNotRestart(t *testing.T) {
	f := newReconcileFixture(t, "0.129.0", "0.128.2")
	out, err := executeRoot(t, "daemon", "reconcile", "--path", f.unit+".missing")
	if err == nil || f.restarts != 0 {
		t.Fatalf("reconcile without a unit: err %v after %d restarts\n%s", err, f.restarts, out)
	}
	if !strings.Contains(out, "no launchd or systemd unit") {
		t.Errorf("output does not say why:\n%s", out)
	}
}

func TestIsLocalDaemon(t *testing.T) {
	for base, want := range map[string]bool{
		"http://127.0.0.1:7878":    true,
		"http://localhost:7878":    true,
		"https://[::1]:7878":       true,
		"http://192.168.1.20:7878": false,
		"http://tokenops.local":    false,
		"http://example.com:7878":  false,
		"::not a url":              false,
	} {
		if got := isLocalDaemon(base); got != want {
			t.Errorf("isLocalDaemon(%q) = %v, want %v", base, got, want)
		}
	}
}
