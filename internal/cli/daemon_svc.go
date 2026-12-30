package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"go.klarlabs.de/tokenops/internal/daemon"
	"go.klarlabs.de/tokenops/internal/infra/versionskew"
)

func newDaemonCmd(rf *rootFlags) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "daemon",
		Short: "Install, restart, inspect or remove the background daemon",
		Long: `daemon writes a launchd LaunchAgent (macOS) or systemd user unit
(Linux) that keeps ` + "`tokenops start`" + ` alive across reboot.

` + "`tokenops serve`" + ` is the MCP server and ingests nothing.
` + "`tokenops start`" + ` runs the pollers. Nothing supervised start, so a
reboot silently ended observability while the client kept respawning
serve — that went unnoticed for 27 days. This command is the
installable form of deploy/launchd and deploy/systemd.

  tokenops daemon install            # write + load the unit
  tokenops daemon install --no-load  # write only
  tokenops --config FILE daemon install   # the daemon reads FILE
  tokenops daemon status
  tokenops daemon restart           # re-read config after a config change
  tokenops daemon reconcile         # bring an older daemon onto this version
  tokenops daemon uninstall`,
		Args: cobra.NoArgs,
	}
	cmd.AddCommand(newDaemonInstallCmd(rf), newDaemonUninstallCmd(), newDaemonStatusCmd(), newDaemonRestartCmd(rf),
		newDaemonReconcileCmd(rf))
	return cmd
}

type daemonFlags struct {
	kind   string
	bin    string
	home   string
	path   string
	noLoad bool
	dryRun bool
}

func (f daemonFlags) resolve() (daemon.UnitKind, string, string, string, error) {
	kind, err := daemon.ParseUnitKind(f.kind)
	if err != nil {
		return "", "", "", "", err
	}
	bin := f.bin
	if bin == "" {
		bin = selfExe()
	}
	home := f.home
	if home == "" {
		var herr error
		home, herr = os.UserHomeDir()
		if herr != nil {
			return "", "", "", "", fmt.Errorf("home directory: %w", herr)
		}
	}
	path := f.path
	if path == "" {
		path = daemon.DefaultUnitPath(kind, home)
	}
	return kind, bin, home, path, nil
}

// unitSpec is what the unit is rendered from: the binary and the home, and
// the config this shell uses when a daemon started by the supervisor would
// not find it by itself. The supervisor starts the daemon without the
// shell's flags and environment, so a --config or an XDG_CONFIG_HOME the
// unit does not carry leaves the daemon on another config than the one
// every later command writes.
func (f daemonFlags) unitSpec(rf *rootFlags, bin, home string) (daemon.UnitSpec, error) {
	spec := daemon.UnitSpec{Bin: bin, Home: home}
	if rf != nil && rf.configPath != "" {
		abs, err := filepath.Abs(rf.configPath)
		if err != nil {
			return spec, fmt.Errorf("config path: %w", err)
		}
		if _, err := loadConfig(rf); err != nil {
			return spec, fmt.Errorf("a daemon would not start with %s: %w", abs, err)
		}
		spec.Config = abs
	}
	// A --home is another home than this shell's (another account's, a
	// test's): this shell's config directory says nothing about it.
	if dir := os.Getenv("XDG_CONFIG_HOME"); f.home == "" && filepath.IsAbs(dir) &&
		!daemon.SameFile(dir, filepath.Join(home, ".config")) {
		spec.ConfigHome = filepath.Clean(dir)
	}
	return spec, nil
}

// applyUnit has the supervisor run the unit. A var so tests can fail it
// without a real supervisor.
var applyUnit = daemon.ApplyUnit

// restartUnit and startRetryPause drive the one retry of a start that never
// answered. Vars so tests neither kick the real job nor wait.
var (
	restartUnit     = daemon.RestartUnit
	startRetryPause = 5 * time.Second
)

// confirmStartedOrRetry waits for the daemon the unit just started and, if it
// never answers, restarts the unit once and waits again. After an upgrade
// launchd has refused the first start of a new binary (exit reason
// OS_REASON_CODESIGNING, "spawn failed") and left the daemon down, while the
// next start of the same file worked; the Homebrew hook that runs this
// cannot fail the upgrade, so without the retry nobody saw it.
func confirmStartedOrRetry(cmd *cobra.Command, rf *rootFlags, kind daemon.UnitKind, unit string) error {
	err := confirmDaemonStarted(cmd, rf)
	if err == nil {
		return nil
	}
	fmt.Fprintf(cmd.OutOrStdout(), "The daemon did not answer (%v); restarting it once.\n", err)
	select {
	case <-cmd.Context().Done():
		return err
	case <-time.After(startRetryPause):
	}
	if rerr := restartUnit(kind, unit); rerr != nil {
		return errors.Join(err, fmt.Errorf("retry: %w", rerr))
	}
	return confirmDaemonStarted(cmd, rf)
}

