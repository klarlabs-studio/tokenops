package reconstruct

import (
	"fmt"
	"time"

	"go.klarlabs.de/tokenops/internal/capability/outcomes"
	"go.klarlabs.de/tokenops/internal/capability/sessions"
	"go.klarlabs.de/tokenops/pkg/eventschema"
)

// FindIntent resolves an execution ID against the current transcript snapshot.
func FindIntent(id string, w sessions.Window, at time.Time) (IntentTask, error) {
	tasks, readErr := ReadIntent(w, at, 0)
	for _, task := range tasks {
		if task.ExecutionID == id {
			return task, nil
		}
	}
	if readErr != nil {
		return IntentTask{}, readErr
	}
	return IntentTask{}, fmt.Errorf("intent execution %q was not found; refresh 'tokenops story --intent' and use the same transcript options", id)
}

// OutcomePreview is the result of reading verification evidence without recording an assessment.
type OutcomePreview struct {
	ExecutionID string                        `json:"execution_id"`
	WorkID      string                        `json:"work_id,omitempty"`
	Harness     string                        `json:"harness"`
	Result      eventschema.OutcomeResult     `json:"result"`
	Assessment  eventschema.OutcomeAssessment `json:"assessment,omitempty"`
	Caveat      string                        `json:"caveat,omitempty"`
	Evidence    []eventschema.EvidenceRef     `json:"evidence,omitempty"`
}

// DetectIntentOutcome checks one task snapshot and attaches its bounded evidence.
func DetectIntentOutcome(task IntentTask, decisionID, root string, at time.Time) (*eventschema.Envelope, outcomes.VerificationGap, error) {
	window := task.Window()
	ref, err := outcomes.SessionWindowReference(window, at)
	if err != nil {
		return nil, "", err
	}
	var env *eventschema.Envelope
	var gap outcomes.VerificationGap
	switch task.Harness {
	case "claude-code":
		env, gap, err = outcomes.DetectWindow(task.ExecutionID, decisionID, root, window)
	case "codex":
		env, gap, err = outcomes.DetectCodexWindow(task.ExecutionID, decisionID, root, window)
	default:
		return nil, "Automatic transcript verification is unavailable for this harness.", nil
	}
	if env != nil {
		env.Timestamp = at
		env.Association.Work = task.WorkID
		out := env.Payload.(*eventschema.OutcomeEvent)
		out.Evidence = append(out.Evidence, ref)
	}
	return env, gap, err
}

// PreviewOutcome builds the read-only response from a detected result or an evidence gap.
func PreviewOutcome(task IntentTask, env *eventschema.Envelope, gap outcomes.VerificationGap) OutcomePreview {
	preview := OutcomePreview{ExecutionID: task.ExecutionID, WorkID: task.WorkID, Harness: task.Harness,
		Result: eventschema.OutcomeUnknown, Caveat: string(gap)}
	if env != nil {
		out := env.Payload.(*eventschema.OutcomeEvent)
		preview.Result, preview.Assessment, preview.Caveat, preview.Evidence = out.Result, out.Assessment, out.Caveat, out.Evidence
	} else if preview.Caveat == "" {
		preview.Caveat = "No recognized verifier result was found after the final edit."
	}
	return preview
}
