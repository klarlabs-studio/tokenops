package verify

import (
	"context"
	"time"

	"go.klarlabs.de/tokenops/internal/capability/reconstruct"
	"go.klarlabs.de/tokenops/internal/contexts/governance/agentdx"
	"go.klarlabs.de/tokenops/internal/contexts/spend/vendorusage/claudecodejsonl"
	"go.klarlabs.de/tokenops/internal/contexts/spend/vendorusage/codexjsonl"
	"go.klarlabs.de/tokenops/internal/contexts/work"
	"go.klarlabs.de/tokenops/internal/storage/sqlite"
	"go.klarlabs.de/tokenops/pkg/eventschema"
)

type intentJoin struct {
	byExecution map[string]reconstruct.IntentTask
	byActor     map[string][]reconstruct.IntentTask
}

func newIntentJoin(tasks []reconstruct.IntentTask) ([]reconstruct.Work, *intentJoin) {
	rs := make([]reconstruct.Work, 0, len(tasks))
	join := &intentJoin{
		byExecution: make(map[string]reconstruct.IntentTask, len(tasks)),
		byActor:     make(map[string][]reconstruct.IntentTask),
	}
	for _, task := range tasks {
		actor := "session:" + task.SessionID
		exec := work.Attempt(work.ID(task.ExecutionID), work.ID(task.WorkID), work.ActorID(actor), task.Start)
		// The execution attribution interval includes EndedAt. A transcript
		// snapshot excludes its End, which can be the next task's start.
		exec.EndedAt = task.End.Add(-time.Nanosecond)
		rs = append(rs, reconstruct.Work{Execution: exec})
		join.byExecution[task.ExecutionID] = task
		join.byActor[actor] = append(join.byActor[actor], task)
	}
	return rs, join
}

// link keeps direct associations and links unassigned evidence only when
// one task owns its timestamp. An assessment also needs the exact snapshot.
func (j *intentJoin) link(env *eventschema.Envelope) *eventschema.Envelope {
	if id := env.Association.Execution; id != "" {
		if _, ok := env.Payload.(*eventschema.OutcomeEvent); ok && reconstruct.IsIntentExecution(id) {
			task, exists := j.byExecution[id]
			if !exists || !task.MatchesAssessment(env) {
				return nil
			}
		}
		return env
	}
	if _, ok := env.Payload.(*eventschema.OutcomeEvent); ok {
		return nil
	}
	if env.Correlation.Experiment != "" {
		// An experiment ID does not identify the execution that received
		// treatment. Keep lifecycle records so unlinked assignments still
		// prevent a randomized comparison.
		if _, ok := env.Payload.(*eventschema.ExperimentEvent); !ok {
			return nil
		}
		metadata := *env
		metadata.Association.Actor = ""
		return &metadata
	}
	actor := env.Association.Actor
	var source string
	if actor == "" {
		if prompt, ok := env.Payload.(*eventschema.PromptEvent); ok && prompt.SessionID != "" {
			source, actor = env.Source, "session:"+prompt.SessionID
		}
	}
	var execution string
	for _, task := range j.byActor[actor] {
		if env.Association.Work != "" && env.Association.Work != task.WorkID {
			continue
		}
		if (source != "" && intentUsageSource(task) != source) || !task.Window().Includes(env.Timestamp) {
			continue
		}
		if execution != "" {
			return nil
		}
		execution = task.ExecutionID
	}
	if execution == "" {
		return nil
	}
	linked := *env
	linked.Association.Execution = execution
	return &linked
}

// readUsage reads native prompt records indexed by session ID, which those
// collectors persist independently of the execution and actor associations.
func (j *intentJoin) readUsage(ctx context.Context, events EventReader, actors []string, keep func(*eventschema.Envelope)) error {
	for _, actor := range actors {
		filters := make(map[string]sqlite.Filter)
		for _, task := range j.byActor[actor] {
			source := intentUsageSource(task)
			f, ok := filters[source]
			if !ok {
				f = sqlite.Filter{Type: eventschema.EventTypePrompt, Source: source, SessionID: task.SessionID, Since: task.Start, Until: task.End}
			}
			if task.Start.Before(f.Since) {
				f.Since = task.Start
			}
			if task.End.After(f.Until) {
				f.Until = task.End
			}
			filters[source] = f
		}
		for _, f := range filters {
			if err := events.EachMatching(ctx, f, func(env *eventschema.Envelope) error {
				if env == nil || env.Association.Execution != "" || env.Correlation.Experiment != "" || env.Association.Actor != "" {
					return nil // Already considered by the linked query, or explicitly owned elsewhere.
				}
				keep(env)
				return nil
			}); err != nil {
				return err
			}
		}
	}
	return nil
}

func intentUsageSource(task reconstruct.IntentTask) string {
	switch task.Harness {
	case string(agentdx.SourceClaudeCode):
		return claudecodejsonl.SourceTag
	case string(agentdx.SourceCodex):
		return codexjsonl.SourceTag
	default:
		return ""
	}
}
