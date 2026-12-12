package cli

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"go.klarlabs.de/tokenops/internal/capability/outcomes"
	"go.klarlabs.de/tokenops/internal/capability/reconstruct"
	"go.klarlabs.de/tokenops/internal/capability/sessions"
	"go.klarlabs.de/tokenops/internal/capability/uniteconomics"
	"go.klarlabs.de/tokenops/internal/capability/verify"
	"go.klarlabs.de/tokenops/internal/contexts/observability/analytics"
	"go.klarlabs.de/tokenops/internal/storage/sqlite"
	"go.klarlabs.de/tokenops/pkg/eventschema"
)

func TestIntentOutcomeFromLocalTranscripts(t *testing.T) {
	for _, harness := range []string{"claude-code", "codex"} {
		t.Run(harness, func(t *testing.T) {
			ctx := context.Background()
			home := t.TempDir()
			codexHome, claudeHome := filepath.Join(home, "codex"), filepath.Join(home, "claude")
			t.Setenv("CODEX_HOME", codexHome)
			t.Setenv("CLAUDE_CONFIG_DIR", claudeHome)
			roots := map[string]string{"codex": filepath.Join(codexHome, "sessions"), "claude-code": filepath.Join(claudeHome, "projects")}
			root := roots[harness]
			for _, dir := range roots {
				if err := os.MkdirAll(dir, 0o700); err != nil {
					t.Fatal(err)
				}
			}
			at := time.Now().UTC().Truncate(time.Second).Add(-time.Hour)
			seedIntentTranscript(t, root, harness, at)
			db := filepath.Join(t.TempDir(), "events.db")
			store, err := sqlite.Open(ctx, db, sqlite.Options{})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = store.Close() })
			type row struct {
				reconstruct.IntentTask
				Outcome eventschema.OutcomeEvent
			}
			read := func() []row {
				var rows []row
				output := runIntentTestCommand(t, newStoryCmd(&rootFlags{}), "--intent", "--json", "--root", root, "--source", harness, "--db", db)
				if err := json.Unmarshal(output, &rows); err != nil {
					t.Fatal(err)
				}
				if len(rows) != 2 {
					t.Fatalf("got %d tasks, want 2", len(rows))
				}
				return rows
			}

			rows := read()
			exploration, coding := rows[0], rows[1]
			if coding.SessionID != intentTestSession || exploration.SessionID != intentTestSession {
				t.Fatal("intent and usage must use the transcript's canonical session ID")
			}
			if coding.Intent.Initial == nil || coding.Intent.Initial.Text != "Repair the checkout timeout" ||
				coding.Intent.Initial.Source != "inferred" || coding.Intent.Current.Text != "limit the fix to guest checkout" ||
				len(coding.Intent.Revisions) != 1 || exploration.Intent.Initial.Source != "stated" ||
				coding.Outcome.Result != eventschema.OutcomeUnknown || exploration.Outcome.Result != eventschema.OutcomeUnknown {
				t.Fatalf("unexpected intent or inferred outcome: %+v", rows)
			}

			runIntentTestCommand(t, newOutcomeRecordCmd(), coding.ExecutionID, "--result", "partial",
				"--db", db, "--story-root", root, "--story-source", harness)
			file := filepath.Join(root, "requirements.json")
			if err := os.WriteFile(file, []byte(`{"questions_resolved":true}`), 0o600); err != nil {
				t.Fatal(err)
			}
			runIntentTestCommand(t, newOutcomeCheckJSONCmd(), exploration.ExecutionID, "--file", file,
				"--pointer", "/questions_resolved", "--equals", "true", "--db", db, "--story-root", root, "--story-source", harness)

			rows = read()
			if rows[1].Outcome.Assessment != eventschema.OutcomeHuman || rows[1].Outcome.Result != eventschema.OutcomePartial ||
				rows[0].Outcome.Assessment != eventschema.OutcomeVerification || rows[0].Outcome.Result != eventschema.OutcomeAchieved {
				t.Fatalf("outcomes = %+v, %+v", rows[1].Outcome, rows[0].Outcome)
			}
			events, err := store.Query(ctx, sqlite.Filter{Type: eventschema.EventTypeOutcome})
			if err != nil {
				t.Fatal(err)
			}
			raw, err := json.Marshal(events)
			if err != nil {
				t.Fatal(err)
			}
			for _, secret := range []string{"Repair the checkout", "guest checkout", "Explore billing"} {
				if bytes.Contains(raw, []byte(secret)) {
					t.Fatalf("transcript text stored in outcome event: %s", secret)
				}
			}
			join := uniteconomics.OutcomeJoin(events)
			for _, check := range []struct {
				at   time.Time
				want eventschema.OutcomeResult
			}{
				{coding.Start.Add(-time.Nanosecond), ""},
				{coding.Start, eventschema.OutcomePartial},
				{coding.End, ""},
				{exploration.Start, eventschema.OutcomeAchieved},
				{exploration.End, ""},
			} {
				result, _ := join(analytics.SessionTurn{SessionID: coding.SessionID, At: check.at})
				if result != check.want {
					t.Errorf("at %v outcome = %q, want %q", check.at, result, check.want)
				}
			}

			prompt := func(id, source string, at time.Time, tokens int64) *eventschema.Envelope {
				return &eventschema.Envelope{
					ID: id, SchemaVersion: eventschema.SchemaVersion, Timestamp: at,
					Type: eventschema.EventTypePrompt, Source: source,
					Payload: &eventschema.PromptEvent{Provider: "openai", RequestModel: "test", SessionID: intentTestSession,
						InputTokens: tokens, TotalTokens: tokens, TokenSource: eventschema.TokenSourceVendorReported},
				}
			}
			apply := func(id string, at time.Time, legacy bool) *eventschema.Envelope {
				event := &eventschema.Envelope{
					ID: id, SchemaVersion: eventschema.SchemaVersion, Timestamp: at,
					Type: eventschema.EventTypeOptimization, Source: "read-guard",
					Payload: &eventschema.OptimizationEvent{
						Kind: eventschema.OptimizationTypeReadDedup, Decision: eventschema.OptimizationDecisionApplied,
					},
				}
				if legacy {
					event.Attributes = map[string]string{"session_id": intentTestSession}
				} else {
					event.Association.Actor = "session:" + intentTestSession
				}
				return event
			}
			// A later judgment with the correct IDs and a conflicting scope
			// must not replace the human assessment for the actual window.
			wrongRef, err := outcomes.SessionWindowReference(exploration.Window(), time.Now())
			if err != nil {
				t.Fatal(err)
			}
			wrongAssessment := &eventschema.Envelope{
				ID: "wrong-scope", SchemaVersion: eventschema.SchemaVersion, Timestamp: time.Now().Add(time.Second),
				Type:        eventschema.EventTypeOutcome,
				Association: eventschema.Association{Work: coding.WorkID, Execution: coding.ExecutionID},
				Payload: &eventschema.OutcomeEvent{Result: eventschema.OutcomeAchieved, Assessment: eventschema.OutcomeHuman,
					Evidence: []eventschema.EvidenceRef{wrongRef}},
			}
			if err := store.AppendBatch(ctx, []*eventschema.Envelope{
				prompt("coding", harness+"-jsonl", coding.Start, 80),
				prompt("exploration", harness+"-jsonl", exploration.Start, 100),
				prompt("outside", harness+"-jsonl", exploration.End, 999),
				prompt("wrong-source", "other", coding.Start, 999),
				apply("coding-applied", coding.Start, harness == "claude-code"),
				apply("outside-applied", coding.End, false),
				wrongAssessment,
			}); err != nil {
				t.Fatal(err)
			}

			verifyTasks := func() verify.Report {
				t.Helper()
				var report verify.Report
				output := runIntentTestCommand(t, newVerifyCmd(), "--intent", "--days", "1", "--each", "--json", "--db", db)
				if err := json.Unmarshal(output, &report); err != nil {
					t.Fatal(err)
				}
				for _, secret := range []string{"Repair the checkout", "guest checkout", "Explore billing"} {
					if bytes.Contains(output, []byte(secret)) {
						t.Fatalf("transcript text in comparison: %s", secret)
					}
				}
				return report
			}
			report := verifyTasks()
			if !report.Intent || !report.Observational() || report.BaselineCount != 1 || report.InterventionCount != 1 ||
				report.BaselineOutcomes.Achieved != 1 || report.InterventionOutcomes.Partial != 1 {
				t.Fatalf("unexpected intent comparison: %+v", report)
			}
			wantTokens := map[string]float64{coding.ExecutionID: 80, exploration.ExecutionID: 100}
			for _, attempt := range report.Attributed {
				id := string(attempt.Execution.ID)
				if tokens := attempt.Tokens.AmountOr(-1); tokens != wantTokens[id] || attempt.Intervened != (id == coding.ExecutionID) {
					t.Errorf("unexpected attributed attempt: %+v", attempt)
				}
			}
			if len(report.Attributed) != len(wantTokens) {
				t.Fatalf("got %d attempts, want %d", len(report.Attributed), len(wantTokens))
			}

			resumeIntentTranscript(t, root, harness, at, exploration.End.Add(time.Second))
			report = verifyTasks()
			if report.BaselineOutcomes.Unknown != 1 || report.BaselineOutcomes.Achieved != 0 ||
				report.InterventionOutcomes.Partial != 1 {
				t.Fatalf("a resumed task retained an old assessment: %+v", report)
			}
		})
	}
}

