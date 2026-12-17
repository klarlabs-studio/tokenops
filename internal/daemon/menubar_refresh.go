package daemon

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"

	"go.klarlabs.de/tokenops/internal/infra/menubarapp"
)

// startMenubarRefresh refreshes the installed menu bar app to the one shipped
// beside this binary, and reopens it when the person keeps it in the menu
// bar and it is not running: every daemon start, whether after an upgrade,
// a restart or a reboot, ends with the menu bar as the person left it. It
// runs as a supervised task, off the start-up path, and never fails the
// daemon: a failure is logged and the daemon carries on.
func (s *startup) startMenubarRefresh() {
	if runtime.GOOS != "darwin" {
		return
	}
	s.sup.Go("menubar-refresh", func(ctx context.Context) error {
		refreshMenubarOnStart(ctx, s.logger)
		return nil
	})
}

// refreshMenubarOnStart finds the shipped app beside the running binary and
// the installed copy in ~/Applications, and refreshes the second from the
// first. A shutdown (ctx done) ends it without waiting for the app.
func refreshMenubarOnStart(ctx context.Context, logger *slog.Logger) {
	exe, err := os.Executable()
	if err != nil {
		logger.Warn("menu bar refresh skipped: cannot resolve own executable", "err", err)
		return
	}
	home, err := os.UserHomeDir()
	if err != nil {
		logger.Warn("menu bar refresh skipped: no home directory", "err", err)
		return
	}
	dst := filepath.Join(home, "Applications", menubarapp.AppName)
	refreshMenubarAt(ctx, menubarapp.ShippedBeside(exe), dst, menubarapp.System(ctx), logger)
}

// refreshMenubarAt runs the refresh and logs its outcome. Its result is for
// the caller that wants to know what happened.
func refreshMenubarAt(ctx context.Context, src, dst string, ops menubarapp.Ops, logger *slog.Logger) menubarapp.Result {
	res, err := menubarapp.Refresh(ctx, src, dst, ops)
	switch {
	case err != nil:
		logger.Warn("menu bar app refresh failed; the daemon is unaffected", "app", dst, "reopened_old", res.Relaunched, "err", err)
	case res.Refreshed:
		logger.Info("menu bar app refreshed to this version", "app", dst, "relaunched", res.Relaunched)
	case res.Relaunched:
		logger.Info("menu bar app reopened: it is kept in the menu bar and was not running", "app", dst)
	}
	return res
}
