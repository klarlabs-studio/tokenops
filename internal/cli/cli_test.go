package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func executeRoot(t *testing.T, args ...string) (stdout string, err error) {
	t.Helper()
	cmd := NewRoot()
	var outBuf, errBuf bytes.Buffer
	cmd.SetOut(&outBuf)
	cmd.SetErr(&errBuf)
	cmd.SetArgs(args)
	cmd.SetContext(context.Background())
	err = cmd.Execute()
	return outBuf.String(), err
}

func TestRootHelpListsSubcommands(t *testing.T) {
	out, err := executeRoot(t, "--help")
	if err != nil {
		t.Fatalf("help: %v", err)
	}
	for _, want := range []string{"start", "daemon", "status", "version", "config"} {
		if !strings.Contains(out, want) {
			t.Errorf("help output missing %q\n%s", want, out)
		}
	}
}

func TestVersionSubcommand(t *testing.T) {
	out, err := executeRoot(t, "version")
	if err != nil {
		t.Fatalf("version: %v", err)
	}
	if !strings.HasPrefix(out, "tokenops ") {
		t.Errorf("output = %q, want prefix 'tokenops '", out)
	}
}

func TestVersionJSONReportsNotCheckedWithoutTerminal(t *testing.T) {
	out, err := executeRoot(t, "version", "--json")
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Version string `json:"version"`
		Update  struct {
			Status string `json:"status"`
		} `json:"update"`
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatal(err)
	}
	if got.Version == "" || got.Update.Status != "not_checked" {
		t.Fatalf("expected build metadata and update.status=not_checked, got %s", out)
	}
}

func TestConfigShowYAML(t *testing.T) {
	// Point at an empty temp config rather than whatever happens to be in
	// the developer's home directory. Reading the real one made this test's
	// outcome depend on the machine running it — it failed the moment a
	// config key was renamed, on exactly the machine that still used it.
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	t.Setenv("TOKENOPS_LISTEN", "127.0.0.1:9999")
	out, err := executeRoot(t, "config", "show")
	if err != nil {
		t.Fatalf("config show: %v", err)
	}
	if !strings.Contains(out, "listen: 127.0.0.1:9999") {
		t.Errorf("yaml missing listen override:\n%s", out)
	}
}

func TestConfigShowJSON(t *testing.T) {
	out, err := executeRoot(t, "config", "show", "--json")
	if err != nil {
		t.Fatalf("config show --json: %v", err)
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, out)
	}
	if _, ok := got["Listen"]; !ok {
		t.Errorf("Listen key missing in: %v", got)
	}
}

func TestConfigShowReadsFileFlag(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(path, []byte("listen: 127.0.0.1:9001\n"), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	out, err := executeRoot(t, "--config", path, "config", "show")
	if err != nil {
		t.Fatalf("config show: %v", err)
	}
	if !strings.Contains(out, "127.0.0.1:9001") {
		t.Errorf("file-loaded listen missing:\n%s", out)
	}
}

func TestFlagOverridesWinOverEnv(t *testing.T) {
	t.Setenv("TOKENOPS_LISTEN", "127.0.0.1:1111")
	out, err := executeRoot(t, "--listen", "127.0.0.1:2222", "config", "show")
	if err != nil {
		t.Fatalf("config show: %v", err)
	}
	if !strings.Contains(out, "127.0.0.1:2222") {
		t.Errorf("flag override lost:\n%s", out)
	}
}

func TestInvalidLogLevelFails(t *testing.T) {
	_, err := executeRoot(t, "--log-level", "verbose", "config", "show")
	if err == nil {
		t.Fatal("expected validation error, got nil")
	}
	if !strings.Contains(err.Error(), "log level") {
		t.Errorf("error = %q, want mention of log level", err)
	}
}

// fakeDoer is a tiny httpDoer that returns canned responses keyed by URL
// path so status tests can run without binding a socket.
type fakeDoer struct {
	responses map[string]fakeResponse
	netErr    error
}

type fakeResponse struct {
	status int
	body   string
}

func (f *fakeDoer) Do(req *http.Request) (*http.Response, error) {
	if f.netErr != nil {
		return nil, f.netErr
	}
	r, ok := f.responses[req.URL.Path]
	if !ok {
		return nil, errors.New("no fake response for " + req.URL.Path)
	}
	return &http.Response{
		StatusCode: r.status,
		Body:       io.NopCloser(strings.NewReader(r.body)),
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Request:    req,
	}, nil
}

func TestStatusJSON(t *testing.T) {
	prev := statusClient
	t.Cleanup(func() { SetStatusClient(prev) })
	SetStatusClient(&fakeDoer{responses: map[string]fakeResponse{
		"/healthz": {status: 200, body: `{"status":"ok"}`},
		"/readyz":  {status: 200, body: `{"status":"ready"}`},
		"/version": {status: 200, body: `{"version":"dev"}`},
	}})
	out, err := executeRoot(t, "status", "--addr", "127.0.0.1:7878", "--json")
	if err != nil {
		t.Fatalf("status: %v", err)
	}
	var got daemonProbe
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("not json: %v\n%s", err, out)
	}
	if got.Health.Status != 200 || got.Health.Body["status"] != "ok" {
		t.Errorf("health body unexpected: %+v", got.Health)
	}
	if got.Ready.Status != 200 || got.Version.Status != 200 {
		t.Errorf("non-200 in: %+v / %+v", got.Ready, got.Version)
	}
}