func TestReadIntentBoundsSnapshotToObservationTime(t *testing.T) {
	for _, harness := range []string{"claude-code", "codex"} {
		t.Run(harness, func(t *testing.T) {
			root := t.TempDir()
			at := time.Now().UTC().Truncate(time.Second).Add(-time.Hour)
			seedIntentTranscript(t, root, harness, at)
			lastPrompt := at.Add(20 * time.Minute)
			for _, test := range []struct {
				name                    string
				observation, until, end time.Time
				count                   int
			}{
				{"new task at observation", lastPrompt, time.Time{}, at.Add(19*time.Minute + time.Second + time.Nanosecond), 1},
				{"completion after observation", lastPrompt.Add(time.Nanosecond), at.Add(time.Hour), lastPrompt.Add(time.Nanosecond), 2},
				{"explicit earlier cutoff", at.Add(time.Hour), lastPrompt, at.Add(19*time.Minute + time.Second + time.Nanosecond), 1},
			} {
				t.Run(test.name, func(t *testing.T) {
					win := sessions.Window{Root: root, Source: harness, Until: test.until}
					tasks, err := reconstruct.ReadIntent(win, test.observation, 0)
					if err != nil {
						t.Fatal(err)
					}
					if len(tasks) != test.count {
						t.Fatalf("got %d tasks, want %d", len(tasks), test.count)
					}
					if !tasks[0].End.Equal(test.end) {
						t.Fatalf("task ends at %v, want %v", tasks[0].End, test.end)
					}
					if _, err := outcomes.SessionWindowReference(tasks[0].Window(), test.observation); err != nil {
						t.Fatal(err)
					}
				})
			}
		})
	}
}

