package cli

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.klarlabs.de/tokenops/internal/claudehome"
)

// A daemon that answers every check says nothing about the client's hooks:
// with hooks that run bare tokenops, no guard acts, and status said "clear".
func TestStatusNamesGuardsThatDoNotRun(t *testing.T) {
	path := bareFile(t) // the settings.json of CLAUDE_CONFIG_DIR
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"status":"ready","version":"test"}`))
	}))
	defer srv.Close()
	const repair = "tokenops hooks install --coach --read-guard --route-guard --boundary"
	up := []string{"status", "--addr", strings.TrimPrefix(srv.URL, "http://")}
	down := []string{"status", "--addr", "127.0.0.1:1"}

	for name, args := range map[string][]string{"daemon up": up, "daemon down": down} {
		got := runWithStdin(t, "", args...)
		if !strings.Contains(got, "5 Claude Code hooks") || !strings.Contains(got, repair) {
			t.Errorf("%s: status does not name the broken hooks:\n%s", name, got)
		}
		if n := strings.Count(got, "call tokenops with no subcommand"); n > 1 {
			t.Errorf("%s: the warning is printed %d times:\n%s", name, n, got)
		}
		if strings.Contains(got, "status: clear") {
			t.Errorf("%s: status says clear:\n%s", name, got)
		}
		if js := runWithStdin(t, "", append(args, "--json")...); !strings.Contains(js, repair) {
			t.Errorf("%s: json lacks the warning:\n%s", name, js)
		}
	}

	// The repair rewrites the operator's file only, so a managed policy's
	// entry is not warned about: nothing named here would clear it.
	managed := filepath.Join(claudehome.ManagedDir, "managed-settings.json")
	if err := os.MkdirAll(claudehome.ManagedDir, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(managed, []byte(bareSettings), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Remove(managed) })
	runWithStdin(t, "", "hooks", "install", "--coach", "--read-guard", "--route-guard", "--boundary")
	if got := runWithStdin(t, "", up...); strings.Contains(got, "subcommand") {
		t.Errorf("warns after the repair it named:\n%s", got)
	}

	// A bare call where TokenOps installs nothing may be the operator's own.
	own := `{"hooks":{"SessionStart":[{"hooks":[{"type":"command","command":"/opt/homebrew/bin/tokenops"}]}]}}`
	if err := os.WriteFile(path, []byte(own), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := runWithStdin(t, "", up...); strings.Contains(got, "subcommand") {
		t.Errorf("warned about a hook TokenOps does not install:\n%s", got)
	}
}
