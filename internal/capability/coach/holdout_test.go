package coach

import (
	"fmt"
	"testing"
	"time"

	"go.klarlabs.de/tokenops/internal/config"
	ft "go.klarlabs.de/tokenops/internal/contexts/coaching/followthrough"
	"go.klarlabs.de/tokenops/internal/contexts/learning"
)

// A held-back move reaches the verdict as a held run of the move it was
// held from, and is never counted as advice the operator ignored.
func TestHeldMovesAreEvidenceNotInterventions(t *testing.T) {
	at := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)
	l := &memLedger{}
	var held, moved string
	for i := range 100 {
		ref := fmt.Sprintf("toolu_%d", i)
		if learning.InMoveHoldout(ref, 10) {
			held = ref
		} else {
			moved = ref
		}
	}
	if !HoldSubagentMove(l, at, 10, "s1", held, "edit", "claude-opus-5", "claude-sonnet-5") ||
		HoldSubagentMove(l, at, 10, "s1", moved, "edit", "claude-opus-5", "claude-sonnet-5") {
		t.Fatal("the draw and the recorded arm disagree")
	}
	RecordSubagentMove(l, at, "m1", "s1", moved, "edit", "claude-opus-5", "claude-sonnet-5", "", 10)
	moves := subagentMoves(l)
	for _, ref := range []string{held, moved} {
		m := moves[ref]
		if m.Held != (ref == held) || m.From != "opus" || m.To != "sonnet" ||
			m.Assignment == nil || m.Assignment.HoldoutPercent != 10 ||
			m.Assignment.AssignedFrom != "claude-opus-5" || m.Assignment.AssignedTo != "claude-sonnet-5" {
			t.Errorf("move %s = %+v", ref, m)
		}
	}
	if n := CountMoves(l, config.PowerModels); n != 1 {
		t.Errorf("moves counted = %d, want the one made", n)
	}
	if kept := ft.Prune(l.entries, at.Add(time.Hour), 28*24*time.Hour); len(kept) != 2 {
		t.Errorf("pruning dropped the holdout: %+v", kept)
	}
}
