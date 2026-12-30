package state

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"go.klarlabs.de/tokenops/internal/contexts/observability/freshness"
	"go.klarlabs.de/tokenops/internal/contexts/spend/vendorusage/codexappserver"
)

// assessPlan is Codex's two plan sources as the daemon assesses them: the
// app server failing every poll with err, and the rollouts last written
// jsonlAge ago (never, when zero).
func assessPlan(err error, jsonlAge time.Duration) []SourceReport {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	in := freshness.Inputs{
		Sources: []freshness.Source{
			{Name: "codex_app_server", Tag: "codex-app-server"},
			{Name: "codex_jsonl", Tag: "codex-jsonl"},
		},
		Polls: map[string]freshness.Poll{"codex-app-server": {
			LastAttemptAt: now, LastError: err, LastErrorAt: now, FailingSince: now.Add(-time.Hour),
		}},
		EventsInWindow: map[string]int64{},
		LastEventAt:    map[string]time.Time{},
		Now:            now,
		Window:         24 * time.Hour,
	}
	if jsonlAge > 0 {
		in.LastEventAt["codex-jsonl"] = now.Add(-jsonlAge)
		if jsonlAge < in.Window {
			in.EventsInWindow["codex-jsonl"] = 3
		}
	}
	return freshness.Assess(in)
}

func only(t *testing.T, got []string) string {
	t.Helper()
	if len(got) != 1 {
		t.Fatalf("got %d warnings %q, want one", len(got), got)
	}
	return got[0]
}

func wantAll(t *testing.T, s string, has []string, lacks []string) {
	t.Helper()
	for _, sub := range has {
		if !strings.Contains(s, sub) {
			t.Errorf("%q lacks %q", s, sub)
		}
	}
	for _, sub := range lacks {
		if strings.Contains(s, sub) {
			t.Errorf("%q says %q", s, sub)
		}
	}
}

func TestATimeoutIsNotARefusedSignIn(t *testing.T) {
	timeout := fmt.Errorf("codex-app-server: no answer in 20s: %w", context.DeadlineExceeded)
	signIn := []string{"refused", "sign-in", "key"}

	t.Run("covered by the fallback", func(t *testing.T) {
		w := SourceWarnings(assessPlan(timeout, 28*time.Minute))
		wantAll(t, only(t, w.Covered),
			[]string{"is not answering in time", "codex-jsonl", "last observed 28m ago"}, signIn)
	})
	t.Run("no usable fallback", func(t *testing.T) {
		w := SourceWarnings(assessPlan(timeout, 50*time.Hour))
		wantAll(t, only(t, w.Failing),
			[]string{"is not answering in time", "no current reading", "2 days ago"}, signIn)
	})
	t.Run("never read", func(t *testing.T) {
		w := SourceWarnings(assessPlan(timeout, 0))
		wantAll(t, only(t, w.Failing), []string{"is not answering in time", "no current reading"}, signIn)
	})
}

func TestARefusalStillNamesTheSignIn(t *testing.T) {
	t.Run("covered by the fallback", func(t *testing.T) {
		w := SourceWarnings(assessPlan(codexappserver.ErrNotSignedIn, 28*time.Minute))
		wantAll(t, only(t, w.Covered), []string{"is being refused", "last observed 28m ago"}, nil)
	})
	t.Run("no usable fallback", func(t *testing.T) {
		w := SourceWarnings(assessPlan(codexappserver.ErrNotSignedIn, 0))
		wantAll(t, only(t, w.Failing), []string{"is being refused", "sign-in or key", "no current reading"}, nil)
	})
}

func TestAnyOtherFailureIsNotCalledARefusal(t *testing.T) {
	w := SourceWarnings(assessPlan(errors.New("codex-app-server: the app server closed without answering"), 0))
	wantAll(t, only(t, w.Failing), []string{"is failing", "closed without answering"}, []string{"refused", "sign-in"})
}

// The next action of the status names the sign-in only when a source was
// refused.
func TestNextActionForATimeoutIsNotASignIn(t *testing.T) {
	for name, tc := range map[string]struct {
		err    error
		signIn bool
	}{
		"timeout": {context.DeadlineExceeded, false},
		"refusal": {codexappserver.ErrNotSignedIn, true},
	} {
		t.Run(name, func(t *testing.T) {
			in := StatusInputs{Ready: true}
			in.ApplySourceWarnings(SourceWarnings(assessPlan(tc.err, 0)))
			got := ComputeStatus(in).NextActions
			if has := slices.Contains(got, FailingSourceNextAction); has != tc.signIn {
				t.Errorf("sign-in next action present = %v, want %v: %q", has, tc.signIn, got)
			}
		})
	}
}

// A store that could not say when a source last read is not a source that
// never did.
func TestAnUnknownLastReadingIsNotNone(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	reports := freshness.Assess(freshness.Inputs{
		Sources: []freshness.Source{{Name: "codex_app_server", Tag: "codex-app-server"}},
		Polls: map[string]freshness.Poll{"codex-app-server": {
			LastAttemptAt: now, LastError: context.DeadlineExceeded, LastErrorAt: now, FailingSince: now.Add(-time.Hour),
		}},
		EventsInWindow:   map[string]int64{},
		LastEventUnknown: true,
		Now:              now,
		Window:           24 * time.Hour,
	})
	wantAll(t, only(t, SourceWarnings(reports).Failing),
		[]string{"no current reading", "not known"}, []string{"no earlier one is on record"})
}

// With no count of the window, another source may well be reading the plan.
func TestAnUncountedWindowClaimsNoMissingReading(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	reports := freshness.Assess(freshness.Inputs{
		Sources: []freshness.Source{
			{Name: "codex_app_server", Tag: "codex-app-server"},
			{Name: "codex_jsonl", Tag: "codex-jsonl"},
		},
		Polls: map[string]freshness.Poll{"codex-app-server": {
			LastAttemptAt: now, LastError: context.DeadlineExceeded, LastErrorAt: now, FailingSince: now.Add(-time.Hour),
		}},
		EventsUnknown:    true,
		LastEventUnknown: true,
		Now:              now,
		Window:           24 * time.Hour,
	})
	wantAll(t, only(t, SourceWarnings(reports).Failing),
		[]string{"not known"}, []string{"no current reading"})
}

// The same when the failing reader is the only one there is.
func TestAnUncountedWindowOfTheOnlyReaderClaimsNothing(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	reports := freshness.Assess(freshness.Inputs{
		Sources: []freshness.Source{{Name: "codex_app_server", Tag: "codex-app-server"}},
		Polls: map[string]freshness.Poll{"codex-app-server": {
			LastAttemptAt: now, LastError: context.DeadlineExceeded, LastErrorAt: now, FailingSince: now.Add(-time.Hour),
		}},
		EventsUnknown:    true,
		LastEventUnknown: true,
		Now:              now,
		Window:           24 * time.Hour,
	})
	wantAll(t, only(t, SourceWarnings(reports).Failing), []string{"not known"}, []string{"no current reading"})
}
