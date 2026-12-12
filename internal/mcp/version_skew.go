package mcp

import (
	"fmt"
	"log/slog"

	"go.klarlabs.de/tokenops/internal/capability/state"
	"go.klarlabs.de/tokenops/internal/infra/versionskew"
)

// DaemonReconcileNextAction is the path for a daemon older than the
// installed tokenops. It is the operator's to run: the MCP server never
// restarts the daemon, and the command restarts only the supervised
// daemon — never this server or the client holding it.
const DaemonReconcileNextAction = "ask the operator to run `" + versionskew.ReconcileCommand +
	"` in a terminal: it restarts only the local supervised daemon onto the installed version and verifies it is ready on it (this MCP server and its client keep running); then call tokenops_status again to confirm"

// versionSkew compares the three local tokenops processes an agent depends
// on: this MCP server, the installed tokenops on disk and the running
// daemon. Each upgrades on its own schedule — the server lives as long as
// its client, the daemon until it restarts — so the comparison is made on
// every status call, against the daemon as it answers now.
type versionSkew struct {
	// Server is this MCP server's build.
	Server string `json:"server" jsonschema:"description=version of this MCP server process"`
	// Installed is the tokenops installed on disk: the server's own
	// version while its binary is current; the version an install's path
	// names when it was replaced; empty when that is not known.
	Installed string `json:"installed,omitempty" jsonschema:"description=version of the tokenops installed on disk, when known"`
	// Daemon is the version the daemon reports; empty when none answered.
	Daemon string `json:"daemon,omitempty" jsonschema:"description=version the running daemon reports"`
	// ServerStale: an install replaced this server's binary.
	ServerStale bool `json:"server_stale" jsonschema:"description=true when this MCP server runs a binary an install has since replaced; the client must restart or reconnect it"`
	// DaemonRelation is the daemon against the installed version (this
	// server's, when the installed one is not known).
	DaemonRelation versionskew.Relation `json:"daemon_relation,omitempty" jsonschema:"description=the daemon's version against the installed one: match, daemon_older, daemon_newer or unknown"`
	// DaemonUpdating: the daemon reports an install replaced its binary.
	DaemonUpdating bool `json:"daemon_updating,omitempty" jsonschema:"description=true when the daemon reports an install replaced its binary and it has not switched yet"`
	// Compatible: this server and the daemon run the same release.
	Compatible  bool     `json:"compatible" jsonschema:"description=true when this MCP server and the daemon run the same release"`
	Warnings    []string `json:"warnings,omitempty"`
	NextActions []string `json:"next_actions,omitempty"`
	// daemonWarning is the daemon's line among Warnings, for the status.
	daemonWarning string
}

// assessVersionSkew compares server, installed and daemon. daemon is the
// daemon's /version answer, zero when none answered. It runs nothing and
// restarts nothing.
func assessVersionSkew(server string, drift BinaryDrift, daemon DaemonVersionInfo) *versionSkew {
	v := &versionSkew{Server: server, Installed: server, Daemon: daemon.Version, ServerStale: drift.OutOfDate}
	if drift.OutOfDate {
		v.Installed = versionskew.InstallPathVersion(drift.Installed)
		v.Warnings = append(v.Warnings, driftWarning(drift))
		v.NextActions = append(v.NextActions, StaleServerNextAction)
	}
	if daemon.Version == "" {
		return v
	}
	v.DaemonUpdating = daemon.Updating
	v.Compatible = versionskew.Assess(server, daemon.Version).Relation == versionskew.Match
	reference := v.Installed
	if reference == "" {
		reference = server
	}
	skew := versionskew.Assess(reference, daemon.Version)
	v.DaemonRelation = skew.Relation
	switch skew.Relation {
	case versionskew.DaemonOlder:
		v.daemonWarning = "the daemon " + daemonOlderWarning(skew, daemon)
		v.Warnings = append(v.Warnings, v.daemonWarning)
		v.NextActions = append(v.NextActions, DaemonReconcileNextAction)
	case versionskew.DaemonNewer:
		// A daemon newer than this server while the server's binary is
		// current: the daemon runs a build from elsewhere. Restarting the
		// client would not change this server, so only the fact is said.
		if !drift.OutOfDate {
			v.Warnings = append(v.Warnings, fmt.Sprintf(
				"the daemon runs tokenops %s, newer than this MCP server and the installed tokenops %s; the daemon is left as it is, and this server answers with %s's tools",
				daemon.Version, server, server))
		}
	}
	return v
}

// daemonOlderWarning words a daemon behind the installed release.
func daemonOlderWarning(skew versionskew.Skew, daemon DaemonVersionInfo) string {
	if daemon.Updating && daemon.RestartsItself {
		return fmt.Sprintf("still runs tokenops %s while %s is installed; it restarts itself onto it within about a minute",
			skew.Daemon, skew.Client)
	}
	return fmt.Sprintf("runs tokenops %s, older than the installed tokenops %s", skew.Daemon, skew.Client)
}

// daemonSkewProblem is the daemon part of the skew as a status problem, or
// nil when the daemon is on the installed release.
func (v *versionSkew) daemonSkewProblem() *state.Problem {
	if v == nil || v.daemonWarning == "" {
		return nil
	}
	return &state.Problem{Warning: v.daemonWarning, NextAction: DaemonReconcileNextAction}
}

// daemonVersionInfo asks a live daemon for its /version. A daemon the probe
// did not reach is not asked.
func daemonVersionInfo(d ControlDeps, r DaemonReport) DaemonVersionInfo {
	if !r.Alive || r.URL == "" {
		return DaemonVersionInfo{}
	}
	if d.DaemonVersionInfo != nil {
		if info, err := d.DaemonVersionInfo(r.URL); err == nil {
			return info
		}
		return DaemonVersionInfo{}
	}
	if d.DaemonVersion != nil {
		return DaemonVersionInfo{Version: d.DaemonVersion(r.URL)}
	}
	return DaemonVersionInfo{}
}

// LogVersionSkew compares this server, the installed tokenops and the
// daemon once, at startup, and logs what it found. The log goes to the
// logger's writer (stderr for `tokenops serve`), never to the protocol
// stream on stdout. Agents read the same comparison from tokenops_status.
func LogVersionSkew(logger *slog.Logger, server string, d ControlDeps) {
	if logger == nil {
		return
	}
	var report DaemonReport
	if d.DaemonProbe != nil {
		report = d.DaemonProbe()
	}
	v := assessVersionSkew(server, binaryDrift(d), daemonVersionInfo(d, report))
	attrs := []any{"server", v.Server, "installed", v.Installed, "daemon", v.Daemon,
		"server_stale", v.ServerStale, "daemon_relation", v.DaemonRelation, "compatible", v.Compatible}
	if len(v.Warnings) == 0 {
		logger.Info("tokenops versions", attrs...)
		return
	}
	for i, w := range v.Warnings {
		next := ""
		if i < len(v.NextActions) {
			next = v.NextActions[i]
		}
		logger.Warn(w, append(attrs, "next_action", next)...)
	}
}
