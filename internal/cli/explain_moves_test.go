package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	coachcap "go.klarlabs.de/tokenops/internal/capability/coach"
	"go.klarlabs.de/tokenops/internal/capability/outcomes"
	"go.klarlabs.de/tokenops/internal/contexts/coaching/moveverdict"
	"go.klarlabs.de/tokenops/internal/infra/claudelimits"
	"go.klarlabs.de/tokenops/internal/infra/moveverify"
	"go.klarlabs.de/tokenops/internal/storage/sqlite"
	"go.klarlabs.de/tokenops/pkg/eventschema"
)

func runRoot(t *testing.T, args ...string) string {
	t.Helper()
	var out bytes.Buffer
	root := NewRoot()
	root.SetArgs(args)
	root.SetOut(&out)
	root.SetErr(&out)
	if err := root.Execute(); err != nil {
		t.Fatalf("%v: %v\n%s", args, err, out.String())
	}
	return out.String()
}

// `tokenops explain moves` says, per move kind, what was judged and why a
// move was retracted, and `tokenops coach reinstate` restores it.
func TestExplainMovesAndReinstate(t *testing.T) {
	store := coachcap.MoveStore()
	_ = os.RemoveAll(store.Dir)
	t.Cleanup(func() { _ = os.RemoveAll(store.Dir) })
	if out := runRoot(t, "explain", "moves"); !strings.Contains(out, "No autonomous model moves to judge yet") {
		t.Fatalf("empty explain = %q", out)
	}
	k := moveverdict.Key{Kind: "edit", From: "opus", To: "sonnet"}
	ev := moveverdict.Belief{Key: k, Moves: 10, Judged: 10, Bad: 6, Baseline: 10, BaselineBad: 1, Rate: 0.6, BaselineRate: 0.1,
		Verdict: moveverdict.VerdictDropped, Why: "subagent runs went wrong 60% of the time on sonnet against 10% on opus"}
	if err := store.Update(func(st *moveverify.State) error {
		st.Retractions = []moveverdict.Retraction{{ID: "d1", Key: k, At: time.Now(), Reason: ev.Why, Evidence: ev}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	out := runRoot(t, "explain", "moves")
	for _, want := range []string{"edit work, opus → sonnet: 10 moves, 10 judged against 10 comparable runs", "quality dropped", "retracted", "tokenops coach reinstate edit",
		"holds only when its sample could detect a drop of 15 points (80% power)", "not enough evidence yet"} {
		if !strings.Contains(out, want) {
			t.Errorf("explain moves lacks %q:\n%s", want, out)
		}
	}
	if out := runRoot(t, "coach", "reinstate", "edit"); !strings.Contains(out, "Reinstated opus → sonnet for edit (decision d1)") {
		t.Fatalf("reinstate = %q", out)
	}
	if store.Retracted()("edit", "opus", "sonnet") {
		t.Fatal("still retracted after reinstate")
	}
	if out := runRoot(t, "coach", "reinstate", "deep"); !strings.Contains(out, "No retracted move") {
		t.Fatalf("reinstate of nothing = %q", out)
	}
}

// `tokenops explain price` names λ, the window it comes from, projected
// against remaining, and why each kind of work was or was not escalated.
func TestExplainPrice(t *testing.T) {
	_ = os.Remove(claudelimits.DefaultPath())
	if out := runRoot(t, "explain", "price"); !strings.Contains(out, "No price of quota") {
		t.Fatalf("no reading = %q", out)
	}
	writeCoachConfig(t, fourTiers)
	writePressedWeek(t)
	out := runRoot(t, "explain", "price")
	for _, want := range []string{
		"Price of quota (λ): 0.74, from the Claude weekly window",
		"wants ~212% of the plan; 54% is left",
		"edit work not escalated to claude-opus-5",
		"deep work not escalated to claude-fable-5",
		"never a cap",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("explain price lacks %q:\n%s", want, out)
		}
	}
	var v quotaPriceView
	if err := json.Unmarshal([]byte(runRoot(t, "explain", "price", "--json")), &v); err != nil || v.Price == nil || v.Price.Lambda < 0.7 || len(v.Escalations) != 2 {
		t.Fatalf("json = %+v %v", v, err)
	}
}

func TestExplainMovesReportsSequentialAndTaskEvidence(t *testing.T) {
	state := moveverify.Store{Dir: t.TempDir()}
	original := coachcap.MoveStore
	coachcap.MoveStore = func() moveverify.Store { return state }
	t.Cleanup(func() { coachcap.MoveStore = original })

	at := time.Now().UTC().Add(-time.Hour)
	if err := state.SaveSession(moveverify.SessionFile{Session: "smoke", Calls: []moveverdict.Observation{{
		Ref: "move", At: at, Kind: "edit", Moved: true, Trials: 1,
		Assignment: &moveverdict.RandomAssignment{AssignedFrom: "claude-opus-5", AssignedTo: "claude-sonnet-5", HoldoutPercent: 10},
	}}}); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "events.db")
	db, err := sqlite.Open(ctx, path, sqlite.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	prompt := &eventschema.Envelope{
		ID: "proxy-turn", Source: "proxy", Type: eventschema.EventTypePrompt,
		SchemaVersion: eventschema.SchemaVersion, Timestamp: at.Add(time.Second),
		Association: eventschema.Association{Execution: "exec"},
		Payload: &eventschema.PromptEvent{Provider: eventschema.ProviderAnthropic, RequestModel: "claude-sonnet-5",
			SessionID: "smoke", WorkflowID: "wf", TotalTokens: 27},
	}
	assessment := outcomes.Event(outcomes.Record{
		ExecutionID: "exec", At: at.Add(time.Minute), Result: eventschema.OutcomeAchieved, Via: outcomes.ViaCLI,
	})
	for _, e := range []*eventschema.Envelope{prompt, assessment} {
		if err := db.Append(ctx, e); err != nil {
			t.Fatal(err)
		}
	}
	var report struct {
		Sequential []moveverdict.SequentialBelief `json:"sequential_randomized"`
		Tasks      []coachcap.MoveTaskEvidence    `json:"whole_task_outcomes"`
	}
	if err := json.Unmarshal([]byte(runRoot(t, "explain", "moves", "--db", path, "--json")), &report); err != nil {
		t.Fatal(err)
	}
	if len(report.Sequential) != 1 || report.Sequential[0].Verdict != moveverdict.VerdictNotEnoughEvidence ||
		len(report.Tasks) != 1 || report.Tasks[0].Tokens != 27 || report.Tasks[0].Result != eventschema.OutcomeAchieved {
		t.Fatalf("unexpected move report: %+v", report)
	}
}
