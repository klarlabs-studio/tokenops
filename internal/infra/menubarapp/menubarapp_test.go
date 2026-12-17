package menubarapp

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// bundle lays out a minimal app bundle: an Info.plist with the given
// version strings (empty means the key is omitted) and an executable with
// the given content.
func bundle(t *testing.T, root, short, build, exe string) string {
	t.Helper()
	app := filepath.Join(root, AppName)
	if err := os.MkdirAll(filepath.Join(app, "Contents", "MacOS"), 0o755); err != nil {
		t.Fatal(err)
	}
	var plist strings.Builder
	plist.WriteString(`<?xml version="1.0" encoding="UTF-8"?><plist version="1.0"><dict>`)
	if short != "" {
		plist.WriteString("<key>CFBundleShortVersionString</key><string>" + short + "</string>")
	}
	if build != "" {
		plist.WriteString("<key>CFBundleVersion</key><string>" + build + "</string>")
	}
	plist.WriteString(`</dict></plist>`)
	if err := os.WriteFile(filepath.Join(app, "Contents", "Info.plist"), []byte(plist.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(app, "Contents", "MacOS", "TokenOps"), []byte(exe), 0o755); err != nil {
		t.Fatal(err)
	}
	return app
}

func TestDiffersByVersion(t *testing.T) {
	root := t.TempDir()
	shipped := bundle(t, filepath.Join(root, "s"), "0.66.0", "1", "same")
	installed := bundle(t, filepath.Join(root, "i"), "0.65.0", "1", "same")
	got, err := Differs(shipped, installed)
	if err != nil || !got {
		t.Fatalf("different versions: differs=%v err=%v", got, err)
	}
}

// A same-version rebuild (a dev build, or a fix shipped without a bump)
// still has different bytes, so the executable's content decides.
func TestDiffersByExecutableContentWhenVersionsMatch(t *testing.T) {
	root := t.TempDir()
	shipped := bundle(t, filepath.Join(root, "s"), "0.66.0", "1", "new bytes")
	installed := bundle(t, filepath.Join(root, "i"), "0.66.0", "1", "old bytes")
	if got, err := Differs(shipped, installed); err != nil || !got {
		t.Fatalf("same version, different bytes: differs=%v err=%v", got, err)
	}
}

func TestIdenticalBundlesDoNotDiffer(t *testing.T) {
	root := t.TempDir()
	shipped := bundle(t, filepath.Join(root, "s"), "0.66.0", "1", "same")
	installed := bundle(t, filepath.Join(root, "i"), "0.66.0", "1", "same")
	if got, err := Differs(shipped, installed); err != nil || got {
		t.Fatalf("identical bundles: differs=%v err=%v", got, err)
	}
}

// Without version keys the executable alone decides.
func TestDiffersWithoutVersionKeysUsesExecutable(t *testing.T) {
	root := t.TempDir()
	same := bundle(t, filepath.Join(root, "s"), "", "", "same")
	other := bundle(t, filepath.Join(root, "i"), "", "", "same")
	if got, err := Differs(same, other); err != nil || got {
		t.Fatalf("no versions, same bytes: differs=%v err=%v", got, err)
	}
	changed := bundle(t, filepath.Join(root, "c"), "", "", "changed")
	if got, err := Differs(same, changed); err != nil || !got {
		t.Fatalf("no versions, different bytes: differs=%v err=%v", got, err)
	}
}

// An installed copy whose executable is gone is broken; a refresh fixes it.
func TestDiffersWhenInstalledExecutableIsMissing(t *testing.T) {
	root := t.TempDir()
	shipped := bundle(t, filepath.Join(root, "s"), "0.66.0", "1", "x")
	installed := bundle(t, filepath.Join(root, "i"), "0.66.0", "1", "x")
	if err := os.Remove(filepath.Join(installed, "Contents", "MacOS", "TokenOps")); err != nil {
		t.Fatal(err)
	}
	if got, err := Differs(shipped, installed); err != nil || !got {
		t.Fatalf("broken install: differs=%v err=%v", got, err)
	}
}

// fakeOps records what a refresh did instead of touching launchd or the
// real ~/Applications.
type fakeOps struct {
	running bool
	quits   int
	copies  []string
	opened  []string
	copyErr error
}

func (f *fakeOps) ops() Ops {
	return Ops{
		Running: func() bool { return f.running },
		Quit:    func() { f.quits++ },
		Replace: func(src, dst string) error {
			f.copies = append(f.copies, src+" -> "+dst)
			return f.copyErr
		},
		Open: func(dst string) error { f.opened = append(f.opened, dst); return nil },
	}
}

// The incident this guards against: an upgrade left the menu bar app at the
// old version. The refresh replaces it and reopens it because it was open.
func TestRefreshReplacesDifferingAppAndRelaunchesWhenRunning(t *testing.T) {
	root := t.TempDir()
	shipped := bundle(t, filepath.Join(root, "s"), "0.66.0", "1", "new")
	installed := bundle(t, filepath.Join(root, "Applications"), "0.65.0", "1", "old")
	f := &fakeOps{running: true}
	res, err := Refresh(context.Background(), shipped, installed, f.ops())
	if err != nil {
		t.Fatal(err)
	}
	if !res.Refreshed || !res.Relaunched {
		t.Fatalf("result = %+v, want refreshed and relaunched", res)
	}
	if f.quits != 1 || len(f.copies) != 1 || len(f.opened) != 1 || f.opened[0] != installed {
		t.Errorf("quit=%d copies=%v opened=%v", f.quits, f.copies, f.opened)
	}
}

// A refresh of an app that was closed installs the new copy and leaves it
// closed: it must not pop a window open on every upgrade or restart.
func TestRefreshDoesNotLaunchAppThatWasNotRunning(t *testing.T) {
	root := t.TempDir()
	shipped := bundle(t, filepath.Join(root, "s"), "0.66.0", "1", "new")
	installed := bundle(t, filepath.Join(root, "Applications"), "0.65.0", "1", "old")
	f := &fakeOps{running: false}
	res, err := Refresh(context.Background(), shipped, installed, f.ops())
	if err != nil {
		t.Fatal(err)
	}
	if !res.Refreshed || res.Relaunched {
		t.Fatalf("result = %+v, want refreshed and not relaunched", res)
	}
	if f.quits != 0 || len(f.copies) != 1 || len(f.opened) != 0 {
		t.Errorf("quit=%d copies=%v opened=%v", f.quits, f.copies, f.opened)
	}
}

// A plain daemon restart with nothing new shipped must not touch the app:
// no copy, no quit, no relaunch.
func TestRefreshIsNoOpWhenShippedEqualsInstalled(t *testing.T) {
	root := t.TempDir()
	shipped := bundle(t, filepath.Join(root, "s"), "0.66.0", "1", "same")
	installed := bundle(t, filepath.Join(root, "Applications"), "0.66.0", "1", "same")
	f := &fakeOps{running: true}
	res, err := Refresh(context.Background(), shipped, installed, f.ops())
	if err != nil {
		t.Fatal(err)
	}
	if res.Refreshed || res.Relaunched || f.quits != 0 || len(f.copies) != 0 || len(f.opened) != 0 {
		t.Fatalf("equal app was touched: result=%+v quit=%d copies=%v opened=%v", res, f.quits, f.copies, f.opened)
	}
}

// Never installed: a daemon start must not install an app nobody asked for.
func TestRefreshNeverInstallsAnAbsentApp(t *testing.T) {
	root := t.TempDir()
	shipped := bundle(t, filepath.Join(root, "s"), "0.66.0", "1", "new")
	absent := filepath.Join(root, "Applications", AppName)
	f := &fakeOps{running: true}
	res, err := Refresh(context.Background(), shipped, absent, f.ops())
	if err != nil {
		t.Fatal(err)
	}
	if res.Refreshed || len(f.copies) != 0 || len(f.opened) != 0 {
		t.Fatalf("absent app was installed: result=%+v copies=%v", res, f.copies)
	}
	if _, err := os.Stat(absent); !os.IsNotExist(err) {
		t.Error("absent app now exists on disk")
	}
}

// No shipped bundle beside the binary (a source build) changes nothing.
func TestRefreshWithoutShippedBundleIsNoOp(t *testing.T) {
	root := t.TempDir()
	installed := bundle(t, filepath.Join(root, "Applications"), "0.65.0", "1", "old")
	f := &fakeOps{running: true}
	res, err := Refresh(context.Background(), "", installed, f.ops())
	if err != nil || res.Refreshed || len(f.copies) != 0 {
		t.Fatalf("no shipped app: result=%+v err=%v copies=%v", res, err, f.copies)
	}
}

// A failed copy is reported and never claims a refresh. The app the
// refresh quit is reopened when its old copy is still in place, so a failed
// upgrade does not leave the menu bar empty; the daemon keeps running.
func TestRefreshCopyFailureReopensTheOldAppAndIsReported(t *testing.T) {
	root := t.TempDir()
	shipped := bundle(t, filepath.Join(root, "s"), "0.66.0", "1", "new")
	installed := bundle(t, filepath.Join(root, "Applications"), "0.65.0", "1", "old")
	f := &fakeOps{running: true, copyErr: os.ErrPermission}
	res, err := Refresh(context.Background(), shipped, installed, f.ops())
	if err == nil {
		t.Fatal("copy failure not reported")
	}
	if res.Refreshed || !res.Relaunched || len(f.opened) != 1 || f.opened[0] != installed {
		t.Errorf("after failed copy: result=%+v opened=%v, want the old app reopened", res, f.opened)
	}
}

// When the failed copy took the old app with it, there is nothing to reopen.
func TestRefreshCopyFailureWithAppGoneOpensNothing(t *testing.T) {
	root := t.TempDir()
	shipped := bundle(t, filepath.Join(root, "s"), "0.66.0", "1", "new")
	installed := bundle(t, filepath.Join(root, "Applications"), "0.65.0", "1", "old")
	f := &fakeOps{running: true}
	ops := f.ops()
	ops.Replace = func(src, dst string) error {
		_ = os.RemoveAll(dst)
		return os.ErrPermission
	}
	res, err := Refresh(context.Background(), shipped, installed, ops)
	if err == nil || res.Refreshed || res.Relaunched || len(f.opened) != 0 {
		t.Errorf("result=%+v err=%v opened=%v, want error and nothing opened", res, err, f.opened)
	}
}

func TestShippedBesideResolvesSymlinkedBinary(t *testing.T) {
	root := t.TempDir()
	caskDir := filepath.Join(root, "Caskroom", "tokenops", "0.66.0")
	bundle(t, caskDir, "0.66.0", "1", "x")
	bin := filepath.Join(caskDir, "tokenops")
	if err := os.WriteFile(bin, []byte("bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "bin", "tokenops")
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(bin, link); err != nil {
		t.Fatal(err)
	}
	got := ShippedBeside(link)
	if got == "" || filepath.Base(got) != AppName {
		t.Fatalf("ShippedBeside(%s) = %q", link, got)
	}
	if ShippedBeside(filepath.Join(root, "nowhere", "tokenops")) != "" {
		t.Error("a binary with no bundle beside it reported one")
	}
}

// writeIntent writes the app's preferences file with the given JSON.
func writeIntent(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "TokenOps", "menubar.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// The app records whether the person keeps it in the menu bar; the daemon
// reads that back. Only an explicit yes counts: a missing, unreadable or
// older file (no such keys) is not a request to open anything.
func TestWantedReadsTheAppsIntent(t *testing.T) {
	tests := []struct {
		name string
		body string
		want bool
	}{
		{"left open", `{"open":true}`, true},
		{"quit from its menu", `{"open":false}`, false},
		// Quit is the person's word: Launch at Login only asks macOS to
		// start the app at the next login, never a daemon to reopen it
		// (#1094; #1026 had counted it as kept).
		{"quit, but launch at login on", `{"open":false,"launch_at_login":true}`, false},
		{"open, launch at login off", `{"open":true,"launch_at_login":false}`, true},
		{"launch at login on, open unknown (an older app)", `{"launch_at_login":true}`, true},
		{"an older app that records neither", `{"ring":"anthropic"}`, false},
		{"garbage", `not json`, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := Wanted(writeIntent(t, tc.body)); got != tc.want {
				t.Errorf("Wanted = %v, want %v", got, tc.want)
			}
		})
	}
	if Wanted(filepath.Join(t.TempDir(), "absent.json")) {
		t.Error("a missing file asked for the app")
	}
}

// The incident: after an upgrade the app was gone from the menu bar,
// because a refresh reopened it only when it happened to be running at the
// moment the new daemon started. Whether the person keeps it in the menu
// bar decides as well, so an app that was not running then (it had exited,
// or macOS had not started it after a reboot) comes back on the new version.
func TestRefreshReopensWhatThePersonKeepsInTheMenuBar(t *testing.T) {
	tests := []struct {
		name         string
		running      bool
		wanted       bool
		wantQuit     int
		wantOpened   int
		wantReopened bool
	}{
		{"running and wanted", true, true, 1, 1, true},
		{"running, intent unknown", true, false, 1, 1, true},
		{"not running but kept in the menu bar", false, true, 0, 1, true},
		{"not running and quit by the person", false, false, 0, 0, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			shipped := bundle(t, filepath.Join(root, "s"), "0.67.0", "1", "new")
			installed := bundle(t, filepath.Join(root, "Applications"), "0.66.0", "1", "old")
			f := &fakeOps{running: tc.running}
			ops := f.ops()
			ops.Wanted = func() bool { return tc.wanted }
			res, err := Refresh(context.Background(), shipped, installed, ops)
			if err != nil {
				t.Fatal(err)
			}
			if !res.Refreshed || res.Relaunched != tc.wantReopened || f.quits != tc.wantQuit || len(f.opened) != tc.wantOpened {
				t.Errorf("result=%+v quits=%d opened=%v", res, f.quits, f.opened)
			}
		})
	}
}

// `tokenops menubar` always ends with the app open: it installs or
// replaces the copy only when that is needed, never quits an app that is
// already the shipped one, and opens it when it is not running.
func TestInstallEndsWithTheAppOpen(t *testing.T) {
	tests := []struct {
		name          string
		installed     string // "" means not installed
		shipped       bool
		running       bool
		wantCopies    int
		wantQuits     int
		wantOpened    int
		wantRefreshed bool
	}{
		{"first install", "", true, false, 1, 0, 1, true},
		{"installed, current, not running", "new", true, false, 0, 0, 1, false},
		{"installed, current, running", "new", true, true, 0, 0, 0, false},
		{"installed, stale, running", "old", true, true, 1, 1, 1, true},
		{"installed, stale, not running", "old", true, false, 1, 0, 1, true},
		{"installed, nothing shipped (source build), not running", "old", false, false, 0, 0, 1, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			src := ""
			if tc.shipped {
				src = bundle(t, filepath.Join(root, "s"), "0.67.0", "1", "new")
			}
			dst := filepath.Join(root, "Applications", AppName)
			if tc.installed != "" {
				v := "0.67.0"
				if tc.installed == "old" {
					v = "0.66.0"
				}
				dst = bundle(t, filepath.Join(root, "Applications"), v, "1", tc.installed)
			}
			f := &fakeOps{running: tc.running}
			ops := f.ops()
			// A quit stops the app; an open starts it.
			ops.Quit = func() { f.quits++; f.running = false }
			ops.Open = func(p string) error { f.opened = append(f.opened, p); f.running = true; return nil }
			res, err := Install(src, dst, ops)
			if err != nil {
				t.Fatal(err)
			}
			if len(f.copies) != tc.wantCopies || f.quits != tc.wantQuits || len(f.opened) != tc.wantOpened || res.Refreshed != tc.wantRefreshed {
				t.Errorf("result=%+v copies=%v quits=%d opened=%v", res, f.copies, f.quits, f.opened)
			}
			if !f.running {
				t.Error("the app is not open at the end")
			}
		})
	}
}

func TestInstallWithoutAnyAppSaysWhereItComesFrom(t *testing.T) {
	f := &fakeOps{}
	_, err := Install("", filepath.Join(t.TempDir(), AppName), f.ops())
	if !errors.Is(err, ErrNotShipped) {
		t.Fatalf("err = %v, want ErrNotShipped", err)
	}
}

// An open is confirmed: `open` can return before the app is up, or hand
// the request to an instance that is still exiting. The launch waits for
// the process and asks once more before it reports failure.
func TestLaunchConfirmsTheAppRuns(t *testing.T) {
	tests := []struct {
		name      string
		upAfter   int // the app is seen running from this check on; -1 never
		openErr   error
		wantOpens int
		wantErr   bool
	}{
		{"up at once", 0, nil, 1, false},
		{"up after a few checks", 3, nil, 1, false},
		{"first open lost, second works", launchChecks + 1, nil, 2, false},
		{"never starts", -1, nil, 2, true},
		{"open fails", -1, os.ErrPermission, 1, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			opens, checks := 0, 0
			err := launch(
				func() error { opens++; return tc.openErr },
				func() bool { checks++; return tc.upAfter >= 0 && checks > tc.upAfter },
				func(time.Duration) bool { return true },
			)
			if (err != nil) != tc.wantErr || opens != tc.wantOpens {
				t.Errorf("err=%v opens=%d", err, opens)
			}
		})
	}
}

