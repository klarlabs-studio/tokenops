package cli

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"time"

	"github.com/spf13/cobra"

	"go.klarlabs.de/tokenops/internal/daemon"
	"go.klarlabs.de/tokenops/internal/infra/versionskew"
	"go.klarlabs.de/tokenops/internal/mcp"
	"go.klarlabs.de/tokenops/internal/version"
)

// reconcileTarget is the daemon a reconciliation addresses: where it
// answers, and the unit that supervises it.
type reconcileTarget struct {
	Base string
	Kind daemon.UnitKind
	Unit string
}

// runReconcile is the reconciliation the CLI runs. A var so tests of the
// commands that call it neither restart nor probe a real daemon.
var runReconcile = reconcileDaemon

// reconcilePolicy bounds every reconciliation the CLI runs. A var so tests
// need not wait out the backoff.
var reconcilePolicy = versionskew.DefaultPolicy

// newReconcileGuard opens the guard for automatic attempts. A var so tests
// keep it in a temp dir.
var newReconcileGuard = func() (versionskew.Guard, error) { return versionskew.DefaultGuard() }

// reconcileDaemon runs the shared policy against the real daemon at
// t.Base and the unit at t.Unit. It only ever restarts that unit: it does
// not install, rewrite or re-point it.
func reconcileDaemon(ctx context.Context, t reconcileTarget, automatic bool) versionskew.Result {
	_, unitErr := os.Stat(t.Unit)
	req := versionskew.Request{
		Client:     version.Version,
		Local:      isLocalDaemon(t.Base),
		Supervised: t.Unit != "" && unitErr == nil,
		Automatic:  automatic,
	}
	req.MissingBinary = daemon.UnitMissingBinary(t.Kind, t.Unit)
	deps := versionskew.Deps{
		Version: func(ctx context.Context) (string, error) { return fetchDaemonVersion(ctx, t.Base) },
		Restart: func(context.Context) error {
			// Asked before every attempt: an upgrade can delete it meanwhile.
			if bin := daemon.UnitMissingBinary(t.Kind, t.Unit); bin != "" {
				return fmt.Errorf("the unit starts %s, which is no longer there; run `%s`", bin, versionskew.ReinstallCommand)
			}
			return restartUnit(t.Kind, t.Unit)
		},
		WaitReady: func(ctx context.Context) error {
			_, err := awaitDaemonHealth(ctx, t.Base, daemonStartTimeout)
			return err
		},
		Pause: pause,
		Now:   time.Now,
	}
	if automatic {
		g, err := newReconcileGuard()
		if err != nil {
			return versionskew.Result{Outcome: versionskew.Refused, Client: req.Client,
				Reason: fmt.Sprintf("automatic reconciliation cannot record its attempts: %v", err), NextAction: "run `" + versionskew.ReconcileCommand + "`"}
		}
		deps.Guard = g
	}
	return versionskew.Reconcile(ctx, req, reconcilePolicy, deps)
}

// fetchDaemonVersion asks the daemon at base for /version.
func fetchDaemonVersion(ctx context.Context, base string) (string, error) {
	res := fetchEndpoint(ctx, base+"/version")
	if res.Error != "" {
		return "", fmt.Errorf("%s", res.Error)
	}
	v, _ := res.Body["version"].(string)
	if v == "" {
		return "", fmt.Errorf("/version answered HTTP %d without a version", res.Status)
	}
	return v, nil
}

func pause(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// isLocalDaemon reports whether base addresses this machine: a loopback
// IP or localhost. Anything else is never restarted from here.
func isLocalDaemon(base string) bool {
	u, err := url.Parse(base)
	if err != nil {
		return false
	}
	host := u.Hostname()
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// reconcileTargetFor is the configured daemon and the unit f addresses.
func reconcileTargetFor(rf *rootFlags, f daemonFlags) (reconcileTarget, error) {
	cfg, err := loadConfig(rf)
	if err != nil {
		return reconcileTarget{}, err
	}
	base := mcp.ConfiguredDaemonURL(cfg)
	if base == "" {
		return reconcileTarget{}, fmt.Errorf("daemon listen address %q cannot be probed", cfg.Listen)
	}
	kind, _, _, unit, err := f.resolve()
	if err != nil {
		return reconcileTarget{}, err
	}
	return reconcileTarget{Base: base, Kind: kind, Unit: unit}, nil
}

// newDaemonReconcileCmd restarts a stale local supervised daemon onto the
// installed release and verifies it, through the shared policy.
func newDaemonReconcileCmd(rf *rootFlags) *cobra.Command {
	f := daemonFlags{kind: "auto"}
	var jsonOut bool
	cmd := &cobra.Command{
		Use:   "reconcile",
		Short: "Restart a daemon older than this tokenops onto the installed version, and verify it",
		Long: `reconcile compares this tokenops with the version the local daemon reports.
When the daemon is older and a launchd or systemd unit supervises it, it
restarts the unit, waits until the daemon answers ready and checks it now
reports this version. It makes at most two restarts.

It never restarts a daemon newer than this tokenops or one on another
machine, never installs or re-points the unit, and leaves config and data
as they are. Exit status is non-zero when nothing was reconciled.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			target, err := reconcileTargetFor(rf, f)
			if err != nil {
				return err
			}
			res := runReconcile(cmd.Context(), target, false)
			if jsonOut {
				if err := writeControlJSON(cmd, res); err != nil {
					return err
				}
			} else {
				writeReconcileText(cmd.OutOrStdout(), res)
			}
			switch res.Outcome {
			case versionskew.Unchanged, versionskew.Reconciled:
				return nil
			}
			return fmt.Errorf("daemon not reconciled (%s): %s", res.Outcome, res.Reason)
		},
	}
	cmd.Flags().BoolVar(&jsonOut, "json", false, "emit JSON")
	cmd.Flags().StringVar(&f.kind, "kind", "auto", "supervisor: auto, launchd, or systemd")
	cmd.Flags().StringVar(&f.home, "home", "", "home directory of the unit (defaults to $HOME)")
	cmd.Flags().StringVar(&f.path, "path", "", "override unit file path")
	return cmd
}

func writeReconcileText(w io.Writer, r versionskew.Result) {
	switch r.Outcome {
	case versionskew.Unchanged:
		fmt.Fprintf(w, "daemon already runs tokenops %s, the same as this tokenops; nothing to do\n", r.After)
	case versionskew.Reconciled:
		fmt.Fprintf(w, "daemon restarted from tokenops %s onto %s; it answers ready and reports the installed version (%d restart(s))\n",
			r.Before, r.After, r.Attempts)
		fmt.Fprintln(w, "config and data are unchanged")
	default:
		fmt.Fprintf(w, "daemon not reconciled (%s): %s\n", r.Outcome, r.Reason)
	}
	if r.NextAction != "" {
		fmt.Fprintln(w, "  next: "+r.NextAction)
	}
}
