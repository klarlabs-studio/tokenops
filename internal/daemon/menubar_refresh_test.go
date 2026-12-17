package daemon

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"go.klarlabs.de/tokenops/internal/infra/menubarapp"
)

// The daemon refreshes the installed menu bar app with the same rules as
// `tokenops menubar --refresh`. These tests inject the process operations
// and use temp dirs, so the real ~/Applications and TokenOps.app stay alone.
type menubarFake struct {
	running bool
	quits   int
	copied  int
	opened  int
}

func (f *menubarFake) ops() menubarapp.Ops {
	return menubarapp.Ops{
		Running: func() bool { return f.running },
		Quit:    func() { f.quits++ },
		Replace: func(string, string) error { f.copied++; return nil },
		Open:    func(string) error { f.opened++; return nil },
	}
}

// writeApp writes a minimal bundle at dir/TokenOps.app with the given
// executable bytes.
func writeApp(t *testing.T, dir, exe string) string {
	t.Helper()
	app := filepath.Join(dir, menubarapp.AppName)
	if err := os.MkdirAll(filepath.Join(app, "Contents", "MacOS"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(app, "Contents", "MacOS", "TokenOps"), []byte(exe), 0o755); err != nil {
		t.Fatal(err)
	}
	return app
}

// A daemon start after a plain restart, with the app unchanged, does nothing.
func TestMenubarRefreshAtStartIsNoOpWhenIdentical(t *testing.T) {
	root := t.TempDir()
	shipped := writeApp(t, filepath.Join(root, "shipped"), "same")
	installed := writeApp(t, filepath.Join(root, "Applications"), "same")
	f := &menubarFake{running: true}
	res := refreshMenubarAt(context.Background(), shipped, installed, f.ops(), discardLogger())
	if res.Refreshed || f.quits != 0 || f.copied != 0 || f.opened != 0 {
		t.Fatalf("identical app touched: %+v quits=%d copied=%d opened=%d", res, f.quits, f.copied, f.opened)
	}
}

// An upgrade leaves the installed app behind; the first start on the new
// binary replaces it and reopens it because it was open.
func TestMenubarRefreshAtStartReplacesStaleAppAndReopensIt(t *testing.T) {
	root := t.TempDir()
	shipped := writeApp(t, filepath.Join(root, "shipped"), "new build")
	installed := writeApp(t, filepath.Join(root, "Applications"), "old build")
	f := &menubarFake{running: true}
	res := refreshMenubarAt(context.Background(), shipped, installed, f.ops(), discardLogger())
	if !res.Refreshed || !res.Relaunched || f.copied != 1 || f.opened != 1 {
		t.Fatalf("stale app: %+v copied=%d opened=%d", res, f.copied, f.opened)
	}
}

// Never installed means the daemon does not install it.
func TestMenubarRefreshAtStartNeverInstalls(t *testing.T) {
	root := t.TempDir()
	shipped := writeApp(t, filepath.Join(root, "shipped"), "new build")
	absent := filepath.Join(root, "Applications", menubarapp.AppName)
	f := &menubarFake{running: true}
	res := refreshMenubarAt(context.Background(), shipped, absent, f.ops(), discardLogger())
	if res.Refreshed || f.copied != 0 {
		t.Fatalf("absent app installed: %+v copied=%d", res, f.copied)
	}
	if _, err := os.Stat(absent); !os.IsNotExist(err) {
		t.Error("absent app exists after refresh")
	}
}

// The incident: every upgrade logged relaunched=false and left the menu
// bar empty, because the app was not running when the new daemon started.
// An app the person keeps in the menu bar is reopened on the new version.
func TestMenubarRefreshAtStartReopensAnAppThePersonKeeps(t *testing.T) {
	root := t.TempDir()
	shipped := writeApp(t, filepath.Join(root, "shipped"), "new build")
	installed := writeApp(t, filepath.Join(root, "Applications"), "old build")
	f := &menubarFake{running: false}
	ops := f.ops()
	ops.Wanted = func() bool { return true }
	res := refreshMenubarAt(context.Background(), shipped, installed, ops, discardLogger())
	if !res.Refreshed || !res.Relaunched || f.quits != 0 || f.opened != 1 {
		t.Fatalf("kept app: %+v quits=%d opened=%d", res, f.quits, f.opened)
	}
}

// #1094: a daemon start on a release whose app is already installed (a
// first refresh got there before this one, or a plain restart or reboot)
// still ends with the menu bar as the person left it: an app they keep
// there is reopened, one they quit stays closed. Neither is copied or quit.
func TestMenubarRefreshAtStartBringsBackAnEnabledApp(t *testing.T) {
	tests := []struct {
		name       string
		wanted     bool
		wantOpened int
	}{
		{"enabled", true, 1},
		{"disabled", false, 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			shipped := writeApp(t, filepath.Join(root, "shipped"), "new build")
			installed := writeApp(t, filepath.Join(root, "Applications"), "new build")
			f := &menubarFake{running: false}
			ops := f.ops()
			ops.Wanted = func() bool { return tc.wanted }
			res := refreshMenubarAt(context.Background(), shipped, installed, ops, discardLogger())
			if res.Refreshed || res.Relaunched != (tc.wantOpened > 0) || f.opened != tc.wantOpened || f.copied != 0 || f.quits != 0 {
				t.Fatalf("%+v opened=%d copied=%d quits=%d", res, f.opened, f.copied, f.quits)
			}
		})
	}
}

// An upgrade of an app the person quit installs the new copy and does not
// open it.
func TestMenubarRefreshAtStartLeavesADisabledAppClosedOnUpgrade(t *testing.T) {
	root := t.TempDir()
	shipped := writeApp(t, filepath.Join(root, "shipped"), "new build")
	installed := writeApp(t, filepath.Join(root, "Applications"), "old build")
	f := &menubarFake{running: false}
	ops := f.ops()
	ops.Wanted = func() bool { return false }
	res := refreshMenubarAt(context.Background(), shipped, installed, ops, discardLogger())
	if !res.Refreshed || res.Relaunched || f.copied != 1 || f.opened != 0 {
		t.Fatalf("disabled app: %+v copied=%d opened=%d", res, f.copied, f.opened)
	}
}