// A quit waits for the process to be gone, so a reopen right after it is
// not handed to the exiting instance; one that ignores the request is
// stopped hard.
func TestStopWaitsForTheAppToExit(t *testing.T) {
	tests := []struct {
		name      string
		goneAfter int // checks until gone; -1 only after the hard stop
		wantHard  bool
	}{
		{"exits at once", 0, false},
		{"exits after a moment", 4, false},
		{"ignores the request", -1, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			checks, hard := 0, false
			stop(
				func(force bool) { hard = hard || force },
				func() bool {
					checks++
					if hard {
						return false
					}
					return tc.goneAfter < 0 || checks <= tc.goneAfter
				},
				func(time.Duration) bool { return true },
			)
			if hard != tc.wantHard {
				t.Errorf("hard stop = %v, want %v", hard, tc.wantHard)
			}
		})
	}
}

// #1094: after an upgrade the menu bar stayed empty although the person
// kept the app there. The installed copy was already the new one (another
// refresh got there first), so the daemon's start-up refresh returned
// without looking at the app at all. Every start now ends with the app the
// person keeps in the menu bar running, and leaves one they quit closed,
// whether or not the copy changed. Nothing is copied or quit for a copy
// that is already current.
func TestRefreshOfCurrentAppEnsuresWhatThePersonKeepsIsRunning(t *testing.T) {
	tests := []struct {
		name         string
		running      bool
		wanted       bool
		wantOpened   int
		wantReopened bool
	}{
		{"enabled, not running: reopened", false, true, 1, true},
		{"disabled, not running: stays closed", false, false, 0, false},
		{"enabled, running: left alone", true, true, 0, false},
		{"disabled, running: left alone", true, false, 0, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			shipped := bundle(t, filepath.Join(root, "s"), "0.67.0", "1", "same")
			installed := bundle(t, filepath.Join(root, "Applications"), "0.67.0", "1", "same")
			f := &fakeOps{running: tc.running}
			ops := f.ops()
			ops.Wanted = func() bool { return tc.wanted }
			res, err := Refresh(context.Background(), shipped, installed, ops)
			if err != nil {
				t.Fatal(err)
			}
			if res.Refreshed || res.Relaunched != tc.wantReopened || f.quits != 0 || len(f.copies) != 0 || len(f.opened) != tc.wantOpened {
				t.Errorf("result=%+v quits=%d copies=%v opened=%v", res, f.quits, f.copies, f.opened)
			}
			if tc.wantOpened > 0 && f.opened[0] != installed {
				t.Errorf("opened %v, want the installed app %s", f.opened, installed)
			}
		})
	}
}