func runIntentTestCommand(t *testing.T, cmd *cobra.Command, args ...string) []byte {
	t.Helper()
	var output bytes.Buffer
	cmd.SetOut(&output)
	cmd.SetArgs(args)
	if err := cmd.ExecuteContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	return output.Bytes()
}

const intentTestSession = "04cf5687-ef4e-4c50-a1ef-b413dc973c01"

func seedIntentTranscript(t *testing.T, root, harness string, at time.Time) {
	t.Helper()
	const session = intentTestSession
	prompts := []string{"Hey, let's get this going", "Repair the checkout timeout", "Go ahead", "Actually, limit the fix to guest checkout", "New task: Explore billing requirements"}
	var lines []string
	var file string
	if harness == "claude-code" {
		dir := filepath.Join(root, "project")
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		file = filepath.Join(dir, session+".jsonl")
	} else {
		file = filepath.Join(root, "rollout-"+at.Format("2006-01-02T15-04-05")+"-"+session+".jsonl")
		lines = append(lines, fmt.Sprintf(`{"type":"session_meta","timestamp":%q,"payload":{"id":%q}}`, at.Format(time.RFC3339), session))
	}
	for i, prompt := range prompts {
		// The third prompt resumes work after a pause beyond the idle gap.
		offset := []int{0, 1, 18, 19, 20}[i]
		start := at.Add(time.Duration(offset) * time.Minute)
		ts, end := start.Format(time.RFC3339), start.Add(time.Second).Format(time.RFC3339)
		if harness == "claude-code" {
			lines = append(lines,
				fmt.Sprintf(`{"type":"user","timestamp":%q,"sessionId":%q,"message":{"content":%q}}`, ts, session, prompt),
				fmt.Sprintf(`{"type":"assistant","timestamp":%q,"sessionId":%q,"message":{"content":[{"type":"text","text":"Done"}],"stop_reason":"end_turn"}}`, end, session),
			)
		} else {
			lines = append(lines,
				fmt.Sprintf(`{"type":"response_item","timestamp":%q,"payload":{"type":"message","role":"user","content":[{"type":"input_text","text":%q}]}}`, ts, prompt),
				fmt.Sprintf(`{"type":"event_msg","timestamp":%q,"payload":{"type":"task_complete"}}`, end),
			)
		}
	}
	if err := os.WriteFile(file, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func resumeIntentTranscript(t *testing.T, root, harness string, at, resume time.Time) {
	t.Helper()
	stamp := resume.Format(time.RFC3339)
	var file, line string
	if harness == "claude-code" {
		file = filepath.Join(root, "project", intentTestSession+".jsonl")
		line = fmt.Sprintf(`{"type":"user","timestamp":%q,"sessionId":%q,"message":{"content":"Go ahead"}}`, stamp, intentTestSession)
	} else {
		file = filepath.Join(root, "rollout-"+at.Format("2006-01-02T15-04-05")+"-"+intentTestSession+".jsonl")
		line = fmt.Sprintf(`{"type":"response_item","timestamp":%q,"payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"Go ahead"}]}}`, stamp)
	}
	f, err := os.OpenFile(file, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if _, err := f.WriteString(line + "\n"); err != nil {
		t.Fatal(err)
	}
}

func TestDetectIntentUsesOnlyCompletedVerifiersWithinTask(t *testing.T) {
	root := t.TempDir()
	db := filepath.Join(t.TempDir(), "events.db")
	at := time.Now().UTC().Truncate(time.Second).Add(-time.Hour)
	const session = intentTestSession
	var lines []string
	add := func(offset int, role, content string) {
		t.Helper()
		lines = append(lines, fmt.Sprintf(`{"timestamp":%q,"sessionId":%q,"type":%q,"message":{"content":%s}}`,
			at.Add(time.Duration(offset)*time.Second).Format(time.RFC3339), session, role, content))
	}
	add(0, "user", `"Repair checkout timeout handling"`)
	add(1, "assistant", `[{"type":"tool_use","id":"edit","name":"Edit"}]`)
	add(2, "assistant", `[{"type":"tool_use","id":"pass","name":"Bash","input":{"command":"go test ./checkout -run TestPrivateLabel"}}]`)
	add(3, "user", `[{"type":"tool_result","tool_use_id":"pass","content":"private test output"}]`)
	add(4, "assistant", `[{"type":"tool_use","id":"masked","name":"Bash","input":{"command":"go test ./checkout || true"}}]`)
	add(5, "user", `[{"type":"tool_result","tool_use_id":"masked","is_error":true}]`)
	add(6, "assistant", `[{"type":"tool_use","id":"crossing","name":"Bash","input":{"command":"go test ./checkout"}}]`)
	add(7, "assistant", `[{"type":"text","text":"Checkout done"}]`)
	add(8, "assistant", `[{"type":"tool_use","id":"compile","name":"Bash","input":{"command":"go test -c ./checkout"}}]`)
	add(9, "user", `[{"type":"tool_result","tool_use_id":"compile","is_error":true}]`)
	add(10, "user", `"New task: Repair billing error handling"`)
	add(11, "user", `[{"type":"tool_result","tool_use_id":"crossing","is_error":true}]`)
	add(12, "assistant", `[{"type":"tool_use","id":"racing","name":"Bash","input":{"command":"go test ./billing"}}]`)
	add(13, "assistant", `[{"type":"tool_use","id":"later-edit","name":"Edit"}]`)
	add(14, "user", `[{"type":"tool_result","tool_use_id":"racing","content":"passed"}]`)
	add(15, "assistant", `[{"type":"text","text":"Billing done"}]`)
	project := filepath.Join(root, "project")
	if err := os.Mkdir(project, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(project, session+".jsonl"), []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	store, err := sqlite.Open(ctx, db, sqlite.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	type row struct {
		reconstruct.IntentTask
		Outcome eventschema.OutcomeEvent
	}
	read := func() []row {
		t.Helper()
		var rows []row
		raw := runIntentTestCommand(t, newStoryCmd(&rootFlags{}), "--intent", "--json", "--root", root, "--source", "claude-code", "--db", db)
		if err := json.Unmarshal(raw, &rows); err != nil {
			t.Fatal(err)
		}
		if len(rows) != 2 {
			t.Fatalf("got %d tasks, want 2", len(rows))
		}
		return rows
	}
	rows := read()
	billing, checkout := rows[0], rows[1]
	scope := []string{"--story-root", root, "--story-source", "claude-code", "--db", db}
	cmd := newOutcomeDetectCmd()
	cmd.SetArgs(append([]string{billing.ExecutionID}, scope...))
	if err := cmd.ExecuteContext(ctx); err == nil || !strings.Contains(err.Error(), "no recognized verifier") {
		t.Fatalf("billing detection = %v, want no verifier", err)
	}
	output := runIntentTestCommand(t, newOutcomeDetectCmd(), append([]string{checkout.ExecutionID}, scope...)...)
	for _, withheld := range []string{"TestPrivateLabel", "private test output"} {
		if bytes.Contains(output, []byte(withheld)) {
			t.Fatalf("verifier output retained %q", withheld)
		}
	}
	rows = read()
	if rows[0].Outcome.Result != eventschema.OutcomeUnknown || rows[1].Outcome.Assessment != eventschema.OutcomeVerification ||
		rows[1].Outcome.Result != eventschema.OutcomeAchieved {
		t.Fatalf("unexpected assessed outcomes: %+v, %+v", rows[0].Outcome, rows[1].Outcome)
	}
}

func TestIntentReportsClaudeRateLimitSeparatelyFromOutcome(t *testing.T) {
	root := t.TempDir()
	project := filepath.Join(root, "project")
	if err := os.Mkdir(project, 0o700); err != nil {
		t.Fatal(err)
	}
	at := time.Now().UTC().Truncate(time.Second).Add(-time.Hour)
	var lines []string
	add := func(offset int, fields string) {
		lines = append(lines, fmt.Sprintf(`{"timestamp":%q,"sessionId":%q,%s}`,
			at.Add(time.Duration(offset)*time.Second).Format(time.RFC3339), intentTestSession, fields))
	}
	const limit = `"type":"assistant","isApiErrorMessage":true,"error":"rate_limit","message":{"content":[{"type":"text","text":"private provider message"}]}`
	add(0, `"type":"user","message":{"content":"Repair checkout timeout handling"}`)
	add(1, limit)
	add(2, `"type":"assistant","isSidechain":true,"message":{"content":"Background response"}`)
	add(3, `"type":"user","message":{"content":"New task: Repair billing error handling"}`)
	add(4, limit)
	add(5, `"type":"user","message":{"content":"Go ahead"}`)
	add(6, `"type":"assistant","message":{"content":"Earlier you hit a rate limit; billing is fixed."}`)
	add(7, `"type":"user","message":{"content":"New task: Update order handling"}`)
	add(8, `"type":"assistant","error":"rate_limit","message":{"content":"Example quoted rate limit."}`)
	add(9, `"type":"user","message":{"content":"New task: Update order status validation"}`)
	add(10, limit)
	add(11, `"type":"assistant","isApiErrorMessage":true,"error":{"code":"server_error"},"message":{"content":"Different API error"}`)
	if err := os.WriteFile(filepath.Join(project, intentTestSession+".jsonl"), []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	db := filepath.Join(t.TempDir(), "events.db")
	store, err := sqlite.Open(context.Background(), db, sqlite.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	args := []string{"--intent", "--root", root, "--source", "claude-code", "--db", db}
	type row struct {
		reconstruct.IntentTask
		Outcome eventschema.OutcomeEvent
	}
	var rows []row
	raw := runIntentTestCommand(t, newStoryCmd(&rootFlags{}), append([]string{"--json"}, args...)...)
	if err := json.Unmarshal(raw, &rows); err != nil {
		t.Fatal(err)
	}
	if len(rows) != 4 {
		t.Fatalf("got %d tasks, want 4", len(rows))
	}
	blocked := rows[3]
	if b := blocked.Blocker; b == nil || b.Kind != "rate_limit" || b.Source != "claude-code" || !b.ObservedAt.Equal(at.Add(time.Second)) {
		t.Fatalf("blocker = %+v, want the first task's rate limit", b)
	}
	for i, r := range rows {
		if r.Outcome.Result != eventschema.OutcomeUnknown {
			t.Errorf("task %d outcome = %s, want unknown", i, r.Outcome.Result)
		}
		if i < 3 && r.Blocker != nil {
			t.Errorf("task %d has an unexpected blocker: %+v", i, r.Blocker)
		}
	}
	prose := runIntentTestCommand(t, newStoryCmd(&rootFlags{}), args...)
	if bytes.Count(prose, []byte("Blocker: Claude Code hit a rate limit")) != 1 {
		t.Fatalf("expected one rate-limit blocker in text, got %s", prose)
	}
	if bytes.Contains(raw, []byte("private provider message")) || bytes.Contains(prose, []byte("private provider message")) {
		t.Fatal("report retained the provider's raw error message")
	}
}

func TestIntentReportsRateLimitsAcrossClients(t *testing.T) {
	at := time.Now().UTC().Truncate(time.Second).Add(-time.Hour)
	for _, tc := range []struct {
		source, label, provider string
	}{
		{source: "codex", label: "Codex"},
		{source: "copilot", label: "GitHub Copilot CLI"},
		{source: "opencode", label: "OpenCode via openrouter", provider: "openrouter"},
		{source: "pi", label: "Pi via openrouter", provider: "openrouter"},
	} {
		t.Run(tc.source, func(t *testing.T) {
			root := t.TempDir()
			write := seedProviderBlockerTranscript(t, root, tc.source, at)
			if tc.source == "opencode" {
				root = filepath.Join(root, "store.db")
			}
			db := filepath.Join(t.TempDir(), "events.db")
			store, err := sqlite.Open(context.Background(), db, sqlite.Options{})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = store.Close() })
			read := func() []struct {
				reconstruct.IntentTask
				Outcome eventschema.OutcomeEvent
			} {
				t.Helper()
				var rows []struct {
					reconstruct.IntentTask
					Outcome eventschema.OutcomeEvent
				}
				output := runIntentTestCommand(t, newStoryCmd(&rootFlags{}), "--intent", "--json", "--root", root, "--source", tc.source, "--db", db)
				if bytes.Contains(output, []byte("private error details")) {
					t.Fatal("provider error contents escaped into story output")
				}
				if err := json.Unmarshal(output, &rows); err != nil {
					t.Fatal(err)
				}
				if len(rows) != 2 {
					t.Fatalf("got %d tasks, want 2", len(rows))
				}
				return rows
			}

			write(false)
			rows := read()
			blocker := rows[1].Blocker
			if blocker == nil || blocker.Kind != "rate_limit" || blocker.Source != tc.source ||
				blocker.Provider != tc.provider || !blocker.ObservedAt.Equal(at.Add(time.Second)) {
				t.Fatalf("blocker = %+v", blocker)
			}
			if rows[1].Outcome.Result != eventschema.OutcomeUnknown || rows[0].Blocker != nil {
				t.Fatalf("quota evidence changed an outcome or crossed task boundaries: %+v", rows)
			}
			prose := runIntentTestCommand(t, newStoryCmd(&rootFlags{}), "--intent", "--root", root, "--source", tc.source, "--db", db)
			if !bytes.Contains(prose, []byte("Blocker: "+tc.label+" hit a rate limit")) {
				t.Fatalf("missing client name in text report: %s", prose)
			}

			write(true)
			if rows = read(); rows[1].Blocker != nil {
				t.Fatalf("successful retry left stale blocker: %+v", rows[1].Blocker)
			}
		})
	}
}

func seedProviderBlockerTranscript(t *testing.T, root, source string, at time.Time) func(bool) {
	t.Helper()
	const first = "Repair the checkout timeout"
	const next = "New task: audit billing"
	if source == "opencode" {
		return func(recovered bool) {
			t.Helper()
			db, err := sql.Open("sqlite", filepath.Join(root, "store.db"))
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = db.Close() })
			exec := func(statement string, args ...any) {
				t.Helper()
				if _, err := db.Exec(statement, args...); err != nil {
					t.Fatal(err)
				}
			}
			exec(`CREATE TABLE IF NOT EXISTS session_message (id TEXT PRIMARY KEY, session_id TEXT, type TEXT, time_created INTEGER, data TEXT)`)
			add := func(offset time.Duration, kind, data string) {
				t.Helper()
				stamp := at.Add(offset).UnixMilli()
				exec(`INSERT OR REPLACE INTO session_message VALUES (?, ?, ?, ?, ?)`, stamp, intentTestSession, kind, stamp, data)
			}
			add(0, "user", fmt.Sprintf(`{"text":%q}`, first))
			add(time.Second, "assistant", `{"model":{"providerID":"openrouter","id":"fixture"},"error":{"type":"api","status":429,"message":"private error details"}}`)
			// A persisted retry and an incomplete assistant row don't clear the blocker.
			add(time.Second*2, "assistant", `{"retry":{"attempt":1,"error":{"status":429}}}`)
			add(2*time.Minute, "user", fmt.Sprintf(`{"text":%q}`, next))
			if recovered {
				add(3*time.Second, "assistant", fmt.Sprintf(`{"time":{"completed":%d}}`, at.Add(3*time.Second).UnixMilli()))
			}
		}
	}

	if source == "pi" {
		return func(recovered bool) {
			t.Helper()
			stamp := func(delta time.Duration) string { return at.Add(delta).Format(time.RFC3339) }
			header := fmt.Sprintf(`{"type":"session","version":3,"id":%q,"cwd":"/projects/billing"}`, intentTestSession)
			message := func(id, parent string, delta time.Duration, data string) string {
				return fmt.Sprintf(`{"type":"message","id":%q,"parentId":%q,"timestamp":%q,"message":{%s}}`, id, parent, stamp(delta), data)
			}
			lines := []string{
				header,
				message("start", "", 0, fmt.Sprintf(`"role":"user","content":[{"type":"text","text":%q}]`, first)),
				message("error", "start", time.Second, `"role":"assistant","api":"openai-completions","provider":"openrouter","stopReason":"error","errorMessage":"429: private error details"`),
				message("abandoned", "error", 2*time.Second, `"role":"assistant","stopReason":"stop"`),
			}
			leaf := "error"
			if recovered {
				lines = append(lines, message("recovery", leaf, 3*time.Second, `"role":"assistant","stopReason":"toolUse"`))
				leaf = "recovery"
			}
			lines = append(lines, message("next", leaf, 2*time.Minute, fmt.Sprintf(`"role":"user","content":%q`, next)))
			if err := os.WriteFile(filepath.Join(root, "session.jsonl"), []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}

	var path string
	var wrap func(time.Time, string, string) string
	var promptKind, errorKind, replyKind string
	var prompt, failure, reply string
	if source == "codex" {
		path = filepath.Join(root, "rollout-"+at.Format("2006-01-02T15-04-05")+"-"+intentTestSession+".jsonl")
		wrap = func(at time.Time, kind, data string) string {
			channel := "event_msg"
			if kind == "message" || kind == "function_call" {
				channel = "response_item"
			}
			return fmt.Sprintf(`{"timestamp":%q,"type":%q,"payload":{"type":%q,%s}}`, at.Format(time.RFC3339), channel, kind, data)
		}
		promptKind, errorKind, replyKind = "message", "task_complete", "function_call"
		prompt = `"role":"user","content":[{"type":"input_text","text":%q}]`
		failure = `"error":{"codex_error_info":{"response_too_many_failed_attempts":{"http_status_code":429}},"message":"private error details"}`
		reply = `"name":"read","call_id":"read-1"`
	} else {
		path = filepath.Join(root, intentTestSession, "events.jsonl")
		wrap = func(at time.Time, kind, data string) string {
			return fmt.Sprintf(`{"timestamp":%q,"type":%q,"data":{%s}}`, at.Format(time.RFC3339), kind, data)
		}
		promptKind, errorKind, replyKind = "user.message", "session.error", "assistant.message"
		prompt = `"content":%q`
		failure = `"errorType":"quota","message":"private error details"`
		reply = `"content":"done"`
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	return func(recovered bool) {
		t.Helper()
		lines := []string{
			wrap(at, promptKind, fmt.Sprintf(prompt, first)),
			wrap(at.Add(time.Second), errorKind, failure),
		}
		if recovered {
			lines = append(lines, wrap(at.Add(3*time.Second), replyKind, reply))
		}
		lines = append(lines, wrap(at.Add(2*time.Minute), promptKind, fmt.Sprintf(prompt, next)))
		if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestIntentAutoKeepsClientSessionIDsSeparate(t *testing.T) {
	home := t.TempDir()
	codexHome, copilotHome := filepath.Join(home, "codex"), filepath.Join(home, "copilot")
	t.Setenv("CODEX_HOME", codexHome)
	t.Setenv("COPILOT_HOME", copilotHome)
	at := time.Now().UTC().Truncate(time.Second).Add(-time.Hour)
	seedProviderBlockerTranscript(t, filepath.Join(codexHome, "sessions"), "codex", at)(false)
	seedProviderBlockerTranscript(t, filepath.Join(copilotHome, "session-state"), "copilot", at)(true)

	var tasks []reconstruct.IntentTask
	output := runIntentTestCommand(t, newStoryCmd(&rootFlags{}), "--intent", "--json")
	if err := json.Unmarshal(output, &tasks); err != nil {
		t.Fatal(err)
	}
	if len(tasks) != 4 {
		t.Fatalf("got %d tasks, want 4 across both clients", len(tasks))
	}
	blocked := 0
	for _, task := range tasks {
		if task.Harness == "copilot" {
			raw := runIntentTestCommand(t, newOutcomeDetectCmd(), task.ExecutionID, "--dry-run", "--story-source", "copilot")
			var preview reconstruct.OutcomePreview
			if err := json.Unmarshal(raw, &preview); err != nil {
				t.Fatal(err)
			}
			if preview.Result != eventschema.OutcomeUnknown || preview.Assessment != "" || preview.Harness != "copilot" ||
				!strings.Contains(preview.Caveat, "unavailable for this harness") {
				t.Fatalf("unsupported harness preview = %+v", preview)
			}
		}
		if task.Blocker != nil {
			blocked++
			if task.Harness != "codex" || task.Blocker.Source != "codex" {
				t.Fatalf("blocker crossed clients: %+v", task)
			}
		}
	}
	if blocked != 1 {
		t.Fatalf("got %d blocked tasks, want 1", blocked)
	}
}

func TestGeminiIntentReplaysSavedConversation(t *testing.T) {
	root := t.TempDir()
	chats := filepath.Join(root, "checkout", "chats")
	t.Setenv("GEMINI_CLI_HOME", filepath.Join(root, "unrelated"))
	if err := os.MkdirAll(chats, 0o700); err != nil {
		t.Fatal(err)
	}
	stamp := time.Now().UTC().Add(-time.Hour).Truncate(time.Second)
	message := func(id, kind string, at time.Time, content string) string {
		return fmt.Sprintf(`{"id":%q,"type":%q,"timestamp":%q,"content":%s}`, id, kind, at.Format(time.RFC3339), content)
	}
	legacy := message("legacy", "user", stamp, `"Inspect the legacy billing export"`)
	stream := []string{
		`{"sessionId":"gemini-replay","kind":"main"}`,
		message("intent", "user", stamp, `[{"text":"Inspect the checkout receipts"}]`),
		message("answer", "gemini", stamp.Add(time.Second), `[{"text":"a response"}]`),
		message("removed", "user", stamp.Add(2*time.Second), `"New task: discard the old direction"`),
		`{"$rewindTo":"removed"}`,
		message("notice", "error", stamp.Add(3*time.Second), `[{"text":"429: private error details"}]`),
		`{"$patch":{"updates":[{"id":"intent","content":[{"text":"Inspect the receipts for renewal discrepancies"}]}]}}`,
	}
	for name, contents := range map[string]string{
		"session-legacy.json":    `{"sessionId":"gemini-legacy","messages":[` + legacy + `]}`,
		"session-current.jsonl":  strings.Join(stream, "\n") + "\n",
		"session-subagent.jsonl": `{"sessionId":"gemini-subagent","kind":"subagent"}` + "\n" + legacy,
	} {
		if err := os.WriteFile(filepath.Join(chats, name), []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	output := runIntentTestCommand(t, newStoryCmd(&rootFlags{}), "--intent", "--json", "--root", root, "--source", "gemini-cli")
	var rows []reconstruct.IntentTask
	if err := json.Unmarshal(output, &rows); err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || !bytes.Contains(output, []byte("Inspect the receipts for renewal discrepancies")) ||
		!bytes.Contains(output, []byte("Inspect the legacy billing export")) {
		t.Fatalf("expected one legacy task and one patched task, got %s", output)
	}
	for _, row := range rows {
		if row.Harness != "gemini-cli" || row.Blocker != nil {
			t.Fatalf("unexpected task or blocker: %+v", row)
		}
	}
	if bytes.Contains(output, []byte("private error details")) || bytes.Contains(output, []byte("discard the old direction")) {
		t.Fatal("notification text or discarded message escaped the transcript reader")
	}
}

func TestDetectCodexIntentStoresScopedVerifierEvidence(t *testing.T) {
	root := t.TempDir()
	db := filepath.Join(t.TempDir(), "events.db")
	at := time.Now().UTC().Truncate(time.Second).Add(-time.Hour)
	path := filepath.Join(root, "rollout-"+at.Format("2006-01-02T15-04-05")+"-"+intentTestSession+".jsonl")
	row := func(offset int, kind, payload string) string {
		ts := at.Add(time.Duration(offset) * time.Second).Format(time.RFC3339)
		return fmt.Sprintf(`{"timestamp":%q,"type":%q,"payload":%s}`, ts, kind, payload)
	}
	output := "Chunk ID: fee2\nWall time: 0.1 seconds\nProcess exited with code 0\nFinal output:\nprivate verifier output"
	lines := []string{
		row(0, "session_meta", fmt.Sprintf(`{"id":%q}`, intentTestSession)),
		row(1, "response_item", `{"type":"message","role":"user","content":[{"type":"input_text","text":"Repair checkout timeout handling"}]}`),
		row(2, "response_item", `{"type":"function_call","name":"exec_command","call_id":"test-call","arguments":"{\"cmd\":\"go test ./checkout -run TestPrivateLabel\"}"}`),
		row(3, "response_item", fmt.Sprintf(`{"type":"function_call_output","call_id":"test-call","output":%q}`, output)),
		row(4, "event_msg", `{"type":"task_complete"}`),
		row(1810, "response_item", `{"type":"message","role":"user","content":[{"type":"input_text","text":"Repair a separate retry failure"}]}`),
		row(1811, "response_item", `{"type":"function_call","name":"exec_command","call_id":"retry-test","arguments":"{\"cmd\":\"go test ./retry\"}"}`),
		row(1812, "response_item", fmt.Sprintf(`{"type":"function_call_output","call_id":"retry-test","output":%q}`, output)),
		row(1813, "response_item", `{"type":"function_call","name":"exec_command","call_id":"fmt","arguments":"{\"cmd\":\"gofmt -w retry.go\"}"}`),
		row(1814, "response_item", fmt.Sprintf(`{"type":"function_call_output","call_id":"fmt","output":%q}`, output)),
		row(1815, "event_msg", `{"type":"task_complete"}`),
	}
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	store, err := sqlite.Open(context.Background(), db, sqlite.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	type view struct {
		reconstruct.IntentTask
		Outcome eventschema.OutcomeEvent
	}
	read := func() []view {
		t.Helper()
		var rows []view
		raw := runIntentTestCommand(t, newStoryCmd(&rootFlags{}), "--intent", "--json", "--root", root, "--source", "codex", "--db", db)
		if err := json.Unmarshal(raw, &rows); err != nil {
			t.Fatal(err)
		}
		if len(rows) != 2 {
			t.Fatalf("got %d tasks, want 2", len(rows))
		}
		return rows
	}
	rows := read()
	initial := rows[1]
	if initial.Outcome.Result != eventschema.OutcomeUnknown {
		t.Fatalf("initial outcome = %s, want unknown", initial.Outcome.Result)
	}
	previewDB := filepath.Join(t.TempDir(), "preview.db")
	for _, tc := range []struct {
		task   view
		result eventschema.OutcomeResult
		caveat string
	}{
		{initial, eventschema.OutcomeAchieved, "verifier after the last edit passed"},
		{rows[0], eventschema.OutcomeUnknown, "Possible edits continued after a completed verifier started"},
	} {
		raw := runIntentTestCommand(t, newOutcomeDetectCmd(), tc.task.ExecutionID, "--dry-run",
			"--story-root", root, "--story-source", "codex", "--db", previewDB)
		var preview reconstruct.OutcomePreview
		if err := json.Unmarshal(raw, &preview); err != nil {
			t.Fatal(err)
		}
		if preview.ExecutionID != tc.task.ExecutionID || preview.WorkID != tc.task.WorkID || preview.Harness != "codex" ||
			preview.Result != tc.result || !strings.Contains(preview.Caveat, tc.caveat) {
			t.Fatalf("unexpected preview: %+v", preview)
		}
		if preview.Result == eventschema.OutcomeAchieved && (preview.Assessment != eventschema.OutcomeVerification || len(preview.Evidence) != 2) {
			t.Fatalf("verified preview lacks scoped evidence: %+v", preview)
		}
		if preview.Result == eventschema.OutcomeUnknown && (preview.Assessment != "" || len(preview.Evidence) != 0) {
			t.Fatalf("unknown preview contains an assessment: %+v", preview)
		}
		for _, withheld := range []string{"Repair checkout", "TestPrivateLabel", "private verifier output"} {
			if bytes.Contains(raw, []byte(withheld)) {
				t.Fatalf("outcome preview retained %q", withheld)
			}
		}
	}
	if _, err := os.Stat(previewDB); !os.IsNotExist(err) {
		t.Fatalf("preview database should be absent, stat error = %v", err)
	}

	raw := runIntentTestCommand(t, newOutcomeDetectCmd(), initial.ExecutionID, "--story-root", root, "--story-source", "codex", "--db", db)
	for _, withheld := range []string{"Repair checkout", "TestPrivateLabel", "private verifier output"} {
		if bytes.Contains(raw, []byte(withheld)) {
			t.Fatalf("outcome retained %q", withheld)
		}
	}
	if !bytes.Contains(raw, []byte(`"codex_rollout"`)) {
		t.Fatal("outcome is missing Codex verifier provenance")
	}
	after := read()[1].Outcome
	if after.Result != eventschema.OutcomeAchieved || after.Assessment != eventschema.OutcomeVerification {
		t.Fatalf("unexpected assessed outcome: %+v", after)
	}

	cmd := newOutcomeDetectCmd()
	cmd.SetArgs([]string{rows[0].ExecutionID, "--story-root", root, "--story-source", "codex", "--db", db})
	if err := cmd.ExecuteContext(context.Background()); err == nil || !strings.Contains(err.Error(), "Possible edits continued after a completed verifier started.") {
		t.Fatalf("post-edit detection = %v, want superseded verifier diagnostic", err)
	}
	if result := read()[0].Outcome.Result; result != eventschema.OutcomeUnknown {
		t.Fatalf("post-edit outcome = %s, want unknown", result)
	}
}
