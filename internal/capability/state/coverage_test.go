package state

import (
	"slices"
	"strings"
	"testing"
	"time"

	"go.klarlabs.de/tokenops/internal/contexts/observability/freshness"
)

const day = 24 * time.Hour

// meterQuiet is a claude.ai browser-session reader silent for 25 days,
// graded critical on its own.
func meterQuiet() SourceReport {
	return SourceReport{
		Tag: "claude-usage-meter", State: freshness.StateStale,
		Severity: freshness.SeverityCritical, SilentFor: 25 * day, Window: 48 * time.Hour,
	}
}

func healthy(tag string) SourceReport {
	return SourceReport{Tag: tag, State: freshness.StateHealthy, Severity: freshness.SeverityOK, EventsInWindow: 10}
}

// A plan source is covered only by another plan source of its provider
// that is producing now: a transcript reader says nothing about the plan's
// windows, and an idle sibling is no reading.
func TestAnnotateCoverage(t *testing.T) {
	tests := []struct {
		name         string
		others       []SourceReport
		wantCovered  []string
		wantSeverity string
	}{
		{"status line producing covers it", []SourceReport{healthy("claude-code-statusline"), healthy("claude-code-jsonl")},
			[]string{"claude-code-statusline"}, freshness.SeverityWarning},
		{"transcripts alone do not cover the plan", []SourceReport{healthy("claude-code-jsonl")},
			nil, freshness.SeverityCritical},
		{"idle sibling is no reading", []SourceReport{{Tag: "claude-code-statusline", State: freshness.StateIdle, Severity: freshness.SeverityOK}},
			nil, freshness.SeverityCritical},
		{"another provider does not cover it", []SourceReport{healthy("codex-app-server")},
			nil, freshness.SeverityCritical},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reports := append([]SourceReport{meterQuiet()}, tt.others...)
			got := AnnotateCoverage(reports)[0]
			if !slices.Equal(got.CoveredBy, tt.wantCovered) || got.Severity != tt.wantSeverity {
				t.Errorf("covered_by %v severity %q; want %v %q", got.CoveredBy, got.Severity, tt.wantCovered, tt.wantSeverity)
			}
			again := AnnotateCoverage(reports)[0]
			if !slices.Equal(again.CoveredBy, got.CoveredBy) {
				t.Errorf("not idempotent: %v then %v", got.CoveredBy, again.CoveredBy)
			}
		})
	}
}

// The dogfood case: a redundant plan source quiet for weeks while the
// daemon is ingesting and another source reads the same plan. Status stays
// ready, the note says the plan reading is unaffected, and the action is
// the source's own sign-in — never a daemon restart.
func TestStatus_CoveredPlanSourceIsANoteNotADegradation(t *testing.T) {
	w := SourceWarnings([]SourceReport{meterQuiet(), healthy("claude-code-statusline"), healthy("claude-code-jsonl")})
	if len(w.Stale)+len(w.Failing)+len(w.Unread) != 0 {
		t.Fatalf("covered source reported as a fault: stale %v failing %v unread %v", w.Stale, w.Failing, w.Unread)
	}
	if len(w.Covered) != 1 {
		t.Fatalf("covered = %v; want one note", w.Covered)
	}
	note := w.Covered[0]
	for _, sub := range []string{"[warning]", "claude-usage-meter", "25 days", "claude-code-statusline", "unaffected", "tokenops vendor-usage setup claude-subscription"} {
		if !strings.Contains(note, sub) {
			t.Errorf("note %q lacks %q", note, sub)
		}
	}
	var in StatusInputs
	in.Ready = true
	in.ApplySourceWarnings(w)
	st := ComputeStatus(in)
	if st.State != Ready {
		t.Errorf("state = %q; want ready while the plan is still read", st.State)
	}
	if len(st.Warnings) != 0 || len(st.Notes) != 1 {
		t.Errorf("warnings %v notes %v; want none and one", st.Warnings, st.Notes)
	}
	for _, a := range st.NextActions {
		if strings.Contains(a, "daemon restart") {
			t.Errorf("next action %q tells the operator to restart a daemon that is ingesting", a)
		}
	}
	if !slices.ContainsFunc(st.NextActions, func(a string) bool { return strings.Contains(a, "claude-subscription") }) {
		t.Errorf("next actions %v lack the source's own reconnect", st.NextActions)
	}
}

// Uncovered, the same quiet source is a real loss of the plan reading and
// degrades the status — but while other sources ingest, the remedy is its
// sign-in, not a restart.
func TestStatus_UncoveredSourceWhileIngestingNamesItsOwnRemedy(t *testing.T) {
	w := SourceWarnings([]SourceReport{meterQuiet(), healthy("claude-code-jsonl")})
	if len(w.Unread) != 1 || len(w.Stale) != 0 || len(w.Covered) != 0 {
		t.Fatalf("unread %v stale %v covered %v; want one unread", w.Unread, w.Stale, w.Covered)
	}
	for _, sub := range []string{"[critical]", "will not bring it back", "plan windows have no current reading", "tokenops vendor-usage setup claude-subscription"} {
		if !strings.Contains(w.Unread[0], sub) {
			t.Errorf("warning %q lacks %q", w.Unread[0], sub)
		}
	}
	in := StatusInputs{Ready: true}
	in.ApplySourceWarnings(w)
	st := ComputeStatus(in)
	if st.State != Degraded {
		t.Errorf("state = %q; want degraded", st.State)
	}
	for _, a := range st.NextActions {
		if strings.Contains(a, "daemon restart") {
			t.Errorf("next action %q suggests a restart while the daemon ingests", a)
		}
	}
}

// With nothing ingesting, the daemon is the likely cause and keeps its
// remedy.
func TestStatus_QuietSourceWithNothingIngestingKeepsDaemonRemedy(t *testing.T) {
	w := SourceWarnings([]SourceReport{meterQuiet()})
	if len(w.Stale) != 1 || len(w.Unread) != 0 {
		t.Fatalf("stale %v unread %v; want the daemon remedy", w.Stale, w.Unread)
	}
}