// A reopen that fails is reported, so the daemon logs it.
func TestRefreshOfCurrentAppReportsAFailedReopen(t *testing.T) {
	root := t.TempDir()
	shipped := bundle(t, filepath.Join(root, "s"), "0.67.0", "1", "same")
	installed := bundle(t, filepath.Join(root, "Applications"), "0.67.0", "1", "same")
	f := &fakeOps{}
	ops := f.ops()
	ops.Wanted = func() bool { return true }
	ops.Open = func(string) error { return errNotStarted }
	res, err := Refresh(context.Background(), shipped, installed, ops)
	if !errors.Is(err, errNotStarted) || res.Relaunched {
		t.Fatalf("result=%+v err=%v, want the failed open reported", res, err)
	}
}

// A source build ships no app beside its binary: its daemon, and every
// test that starts one, never opens the installed app.
func TestRefreshWithoutShippedBundleNeverOpensTheApp(t *testing.T) {
	root := t.TempDir()
	installed := bundle(t, filepath.Join(root, "Applications"), "0.67.0", "1", "same")
	f := &fakeOps{running: false}
	ops := f.ops()
	ops.Wanted = func() bool { return true }
	res, err := Refresh(context.Background(), "", installed, ops)
	if err != nil || res.Relaunched || len(f.opened) != 0 {
		t.Fatalf("source build opened the app: result=%+v err=%v opened=%v", res, err, f.opened)
	}
}

