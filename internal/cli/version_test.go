package cli

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.klarlabs.de/tokenops/internal/version"
)

type releaseTransportFunc func(*http.Request) (*http.Response, error)

func (f releaseTransportFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestVersionUpdateOutputAndOptOuts(t *testing.T) {
	home := t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE", "XDG_CONFIG_HOME"} {
		t.Setenv(key, home)
	}
	for _, key := range []string{"CI", "GITHUB_ACTIONS", "TOKENOPS_UPDATES_DISABLED", "HTTP_PROXY", "HTTPS_PROXY", "NO_PROXY", "ALL_PROXY", "http_proxy", "https_proxy", "no_proxy", "all_proxy"} {
		t.Setenv(key, "")
	}
	old := version.Version
	version.Version = "v1.4.2"
	t.Cleanup(func() { version.Version = old })

	calls := 0
	transport := releaseTransportFunc(func(*http.Request) (*http.Response, error) {
		calls++
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"tag_name":"v1.5.0"}`))}, nil
	})
	run := func(tty bool, configPath string, args ...string) (string, string) {
		t.Helper()
		cmd := newVersionCmd(&rootFlags{configPath: configPath}, func(any) bool { return tty }, transport)
		var stdout, stderr bytes.Buffer
		cmd.SetOut(&stdout)
		cmd.SetErr(&stderr)
		cmd.SetArgs(args)
		if err := cmd.ExecuteContext(t.Context()); err != nil {
			t.Fatal(err)
		}
		return stdout.String(), stderr.String()
	}
	stdout, stderr := run(true, "")
	if stdout != fmt.Sprintf("tokenops %s\n", version.String()) || stderr != "1.5.0 is out, you have 1.4.2\n" {
		t.Fatalf("stdout = %q, stderr = %q", stdout, stderr)
	}
	stdout, stderr = run(true, "", "--json")
	if !strings.Contains(stdout, `"status": "update_available"`) || !strings.Contains(stdout, `"latest": "1.5.0"`) || stderr != "" {
		t.Fatalf("JSON stdout = %q, stderr = %q", stdout, stderr)
	}

	path := filepath.Join(home, "config.yaml")
	if err := os.WriteFile(path, []byte("updates:\n  disabled: true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, config, env string
		tty               bool
	}{
		{name: "setting", config: path, tty: true},
		{name: "environment", env: "TOKENOPS_UPDATES_DISABLED", tty: true},
		{name: "CI", env: "CI", tty: true},
		{name: "no terminal"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.env != "" {
				t.Setenv(tc.env, "true")
			}
			stdout, stderr := run(tc.tty, tc.config, "--json")
			if !strings.Contains(stdout, `"status": "not_checked"`) || strings.Contains(stdout, `"latest"`) || stderr != "" {
				t.Fatalf("JSON stdout = %q, stderr = %q", stdout, stderr)
			}
			// Run with a fresh home too, where a missing guard would send a request.
			fresh := t.TempDir()
			t.Setenv("HOME", fresh)
			t.Setenv("USERPROFILE", fresh)
			_, stderr = run(tc.tty, tc.config)
			if stderr != "" || calls != 1 {
				t.Fatalf("stderr = %q, total requests = %d, want 1", stderr, calls)
			}
		})
	}
}
