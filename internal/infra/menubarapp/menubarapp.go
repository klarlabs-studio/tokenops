// Package menubarapp keeps the installed menu bar app in step with the one
// shipped beside the tokenops binary.
//
// The app ships with the Homebrew install on macOS. `tokenops menubar`
// copies it to ~/Applications, a path that stays put across upgrades, and
// the running daemon refreshes that copy when it starts on a new binary.
// The copy and the relaunch are injected through Ops so the decision can be
// tested without touching the real app or its process.
package menubarapp

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// AppName is the bundle's name.
const AppName = "TokenOps.app"

// ProcessPattern matches the running app's command line for pgrep -f and
// pkill -f (an extended regex): the bundle's own binary only. The bundle
// also holds the presence helper (Contents/MacOS/tokenops-presence), which
// a refresh must never kill: it may be holding the person's Touch ID dialog
// for an approval.
const ProcessPattern = AppName + "/Contents/MacOS/TokenOps( |$)"

// Result says what a refresh or an install did.
type Result struct {
	// Refreshed reports that the installed copy was replaced.
	Refreshed bool
	// Relaunched reports that the app was opened: it was running, or the
	// person keeps it in the menu bar.
	Relaunched bool
}

// ErrNotShipped is an install with no app beside the binary and none
// installed.
var ErrNotShipped = errors.New("the menu bar app is not beside this binary: it ships with the Homebrew install (brew install --cask klarlabs-studio/tap/tokenops); from a source checkout, run `make menubar`")

// Ops are the side effects a refresh needs. System provides the real ones.
type Ops struct {
	Running func() bool
	// Wanted reports that the person keeps the app in the menu bar (see
	// Wanted). Nil is no.
	Wanted  func() bool
	Quit    func()
	Replace func(src, dst string) error
	Open    func(dst string) error
}

// System returns the operations that act on the real app: pgrep, pkill,
// ditto, and open. A quit waits for the app to exit and an open waits for
// it to run, so a reopen right after a quit is not lost. Both waits end
// when ctx is done, so a daemon shutting down is not held by them. Only
// this user's app is looked for or stopped: another account's TokenOps on
// the same Mac is never touched.
func System(ctx context.Context) Ops {
	uid := os.Getuid()
	wait := waitFor(ctx)
	running := func() bool { return exec.CommandContext(ctx, "pgrep", pgrepArgs(uid)...).Run() == nil }
	return Ops{
		Running: running,
		Wanted:  func() bool { return Wanted(IntentPath()) },
		Quit: func() {
			stop(func(force bool) {
				_ = exec.CommandContext(ctx, "pkill", pkillArgs(uid, force)...).Run()
			}, running, wait)
		},
		Replace: copyApp,
		Open: func(dst string) error {
			return launch(func() error { return exec.CommandContext(ctx, "open", dst).Run() }, running, wait)
		},
	}
}

// pgrepArgs finds the app's own process among this user's processes.
func pgrepArgs(uid int) []string {
	return []string{"-U", strconv.Itoa(uid), "-f", ProcessPattern}
}

// pkillArgs stops the app's own process among this user's processes;
// force stops it hard.
func pkillArgs(uid int, force bool) []string {
	args := []string{"-U", strconv.Itoa(uid), "-f", ProcessPattern}
	if force {
		args = append([]string{"-KILL"}, args...)
	}
	return args
}

// waitFor sleeps for d, or less when ctx is done first; it reports
// whether the wait ran its course.
func waitFor(ctx context.Context) func(time.Duration) bool {
	return func(d time.Duration) bool {
		t := time.NewTimer(d)
		defer t.Stop()
		select {
		case <-ctx.Done():
			return false
		case <-t.C:
			return true
		}
	}
}

// launchChecks and launchEvery bound how long an open waits for the app
// to run, per attempt: five seconds.
const (
	launchChecks = 20
	launchEvery  = 250 * time.Millisecond
)

// errNotStarted is an open that never showed the app running.
var errNotStarted = errors.New("the app did not start")

// launch opens the app and waits until it runs. `open` returns once
// Launch Services took the request, which it may hand to an instance that
// is still exiting; so an app not seen running is opened once more before
// the launch fails.
// A wait that is cut short (the caller is shutting down) ends the launch
// with errCancelled.
func launch(open func() error, running func() bool, wait func(time.Duration) bool) error {
	for attempt := 0; attempt < 2; attempt++ {
		if err := open(); err != nil {
			return err
		}
		for range launchChecks {
			if running() {
				return nil
			}
			if !wait(launchEvery) {
				return errCancelled
			}
		}
	}
	return errNotStarted
}

