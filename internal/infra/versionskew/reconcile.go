package versionskew

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// Outcome is how a reconciliation ended.
type Outcome string

const (
	// Unchanged: nothing to do; the daemon already runs the client's release.
	Unchanged Outcome = "unchanged"
	// Reconciled: the daemon was restarted, answered ready and reported
	// the client's release.
	Reconciled Outcome = "reconciled"
	// Refused: the policy does not allow a restart here. Nothing was touched.
	Refused Outcome = "refused"
	// Failed: a restart was attempted and the daemon did not come back
	// ready on the client's release.
	Failed Outcome = "failed"
)

// Request is one ask to reconcile the local daemon with this client.
type Request struct {
	// Client is the version of the process asking: the installed release
	// the daemon should run.
	Client string
	// Local reports that the daemon address is on this machine. A remote
	// daemon is never restarted.
	Local bool
	// Supervised reports that a launchd or systemd unit is installed, so
	// a restart starts the installed binary rather than ending the daemon.
	Supervised bool
	// Automatic marks a reconciliation nobody asked for on this call (the
	// opt-in auto_reconcile). It runs at most once per version pair within
	// the policy's cooldown, so it can never become a restart loop.
	Automatic bool
}

// Deps are the side effects, injected so the policy is tested without a
// supervisor or a daemon.
type Deps struct {
	// Version asks the daemon which version it runs.
	Version func(ctx context.Context) (string, error)
	// Restart restarts the supervised unit; it must not install, rewrite
	// or re-point the unit.
	Restart func(ctx context.Context) error
	// WaitReady waits until the restarted daemon answers its health check.
	WaitReady func(ctx context.Context) error
	// Pause waits between attempts; it returns early when ctx ends.
	Pause func(ctx context.Context, d time.Duration) error
	// MissingBinary names the binary the unit starts when it is gone, ""
	// otherwise; nil never is. Such a unit cannot start again, so it is
	// asked before every restart: an upgrade can delete it meanwhile.
	MissingBinary func() string
	// Guard remembers automatic attempts. Nil disables automatic runs.
	Guard Guard
	// Now is the clock.
	Now func() time.Time
}

// Policy bounds a reconciliation.
type Policy struct {
	// MaxAttempts is how many restarts one reconciliation tries at most.
	MaxAttempts int
	// Backoff is the pause before a second and later attempt.
	Backoff time.Duration
	// Cooldown is how long an automatic attempt for one version pair
	// blocks another automatic attempt for the same pair.
	Cooldown time.Duration
}

// DefaultPolicy is two restarts five seconds apart, and one automatic
// attempt per version pair a day.
var DefaultPolicy = Policy{MaxAttempts: 2, Backoff: 5 * time.Second, Cooldown: 24 * time.Hour}

// Result is what a reconciliation did and found.
type Result struct {
	Outcome Outcome `json:"outcome"`
	// Before and After are the daemon's versions around the restart.
	Before string `json:"before,omitempty"`
	After  string `json:"after,omitempty"`
	Client string `json:"client"`
	// Attempts is how many restarts were made.
	Attempts int `json:"attempts"`
	// Reason says why it was refused or failed.
	Reason string `json:"reason,omitempty"`
	// NextAction is the one thing to do next, when there is one.
	NextAction string `json:"next_action,omitempty"`
}

// Attempt is one automatic reconciliation, as the guard remembers it.
type Attempt struct {
	From    string    `json:"from"`
	To      string    `json:"to"`
	At      time.Time `json:"at"`
	Outcome Outcome   `json:"outcome"`
}

// Guard remembers the last automatic attempt so it is not repeated.
type Guard interface {
	Last() (Attempt, bool, error)
	Record(Attempt) error
}

