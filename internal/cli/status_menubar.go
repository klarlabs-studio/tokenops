package cli

import (
	"context"
	"runtime"

	"go.klarlabs.de/tokenops/internal/infra/menubarapp"
)

// menubarNotRunningMessage is what status notes when the person keeps the
// menu bar app in the menu bar and it is not running.
const menubarNotRunningMessage = "the menu bar app is enabled but not running, so its plan alerts are not shown; " +
	"`tokenops menubar` opens it (a daemon restart reopens it too)"

// statusMenubar reads the installed menu bar app's state for status.
// Production looks at ~/Applications and this user's app process; tests
// inject a fixed state.
var statusMenubar = func(ctx context.Context) menubarapp.State {
	if runtime.GOOS != "darwin" {
		return menubarapp.State{}
	}
	dst, err := menubarInstalled()
	if err != nil {
		return menubarapp.State{}
	}
	return menubarapp.Inspect(dst, menubarapp.System(ctx))
}

// localMenubarNotes is the status note for this machine's menu bar app.
// It is a note, not a warning: a closed menu bar says nothing about the
// daemon, so it never makes the daemon's status degraded. With --addr the
// status is about a daemon that may be on another machine, and this
// machine's menu bar is not asked about.
func localMenubarNotes(ctx context.Context, addr string) []string {
	if addr != "" {
		return nil
	}
	return menubarNotes(func() menubarapp.State { return statusMenubar(ctx) })
}

// menubarNotes returns the note for a menu bar app that is enabled but not
// running, or nothing. Reading the state never opens or quits the app.
func menubarNotes(inspect func() menubarapp.State) []string {
	if inspect == nil || !inspect().EnabledNotRunning() {
		return nil
	}
	return []string{menubarNotRunningMessage}
}