// errCancelled is a launch or a stop cut short by its caller.
var errCancelled = errors.New("cancelled before the app was seen running")

// stop asks the app to exit and waits until it has; one still running
// after launchChecks is stopped hard. kill(false) asks, kill(true) forces.
// A wait cut short ends the stop where it is.
func stop(kill func(force bool), running func() bool, wait func(time.Duration) bool) {
	for _, force := range []bool{false, true} {
		kill(force)
		for range launchChecks {
			if !running() {
				return
			}
			if !wait(launchEvery) {
				return
			}
		}
	}
}

// intent is what the app records of the person's choice in its
// preferences file (apps/menubar, settings).
type intent struct {
	// Open is true while the app runs and false once the person quit it
	// from its menu.
	Open *bool `json:"open"`
	// LaunchAtLogin mirrors the app's Launch at Login item.
	LaunchAtLogin bool `json:"launch_at_login"`
}

// IntentPath is the app's preferences file; empty when there is no
// config directory.
func IntentPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "TokenOps", "menubar.json")
}

// Wanted reports whether the app's preferences at path say the person
// keeps it in the menu bar. What the app recorded of its own state decides
// whenever it recorded it: open (it ran and they did not quit it) is yes,
// and quit is no even with Launch at Login on, which only asks macOS to
// start it at the next login. Only an app that predates that record falls
// back to Launch at Login. A missing or unreadable file, or one that
// records neither, is no.
func Wanted(path string) bool {
	if path == "" {
		return false
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	var in intent
	if json.Unmarshal(b, &in) != nil {
		return false
	}
	if in.Open != nil {
		return *in.Open
	}
	return in.LaunchAtLogin
}

// ShippedBeside is the app beside the binary at exe, following symlinks:
// Homebrew puts a link on PATH into the versioned Caskroom directory that
// holds the app. Empty when there is none.
func ShippedBeside(exe string) string {
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		exe = real
	}
	app := filepath.Join(filepath.Dir(exe), AppName)
	if st, err := os.Stat(app); err == nil && st.IsDir() {
		return app
	}
	return ""
}

// Refresh replaces the installed app at dst with the shipped one at src
// when they differ, and ends with the app running when the person keeps it
// in the menu bar. It never installs an app that is not already there.
// It reopens dst when it was running, or when the person keeps it in the
// menu bar: a refresh runs when the new daemon starts, and by then the app
// may not be running for reasons that are not the person's choice (it
// exited, an upgrade stopped it, or macOS did not start it after a
// restart). That holds when the installed copy is already current too:
// another refresh may have replaced it first, or the daemon restarted
// with nothing new shipped, and the app is still gone from the menu bar.
// An app the person quit stays closed. Nothing shipped, or nothing
// installed, is a no-op, not an error. A done ctx stops the refresh before
// its next step and is returned.
func Refresh(ctx context.Context, src, dst string, ops Ops) (Result, error) {
	if src == "" {
		return Result{}, nil
	}
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	if _, err := os.Stat(dst); err != nil {
		return Result{}, nil
	}
	differs, err := Differs(src, dst)
	if err != nil {
		return Result{}, err
	}
	if !differs {
		return ensureOpen(ctx, dst, ops)
	}
	running := ops.Running()
	reopen := running || wanted(ops)
	if running {
		ops.Quit()
	}
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	if err := ops.Replace(src, dst); err != nil {
		err = fmt.Errorf("install %s: %w", dst, err)
		// The copy goes to a temporary bundle first, so the old app is
		// usually still in place: reopen it rather than leave the menu
		// bar empty.
		if !reopen {
			return Result{}, err
		}
		if _, statErr := os.Stat(dst); statErr != nil {
			return Result{}, err
		}
		if openErr := ops.Open(dst); openErr != nil {
			return Result{}, errors.Join(err, fmt.Errorf("reopen %s: %w", dst, openErr))
		}
		return Result{Relaunched: true}, err
	}
	res := Result{Refreshed: true}
	if !reopen {
		return res, nil
	}
	if err := ops.Open(dst); err != nil {
		return res, fmt.Errorf("open %s: %w", dst, err)
	}
	res.Relaunched = true
	return res, nil
}

// ensureOpen opens the current app at dst when the person keeps it in the
// menu bar and it is not running. A running app is left as it is.
func ensureOpen(ctx context.Context, dst string, ops Ops) (Result, error) {
	if ops.Running() || !wanted(ops) {
		return Result{}, nil
	}
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	if err := ops.Open(dst); err != nil {
		return Result{}, fmt.Errorf("open %s: %w", dst, err)
	}
	return Result{Relaunched: true}, nil
}

