package reconstruct

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"go.klarlabs.de/tokenops/internal/capability/outcomes"
	"go.klarlabs.de/tokenops/internal/capability/sessions"
	"go.klarlabs.de/tokenops/internal/contexts/governance/agentdx"
	"go.klarlabs.de/tokenops/internal/contexts/governance/story"
	"go.klarlabs.de/tokenops/pkg/eventschema"
)

// IntentTask is the local display of intent and the observed interval
// that can be assessed. The text is never included in an outcome event.
type IntentTask struct {
	WorkID      string         `json:"work_id"`
	ExecutionID string         `json:"execution_id"`
	SessionID   string         `json:"session_id"`
	Harness     string         `json:"harness"`
	Start       time.Time      `json:"start"`
	End         time.Time      `json:"end_exclusive"`
	Boundary    string         `json:"boundary"`
	Intent      story.Intent   `json:"intent"`
	Blocker     *IntentBlocker `json:"blocker,omitempty"`
}

// IntentBlocker is a harness observation about execution, separate from its outcome.
type IntentBlocker struct {
	Kind       string    `json:"kind"`
	Source     string    `json:"source"`
	Provider   string    `json:"provider,omitempty"`
	ObservedAt time.Time `json:"observed_at"`
}

// Window returns the usage scope of this particular observed snapshot.
func (t IntentTask) Window() outcomes.WorkWindow {
	return outcomes.WorkWindow{WorkID: t.SessionID, Start: t.Start, End: t.End}
}

// MatchesAssessment reports whether an explicit judgment applies to this snapshot.
func (t IntentTask) MatchesAssessment(event *eventschema.Envelope) bool {
	if event == nil || event.Association.Work != t.WorkID || event.Association.Execution != t.ExecutionID {
		return false
	}
	window := t.Window()
	refs := outcomes.SessionWindows(event)
	if len(refs) == 0 || event.Timestamp.Before(window.End) {
		return false
	}
	for _, ref := range refs {
		if ref.WorkID != window.WorkID || !ref.Start.Equal(window.Start) || !ref.End.Equal(window.End) {
			return false
		}
	}
	return true
}

// Assess resolves only judgments linked to this observed transcript window.
func (t IntentTask) Assess(events []*eventschema.Envelope) eventschema.OutcomeEvent {
	var matched []*eventschema.Envelope
	for _, event := range events {
		if t.MatchesAssessment(event) {
			matched = append(matched, event)
		}
	}
	return outcomes.Resolve(matched)
}

var intentSources = []agentdx.Source{
	agentdx.SourceClaudeCode,
	agentdx.SourceCodex,
	agentdx.SourceCursor,
	agentdx.SourceOpencode,
	agentdx.SourceCopilot,
	agentdx.SourceGeminiCLI,
	agentdx.SourcePi,
}

// IntentSource reports whether the source has a reader for local task intent.
func IntentSource(source string) bool {
	return source == "" || source == string(agentdx.SourceAuto) || slices.Contains(intentSources, agentdx.Source(source))
}

// ReadIntent reads primary operator instructions from local transcripts.
func ReadIntent(w sessions.Window, now time.Time, limit int) ([]IntentTask, error) {
	w.Role = agentdx.RolePrimary
	// A live transcript can grow while it is being scanned. Bound the evidence
	// to records observed before the snapshot time, also honoring earlier cutoffs.
	if w.Until.IsZero() || now.Before(w.Until) {
		w.Until = now
	}
	if w.Root != "" || (w.Source != "" && w.Source != string(agentdx.SourceAuto)) {
		units, err := sessions.Units(w, now)
		return IntentTasks(units, limit), err
	}
	// IDs come from each client's own namespace. Build units before mixing
	// clients so an overlapping session ID cannot attach a blocker to another task.
	var units []agentdx.Unit
	errs := make([]error, 0, len(intentSources))
	for _, source := range intentSources {
		w.Source = string(source)
		rows, err := sessions.Units(w, now)
		units = append(units, rows...)
		if err != nil {
			errs = append(errs, err)
		}
	}
	return IntentTasks(units, limit), errors.Join(errs...)
}

// IntentTasks reconstructs recent tasks and snapshots their observed work
// windows. IDs depend on transcript positions rather than prompt content.
func IntentTasks(units []agentdx.Unit, limit int) []IntentTask {
	tasks := story.Group(units, story.Options{IntentBoundaries: true})
	seen := map[[2]string]time.Time{}
	out := make([]IntentTask, 0, len(tasks))
	for i := len(tasks) - 1; i >= 0; i-- {
		t := tasks[i]
		harness := t.Units[0].Harness
		if !IntentSource(harness) || harness == "" || t.SessionID == "" || t.Start.IsZero() {
			continue
		}
		key := [2]string{harness, t.SessionID}
		end := t.End
		var response agentdx.ModelResponse
		for _, u := range t.Units {
			if u.LastActivity.After(end) {
				end = u.LastActivity
			}
			if !u.LastResponse.At.IsZero() && !u.LastResponse.At.Before(response.At) {
				response = u.LastResponse
			}
		}
		end = end.Add(time.Nanosecond)
		if next := seen[key]; !next.IsZero() && end.After(next) {
			end = next
		}
		seen[key] = t.Start
		workKey := fmt.Sprintf("%s\x00%s\x00%d", harness, t.SessionID, t.Start.UnixNano())
		var blocker *IntentBlocker
		if response.Status == agentdx.ResponseRateLimited && response.At.Before(end) {
			blocker = &IntentBlocker{Kind: "rate_limit", Source: harness, Provider: response.Provider, ObservedAt: response.At}
		}
		out = append(out, IntentTask{
			WorkID:      intentID("work", workKey),
			ExecutionID: intentID("exec", fmt.Sprintf("%s\x00%d", workKey, end.UnixNano())),
			SessionID:   t.SessionID, Harness: harness, Start: t.Start, End: end,
			Boundary: string(t.Boundary), Intent: story.IntentOf(t), Blocker: blocker,
		})
		if limit > 0 && len(out) >= limit {
			break
		}
	}
	return out
}

func intentID(kind, key string) string {
	sum := sha256.Sum256([]byte(key))
	return fmt.Sprintf("%s:intent:%x", kind, sum[:16])
}

// IsIntentExecution identifies an execution that references an observed
// story window.
func IsIntentExecution(id string) bool { return strings.HasPrefix(id, "exec:intent:") }
