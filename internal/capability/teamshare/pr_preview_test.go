package teamshare

import (
	"context"
	"encoding/json"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"go.klarlabs.de/tokenops/internal/capability/outcomes"
	"go.klarlabs.de/tokenops/internal/config"
	"go.klarlabs.de/tokenops/internal/contexts/observability/analytics"
	"go.klarlabs.de/tokenops/internal/infra/sessiondirs"
	"go.klarlabs.de/tokenops/internal/infra/teamclient"
	"go.klarlabs.de/tokenops/internal/storage/sqlite"
	"go.klarlabs.de/tokenops/pkg/eventschema"
	"go.klarlabs.de/tokenops/pkg/teamwire"
)

func TestExplicitPRAttributionPreviewAndLoopbackSync(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	run := func(at time.Time, args ...string) string {
		t.Helper()
		cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
		stamp := at.Format(time.RFC3339)
		cmd.Env = append(cmd.Environ(), "GIT_AUTHOR_DATE="+stamp, "GIT_COMMITTER_DATE="+stamp)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	since := time.Date(2026, 9, 10, 0, 0, 0, 0, time.UTC)
	run(since, "init", "-q", "-b", "main")
	run(since, "config", "user.email", "preview@example.com")
	run(since, "config", "user.name", "Preview Operator")
	run(since, "-c", "commit.gpgsign=false", "commit", "-q", "--allow-empty", "--no-verify", "-m", "internal label A (#1)")
	explicitAt := since.Add(25 * time.Hour)
	run(explicitAt, "-c", "commit.gpgsign=false", "commit", "-q", "--allow-empty", "--no-verify", "-m", "internal label B (#2)")
	sha := run(explicitAt, "rev-parse", "HEAD")

	db, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "preview.db"), sqlite.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	at := explicitAt.Add(time.Minute)
	ref, err := outcomes.MergedPRReference(sha, at)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Append(ctx, outcomes.Event(outcomes.Record{ExecutionID: "preview-execution", At: at, Result: eventschema.OutcomeAchieved,
		Via: outcomes.ViaCLI, Evidence: []eventschema.EvidenceRef{ref}})); err != nil {
		t.Fatal(err)
	}

	d := spendDeps()
	d.Turns = func(context.Context, time.Time) ([]analytics.SessionTurn, error) {
		return []analytics.SessionTurn{{At: since.Add(-time.Hour), SessionID: "preview-session", ExecutionID: "preview-execution",
			Provider: "anthropic", Tokens: 500, Priced: true, APIEquivalentUSD: 2}}, nil
	}
	d.Dirs = func(time.Time) map[string]sessiondirs.Dir {
		return map[string]sessiondirs.Dir{"preview-session": {CWD: dir}}
	}
	until := since.Add(3 * 24 * time.Hour)
	for _, tc := range []struct {
		enabled bool
		want    time.Time
	}{
		{false, since},
		{true, explicitAt},
	} {
		cfg := config.Config{Team: config.TeamConfig{ExplicitPRAttribution: tc.enabled}}
		_, _, placed := machineDeps(cfg, nil, db, nil, nil)
		placed.Turns, placed.Dirs = d.Turns, d.Dirs
		d.Schema3.Placed = PlacedFor(placed)
		opts := Options{Days: 4, Schema: teamwire.SchemaVersion, RepoNames: RepoHidden}
		u, notes := Build(ctx, d, opts, until)
		if len(notes.Unread) != 0 {
			t.Fatalf("preview read failures: %+v", notes.Unread)
		}
		if err := u.Validate(); err != nil {
			t.Fatal(err)
		}
		var prs int64
		for _, row := range u.Units {
			prs += row.MergedPRs
			if row.MergedPRs != 0 && (row.Day != tc.want.Format(teamwire.DayLayout) || row.MergedPRUSD != 2) {
				t.Fatalf("unexpected merged PR attribution: %+v", row)
			}
		}
		if prs != 1 {
			t.Fatalf("expected one merged PR in preview: %+v", u.Units)
		}
		server := &fakeServer{maxSchema: teamwire.SchemaVersion}
		state := filepath.Join(t.TempDir(), "team.json")
		if err := teamclient.Save(state, teamclient.State{URL: server.start(t), DeviceToken: "fixture-token"}); err != nil {
			t.Fatal(err)
		}
		if _, err := Sync(ctx, d, opts, state, until); err != nil {
			t.Fatal(err)
		}
		if len(server.bodies) != 1 {
			t.Fatalf("loopback server received %d uploads, want one", len(server.bodies))
		}
		raw := server.bodies[0]
		var received teamwire.Upload
		if err := json.Unmarshal(raw, &received); err != nil {
			t.Fatal(err)
		}
		if received.Schema != u.Schema || !slices.Equal(received.Units, u.Units) {
			t.Fatalf("preview = %+v, uploaded = %+v", u.Units, received.Units)
		}
		for _, private := range []string{sha, dir, "internal label", "preview-execution", "preview-session"} {
			if strings.Contains(string(raw), private) {
				t.Fatalf("private fixture data appeared in team payload: %q", private)
			}
		}
	}
}
