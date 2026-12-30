// Package versionskew compares the versions of the local tokenops
// processes (the CLI, the MCP server, the supervised daemon) and holds the
// one policy every surface uses to bring a stale local daemon onto the
// installed version.
//
// The processes upgrade separately. A package manager replaces the binary
// on disk; the daemon keeps running the old one until it restarts, and an
// MCP server keeps running it until its client restarts it. Nothing in a
// process notices on its own, so each surface compares what it can see and
// says which side is behind and what to do.
package versionskew

import (
	"fmt"

	"go.klarlabs.de/tokenops/internal/version"
)

// Relation is how the daemon's version stands against the local client's.
type Relation string

const (
	// Match: the same release.
	Match Relation = "match"
	// DaemonOlder: the daemon runs an older release than the client. A
	// restart of the supervised daemon brings it onto the installed one.
	DaemonOlder Relation = "daemon_older"
	// DaemonNewer: the daemon runs a newer release than the client. The
	// client is stale; the daemon must never be replaced by it.
	DaemonNewer Relation = "daemon_newer"
	// Unknown: either side is not a comparable release (a dev build, or
	// a daemon that did not say). Nothing is concluded from it.
	Unknown Relation = "unknown"
)

// Skew is a comparison of the client's version with the daemon's.
type Skew struct {
	Client   string   `json:"client"`
	Daemon   string   `json:"daemon"`
	Relation Relation `json:"relation"`
}

// Assess compares the client's version with the daemon's.
func Assess(client, daemon string) Skew {
	s := Skew{Client: client, Daemon: daemon, Relation: Unknown}
	if c, ok := version.Compare(daemon, client); ok {
		switch {
		case c < 0:
			s.Relation = DaemonOlder
		case c > 0:
			s.Relation = DaemonNewer
		default:
			s.Relation = Match
		}
	}
	return s
}

// Mismatch reports a known difference between the two versions.
func (s Skew) Mismatch() bool { return s.Relation == DaemonOlder || s.Relation == DaemonNewer }

// ReconcileCommand is the supported command that restarts a stale local
// supervised daemon onto the installed version and verifies it.
const ReconcileCommand = "tokenops daemon reconcile"

// ReinstallCommand points the unit at the installed tokenops.
const ReinstallCommand = "tokenops daemon install"

// Warning is the operator-facing line for a mismatch, or "" when there is
// none. updating is the daemon's own report that an install replaced its
// binary and it restarts itself onto it.
func (s Skew) Warning(updating bool) string {
	switch s.Relation {
	case DaemonOlder:
		if updating {
			return fmt.Sprintf("the daemon still runs tokenops %s while %s is installed; it restarts itself onto the installed version within about a minute",
				s.Daemon, s.Client)
		}
		return fmt.Sprintf("the daemon runs tokenops %s, older than this tokenops %s", s.Daemon, s.Client)
	case DaemonNewer:
		return fmt.Sprintf("this tokenops %s is older than the daemon's %s; the daemon is left as it is", s.Client, s.Daemon)
	}
	return ""
}

// NextAction is what to do about a mismatch, or "" when there is none.
// supervised is whether a supervisor unit is installed on this machine.
func (s Skew) NextAction(supervised bool) string {
	switch s.Relation {
	case DaemonOlder:
		if supervised {
			return "run `" + ReconcileCommand + "` to restart it on the installed version now and verify it"
		}
		return "stop the daemon (Ctrl-C) and run `tokenops start` again, or `tokenops daemon install` to have it supervised"
	case DaemonNewer:
		return "upgrade this tokenops (or use the installed one on PATH); the newer daemon keeps running"
	}
	return ""
}
