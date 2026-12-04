package coach

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.klarlabs.de/tokenops/internal/capability/outcomes"
	mv "go.klarlabs.de/tokenops/internal/contexts/coaching/moveverdict"
	"go.klarlabs.de/tokenops/internal/infra/moveverify"
	"go.klarlabs.de/tokenops/internal/storage/sqlite"
	"go.klarlabs.de/tokenops/pkg/eventschema"
)

func TestMoveTaskOutcomes(t *testing.T) {
	ctx := context.Background()
	store, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "events.db"), sqlite.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = store.Close() }()
	at := time.Now().UTC().Truncate(time.Second)
	appendEvent := func(event *eventschema.Envelope) {
		t.Helper()
		if err := store.Append(ctx, event); err != nil {
			t.Fatal(err)
		}
	}
	prompt := func(id, session, workflow, execution string, offset time.Duration, tokens int64) {
		t.Helper()
		appendEvent(&eventschema.Envelope{
			ID: id, Type: eventschema.EventTypePrompt, SchemaVersion: eventschema.SchemaVersion,
			Timestamp: at.Add(offset), Source: "proxy", Association: eventschema.Association{Execution: execution},
			Payload: &eventschema.PromptEvent{Provider: eventschema.ProviderAnthropic, RequestModel: "claude-sonnet-5",
				WorkflowID: workflow, SessionID: session, TotalTokens: tokens, Latency: time.Second},
		})
	}
	prompt("before-move", "one", "wf", "exec", -time.Minute, 100)
	prompt("follow-up-a", "one", "wf", "exec", time.Minute, 20)
	prompt("follow-up-b", "one", "wf", "exec", 2*time.Minute, 15)
	prompt("after-outcome", "one", "wf", "exec", 4*time.Minute, 200)
	prompt("different-session", "two", "other", "other-exec", time.Minute, 500)
	appendEvent(outcomes.Event(outcomes.Record{
		ExecutionID: "wf", At: at.Add(3 * time.Minute), Result: eventschema.OutcomeAchieved, Via: outcomes.ViaCLI,
	}))
	appendEvent(outcomes.Event(outcomes.Record{
		ExecutionID: "exec", At: at.Add(2 * time.Minute), Result: eventschema.OutcomeNotAchieved, Via: outcomes.ViaAgent,
	}))
	assignment := mv.Observation{At: at, Kind: "edit", Moved: true, Assignment: &mv.RandomAssignment{
		AssignedFrom: "claude-opus-5", AssignedTo: "claude-sonnet-5", HoldoutPercent: 10,
	}}
	sessions := []moveverify.SessionFile{
		{Session: "one", Calls: []mv.Observation{assignment}},
		{Session: "two", Calls: []mv.Observation{assignment}},
	}
	results, err := MoveTaskOutcomes(ctx, sessions, store, MoveTaskOptions{})
	if err != nil || len(results) != 1 || results[0].Tokens != 35 || results[0].Requests != 2 ||
		results[0].Result != eventschema.OutcomeAchieved || results[0].Assessment != eventschema.OutcomeHuman {
		t.Fatalf("whole-task evidence = %+v, %v", results, err)
	}

	repo := t.TempDir()
	runGit := func(when time.Time, args ...string) string {
		t.Helper()
		cmd := exec.CommandContext(ctx, "git", append([]string{"-C", repo}, args...)...)
		date := when.Format(time.RFC3339)
		cmd.Env = append(cmd.Environ(), "GIT_AUTHOR_NAME=Fixture", "GIT_COMMITTER_NAME=Fixture",
			"GIT_AUTHOR_EMAIL=fixture@example.com", "GIT_COMMITTER_EMAIL=fixture@example.com",
			"GIT_AUTHOR_DATE="+date, "GIT_COMMITTER_DATE="+date)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	runGit(at, "init", "-q", "-b", "main")
	runGit(at, "remote", "add", "origin", "https://github.com/acme/app.git")
	runGit(at.Add(5*time.Minute), "-c", "commit.gpgsign=false", "commit", "-q", "--allow-empty", "--no-verify", "-m", "feat: merged (#123)")
	sha := runGit(at, "rev-parse", "HEAD")
	runGit(at.Add(7*time.Minute), "-c", "commit.gpgsign=false", "commit", "-q", "--allow-empty", "--no-verify",
		"-m", "Revert merged work", "-m", "This reverts commit "+sha+".")
	transcript := filepath.Join(t.TempDir(), "one.jsonl")
	if err := os.WriteFile(transcript, fmt.Appendf(nil, `{"sessionId":"one","cwd":%q}`+"\n", repo), 0o600); err != nil {
		t.Fatal(err)
	}
	sessions[0].Transcript = transcript
	recordLink := func(sha string, at time.Time) {
		t.Helper()
		ref, err := outcomes.MergedPRReference(sha, at)
		if err != nil {
			t.Fatal(err)
		}
		appendEvent(outcomes.Event(outcomes.Record{ExecutionID: "wf", At: at, Result: eventschema.OutcomeAchieved,
			Via: outcomes.ViaCLI, Evidence: []eventschema.EvidenceRef{ref}}))
	}
	recordLink(sha, at.Add(6*time.Minute))
	opts := MoveTaskOptions{Now: at.Add(10 * time.Minute)}
	results, err = MoveTaskOutcomes(ctx, sessions, store, opts)
	if err != nil || len(results) != 1 || results[0].Tokens != 35 || results[0].Followup == nil {
		t.Fatalf("late link changed assessment or excluded the task: %+v, %v", results, err)
	}
	f := results[0].Followup
	if f.MergeSHA != sha || f.MergedAt == nil || !f.MergedAt.Equal(at.Add(5*time.Minute)) ||
		f.RevertedAt == nil || !f.RevertedAt.Equal(at.Add(7*time.Minute)) || f.Checks != "" {
		t.Fatalf("followup = %+v", f)
	}

	ghDir := t.TempDir()
	fixture := fmt.Sprintf(`#!/bin/sh
[ "$*" = "api --hostname github.com --method GET --paginate --slurp repos/acme/app/commits/%s/check-runs?filter=all&per_page=100" ] || exit 1
cat <<'EOF'
[{"check_runs":[{"head_sha":"%s","status":"completed","conclusion":"failure","completed_at":"%s"}]}]
EOF
`, sha, sha, at.Add(8*time.Minute).Format(time.RFC3339))
	if err := os.WriteFile(filepath.Join(ghDir, "gh"), []byte(fixture), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", ghDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	opts.GitHubChecks = true
	results, err = MoveTaskOutcomes(ctx, sessions, store, opts)
	if err != nil || len(results) != 1 || results[0].Followup == nil || results[0].Followup.Checks != "failed" {
		t.Fatalf("GitHub followup = %+v, %v", results, err)
	}
	recordLink(strings.Repeat("a", len(sha)), at.Add(8*time.Minute))
	results, err = MoveTaskOutcomes(ctx, sessions, store, opts)
	if err != nil || len(results) != 1 || results[0].Followup != nil || results[0].Tokens != 35 {
		t.Fatalf("conflicting SHAs should preserve task but withhold delayed evidence: %+v, %v", results, err)
	}

	sessions[0].Calls = append(sessions[0].Calls, assignment)
	results, err = MoveTaskOutcomes(ctx, sessions, store, MoveTaskOptions{})
	if err != nil || len(results) != 0 {
		t.Fatalf("overlapping assignments produced evidence = %+v, %v", results, err)
	}
}