func newDaemonInstallCmd(rf *rootFlags) *cobra.Command {
	f := daemonFlags{}
	cmd := &cobra.Command{
		Use:   "install",
		Short: "Write and load a launchd/systemd unit for tokenops start",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			kind, bin, home, path, err := f.resolve()
			if err != nil {
				return err
			}
			spec, err := f.unitSpec(rf, bin, home)
			if err != nil {
				return err
			}
			body, err := daemon.RenderUnit(kind, spec)
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			fmt.Fprintf(out, "Installing %s unit using binary:\n  %s\n", kind, bin)
			if reads := daemon.UnitConfigPath(kind, body); reads != "" {
				fmt.Fprintf(out, "The daemon reads its config from:\n  %s\n", reads)
			}
			if f.dryRun {
				fmt.Fprintf(out, "\n--dry-run: would write %s\n\n%s", path, body)
				if !strings.HasSuffix(body, "\n") {
					fmt.Fprintln(out)
				}
				return nil
			}
			existing, readErr := os.ReadFile(path)
			changed := readErr != nil || !daemon.UnitEqual(string(existing), body)
			if !changed {
				fmt.Fprintf(out, "Already up to date: %s\n", path)
			} else {
				if err := daemon.WriteUnit(path, body); err != nil {
					return err
				}
				fmt.Fprintf(out, "Wrote %s\n", path)
			}
			if f.noLoad {
				fmt.Fprintln(out, "Skipped load (--no-load). Enable with:")
				fmt.Fprintln(out, "  "+enableHint(kind, path))
				return nil
			}
			if err := applyUnit(kind, path, changed); err != nil {
				// The supervisor's daemon belongs to another unit and was
				// not touched: nothing stopped, so there is nothing to
				// warn about beyond the refusal itself.
				if errors.As(err, new(*daemon.ForeignJobError)) {
					return err
				}
				// Applying the unit replaces the running daemon, so a
				// failure here can leave none at all. Exit non-zero: a
				// caller that took 0 as success would never learn
				// ingestion had stopped.
				fmt.Fprintln(out, "The daemon could not be started, so nothing is ingesting right now.")
				fmt.Fprintln(out, "Run `tokenops daemon install` again; `tokenops daemon status` shows its state.")
				return fmt.Errorf("start %s unit: %w", kind, err)
			}
			if err := confirmStartedOrRetry(cmd, rf, kind, path); err != nil {
				return err
			}
			fmt.Fprintln(out, "Running and healthy. `tokenops start` will now survive reboot.")
			return nil
		},
	}
	addDaemonFlags(cmd, &f, true)
	return cmd
}

func newDaemonUninstallCmd() *cobra.Command {
	f := daemonFlags{}
	cmd := &cobra.Command{
		Use:   "uninstall",
		Short: "Unload and remove the supervised ingestion unit",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			kind, _, _, path, err := f.resolve()
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			if !f.noLoad && !f.dryRun {
				if err := daemon.DisableUnit(kind, path); err != nil {
					fmt.Fprintf(out, "warning: unload: %v\n", err)
				}
			}
			if f.dryRun {
				fmt.Fprintf(out, "--dry-run: would remove %s\n", path)
				return nil
			}
			if err := daemon.RemoveUnit(path); err != nil {
				return err
			}
			fmt.Fprintf(out, "Removed %s\n", path)
			return nil
		},
	}
	addDaemonFlags(cmd, &f, false)
	return cmd
}

