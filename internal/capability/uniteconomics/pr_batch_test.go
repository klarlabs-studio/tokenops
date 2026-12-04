package uniteconomics

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.klarlabs.de/tokenops/internal/config"
	"go.klarlabs.de/tokenops/internal/contexts/observability/analytics"
	"go.klarlabs.de/tokenops/internal/infra/gitlog"
	"go.klarlabs.de/tokenops/internal/infra/sessiondirs"
)

type batchTurnReader func(context.Context, analytics.Filter) ([]analytics.SessionTurn, error)

func (read batchTurnReader) SessionTurns(ctx context.Context, f analytics.Filter) ([]analytics.SessionTurn, error) {
	return read(ctx, f)
}

func TestMeasurePRBatch(t *testing.T) {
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
	run(t0, "init", "-q", "-b", "main")
	run(t0, "config", "user.email", "pr-batch@example.com")
	run(t0, "config", "user.name", "Operator")
	prs := make([]string, 0, 2)
	for i, subject := range []string{"First PR (#1)", "Second PR (#2)"} {
		run(t0.Add(time.Duration(i+3)*time.Hour), "-c", "commit.gpgsign=false", "commit", "-q", "--allow-empty", "--no-verify", "-m", subject)
		prs = append(prs, run(t0, "rev-parse", "HEAD"))
	}
	first := PRBatchWindow{Start: t0, End: t0.Add(time.Hour)}
	second := PRBatchWindow{Start: t0.Add(2 * time.Hour), End: t0.Add(4 * time.Hour)}
	batch := PRBatch{WorkflowID: "wf", Repo: dir, MergeSHAs: prs, Windows: []PRBatchWindow{second, first}}
	var filters []analytics.Filter
	reader := batchTurnReader(func(_ context.Context, f analytics.Filter) ([]analytics.SessionTurn, error) {
		filters = append(filters, f)
		return []analytics.SessionTurn{{Tokens: 200, APIEquivalentUSD: 0.25, Priced: true}}, nil
	})
	repos := gitlog.NewRepos()
	got, err := MeasurePRBatch(ctx, repos, reader, batch)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Merges) != 2 || got.Merges[0].Number != 1 || got.Merges[1].Number != 2 || got.Cost.Turns != 2 || got.Cost.Tokens != 400 || got.Cost.APIEquivalentUSD != 0.50 {
		t.Fatalf("unexpected report: %+v", got)
	}
	for i, w := range []PRBatchWindow{first, second} {
		if f := filters[i]; f.WorkflowID != "wf" || !f.Since.Equal(w.Start) || !f.Until.Equal(w.End) {
			t.Errorf("unexpected filter for window %d: %+v", i, f)
		}
	}
	batch.Windows = append(batch.Windows, PRBatchWindow{Start: t0.Add(30 * time.Minute), End: t0.Add(90 * time.Minute)})
	if _, err := MeasurePRBatch(ctx, repos, reader, batch); err == nil || !strings.Contains(err.Error(), "overlap") {
		t.Errorf("overlapping windows: %v", err)
	}
	batch.Windows = []PRBatchWindow{first}
	batch.MergeSHAs = []string{prs[0], strings.Repeat("a", 40)}
	if _, err := MeasurePRBatch(ctx, repos, reader, batch); err == nil || !strings.Contains(err.Error(), "missing") {
		t.Errorf("unconfirmed merge: %v", err)
	}
	if len(filters) != 2 {
		t.Errorf("invalid evidence read usage: %v", filters[2:])
	}

	t.Run("Claude Code with a configured transcript path", func(t *testing.T) {
		root := t.TempDir()
		t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
		t.Setenv("CODEX_HOME", t.TempDir())
		t.Setenv("COPILOT_HOME", t.TempDir())
		t.Setenv("OPENCODE_DB", filepath.Join(t.TempDir(), "opencode.db"))
		cfg := config.VendorUsageConfig{ClaudeCodeJSONL: config.ClaudeCodeJSONLUsageConfig{Root: root}}
		const sessionID = "batch-claude"
		project := filepath.Join(root, "project")
		if err := os.Mkdir(project, 0o700); err != nil {
			t.Fatal(err)
		}
		transcript, err := json.Marshal(map[string]string{"sessionId": sessionID, "cwd": dir})
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(project, sessionID+".jsonl")
		if err := os.WriteFile(path, append(transcript, '\n'), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, t0, first.End); err != nil {
			t.Fatal(err)
		}
		reader := batchTurnReader(func(context.Context, analytics.Filter) ([]analytics.SessionTurn, error) {
			return []analytics.SessionTurn{{SessionID: sessionID, Source: "claude-code-jsonl", Tokens: 200}}, nil
		})
		batch := PRBatch{
			WorkflowID: "claude-code:project:" + sessionID,
			MergeSHAs:  prs,
			Windows:    []PRBatchWindow{first},
			Roots:      sessiondirs.ConfiguredRoots(cfg),
		}
		got, err := MeasurePRBatch(ctx, repos, reader, batch)
		if err != nil {
			t.Fatal(err)
		}
		if len(got.Merges) != 2 || got.Cost.Turns != 1 || got.Cost.Tokens != 200 {
			t.Fatalf("unexpected report: %+v", got)
		}
	})
}
