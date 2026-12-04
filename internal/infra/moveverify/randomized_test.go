package moveverify

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.klarlabs.de/tokenops/internal/contexts/coaching/moveverdict"
)

func TestRandomizedCountsSurvivePruningAndReplay(t *testing.T) {
	s := Store{Dir: t.TempDir()}
	now := time.Now()
	assigned := moveverdict.RandomAssignment{AssignedFrom: "claude-opus-5", AssignedTo: "claude-sonnet-5", HoldoutPercent: 10}
	newModel := assigned
	newModel.AssignedTo = "claude-sonnet-6"
	session := SessionFile{
		Session:    "test-session",
		Transcript: "/private/local/transcript.jsonl",
		Calls: []moveverdict.Observation{
			{Ref: "random-move", Kind: "edit", Moved: true, Assignment: &assigned, Trials: 1, Bad: 1},
			{Ref: "random-hold", Kind: "edit", Held: true, Assignment: &assigned, Trials: 1},
			{Ref: "legacy-move", Kind: "edit", Moved: true, Trials: 1},
			{Ref: "new-model", Kind: "edit", Moved: true, Assignment: &newModel, Trials: 1},
		},
	}
	path, _ := s.sessionPath(session.Session)
	writeExpired := func() {
		t.Helper()
		if err := s.SaveSession(session); err != nil {
			t.Fatal(err)
		}
		stale := now.Add(-moveverdict.Lookback - moveverdict.MaxRun - time.Hour)
		if err := os.Chtimes(path, stale, stale); err != nil {
			t.Fatal(err)
		}
	}
	writeExpired()
	if len(s.Sessions(now, false)) != 0 {
		t.Fatal("expired observations entered the recent verdict")
	}
	if _, err := os.Stat(s.randomizedPath()); !os.IsNotExist(err) {
		t.Fatalf("read-only view wrote randomized counts: %v", err)
	}

	retained, cumulative, err := s.RandomizedEvidence()
	if err != nil || len(retained) != 0 || len(cumulative) != 2 || cumulative[0].Held != 1 {
		t.Fatalf("evidence before prune: retained=%+v cumulative=%+v err=%v", retained, cumulative, err)
	}

	// Simulate an interrupted archive write. The source must survive so
	// a later successful prune can use it.
	if err := os.Mkdir(filepath.Join(s.Dir, "randomized.json"), 0o700); err != nil {
		t.Fatal(err)
	}
	s.Sessions(now, true)
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("source removed after archive failure: %v", err)
	}
	if err := os.Remove(s.randomizedPath()); err != nil {
		t.Fatal(err)
	}

	s.Sessions(now, true)
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("expired source kept after archival: %v", err)
	}
	writeExpired()
	s.Sessions(now, true)
	counts, err := s.RetainedRandomized()
	if err != nil || len(counts) != 2 {
		t.Fatalf("counts = %+v, %v", counts, err)
	}
	if counts[0] != (moveverdict.RandomizedCount{Kind: "edit", RandomAssignment: assigned, Moved: 1, MovedBad: 1, Held: 1}) ||
		counts[1] != (moveverdict.RandomizedCount{Kind: "edit", RandomAssignment: newModel, Moved: 1}) {
		t.Fatalf("replayed, legacy, or changed-model calls were counted incorrectly: %+v", counts)
	}
	writeExpired()
	if err := s.SaveSession(SessionFile{Session: "fresh", Calls: []moveverdict.Observation{
		{Ref: "fresh-move", Kind: "edit", Moved: true, Assignment: &assigned, Trials: 1},
	}}); err != nil {
		t.Fatal(err)
	}
	retained, cumulative, err = s.RandomizedEvidence()
	if err != nil || len(retained) != 2 || len(cumulative) != 2 ||
		retained[0] != counts[0] || cumulative[0].Moved != 2 || cumulative[0].Held != 1 {
		t.Fatalf("evidence after replay: retained=%+v cumulative=%+v err=%v", retained, cumulative, err)
	}

	raw, err := os.ReadFile(s.randomizedPath())
	if err != nil {
		t.Fatal(err)
	}
	for _, private := range []string{session.Session, session.Transcript, session.Calls[0].Ref} {
		if strings.Contains(string(raw), private) {
			t.Errorf("archive contains source identifier %q", private)
		}
	}
}