func newDaemonStatusCmd() *cobra.Command {
	f := daemonFlags{}
	var jsonOut bool
	cmd := &cobra.Command{
		Use:   "status",
		Short: "Show whether the supervised ingestion unit is installed",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			kind, bin, _, path, err := f.resolve()
			if err != nil {
				return err
			}
			if jsonOut {
				return writeControlJSON(cmd, daemonStatusOf(kind, bin, path))
			}
			out := cmd.OutOrStdout()
			fmt.Fprintf(out, "This binary: %s\n", bin)
			fmt.Fprintf(out, "Supervisor:  %s (%s)\n", kind, runtime.GOOS)
			st, err := os.Stat(path)
			if err != nil {
				if os.IsNotExist(err) {
					fmt.Fprintf(out, "Unit:        not installed (%s)\n", path)
					fmt.Fprintln(out, "Next:        tokenops daemon install")
					return nil
				}
				return err
			}
			fmt.Fprintf(out, "Unit:        %s (%o)\n", path, st.Mode().Perm())
			// The daemon reads the config its unit gives it, which is not
			// necessarily the one this shell reads and writes.
			if reads := daemon.UnitReads(kind, path); reads != "" {
				fmt.Fprintf(out, "Config:      %s\n", reads)
			}
			// Name where the supervised daemon actually logs. Operators
			// otherwise follow ~/.tokenops/daemon.log, which only the MCP
			// spawn path writes and which can sit stale for months while
			// looking authoritative.
			if home, herr := os.UserHomeDir(); herr == nil {
				if lp := daemon.LogPath(kind, home); lp != "" {
					fmt.Fprintf(out, "Logs:        %s\n", lp)
				}
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&jsonOut, "json", false, "emit JSON")
	addDaemonFlags(cmd, &f, false)
	return cmd
}

func addDaemonFlags(cmd *cobra.Command, f *daemonFlags, install bool) {
	cmd.Flags().StringVar(&f.kind, "kind", "auto", "supervisor: auto, launchd, or systemd")
	cmd.Flags().StringVar(&f.bin, "bin", "", "tokenops binary path (defaults to this executable)")
	cmd.Flags().StringVar(&f.home, "home", "", "home directory used in the unit (defaults to $HOME)")
	cmd.Flags().StringVar(&f.path, "path", "", "override unit file path")
	if install {
		cmd.Flags().BoolVar(&f.noLoad, "no-load", false, "write the unit without calling launchctl/systemctl")
		cmd.Flags().BoolVar(&f.dryRun, "dry-run", false, "print the unit without writing")
	} else {
		cmd.Flags().BoolVar(&f.noLoad, "no-load", false, "skip launchctl/systemctl")
		cmd.Flags().BoolVar(&f.dryRun, "dry-run", false, "print what would change without writing")
	}
}

func enableHint(kind daemon.UnitKind, path string) string {
	switch kind {
	case daemon.UnitLaunchd:
		return fmt.Sprintf("launchctl bootstrap gui/$(id -u) %s && launchctl kickstart -k gui/$(id -u)/%s", path, daemon.LaunchdLabel)
	case daemon.UnitSystemd:
		return "systemctl --user daemon-reload && systemctl --user enable --now " + daemon.SystemdName
	default:
		return ""
	}
}

// newDaemonRestartCmd bounces the supervised daemon so it re-reads config.
//
// The daemon loads its config once, at boot, so `plan set`, `provider set`
// and `vendor-usage enable` all end by telling the operator to restart it.
// None of them could name a command, because there was not one.
func newDaemonRestartCmd(rf *rootFlags) *cobra.Command {
	f := daemonFlags{}
	cmd := &cobra.Command{
		Use:   "restart",
		Short: "Restart the supervised ingestion daemon so it re-reads config",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			kind, _, _, path, err := f.resolve()
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			if _, serr := os.Stat(path); serr != nil {
				if os.IsNotExist(serr) {
					return fmt.Errorf("no unit installed at %s; run `tokenops daemon install`, "+
						"or restart an unsupervised daemon with Ctrl-C and `tokenops start`", path)
				}
				return serr
			}
			if bin := daemon.UnitMissingBinary(kind, path); bin != "" {
				return fmt.Errorf("the unit starts %s, which is no longer there, so a restart would stop the daemon "+
					"and start nothing; run `%s`", bin, versionskew.ReinstallCommand)
			}
			progress := startActivity(cmd.ErrOrStderr(), "Restarting "+daemon.LaunchdLabel)
			if err := restartUnit(kind, path); err != nil {
				progress.failure("Daemon restart failed")
				return err
			}
			warming, err := waitForConfiguredDaemon(cmd.Context(), rf)
			if err != nil {
				progress.failure("Daemon restarted but did not become healthy")
				return err
			}
			if warming {
				progress.success("Daemon restarted; warming up")
			} else {
				progress.success("Daemon restarted and healthy")
			}
			fmt.Fprintf(out, "restarted %s (%s)\n", daemon.LaunchdLabel, kind)
			fmt.Fprintln(out, "it has re-read the config and is answering health checks")
			if warming {
				fmt.Fprintln(out, warmingUpNote)
			}
			return nil
		},
	}
	addDaemonFlags(cmd, &f, false)
	return cmd
}

// daemonStatus is `tokenops daemon status --json`.
type daemonStatus struct {
	Binary     string `json:"binary"`
	Supervisor string `json:"supervisor"`
	OS         string `json:"os"`
	Unit       string `json:"unit"`
	Installed  bool   `json:"installed"`
	// Config is the config file the installed unit's daemon reads.
	Config string `json:"config,omitempty"`
	Logs   string `json:"logs,omitempty"`
}

func daemonStatusOf(kind daemon.UnitKind, bin, path string) daemonStatus {
	st := daemonStatus{Binary: bin, Supervisor: string(kind), OS: runtime.GOOS, Unit: path}
	if _, err := os.Stat(path); err == nil {
		st.Installed = true
		st.Config = daemon.UnitReads(kind, path)
	}
	if home, err := os.UserHomeDir(); err == nil {
		st.Logs = daemon.LogPath(kind, home)
	}
	return st
}
