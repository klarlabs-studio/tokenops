package coach

import (
	"context"
	"path/filepath"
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
	results, err := MoveTaskOutcomes(ctx, sessions, store)
	if err != nil || len(results) != 1 || results[0].Tokens != 35 || results[0].Requests != 2 ||
		results[0].Result != eventschema.OutcomeAchieved || results[0].Assessment != eventschema.OutcomeHuman {
		t.Fatalf("whole-task evidence = %+v, %v", results, err)
	}

	sessions[0].Calls = append(sessions[0].Calls, assignment)
	results, err = MoveTaskOutcomes(ctx, sessions, store)
	if err != nil || len(results) != 0 {
		t.Fatalf("overlapping assignments produced evidence = %+v, %v", results, err)
	}
}
