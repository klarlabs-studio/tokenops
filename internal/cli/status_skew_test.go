package cli

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.klarlabs.de/tokenops/internal/infra/versionskew"
	"go.klarlabs.de/tokenops/internal/version"
)

func TestVersionSkewOf(t *testing.T) {
	tests := []struct {
		name         string
		client       string
		body         map[string]any
		want         versionskew.Relation
		wantWarning  string
		wantNext     string
		wantNilSkew  bool
		wantNoWarned bool
	}{
		{name: "no version said", client: "0.129.0", body: map[string]any{}, wantNilSkew: true},
		{name: "equal", client: "0.129.0", body: map[string]any{"version": "0.129.0"},
			want: versionskew.Match, wantNoWarned: true},
		{name: "daemon older", client: "0.129.0", body: map[string]any{"version": "0.128.2"},
			want: versionskew.DaemonOlder, wantWarning: "older than this tokenops 0.129.0", wantNext: versionskew.ReconcileCommand},
		// The issue: the first status read after `brew upgrade` must say the
		// new version waits and that the daemon switches by itself.
		{name: "daemon older and restarting itself", client: "0.129.0",
			body: map[string]any{"version": "0.128.2", "updating": true, "installed": "0.129.0", "restarts_itself": true},
			want: versionskew.DaemonOlder, wantWarning: "restarts itself onto the installed version within about a minute", wantNext: versionskew.ReconcileCommand},
		{name: "daemon newer", client: "0.128.2", body: map[string]any{"version": "0.129.0"},
			want: versionskew.DaemonNewer, wantWarning: "left as it is", wantNext: "upgrade this tokenops"},
		{name: "development client sees the daemon's own update", client: "dev",
			body: map[string]any{"version": "0.128.2", "updating": true, "installed": "0.129.0", "restarts_itself": true},
			want: versionskew.Unknown, wantWarning: "tokenops 0.129.0 in place of the daemon's binary", wantNext: versionskew.ReconcileCommand},
		{name: "development client, nothing to compare", client: "dev", body: map[string]any{"version": "0.128.2"},
			want: versionskew.Unknown, wantNoWarned: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			prev := version.Version
			t.Cleanup(func() { version.Version = prev })
			version.Version = tt.client
			s := versionSkewOf(endpointResult{Status: 200, Body: tt.body}, true)
			if tt.wantNilSkew {
				if s != nil {
					t.Fatalf("skew = %+v, want none", s)
				}
				return
			}
			if s == nil || s.Relation != tt.want {
				t.Fatalf("skew = %+v, want relation %s", s, tt.want)
			}
			if tt.wantNoWarned {
				if s.Warning != "" || s.NextAction != "" {
					t.Errorf("warned on %s: %+v", tt.want, s)
				}
				return
			}
			if !strings.Contains(s.Warning, tt.wantWarning) || !strings.Contains(s.NextAction, tt.wantNext) {
				t.Errorf("warning %q / next %q, want %q / %q", s.Warning, s.NextAction, tt.wantWarning, tt.wantNext)
			}
		})
	}
}

// statusJSON runs `tokenops status --json` against the fixture's daemon.
func statusJSON(t *testing.T, args ...string) daemonProbe {
	t.Helper()
	out, err := executeRoot(t, append([]string{"status", "--json"}, args...)...)
	if err != nil {
		t.Fatalf("status: %v\n%s", err, out)
	}
	var got daemonProbe
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("not json: %v\n%s", err, out)
	}
	return got
}

func writeStatusConfig(t *testing.T, autoReconcile bool) string {
	t.Helper()
	home, _ := os.UserHomeDir()
	path := filepath.Join(home, "config.yaml")
	body := "listen: 127.0.0.1:7878\n"
	if autoReconcile {
		body += "daemon:\n  auto_reconcile: true\n"
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestStatusReportsAnOlderDaemonWithoutTouchingIt(t *testing.T) {
	f := newReconcileFixture(t, "0.129.0", "0.128.2")
	reconciled := false
	prev := runReconcile
	t.Cleanup(func() { runReconcile = prev })
	runReconcile = func(_ context.Context, _ reconcileTarget, _ bool) versionskew.Result {
		reconciled = true
		return versionskew.Result{}
	}
	got := statusJSON(t, "--config", writeStatusConfig(t, false))
	if reconciled || f.restarts != 0 || got.Reconcile != nil {
		t.Fatalf("status reconciled without the opt-in: %+v", got.Reconcile)
	}
	if got.VersionSkew == nil || got.VersionSkew.Relation != versionskew.DaemonOlder {
		t.Fatalf("version_skew = %+v, want daemon_older", got.VersionSkew)
	}
	if got.Insight.Level == "" || !containsAny(got.Warnings, "older than this tokenops 0.129.0") {
		t.Errorf("warnings = %v, want the skew", got.Warnings)
	}
}

func TestStatusAutoReconcilesWhenOptedIn(t *testing.T) {
	f := newReconcileFixture(t, "0.129.0", "0.128.2")
	cfg := writeStatusConfig(t, true)
	// The supervisor unit at the default path, as `daemon install` writes it.
	_, _, _, unit, err := daemonFlags{kind: "auto"}.resolve()
	if err != nil {
		t.Skipf("no supervisor on this platform: %v", err)
	}
	if err := os.MkdirAll(filepath.Dir(unit), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(unit, []byte("unit"), 0o600); err != nil {
		t.Fatal(err)
	}
	f.unit = unit

	got := statusJSON(t, "--config", cfg)
	if got.Reconcile == nil || got.Reconcile.Outcome != versionskew.Reconciled || f.restarts != 1 {
		t.Fatalf("reconcile = %+v after %d restarts, want reconciled after 1", got.Reconcile, f.restarts)
	}
	if got.VersionSkew == nil || got.VersionSkew.Relation != versionskew.Match {
		t.Fatalf("version_skew after reconcile = %+v, want match (re-read after the restart)", got.VersionSkew)
	}

	// The same pair is not restarted again automatically, even when the
	// daemon is found stale once more.
	f.daemon.set("0.128.2")
	again := statusJSON(t, "--config", cfg)
	if f.restarts != 1 || again.Reconcile == nil || again.Reconcile.Outcome != versionskew.Refused {
		t.Fatalf("second automatic run = %+v after %d restarts, want refused without a restart", again.Reconcile, f.restarts)
	}
}

func TestStatusNeverAutoReconcilesANamedAddress(t *testing.T) {
	f := newReconcileFixture(t, "0.129.0", "0.128.2")
	got := statusJSON(t, "--config", writeStatusConfig(t, true), "--addr", "192.168.1.20:7878")
	if f.restarts != 0 || got.Reconcile != nil {
		t.Fatalf("status --addr reconciled: %+v after %d restarts", got.Reconcile, f.restarts)
	}
}

func TestStatusNeverAutoReconcilesANewerDaemon(t *testing.T) {
	f := newReconcileFixture(t, "0.128.2", "0.129.0")
	got := statusJSON(t, "--config", writeStatusConfig(t, true))
	if f.restarts != 0 || got.Reconcile != nil {
		t.Fatalf("a newer daemon was reconciled: %+v after %d restarts", got.Reconcile, f.restarts)
	}
	if got.VersionSkew == nil || got.VersionSkew.Relation != versionskew.DaemonNewer {
		t.Fatalf("version_skew = %+v, want daemon_newer", got.VersionSkew)
	}
}

func containsAny(lines []string, sub string) bool {
	for _, l := range lines {
		if strings.Contains(l, sub) {
			return true
		}
	}
	return false
}
