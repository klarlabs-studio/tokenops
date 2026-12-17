package cli

import (
	"runtime"

	"go.klarlabs.de/tokenops/internal/infra/menubarapp"
)

// menubarNotRunningMessage is what status shows when the person keeps the
// menu bar app in the menu bar and it is not running.
const menubarNotRunningMessage = "the menu bar app is enabled but not running, so its plan alerts are not shown; " +
	"`tokenops menubar` opens it (a daemon restart reopens it too)"

// statusMenubar reads the installed menu bar app's state for status.
// Production looks at ~/Applications and the app's own process; tests
// inject a fixed state.
var statusMenubar = func() menubarapp.State {
	if runtime.GOOS != "darwin" {
		return menubarapp.State{}
	}
	dst, err := menubarInstalled()
	if err != nil {
		return menubarapp.State{}
	}
	return menubarapp.Inspect(dst, menubarapp.System())
}

// menubarWarnings returns the status warning for a menu bar app that is
// enabled but not running, or nothing. Reading the state never opens or
// quits the app.
func menubarWarnings(inspect func() menubarapp.State) []string {
	if inspect == nil || !inspect().EnabledNotRunning() {
		return nil
	}
	return []string{menubarNotRunningMessage}
}
