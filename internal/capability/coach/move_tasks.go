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
	Followup   *MoveTaskFollowup             `json:"followup,omitempty"`
	linkedSHA  string
	execution  string
}

type taskEventReader interface {
	EachMatching(context.Context, sqlite.Filter, func(*eventschema.Envelope) error) error
}

// MoveTaskOutcomes reads the recent tasks that can be joined through one
// explicit session, workflow and execution. Multiple moves in one session
// cannot be credited independently. These results are descriptive.
func MoveTaskOutcomes(ctx context.Context, sessions []moveverify.SessionFile, events taskEventReader, opts MoveTaskOptions) ([]MoveTaskEvidence, error) {
	type candidate struct {
		session  moveverify.SessionFile
		evidence MoveTaskEvidence
		assigned time.Time
	}
	var candidates []candidate
	uses := map[string]int{}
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
			candidates = append(candidates, candidate{session, evidence, call.At})
			uses[evidence.execution]++
		}
	}
	var results []MoveTaskEvidence
	followup := opts.reader()
	for _, c := range candidates {
		evidence := c.evidence
		if uses[evidence.execution] != 1 {
			continue
		}
		if evidence.linkedSHA != "" {
			evidence.Followup = followup(ctx, c.session, evidence.linkedSHA, c.assigned)
			if err := ctx.Err(); err != nil {
				return nil, err
			}
		}
		results = append(results, evidence)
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
	var assessedID string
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
			assessedID = id
			break
		}
	}
	resolved := outcomes.Resolve(assessments)
	var assessedAt, latest time.Time
	var conflicting bool
	for _, e := range assessments {
		p := e.Payload.(*eventschema.OutcomeEvent)
		conflicting = conflicting || p.Result != resolved.Result
		if assessedAt.IsZero() || e.Timestamp.Before(assessedAt) {
			assessedAt = e.Timestamp
		}
		if e.Timestamp.After(latest) {
			latest = e.Timestamp
		}
	}
	if conflicting {
		assessedAt = latest
	}
	if assessedAt.IsZero() || resolved.Result == eventschema.OutcomeUnknown || resolved.Result == "" {
		return MoveTaskEvidence{}, false, nil
	}
	result := MoveTaskEvidence{
		Kind: call.Kind, RandomAssignment: *call.Assignment, Held: call.Held,
		Result: resolved.Result, Assessment: resolved.Assessment, linkedSHA: uniqueMergeScope(assessments), execution: assessedID,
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

// uniqueMergeScope withholds delayed attribution when assessments of the
// selected execution name different commits.
func uniqueMergeScope(assessments []*eventschema.Envelope) string {
	var sha string
	for _, e := range assessments {
		for _, candidate := range outcomes.MergedPRScopes(e) {
			if sha != "" && candidate != sha {
				return ""
			}
			sha = candidate
		}
	}
	return sha
}

// PoolMoveTaskOutcomes uses only decisive human task assessments. Delayed
// signals are displayed separately from the binary human assessment.
func PoolMoveTaskOutcomes(tasks []MoveTaskEvidence) []mv.PooledTaskBound {
	type cohort struct {
		kind string
		mv.RandomAssignment
	}
	counts := make(map[cohort]mv.RandomizedCount)
	for _, t := range tasks {
		if t.Assessment != eventschema.OutcomeHuman ||
			(t.Result != eventschema.OutcomeAchieved && t.Result != eventschema.OutcomeNotAchieved) {
			continue
		}
		k := cohort{t.Kind, t.RandomAssignment}
		c := counts[k]
		c.Kind, c.RandomAssignment = t.Kind, t.RandomAssignment
		bad := t.Result == eventschema.OutcomeNotAchieved
		if t.Held {
			c.Held++
			if bad {
				c.HeldBad++
			}
		} else {
			c.Moved++
			if bad {
				c.MovedBad++
			}
		}
		counts[k] = c
	}
	all := make([]mv.RandomizedCount, 0, len(counts))
	for _, c := range counts {
		all = append(all, c)
	}
	return mv.PoolTaskBounds(all)
}
