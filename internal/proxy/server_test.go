package proxy

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func newTestServer(t *testing.T) *Server {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	srv := New("127.0.0.1:0",
		WithLogger(slog.New(slog.NewTextHandler(io.Discard, nil))),
		WithShutdownTimeout(time.Second),
	)
	if err := srv.Start(ctx); err != nil {
		cancel()
		t.Fatalf("Start: %v", err)
	}
	t.Cleanup(func() {
		cancel()
		shutdownCtx, c := context.WithTimeout(context.Background(), time.Second)
		defer c()
		_ = srv.Shutdown(shutdownCtx)
	})
	waitListening(t, srv.Addr())
	return srv
}

func waitListening(t *testing.T, addr string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		resp, err := http.Get("http://" + addr + "/healthz")
		if err == nil {
			_ = resp.Body.Close()
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("server never started listening on %s", addr)
}

func TestHealthzReturnsOK(t *testing.T) {
	srv := newTestServer(t)

	resp, err := http.Get("http://" + srv.Addr() + "/healthz")
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	var body map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body["status"] != "ok" {
		t.Errorf("status = %v", body["status"])
	}
}

func TestReadyzReflectsMarkReady(t *testing.T) {
	srv := newTestServer(t)
	t.Cleanup(func() { MarkReady(false) })

	MarkReady(false)
	resp, err := http.Get("http://" + srv.Addr() + "/readyz")
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Errorf("not ready status = %d", resp.StatusCode)
	}
	_ = resp.Body.Close()

	MarkReady(true)
	resp, err = http.Get("http://" + srv.Addr() + "/readyz")
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Errorf("ready status = %d", resp.StatusCode)
	}
	_ = resp.Body.Close()
}

func TestVersionEndpoint(t *testing.T) {
	srv := newTestServer(t)
	resp, err := http.Get("http://" + srv.Addr() + "/version")
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if !strings.Contains(string(body), "version") {
		t.Errorf("missing version field: %s", body)
	}
}

func TestShutdownCancelsServing(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	srv := New("127.0.0.1:0",
		WithLogger(slog.New(slog.NewTextHandler(io.Discard, nil))),
		WithShutdownTimeout(time.Second),
	)
	if err := srv.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}
	waitListening(t, srv.Addr())

	cancel()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		resp, err := http.Get("http://" + srv.Addr() + "/healthz")
		if err != nil {
			return
		}
		_ = resp.Body.Close()
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("server still listening after shutdown")
}

func TestStartTwiceErrors(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	srv := New("127.0.0.1:0",
		WithLogger(slog.New(slog.NewTextHandler(io.Discard, nil))),
	)
	if err := srv.Start(ctx); err != nil {
		t.Fatalf("first Start: %v", err)
	}
	t.Cleanup(func() {
		shutdownCtx, c := context.WithTimeout(context.Background(), time.Second)
		defer c()
		_ = srv.Shutdown(shutdownCtx)
	})
	if err := srv.Start(ctx); err == nil {
		t.Fatal("expected error on second Start")
	}
}

// While an install has replaced the binary and the daemon has not switched
// to it, /version says so and names the version waiting; once it has, the
// answer is the running build alone.
func TestVersionSaysAnUpgradeIsWaiting(t *testing.T) {
	t.Cleanup(func() { MarkInstalled(Installed{}) })
	srv := newTestServer(t)
	get := func() map[string]any {
		resp, err := http.Get("http://" + srv.Addr() + "/version")
		if err != nil {
			t.Fatalf("GET: %v", err)
		}
		defer resp.Body.Close()
		var out map[string]any
		if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	MarkInstalled(Installed{Updating: true, Version: "0.128.0", RestartsItself: true})
	if v := get(); v["updating"] != true || v["installed"] != "0.128.0" || v["restarts_itself"] != true || v["version"] == nil {
		t.Errorf("/version while waiting = %v", v)
	}
	MarkInstalled(Installed{})
	if v := get(); v["updating"] != nil || v["installed"] != nil {
		t.Errorf("/version after the switch = %v", v)
	}
}

// A live source answers every request from a fresh check, so the first
// status read after an upgrade already says an update waits, rather than
// the watch's view from up to 30 seconds before (#1082).
func TestVersionChecksTheInstallOnEveryRequest(t *testing.T) {
	t.Cleanup(func() { SetInstalledSource(nil); MarkInstalled(Installed{}) })
	srv := newTestServer(t)
	get := func() map[string]any {
		resp, err := http.Get("http://" + srv.Addr() + "/version")
		if err != nil {
			t.Fatalf("GET: %v", err)
		}
		defer resp.Body.Close()
		var out map[string]any
		if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	var replaced atomic.Bool
	SetInstalledSource(func() Installed {
		if !replaced.Load() {
			return Installed{}
		}
		return Installed{Updating: true, Version: "0.129.0", RestartsItself: true}
	})
	if v := get(); v["updating"] != nil {
		t.Fatalf("/version before the install = %v", v)
	}
	replaced.Store(true)
	if v := get(); v["updating"] != true || v["installed"] != "0.129.0" {
		t.Errorf("/version right after the install = %v", v)
	}
}
