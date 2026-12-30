//go:build unix

package daemon

import (
	"path/filepath"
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
