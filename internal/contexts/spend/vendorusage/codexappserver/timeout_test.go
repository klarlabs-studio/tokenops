package codexappserver

import (
	"context"
	"io"
	"strings"
	"testing"
	"time"

	"go.klarlabs.de/tokenops/internal/contexts/observability/freshness"
)

// silentConn is an app server that takes what it is sent and never
// answers; ending it fails the read, as killing the process does.
type silentConn struct {
	*io.PipeReader
	w *io.PipeWriter
}

func (silentConn) Write(p []byte) (int, error) { return len(p), nil }

// A conversation that runs out of time is a timeout, not a refusal and not
// an unnamed error, whether the read ends or fails.
func TestAnAppServerThatDoesNotAnswerIsATimeout(t *testing.T) {
	for name, end := range map[string]error{"the pipe closes": nil, "the read fails": io.ErrClosedPipe} {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
			defer cancel()
			_, err := ReadAll(ctx, func(ctx context.Context) (Conn, error) {
				r, w := io.Pipe()
				go func() {
					<-ctx.Done()
					_ = w.CloseWithError(end)
				}()
				return silentConn{PipeReader: r, w: w}, nil
			})
			if got := freshness.FailureOf(err); got != freshness.FailureTimeout {
				t.Errorf("FailureOf(%v) = %q, want timeout", err, got)
			}
		})
	}
}

// A conversation the caller ended did not run out of time.
func TestACancelledReadIsNotCalledATimeout(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	_, err := ReadAll(ctx, func(ctx context.Context) (Conn, error) {
		r, w := io.Pipe()
		go func() {
			cancel()
			<-ctx.Done()
			_ = w.Close()
		}()
		return silentConn{PipeReader: r, w: w}, nil
	})
	if err == nil || strings.Contains(err.Error(), "in time") {
		t.Errorf("err = %v", err)
	}
}
