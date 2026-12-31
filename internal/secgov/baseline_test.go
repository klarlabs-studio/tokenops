package secgov

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type baselineEntry struct {
	Fingerprint string `json:"fingerprint"`
	RuleID      string `json:"rule_id"`
	FilePath    string `json:"file_path"`
	Reason      string `json:"reason"`
	CreatedAt   string `json:"created_at"`
}

// wholeRepository names the rules whose finding belongs to no one file.
var wholeRepository = map[string]bool{"DEPCONF-002": true}

// baselineProblems lists what is wrong with e as a record of an accepted
// finding; tracked reports whether git tracks a path.
func baselineProblems(e baselineEntry, tracked func(string) bool) []string {
	var problems []string
	if e.Fingerprint == "" || e.RuleID == "" {
		problems = append(problems, "missing fingerprint or rule_id")
	}
	why, accepted := strings.CutPrefix(e.Reason, "Accepted: ")
	if !accepted {
		var wrong bool
		why, wrong = strings.CutPrefix(e.Reason, "False positive: ")
		if !wrong {
			problems = append(problems, `reason must start with "Accepted: " or "False positive: "`)
		}
	}
	if len(strings.Fields(why)) < 6 {
		problems = append(problems, "reason is too short for a stranger to follow")
	}
	switch {
	case e.FilePath == "" && !wholeRepository[e.RuleID]:
		problems = append(problems, "missing file_path")
	case e.FilePath != "" && !tracked(e.FilePath):
		problems = append(problems, "file_path is not tracked: "+e.FilePath)
	}
	if _, err := time.Parse(time.RFC3339Nano, e.CreatedAt); err != nil {
		problems = append(problems, "created_at is not a time")
	}
	return problems
}

func TestBaselineProblems(t *testing.T) {
	good := baselineEntry{
		Fingerprint: "a", RuleID: "X-1", FilePath: "kept.go",
		Reason:    "Accepted: the value is a made-up one a test needs.",
		CreatedAt: "2026-12-31T00:00:00Z",
	}
	tracked := func(p string) bool { return p == "kept.go" }
	for name, tc := range map[string]struct {
		change func(*baselineEntry)
		want   int
	}{
		"complete":       {func(*baselineEntry) {}, 0},
		"no reason":      {func(e *baselineEntry) { e.Reason = "" }, 2},
		"no class":       {func(e *baselineEntry) { e.Reason = "it is fine because we have looked at it" }, 1},
		"short reason":   {func(e *baselineEntry) { e.Reason = "Accepted: fine." }, 1},
		"gone file":      {func(e *baselineEntry) { e.FilePath = "gone.go" }, 1},
		"no file":        {func(e *baselineEntry) { e.FilePath = "" }, 1},
		"no fingerprint": {func(e *baselineEntry) { e.Fingerprint = "" }, 1},
		"bad time":       {func(e *baselineEntry) { e.CreatedAt = "today" }, 1},
	} {
		e := good
		tc.change(&e)
		if got := baselineProblems(e, tracked); len(got) != tc.want {
			t.Errorf("%s: got %v, want %d problem(s)", name, got, tc.want)
		}
	}
}

func TestBaselineEntriesHaveReasons(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(repoRoot(t), ".nox", "baseline.json"))
	if os.IsNotExist(err) {
		t.Skip(".nox/baseline.json absent: no accepted findings to govern")
	}
	if err != nil {
		t.Fatalf("read baseline: %v", err)
	}
	var doc struct {
		Entries []baselineEntry `json:"entries"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatalf("parse baseline: %v", err)
	}
	files := trackedFiles(t)
	for i, e := range doc.Entries {
		for _, p := range baselineProblems(e, func(path string) bool { return files[path] }) {
			t.Errorf("entry[%d] (%s %s): %s", i, e.RuleID, shorten(e.Fingerprint), p)
		}
	}
}