// Status reads the app's state without acting on it, and only says
// "enabled but not running" for an installed app the person keeps in the
// menu bar.
func TestInspectReportsEnabledButNotRunning(t *testing.T) {
	tests := []struct {
		name      string
		installed bool
		running   bool
		wanted    bool
		want      bool
	}{
		{"enabled, not running", true, false, true, true},
		{"enabled, running", true, true, true, false},
		{"disabled, not running", true, false, false, false},
		{"not installed, intent left behind", false, false, true, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			dst := filepath.Join(root, "Applications", AppName)
			if tc.installed {
				dst = bundle(t, filepath.Join(root, "Applications"), "0.67.0", "1", "x")
			}
			asked := false
			ops := Ops{
				Running: func() bool { asked = true; return tc.running },
				Wanted:  func() bool { asked = true; return tc.wanted },
				Quit:    func() { t.Error("inspect quit the app") },
				Replace: func(string, string) error { t.Error("inspect copied the app"); return nil },
				Open:    func(string) error { t.Error("inspect opened the app"); return nil },
			}
			st := Inspect(dst, ops)
			if st.EnabledNotRunning() != tc.want {
				t.Errorf("state=%+v EnabledNotRunning=%v, want %v", st, st.EnabledNotRunning(), tc.want)
			}
			if !tc.installed && asked {
				t.Error("asked about an app that is not installed")
			}
		})
	}
}