func TestStatusTextFormat(t *testing.T) {
	prev := statusClient
	t.Cleanup(func() { SetStatusClient(prev) })
	SetStatusClient(&fakeDoer{responses: map[string]fakeResponse{
		"/healthz": {status: 200, body: `{"status":"ok","uptime_ns":93600000000000}`},
		"/readyz": {status: 503, body: `{"status":"not_ready","blockers":["no plan is bound"],` +
			`"next_actions":["run tokenops plan set anthropic claude-max"]}`},
		"/version": {status: 200, body: `{"version":"0.118.18","commit":"990e89f1a3fd","date":"2026-11-10T19:48:36Z"}`},
	}})
	out, err := executeRoot(t, "status", "--addr", "127.0.0.1:7878")
	if err != nil {
		t.Fatalf("status: %v", err)
	}
	// In words, not the probes' JSON bodies.
	for _, want := range []string{"daemon: http://127.0.0.1:7878",
		"daemon   running, up 1d 2h, version 0.118.18 (990e89f, 2026-11-10)",
		"ready    no (not ready)", "    - no plan is bound", "    → run tokenops plan set anthropic claude-max"} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q\n%s", want, out)
		}
	}
	if strings.Contains(out, "{") {
		t.Errorf("a JSON body in the text:\n%s", out)
	}
}

func TestStatusFallsBackWhenDaemonUnreachable(t *testing.T) {
	prev := statusClient
	t.Cleanup(func() { SetStatusClient(prev) })
	SetStatusClient(&fakeDoer{netErr: errors.New("connection refused")})

	out, err := executeRoot(t, "status", "--addr", "127.0.0.1:1")
	if err != nil {
		t.Fatalf("offline fallback should succeed, got %v", err)
	}
	if !strings.Contains(out, "not running") {
		t.Errorf("output should explain daemon is offline: %s", out)
	}
	if !strings.Contains(out, "tokenops start") {
		t.Errorf("output should suggest `tokenops start`: %s", out)
	}
}

func TestStatusAgainstRealServer(t *testing.T) {
	// Sanity check: real httptest server, default statusClient, single call.
	prev := statusClient
	t.Cleanup(func() { SetStatusClient(prev) })
	SetStatusClient(&http.Client{})

	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"status":"ok"}`)
	})
	mux.HandleFunc("/readyz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"status":"ready"}`)
	})
	mux.HandleFunc("/version", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"version":"test"}`)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	addr := strings.TrimPrefix(srv.URL, "http://")
	out, err := executeRoot(t, "status", "--addr", addr, "--json")
	if err != nil {
		t.Fatalf("status: %v", err)
	}
	if !strings.Contains(out, `"status":200`) {
		t.Errorf("expected 200 statuses in:\n%s", out)
	}
}
