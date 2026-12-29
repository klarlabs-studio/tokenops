package cli

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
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
		if strings.Contains(got, "status: clear") {
			t.Errorf("%s: status says clear:\n%s", name, got)
		}
		if js := runWithStdin(t, "", append(args, "--json")...); !strings.Contains(js, repair) {
			t.Errorf("%s: json lacks the warning:\n%s", name, js)
		}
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