// wanted is ops.Wanted, with nil read as no.
func wanted(ops Ops) bool { return ops.Wanted != nil && ops.Wanted() }

// State is what status reports of the installed app.
type State struct {
	// Installed is an app at the installed path.
	Installed bool `json:"installed"`
	// Enabled is the person keeping it in the menu bar (see Wanted).
	Enabled bool `json:"enabled"`
	// Running is the app's own process running.
	Running bool `json:"running"`
}

// EnabledNotRunning is an installed app the person keeps in the menu bar
// that is not running: the menu bar is empty although they asked for it.
func (s State) EnabledNotRunning() bool { return s.Installed && s.Enabled && !s.Running }

// Inspect reads the state of the app installed at dst. It only looks: it
// never opens, quits or copies anything. An app that is not installed is
// not asked about further.
func Inspect(dst string, ops Ops) State {
	if dst == "" {
		return State{}
	}
	if st, err := os.Stat(dst); err != nil || !st.IsDir() {
		return State{}
	}
	return State{Installed: true, Enabled: wanted(ops), Running: ops.Running()}
}

// Install is `tokenops menubar`: it puts the shipped app at dst when dst
// is missing or differs, and ends with the app running. An app that is
// already the shipped one is not quit; one already running is left as it
// is. With nothing shipped (a source build) the installed copy is opened;
// with nothing shipped and nothing installed it returns ErrNotShipped.
func Install(src, dst string, ops Ops) (Result, error) {
	_, statErr := os.Stat(dst)
	installed := statErr == nil
	if src == "" && !installed {
		return Result{}, ErrNotShipped
	}
	var res Result
	if src != "" {
		differs := true
		if installed {
			d, err := Differs(src, dst)
			if err != nil {
				return Result{}, err
			}
			differs = d
		}
		if differs {
			if ops.Running() {
				ops.Quit()
			}
			if err := ops.Replace(src, dst); err != nil {
				return Result{}, fmt.Errorf("install %s: %w", dst, err)
			}
			res.Refreshed = true
		}
	}
	if !res.Refreshed && ops.Running() {
		return res, nil
	}
	if err := ops.Open(dst); err != nil {
		return res, fmt.Errorf("open %s: %w", dst, err)
	}
	res.Relaunched = true
	return res, nil
}

// Differs reports whether the installed app is not the shipped one. The
// bundle version decides when both carry one. The executable's bytes decide
// too: a same-version rebuild is still a different program. An installed
// copy with no executable is broken, so it differs.
func Differs(shipped, installed string) (bool, error) {
	if bundleVersion(shipped) != bundleVersion(installed) {
		return true, nil
	}
	want, err := fileDigest(executable(shipped))
	if err != nil {
		return false, fmt.Errorf("shipped app: %w", err)
	}
	have, err := fileDigest(executable(installed))
	if err != nil {
		return true, nil
	}
	return want != have, nil
}

func executable(app string) string {
	return filepath.Join(app, "Contents", "MacOS", "TokenOps")
}

// bundleVersion is the short version and build number from the app's
// Info.plist, or "" when there is no readable plist.
func bundleVersion(app string) string {
	f, err := os.Open(filepath.Join(app, "Contents", "Info.plist"))
	if err != nil {
		return ""
	}
	defer func() { _ = f.Close() }()
	keys := plistStrings(f)
	return keys["CFBundleShortVersionString"] + "/" + keys["CFBundleVersion"]
}

// plistStrings reads the top-level string values of an XML property list.
func plistStrings(r io.Reader) map[string]string {
	out := map[string]string{}
	dec := xml.NewDecoder(r)
	var key string
	for {
		tok, err := dec.Token()
		if err != nil {
			return out
		}
		start, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		var text string
		switch start.Name.Local {
		case "key":
			if dec.DecodeElement(&key, &start) != nil {
				return out
			}
		case "string":
			if dec.DecodeElement(&text, &start) != nil {
				return out
			}
			if key != "" {
				out[key] = strings.TrimSpace(text)
				key = ""
			}
		}
	}
}

func fileDigest(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// copyApp replaces dst with a copy of the bundle src. ditto keeps the
// bundle's modes, symlinks and signature intact.
func copyApp(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	tmp := dst + ".new"
	_ = os.RemoveAll(tmp)
	if out, err := exec.Command("ditto", src, tmp).CombinedOutput(); err != nil {
		return fmt.Errorf("%v: %s", err, out)
	}
	_ = exec.Command("xattr", "-dr", "com.apple.quarantine", tmp).Run()
	if err := os.RemoveAll(dst); err != nil {
		return err
	}
	return os.Rename(tmp, dst)
}