// The review's case for #1094: an app quit with Launch at Login on was
// reopened on every daemon start and reported as enabled but not running
// for ever. The real preferences file decides, through the real Wanted,
// for a current copy (restart), a stale copy (upgrade) and status.
func TestRecordedIntentDecidesRestartUpgradeAndStatus(t *testing.T) {
	tests := []struct {
		name string
		body string // "" writes no preferences file
		want bool
	}{
		{"open", `{"ring":"anthropic","open":true}`, true},
		{"open, launch at login on", `{"open":true,"launch_at_login":true}`, true},
		{"quit", `{"open":false}`, false},
		{"quit, launch at login on", `{"open":false,"launch_at_login":true}`, false},
		{"older app, launch at login on", `{"launch_at_login":true}`, true},
		{"older app, neither recorded", `{"ring":"anthropic"}`, false},
		{"no preferences", "", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			intentPath := filepath.Join(t.TempDir(), "absent.json")
			if tc.body != "" {
				intentPath = writeIntent(t, tc.body)
			}
			for _, copyState := range []string{"current", "stale"} {
				root := t.TempDir()
				shipped := bundle(t, filepath.Join(root, "s"), "0.67.0", "1", "new")
				installedBytes, installedVersion := "new", "0.67.0"
				if copyState == "stale" {
					installedBytes, installedVersion = "old", "0.66.0"
				}
				installed := bundle(t, filepath.Join(root, "Applications"), installedVersion, "1", installedBytes)
				f := &fakeOps{running: false}
				ops := f.ops()
				ops.Wanted = func() bool { return Wanted(intentPath) }
				res, err := Refresh(context.Background(), shipped, installed, ops)
				if err != nil {
					t.Fatal(err)
				}
				if res.Relaunched != tc.want || (len(f.opened) == 1) != tc.want {
					t.Errorf("%s copy: result=%+v opened=%v, want reopened %v", copyState, res, f.opened, tc.want)
				}
				if st := Inspect(installed, ops); st.EnabledNotRunning() != tc.want {
					t.Errorf("%s copy: Inspect=%+v, want enabled-not-running %v", copyState, st, tc.want)
				}
			}
		})
	}
}

