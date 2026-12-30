//go:build unix

package daemon

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// Reading a named pipe waits for a writer; a unit path that is one says
// nothing.
func TestUnitMissingBinaryDoesNotWaitOnAPipe(t *testing.T) {
	path := filepath.Join(t.TempDir(), "unit")
	if err := syscall.Mkfifo(path, 0o600); err != nil {
		t.Skip(err)
	}
	done := make(chan string, 1)
	go func() { done <- UnitMissingBinary(UnitSystemd, path) }()
	select {
	case got := <-done:
		if got != "" {
			t.Errorf("UnitMissingBinary = %q", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("waits on the pipe")
	}
}

// A drop-in may name another command, and a unit is a small file.
func TestUnitMissingBinaryIsSilentWhenItCannotTell(t *testing.T) {
	unit := "[Service]\nExecStart=/gone/tokenops start\n"
	write := func(t *testing.T, path, body string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	plain := filepath.Join(t.TempDir(), "tokenops.service")
	write(t, plain, unit)
	if got := UnitMissingBinary(UnitSystemd, plain); got != "/gone/tokenops" {
		t.Fatalf("UnitMissingBinary = %q", got)
	}
	overridden := filepath.Join(t.TempDir(), "tokenops.service")
	write(t, overridden, unit)
	write(t, overridden+".d/override.conf", "[Service]\nExecStart =\nExecStart = /opt/tokenops start\n")
	// The drop-in's command is judged; it is not there either.
	if got := UnitMissingBinary(UnitSystemd, overridden); got != "/opt/tokenops" {
		t.Errorf("with a drop-in: %q", got)
	}
	huge := filepath.Join(t.TempDir(), "tokenops.service")
	write(t, huge, unit+strings.Repeat("#", maxUnitBytes))
	if got := UnitMissingBinary(UnitSystemd, huge); got != "" {
		t.Errorf("an oversized unit: %q", got)
	}
}

// The command systemd would start is the one judged: the last ExecStart of
// the unit and its drop-ins.
func TestUnitMissingBinaryFollowsADropIn(t *testing.T) {
	dir := t.TempDir()
	here := filepath.Join(dir, "tokenops")
	unit := filepath.Join(dir, "tokenops.service")
	dropIn := filepath.Join(unit+".d", "override.conf")
	if err := os.Mkdir(unit+".d", 0o755); err != nil {
		t.Fatal(err)
	}
	for path, body := range map[string]string{
		here:   "x",
		unit:   "[Service]\nExecStart=" + here + " start\n",
		dropIn: "[Service]\nExecStart=\nExecStart=/gone/tokenops start\n",
	} {
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if got := UnitMissingBinary(UnitSystemd, unit); got != "/gone/tokenops" {
		t.Errorf("UnitMissingBinary = %q, want the drop-in's", got)
	}
}
