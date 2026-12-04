package verify

import (
	"testing"
	"time"

	"go.klarlabs.de/tokenops/internal/capability/reconstruct"
	"go.klarlabs.de/tokenops/pkg/eventschema"
)

func TestIntentJoinRequiresOneTaskForSessionEvidence(t *testing.T) {
	at := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	const session = "shared-session"
	_, join := newIntentJoin([]reconstruct.IntentTask{
		{SessionID: session, Harness: "codex", WorkID: "work:codex", ExecutionID: "exec:intent:codex", Start: at, End: at.Add(time.Minute)},
		{SessionID: session, Harness: "claude-code", WorkID: "work:claude", ExecutionID: "exec:intent:claude", Start: at, End: at.Add(time.Minute)},
	})
	event := &eventschema.Envelope{
		Timestamp: at, Association: eventschema.Association{Actor: "session:" + session},
		Payload: &eventschema.OptimizationEvent{Decision: eventschema.OptimizationDecisionApplied},
	}
	if got := join.link(event); got != nil {
		t.Fatalf("ambiguous actor evidence joined to %s", got.Association.Execution)
	}
	event.Association.Work = "work:claude"
	if got := join.link(event); got == nil || got.Association.Execution != "exec:intent:claude" {
		t.Fatalf("work-scoped evidence lost its association: %+v", got)
	}
	usage := &eventschema.Envelope{
		Timestamp: at, Source: "codex-jsonl",
		Payload: &eventschema.PromptEvent{SessionID: session},
	}
	if got := join.link(usage); got == nil || got.Association.Execution != "exec:intent:codex" {
		t.Fatalf("native usage lost its source association: %+v", got)
	}
}
