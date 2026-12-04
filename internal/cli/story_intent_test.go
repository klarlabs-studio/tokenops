package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"go.klarlabs.de/tokenops/internal/capability/reconstruct"
	"go.klarlabs.de/tokenops/internal/capability/uniteconomics"
	"go.klarlabs.de/tokenops/internal/contexts/observability/analytics"
	"go.klarlabs.de/tokenops/internal/storage/sqlite"
	"go.klarlabs.de/tokenops/pkg/eventschema"
)

func TestIntentOutcomeFromLocalTranscripts(t *testing.T) {
	for _, harness := range []string{"claude-code", "codex"} {
		t.Run(harness, func(t *testing.T) {
			ctx := context.Background()
			root := t.TempDir()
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
