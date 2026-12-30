package cli

import (
	"context"

	"go.klarlabs.de/tokenops/internal/daemon"
	"go.klarlabs.de/tokenops/internal/infra/versionskew"
	"go.klarlabs.de/tokenops/internal/version"
)

// statusVersionSkew is `tokenops status`'s comparison of this tokenops
// with the daemon, independent of how either was installed.
type statusVersionSkew struct {
	versionskew.Skew
	// Updating is the daemon's own report that an install replaced its
	// binary; Installed is that version when its path names it, and
	// RestartsItself that a supervisor brings the daemon back on it.
	Updating       bool   `json:"updating,omitempty"`
	Installed      string `json:"installed,omitempty"`
	RestartsItself bool   `json:"restarts_itself,omitempty"`
	Warning        string `json:"warning,omitempty"`
	NextAction     string `json:"next_action,omitempty"`
}

// line is the warning and what to do, as one status line.
func (s *statusVersionSkew) line() string {
	if s.NextAction == "" {
		return s.Warning
	}
	return s.Warning + " — " + s.NextAction
}

// versionSkewOf compares this tokenops with what the daemon's /version
// said, or nil when it said no version.
func versionSkewOf(ver endpointResult, supervised bool) *statusVersionSkew {
	daemonVersion, _ := ver.Body["version"].(string)
	if daemonVersion == "" {
		return nil
	}
	s := &statusVersionSkew{Skew: versionskew.Assess(version.Version, daemonVersion)}
	s.Updating, _ = ver.Body["updating"].(bool)
	s.Installed, _ = ver.Body["installed"].(string)
	s.RestartsItself, _ = ver.Body["restarts_itself"].(bool)
	selfRestart := s.Updating && s.RestartsItself
	s.Warning = s.Skew.Warning(selfRestart)
	s.NextAction = s.Skew.NextAction(supervised)
	if s.Warning == "" && s.Updating {
		// The daemon knows an install replaced it even where this
		// tokenops cannot be compared (a development build).
		s.Warning, s.NextAction = updatingWarning(s.Installed, s.RestartsItself, supervised)
	}
	return s
}

// nameReinstall replaces the next action when the installed unit starts a
// binary that is gone: restarting it, by hand or by reconcile, would fail.
func nameReinstall(s *statusVersionSkew) {
	// A newer daemon's unit is not this older tokenops's to re-point.
	if s == nil || s.Relation == versionskew.DaemonNewer {
		return
	}
	kind, _, _, unit, err := daemonFlags{kind: "auto"}.resolve()
	if err != nil {
		return
	}
	if bin := daemon.UnitMissingBinary(kind, unit); bin != "" {
		if s.Updating && s.RestartsItself {
			s.RestartsItself = false
			if s.Warning = s.Skew.Warning(false); s.Warning == "" {
				s.Warning, _ = updatingWarning(s.Installed, false, true)
			}
		}
		s.NextAction = "run `" + versionskew.ReinstallCommand + "`: the unit starts " + bin + ", which is no longer there"
		if s.Warning == "" {
			s.Warning = "the daemon's unit cannot start it again"
		}
	}
}

// updatingWarning is the daemon's own "an install replaced me" report.
func updatingWarning(installed string, restartsItself, supervised bool) (warning, next string) {
	what := "a newer tokenops"
	if installed != "" {
		what = "tokenops " + installed
	}
	if restartsItself {
		return "an install put " + what + " in place of the daemon's binary; the daemon restarts itself onto it within about a minute",
			"run `" + versionskew.ReconcileCommand + "` to do it now"
	}
	if supervised {
		return "an install put " + what + " in place of the daemon's binary, and the daemon still runs the old one",
			"run `tokenops daemon restart`"
	}
	return "an install put " + what + " in place of the daemon's binary, and the daemon still runs the old one",
		"stop it (Ctrl-C) and run `tokenops start` again"
}

// autoReconcile runs the opt-in automatic reconciliation when the daemon
// is older than this tokenops, and reads the daemon's status again after
// a restart so the report shows the daemon as it is now.
func autoReconcile(ctx context.Context, rf *rootFlags, base string, res daemonProbe) daemonProbe {
	skew := versionSkewOf(res.Version, true)
	if skew == nil || skew.Relation != versionskew.DaemonOlder {
		return res
	}
	target, err := reconcileTargetFor(rf, daemonFlags{kind: "auto"})
	if err != nil {
		return res
	}
	r := runReconcile(ctx, target, true)
	if r.Attempts > 0 {
		if fresh, ferr := fetchStatus(ctx, base); ferr == nil {
			fresh.Warnings, fresh.Notes, fresh.NotConnected, fresh.Reachability = res.Warnings, res.Notes, res.NotConnected, res.Reachability
			res = fresh
		}
	}
	res.Reconcile = &r
	return res
}