// A daemon shutting down is not held by a refresh: a done context stops
// it before it quits, copies or opens anything.
func TestRefreshStopsWhenTheContextIsDone(t *testing.T) {
	for _, copyState := range []string{"current", "stale"} {
		t.Run(copyState, func(t *testing.T) {
			root := t.TempDir()
			shipped := bundle(t, filepath.Join(root, "s"), "0.67.0", "1", "new")
			v, b := "0.67.0", "new"
			if copyState == "stale" {
				v, b = "0.66.0", "old"
			}
			installed := bundle(t, filepath.Join(root, "Applications"), v, "1", b)
			f := &fakeOps{running: false}
			ops := f.ops()
			ops.Wanted = func() bool { return true }
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			res, err := Refresh(ctx, shipped, installed, ops)
			if !errors.Is(err, context.Canceled) || res.Relaunched || len(f.opened) != 0 || len(f.copies) != 0 || f.quits != 0 {
				t.Errorf("result=%+v err=%v opened=%v copies=%v quits=%d", res, err, f.opened, f.copies, f.quits)
			}
		})
	}
}

// A launch or a stop whose wait is cut short returns at once instead of
// polling for its full ten seconds.
func TestLaunchAndStopEndWhenTheWaitIsCut(t *testing.T) {
	checks := 0
	err := launch(func() error { return nil }, func() bool { checks++; return false }, func(time.Duration) bool { return false })
	if !errors.Is(err, errCancelled) || checks != 1 {
		t.Errorf("launch: err=%v checks=%d, want errCancelled after one check", err, checks)
	}
	kills, checks := 0, 0
	stop(func(bool) { kills++ }, func() bool { checks++; return true }, func(time.Duration) bool { return false })
	if kills != 1 || checks != 1 {
		t.Errorf("stop: kills=%d checks=%d, want one ask and one check", kills, checks)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	start := time.Now()
	if waitFor(ctx)(time.Hour) || time.Since(start) > time.Second {
		t.Error("waitFor did not end with its context")
	}
	if !waitFor(context.Background())(time.Millisecond) {
		t.Error("waitFor reported a full wait as cut")
	}
}

// pgrep and pkill look only at this user's processes: another account's
// TokenOps on the same Mac is never found or stopped.
func TestProcessLookupsAreScopedToTheUser(t *testing.T) {
	for name, args := range map[string][]string{
		"pgrep":      pgrepArgs(501),
		"pkill":      pkillArgs(501, false),
		"pkill hard": pkillArgs(501, true),
	} {
		joined := strings.Join(args, " ")
		if !strings.Contains(joined, "-U 501 -f "+ProcessPattern) {
			t.Errorf("%s args %q are not scoped to uid 501", name, joined)
		}
	}
	if pkillArgs(501, true)[0] != "-KILL" || pkillArgs(501, false)[0] == "-KILL" {
		t.Error("force decides -KILL")
	}
}
