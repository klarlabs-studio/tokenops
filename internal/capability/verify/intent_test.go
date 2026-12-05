package verify

import (
	"strings"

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

func TestIntentExperimentEvidenceRequiresAnExecution(t *testing.T) {
	at := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	const actor = "session:shared-session"
	const experiment = "experiment:one"
	rs, join := newIntentJoin([]reconstruct.IntentTask{
		{SessionID: "shared-session", Harness: "codex", WorkID: "work:codex", ExecutionID: "exec:intent:codex", Start: at, End: at.Add(time.Minute)},
		{SessionID: "shared-session", Harness: "claude-code", WorkID: "work:claude", ExecutionID: "exec:intent:claude", Start: at, End: at.Add(time.Minute)},
	})
	applied := &eventschema.Envelope{
		Timestamp: at, Association: eventschema.Association{Actor: actor},
		Correlation: eventschema.Correlation{Experiment: experiment},
		Payload:     &eventschema.OptimizationEvent{Decision: eventschema.OptimizationDecisionApplied},
	}
	assignment := &eventschema.Envelope{
		Timestamp: at, Association: eventschema.Association{Actor: actor},
		Correlation: eventschema.Correlation{Experiment: experiment},
		Payload:     &eventschema.ExperimentEvent{Stage: eventschema.ExperimentAssigned, Pair: 1, Assignment: "variant"},
	}

	ambiguous := CompareReconstructedExperiment(rs, []*eventschema.Envelope{join.link(applied), join.link(assignment)}, experiment)
	if ambiguous.BaselineCount != 2 || ambiguous.InterventionCount != 0 {
		t.Fatalf("unlinked evidence changed the cohorts: %d baseline, %d intervention", ambiguous.BaselineCount, ambiguous.InterventionCount)
	}
	if !strings.Contains(ambiguous.RandomizedFallbackReason, "unlinked assignments") {
		t.Fatalf("unlinked assignment lost its diagnostic: %q", ambiguous.RandomizedFallbackReason)
	}
	for _, attempt := range ambiguous.Attributed {
		if attempt.Events != 0 {
			t.Errorf("unlinked experiment records attributed to %s", attempt.Execution.ID)
		}
	}

	applied.Association.Execution = "exec:intent:claude"
	linked := CompareReconstructedExperiment(rs, []*eventschema.Envelope{join.link(applied)}, experiment)
	for _, attempt := range linked.Attributed {
		if attempt.Intervened != (attempt.Execution.ID == "exec:intent:claude") {
			t.Errorf("execution-linked treatment attributed incorrectly: %+v", attempt)
		}
	}
}
