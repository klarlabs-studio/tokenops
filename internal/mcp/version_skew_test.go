package mcp

import (
	"bytes"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"go.klarlabs.de/tokenops/internal/capability/state"
	"go.klarlabs.de/tokenops/internal/infra/versionskew"
	"go.klarlabs.de/tokenops/internal/version"
)

// skewDeps is a live daemon answering /version with info, and this
// server's binary check answering drift. Nothing real is probed.
func skewDeps(drift BinaryDrift, info DaemonVersionInfo, infoErr error) ControlDeps {
	return ControlDeps{
		ReadyCheck:  func() bool { return true },
		DaemonProbe: func() DaemonReport { return DaemonReport{Alive: true, URL: "http://daemon"} },
		DaemonVersionInfo: func(string) (DaemonVersionInfo, error) {
			return info, infoErr
		},
		BinaryDrift: func() BinaryDrift { return drift },
	}
}

func withServerVersion(t *testing.T, v string) {
	t.Helper()
	prev := version.Version
	t.Cleanup(func() { version.Version = prev })
	version.Version = v
}

var upgraded = BinaryDrift{
	OutOfDate: true,
	Running:   "/opt/homebrew/Caskroom/tokenops/0.128.2/tokenops",
	Installed: "/opt/homebrew/Caskroom/tokenops/0.129.0/tokenops",
}

func TestStatusVersionSkew(t *testing.T) {
	tests := []struct {
		name           string
		server         string
		drift          BinaryDrift
		daemon         DaemonVersionInfo
		daemonErr      error
		wantRelation   versionskew.Relation
		wantStale      bool
		wantCompatible bool
		wantInstalled  string
		wantWarnings   []string
		wantNext       []string
		wantState      string
	}{
		{
			name:   "matching versions",
			server: "0.129.0", daemon: DaemonVersionInfo{Version: "0.129.0"},
			wantRelation: versionskew.Match, wantCompatible: true, wantInstalled: "0.129.0", wantState: state.Ready,
		},
		{
			// A long-lived client still holds the server it spawned before
			// the upgrade; the daemon already switched.
			name:   "stale MCP server",
			server: "0.128.2", drift: upgraded, daemon: DaemonVersionInfo{Version: "0.129.0"},
			wantRelation: versionskew.Match, wantStale: true, wantInstalled: "0.129.0",
			wantWarnings: []string{"this MCP server is out of date"},
			wantNext:     []string{"restart your MCP client"},
			wantState:    state.Degraded,
		},
		{
			name:   "stale daemon",
			server: "0.129.0", daemon: DaemonVersionInfo{Version: "0.128.2"},
			wantRelation: versionskew.DaemonOlder, wantInstalled: "0.129.0",
			wantWarnings: []string{"runs tokenops 0.128.2, older than the installed tokenops 0.129.0"},
			wantNext:     []string{versionskew.ReconcileCommand},
			wantState:    state.Degraded,
		},
		{
			name:   "stale daemon restarting itself",
			server: "0.129.0", daemon: DaemonVersionInfo{Version: "0.128.2", Updating: true, Installed: "0.129.0", RestartsItself: true},
			wantRelation: versionskew.DaemonOlder, wantInstalled: "0.129.0",
			wantWarnings: []string{"restarts itself onto it within about a minute"},
			wantNext:     []string{versionskew.ReconcileCommand},
			wantState:    state.Degraded,
		},
		{
			// Both stale: the server must be reconnected and the daemon
			// reconciled, and neither is claimed compatible.
			name:   "stale server and stale daemon",
			server: "0.128.2", drift: upgraded, daemon: DaemonVersionInfo{Version: "0.128.2"},
			wantRelation: versionskew.DaemonOlder, wantStale: true, wantCompatible: true, wantInstalled: "0.129.0",
			wantWarnings: []string{"this MCP server is out of date", "older than the installed tokenops 0.129.0"},
			wantNext:     []string{"restart your MCP client", versionskew.ReconcileCommand},
			wantState:    state.Degraded,
		},
		{
			// After a reconcile whose restart failed, the daemon still
			// answers on the old version: the next status says so again.
			name:   "restart failure leaves the daemon reported stale",
			server: "0.129.0", daemon: DaemonVersionInfo{Version: "0.128.2", Updating: true, Installed: "0.129.0"},
			wantRelation: versionskew.DaemonOlder, wantInstalled: "0.129.0",
			wantWarnings: []string{"older than the installed tokenops 0.129.0"},
			wantNext:     []string{versionskew.ReconcileCommand},
			wantState:    state.Degraded,
		},
		{
			// A restart that never came back answers no version: nothing is
			// claimed about compatibility.
			name:   "restart failure leaves no daemon version",
			server: "0.129.0", daemonErr: errors.New("connection reset"),
			wantInstalled: "0.129.0", wantState: state.Ready,
		},
		{
			name:   "daemon newer than a current server",
			server: "0.128.2", daemon: DaemonVersionInfo{Version: "0.129.0"},
			wantRelation: versionskew.DaemonNewer, wantInstalled: "0.128.2",
			wantWarnings: []string{"newer than this MCP server"},
			wantState:    state.Ready,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			withServerVersion(t, tt.server)
			res := statusInfo(skewDeps(tt.drift, tt.daemon, tt.daemonErr))
			v := res.VersionSkew
			if v == nil {
				t.Fatal("status carries no version_skew")
			}
			if v.DaemonRelation != tt.wantRelation || v.ServerStale != tt.wantStale || v.Compatible != tt.wantCompatible || v.Installed != tt.wantInstalled {
				t.Fatalf("version_skew = %+v; want relation %q stale %v compatible %v installed %q",
					v, tt.wantRelation, tt.wantStale, tt.wantCompatible, tt.wantInstalled)
			}
			if len(v.Warnings) != len(tt.wantWarnings) || len(v.NextActions) != len(tt.wantNext) {
				t.Fatalf("warnings %q / next %q; want %d / %d", v.Warnings, v.NextActions, len(tt.wantWarnings), len(tt.wantNext))
			}
			for i, w := range tt.wantWarnings {
				if !strings.Contains(v.Warnings[i], w) {
					t.Errorf("warning %d = %q, want %q", i, v.Warnings[i], w)
				}
			}
			for i, n := range tt.wantNext {
				if !strings.Contains(v.NextActions[i], n) {
					t.Errorf("next action %d = %q, want %q", i, v.NextActions[i], n)
				}
			}
			if res.State != tt.wantState {
				t.Errorf("state = %s, want %s (warnings %q)", res.State, tt.wantState, res.Warnings)
			}
			if tt.wantRelation == versionskew.DaemonOlder && !containsLine(res.NextActions, versionskew.ReconcileCommand) {
				t.Errorf("status next_actions %q do not name the reconcile", res.NextActions)
			}
		})
	}
}