// Reconcile brings a stale local supervised daemon onto the client's
// release: it restarts the unit, waits until the daemon answers ready, and
// checks the version it reports. It acts only when the daemon is local,
// supervised and older than the client; a newer daemon, an unknown version
// or a remote daemon is reported and left alone. Restarts are bounded by
// the policy, and a daemon that comes back on another version than the
// client's is not restarted again: the unit starts another binary than
// this client's, and only reinstalling the unit would change that, which
// is the operator's call.
func Reconcile(ctx context.Context, req Request, p Policy, d Deps) Result {
	res := Result{Client: req.Client}
	before, err := d.Version(ctx)
	if err != nil {
		return refuse(res, fmt.Sprintf("the daemon did not say which version it runs: %v", err),
			"run `tokenops status` to see whether the daemon is running")
	}
	res.Before = before
	skew := Assess(req.Client, before)
	switch skew.Relation {
	case Match:
		res.Outcome, res.After = Unchanged, before
		return res
	case DaemonNewer:
		return refuse(res, skew.Warning(false), skew.NextAction(req.Supervised))
	case Unknown:
		return refuse(res, fmt.Sprintf("cannot order daemon version %q against this tokenops %q (a development build?)", before, req.Client),
			"run `tokenops daemon restart` if you want the daemon restarted anyway")
	}
	if !req.Local {
		return refuse(res, "the daemon is not on this machine; tokenops restarts only a local daemon",
			"upgrade and restart that daemon where it runs")
	}
	if !req.Supervised {
		return refuse(res, "no launchd or systemd unit is installed, so a restart would end the daemon rather than bring it back",
			skew.NextAction(false))
	}
	if bin := missingBinary(d); bin != "" {
		return refuse(res, goneReason(bin), "run `"+ReinstallCommand+"`")
	}
	var provisional Attempt
	if req.Automatic {
		if reason := blocked(d, before, req.Client, p.Cooldown); reason != "" {
			return refuse(res, reason, "run `"+ReconcileCommand+"` to try again now")
		}
		// Recorded before the restart: a process that dies mid-way must
		// not leave the next automatic run free to try again.
		provisional = Attempt{From: before, To: req.Client, At: d.Now(), Outcome: Failed}
		if err := d.Guard.Record(provisional); err != nil {
			return refuse(res, fmt.Sprintf("cannot record the automatic attempt, so it is not made: %v", err),
				"run `"+ReconcileCommand+"`")
		}
	}
	res = restartUntilCurrent(ctx, req, p, d, res)
	if req.Automatic {
		switch {
		case res.Attempts > 0:
			_ = d.Guard.Record(Attempt{From: before, To: req.Client, At: d.Now(), Outcome: res.Outcome})
		default:
			// Nothing was restarted, so the pair's one try is still open:
			// take back this run's own record, never another's.
			if last, ok, err := d.Guard.Last(); err == nil && ok && sameAttempt(last, provisional) {
				_ = d.Guard.Record(Attempt{})
			}
		}
	}
	return res
}

// restartUntilCurrent makes up to p.MaxAttempts restarts and stops at the
// first that comes back ready, whatever version it reports.
func restartUntilCurrent(ctx context.Context, req Request, p Policy, d Deps, res Result) Result {
	attempts := max(p.MaxAttempts, 1)
	var lastErr error
	for i := range attempts {
		if i > 0 {
			if err := d.Pause(ctx, p.Backoff); err != nil {
				lastErr = errors.Join(lastErr, err)
				break
			}
		}
		if bin := missingBinary(d); bin != "" {
			// Before the first restart nothing was touched.
			if res.Attempts == 0 {
				return refuse(res, goneReason(bin), "run `"+ReinstallCommand+"`")
			}
			res.Outcome, res.Reason, res.NextAction = Failed, goneReason(bin), "run `"+ReinstallCommand+"`"
			return res
		}
		res.Attempts++
		if err := d.Restart(ctx); err != nil {
			lastErr = fmt.Errorf("restart: %w", err)
			continue
		}
		if err := d.WaitReady(ctx); err != nil {
			lastErr = fmt.Errorf("not ready after restart: %w", err)
			continue
		}
		after, err := d.Version(ctx)
		if err != nil {
			lastErr = fmt.Errorf("version after restart: %w", err)
			continue
		}
		res.After = after
		if Assess(req.Client, after).Relation == Match {
			res.Outcome = Reconciled
			return res
		}
		res.Outcome = Failed
		res.Reason = fmt.Sprintf("the daemon restarted and is ready, but runs tokenops %s, not %s: its unit starts another binary than this tokenops",
			after, req.Client)
		res.NextAction = "check `tokenops daemon status` for the binary the unit runs; `tokenops daemon install` points the unit at this tokenops, if that is the one you want"
		return res
	}
	res.Outcome = Failed
	res.Reason = fmt.Sprintf("gave up after %d restart attempt(s): %v", res.Attempts, lastErr)
	res.NextAction = "check `tokenops daemon status` and the daemon log; the daemon's config and data are unchanged"
	return res
}

func missingBinary(d Deps) string {
	if d.MissingBinary == nil {
		return ""
	}
	return d.MissingBinary()
}

func goneReason(bin string) string {
	return "the unit starts " + bin + ", which is no longer there, so a restart would stop the daemon and start nothing"
}

// sameAttempt compares two records; a time read back from the guard's file
// is the same instant, not the same value.
func sameAttempt(a, b Attempt) bool {
	return a.From == b.From && a.To == b.To && a.Outcome == b.Outcome && a.At.Equal(b.At)
}

// blocked is why an automatic attempt may not run, or "".
func blocked(d Deps, from, to string, cooldown time.Duration) string {
	if d.Guard == nil {
		return "automatic reconciliation has nowhere to record its attempts"
	}
	last, ok, err := d.Guard.Last()
	if err != nil {
		return fmt.Sprintf("cannot read the last automatic attempt: %v", err)
	}
	if ok && last.From == from && last.To == to && d.Now().Sub(last.At) < cooldown {
		return fmt.Sprintf("an automatic restart from %s to %s was already tried at %s (%s); it is not repeated automatically",
			from, to, last.At.Format(time.RFC3339), last.Outcome)
	}
	return ""
}

func refuse(res Result, reason, next string) Result {
	res.Outcome, res.Reason, res.NextAction = Refused, reason, next
	return res
}
