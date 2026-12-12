package cli

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"go.klarlabs.de/tokenops/internal/capability/headroom"
	"go.klarlabs.de/tokenops/internal/contexts/spend/plans"
	"go.klarlabs.de/tokenops/internal/storage/sqlite"
	"go.klarlabs.de/tokenops/pkg/eventschema"
)

// headroomDaemon answers /api/plans/headroom with p and counts the asks.
func headroomDaemon(t *testing.T, p headroom.HeadroomPayload) (listen string, asked func() int) {
	t.Helper()
	var (
		mu sync.Mutex
		n  int
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/plans/headroom" {
			http.NotFound(w, r)
			return
		}
		mu.Lock()
		n++
		mu.Unlock()
		_ = json.NewEncoder(w).Encode(p)
	}))
	t.Cleanup(srv.Close)
	u, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	return u.Host, func() int { mu.Lock(); defer mu.Unlock(); return n }
}

// headroomConfig writes a config binding a plan whose store is at db.
func headroomConfig(t *testing.T, db string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yaml")
	body := "plans:\n  anthropic: claude-max\nstorage:\n  path: " + db + "\n"
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// syntheticStore writes n synthetic prompt events over the last two weeks.
func syntheticStore(t *testing.T, n int) string {
	t.Helper()
	db := filepath.Join(t.TempDir(), "events.db")
	st, err := sqlite.Open(context.Background(), db, sqlite.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	now := time.Now().UTC()
	span := 14 * 24 * time.Hour
	envs := make([]*eventschema.Envelope, n)
	for i := range envs {
		envs[i] = &eventschema.Envelope{
			ID: "synthetic-" + time.Duration(i).String(), SchemaVersion: eventschema.SchemaVersion,
			Type: eventschema.EventTypePrompt, Timestamp: now.Add(-span + span/time.Duration(n)*time.Duration(i)),
			Source: "test", Attributes: map[string]string{"granularity": "assistant_turn"},
			Payload: &eventschema.PromptEvent{Provider: eventschema.ProviderAnthropic, InputTokens: 1000, OutputTokens: 100,
				CostSource: eventschema.CostSourcePlanIncluded},
		}
	}
	if err := st.AppendBatch(context.Background(), envs); err != nil {
		t.Fatal(err)
	}
	return db
}

// The daemon holds the month of events headroom reads; plan headroom asks
// it, as the glance and the MCP tool do, and opens no store. It read a
// busy store itself before, and ran out of its 10 s with the daemon up
// (#1084). The configured store does not exist here: opening it would fail.
func TestPlanHeadroomAsksTheDaemon(t *testing.T) {
	listen, asked := headroomDaemon(t, headroom.HeadroomPayload{Reports: []plans.HeadroomReport{
		{Provider: "anthropic", Display: "Claude Max", PlanName: "claude-max", OverageRisk: "low"},
	}})
	cfg := headroomConfig(t, filepath.Join(t.TempDir(), "missing.db"))

	out, err := executeRoot(t, "--config", cfg, "--listen", listen, "plan", "headroom")
	if err != nil {
		t.Fatalf("plan headroom: %v\n%s", err, out)
	}
	if !strings.Contains(out, "anthropic: Claude Max (claude-max) — risk low") || asked() != 1 {
		t.Errorf("asked %d times, output:\n%s", asked(), out)
	}

	out, err = executeRoot(t, "--config", cfg, "--listen", listen, "plan", "headroom", "--json")
	if err != nil {
		t.Fatalf("plan headroom --json: %v\n%s", err, out)
	}
	var reports []plans.HeadroomReport
	if err := json.Unmarshal([]byte(out), &reports); err != nil || len(reports) != 1 || reports[0].Provider != "anthropic" {
		t.Errorf("--json = %s (%v)", out, err)
	}
}

// The daemon's "no plan bound" is the same error the local answer gives.
func TestPlanHeadroomRelaysTheDaemonsUnconfigured(t *testing.T) {
	listen, _ := headroomDaemon(t, headroom.HeadroomPayload{Error: headroom.ErrPlansUnconfigured, Hint: headroom.UnconfiguredHint})
	cfg := headroomConfig(t, filepath.Join(t.TempDir(), "missing.db"))
	_, err := executeRoot(t, "--config", cfg, "--listen", listen, "plan", "headroom")
	if err == nil || err.Error() != headroom.UnconfiguredHint {
		t.Errorf("err = %v, want the unconfigured hint", err)
	}
}

// --db and --local read the store here: the daemon is not asked.
func TestPlanHeadroomLocalAndDBDoNotAskTheDaemon(t *testing.T) {
	listen, asked := headroomDaemon(t, headroom.HeadroomPayload{})
	db := syntheticStore(t, 50)
	cfg := headroomConfig(t, db)
	for _, args := range [][]string{
		{"--config", cfg, "--listen", listen, "plan", "headroom", "--local", "--json"},
		{"--config", cfg, "--listen", listen, "plan", "headroom", "--db", db, "--json"},
	} {
		out, err := executeRoot(t, args...)
		if err != nil {
			t.Fatalf("%v: %v\n%s", args, err, out)
		}
		var reports []plans.HeadroomReport
		if err := json.Unmarshal([]byte(out), &reports); err != nil || len(reports) != 1 {
			t.Errorf("%v: %s (%v)", args, out, err)
		}
	}
	if n := asked(); n != 0 {
		t.Errorf("the daemon was asked %d times", n)
	}
}

// A local read that runs out of time names the store, the budget and why
// the daemon did not answer, and says what to do; it was "headroom
// bindings: sqlite: scan: context deadline exceeded" (#1084). The cause
// stays inspectable.
func TestPlanHeadroomDeadlineIsActionable(t *testing.T) {
	db := syntheticStore(t, 2000)
	cfg := headroomConfig(t, db)
	old := headroomLocalBudget
	headroomLocalBudget = time.Nanosecond
	t.Cleanup(func() { headroomLocalBudget = old })

	cases := []struct {
		name string
		args []string
		why  string
	}{
		{"no daemon", []string{"--config", cfg, "--listen", "127.0.0.1:1", "plan", "headroom"}, "the daemon did not answer"},
		{"--db", []string{"--config", cfg, "plan", "headroom", "--db", db}, "--db and --local read the store here"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := executeRoot(t, tc.args...)
			if err == nil {
				t.Fatal("a read with no time left succeeded")
			}
			if !errors.Is(err, context.DeadlineExceeded) {
				t.Errorf("the deadline is not inspectable: %v", err)
			}
			for _, want := range []string{db, "took longer than 1ns", tc.why, "tokenops daemon status"} {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error lacks %q: %v", want, err)
				}
			}
		})
	}
}