// tokenops_version carries the same comparison.
func TestVersionToolCarriesVersionSkew(t *testing.T) {
	withServerVersion(t, "0.129.0")
	res := versionInfo(skewDeps(BinaryDrift{}, DaemonVersionInfo{Version: "0.128.2"}, nil))
	if res.DaemonVersion != "0.128.2" || res.VersionSkew == nil || res.VersionSkew.DaemonRelation != versionskew.DaemonOlder {
		t.Fatalf("version = %+v", res)
	}
	if !containsLine(res.NextActions, versionskew.ReconcileCommand) {
		t.Errorf("next actions %q do not name the reconcile", res.NextActions)
	}
}

// A daemon wired only with the older string fetcher is still compared.
func TestVersionSkewFallsBackToTheVersionString(t *testing.T) {
	withServerVersion(t, "0.129.0")
	d := ControlDeps{
		DaemonProbe:   func() DaemonReport { return DaemonReport{Alive: true, URL: "http://daemon"} },
		DaemonVersion: func(string) string { return "0.129.0" },
	}
	if v := statusInfo(d).VersionSkew; v == nil || !v.Compatible {
		t.Fatalf("version_skew = %+v, want compatible", v)
	}
}

// The startup comparison is logged to the logger (stderr for serve), and
// says what to do.
func TestLogVersionSkewWritesToTheLogger(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&buf, nil))
	LogVersionSkew(logger, "0.129.0", skewDeps(BinaryDrift{}, DaemonVersionInfo{Version: "0.128.2"}, nil))
	out := buf.String()
	if !strings.Contains(out, "level=WARN") || !strings.Contains(out, "daemon_relation=daemon_older") || !strings.Contains(out, "daemon reconcile") {
		t.Fatalf("log = %s", out)
	}
	buf.Reset()
	LogVersionSkew(logger, "0.129.0", skewDeps(BinaryDrift{}, DaemonVersionInfo{Version: "0.129.0"}, nil))
	if !strings.Contains(buf.String(), "level=INFO") || !strings.Contains(buf.String(), "compatible=true") {
		t.Fatalf("log = %s", buf.String())
	}
}

func containsLine(lines []string, sub string) bool {
	for _, l := range lines {
		if strings.Contains(l, sub) {
			return true
		}
	}
	return false
}
