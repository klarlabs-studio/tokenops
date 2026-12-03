package coach

import (
	"context"
	"time"

	"go.klarlabs.de/tokenops/internal/capability/outcomes"
	mv "go.klarlabs.de/tokenops/internal/contexts/coaching/moveverdict"
	"go.klarlabs.de/tokenops/internal/infra/moveverify"
	"go.klarlabs.de/tokenops/internal/storage/sqlite"
	"go.klarlabs.de/tokenops/pkg/eventschema"
)

// MoveTaskEvidence is one explicitly correlated task's adjudicated outcome.
// Tokens count proxy requests from the move until the recorded assessment.
type MoveTaskEvidence struct {
	Kind string `json:"kind"`
	mv.RandomAssignment
	Held       bool                          `json:"held"`
	Tokens     int64                         `json:"tokens"`
	Requests   int                           `json:"requests"`
	Result     eventschema.OutcomeResult     `json:"result"`
	Assessment eventschema.OutcomeAssessment `json:"assessment"`
}

type taskEventReader interface {
	EachMatching(context.Context, sqlite.Filter, func(*eventschema.Envelope) error) error
}

// MoveTaskOutcomes reads the recent tasks that can be joined through one
// explicit session, workflow and execution. Multiple moves in one session
// cannot be credited independently. These results are descriptive.
func MoveTaskOutcomes(ctx context.Context, sessions []moveverify.SessionFile, events taskEventReader) ([]MoveTaskEvidence, error) {
	var results []MoveTaskEvidence
	for _, session := range sessions {
		call := isolatedAssignment(session)
		if call == nil {
			continue
		}
		evidence, ok, err := readMoveTask(ctx, events, session.Session, *call)
		if err != nil {
			return nil, err
		}
		if ok {
			results = append(results, evidence)
		}
	}
	return results, nil
}

func isolatedAssignment(session moveverify.SessionFile) *mv.Observation {
	if session.Pending || session.Session == "" {
		return nil
	}
	var candidate *mv.Observation
	for i, call := range session.Calls {
		if !call.Moved && !call.Held {
			continue
		}
		a := call.Assignment
		if candidate != nil || call.Moved == call.Held || call.At.IsZero() ||
			a == nil || a.HoldoutPercent <= 0 || a.AssignedFrom == "" || a.AssignedTo == "" {
			return nil
		}
		candidate = &session.Calls[i]
	}
	return candidate
}

type taskPrompt struct {
	start, end time.Time
	tokens     int64
	counted    bool
}

func readMoveTask(ctx context.Context, events taskEventReader, session string, call mv.Observation) (MoveTaskEvidence, bool, error) {
	var workflow, execution string
	var mixed bool
	var prompts []taskPrompt
	err := events.EachMatching(ctx, sqlite.Filter{Type: eventschema.EventTypePrompt, Source: "proxy", SessionID: session, Since: call.At},
		func(e *eventschema.Envelope) error {
			p, ok := e.Payload.(*eventschema.PromptEvent)
			if !ok {
				return nil
			}
			if execution == "" {
				workflow, execution = p.WorkflowID, e.Association.Execution
			}
			if workflow == "" || execution == "" || workflow != p.WorkflowID || execution != e.Association.Execution {
				mixed = true
			}
			tokens := p.TotalTokens
			if tokens == 0 {
				tokens = p.InputTokens + p.OutputTokens
			}
			prompts = append(prompts, taskPrompt{e.Timestamp, e.Timestamp.Add(p.Latency), tokens, p.TokensCounted()})
			return nil
		})
	if err != nil || mixed || execution == "" {
		return MoveTaskEvidence{}, false, err
	}
	var assessments []*eventschema.Envelope
	for _, id := range []string{execution, workflow} {
		err := events.EachMatching(ctx, sqlite.Filter{Type: eventschema.EventTypeOutcome, Execution: id, Since: call.At},
			func(e *eventschema.Envelope) error {
				if p, ok := e.Payload.(*eventschema.OutcomeEvent); ok && p.Assessment == eventschema.OutcomeHuman {
					assessments = append(assessments, e)
				}
				return nil
			})
		if err != nil {
			return MoveTaskEvidence{}, false, err
		}
		if len(assessments) > 0 {
			break
		}
	}
	resolved := outcomes.Resolve(assessments)
	var assessedAt time.Time
	for _, e := range assessments {
		if p := e.Payload.(*eventschema.OutcomeEvent); p.Assessment == resolved.Assessment && e.Timestamp.After(assessedAt) {
			assessedAt = e.Timestamp
		}
	}
	if assessedAt.IsZero() || resolved.Result == eventschema.OutcomeUnknown || resolved.Result == "" {
		return MoveTaskEvidence{}, false, nil
	}
	result := MoveTaskEvidence{
		Kind: call.Kind, RandomAssignment: *call.Assignment, Held: call.Held,
		Result: resolved.Result, Assessment: resolved.Assessment,
	}
	for _, p := range prompts {
		if !p.start.Before(assessedAt) {
			continue
		}
		if !p.counted || p.end.After(assessedAt) {
			return MoveTaskEvidence{}, false, nil
		}
		result.Tokens += p.tokens
		result.Requests++
	}
	return result, result.Requests > 0, nil
}