// Headroom computed here says so on stderr, and why the daemon did not
// answer; the daemon's own answer carries no note. A fallback looked like
// the daemon's answer and hid that it had waited on one (#1086). --local
// and --db asked for here, and get no note.
func TestPlanHeadroomSaysWhenItIsComputedHere(t *testing.T) {
	db := syntheticStore(t, 20)
	cfg := headroomConfig(t, db)
	listen, _ := headroomDaemon(t, headroom.HeadroomPayload{Reports: []plans.HeadroomReport{
		{Provider: "anthropic", Display: "Claude Max", PlanName: "claude-max", OverageRisk: "low"},
	}})
	cases := []struct {
		name string
		args []string
		note bool
	}{
		{"daemon answers", []string{"--config", cfg, "--listen", listen, "plan", "headroom"}, false},
		{"no daemon", []string{"--config", cfg, "--listen", "127.0.0.1:1", "plan", "headroom"}, true},
		{"--local", []string{"--config", cfg, "--listen", listen, "plan", "headroom", "--local"}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cmd := NewRoot()
			var out, errOut strings.Builder
			cmd.SetOut(&out)
			cmd.SetErr(&errOut)
			cmd.SetArgs(tc.args)
			cmd.SetContext(context.Background())
			if err := cmd.Execute(); err != nil {
				t.Fatalf("%v\n%s", err, errOut.String())
			}
			got := strings.Contains(errOut.String(), "computing headroom here from "+db)
			if got != tc.note {
				t.Errorf("note = %v, want %v; stderr:\n%s", got, tc.note, errOut.String())
			}
			if tc.note && !strings.Contains(errOut.String(), "the daemon did not answer") {
				t.Errorf("the note does not say why: %s", errOut.String())
			}
			if strings.Contains(out.String(), "computing headroom here") {
				t.Errorf("the note went to stdout:\n%s", out.String())
			}
		})
	}
}
