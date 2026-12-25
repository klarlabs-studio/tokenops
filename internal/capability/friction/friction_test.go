package friction

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.klarlabs.de/tokenops/internal/capability/findings"
	domain "go.klarlabs.de/tokenops/internal/contexts/coaching/friction"
	"go.klarlabs.de/tokenops/internal/contexts/governance/agentdx"
	"go.klarlabs.de/tokenops/internal/infra/gitlog"
)

var now = time.Date(2026, 12, 25, 15, 0, 0, 0, time.UTC)

// calls is n Bash calls, ago days before now, that each failed with class.
func calls(session string, ago, n int, class domain.Class) []agentdx.Record {
	out := make([]agentdx.Record, 0, 2*n)
	for i := range n {
		r := agentdx.Record{Harness: agentdx.SourceClaudeCode, SessionID: session, At: now.AddDate(0, 0, -ago),
			Kind: agentdx.KindToolUse, ToolName: "Bash", CallID: fmt.Sprintf("%s-%d-%d", session, ago, i)}
		res := r
		res.Kind, res.ToolName, res.Failure = agentdx.KindToolResult, "", class
		out = append(out, r, res)
	}
	return out
}

func counter(t *testing.T, repo string) *Counter {
	t.Helper()
	return &Counter{dir: t.TempDir(), repoOf: func(context.Context, string) string { return repo }}
}

func run(t *testing.T, c *Counter, at time.Time, recs ...[]agentdx.Record) domain.Report {
	t.Helper()
	var all []agentdx.Record
	for _, r := range recs {
		all = append(all, r...)
	}
	var failed error
	c.Observe(context.Background(), at, 7, func(_ int, _ time.Duration, err error) { failed = err })(all, nil)
	if failed != nil {
		t.Fatal(failed)
	}
	r, err := Report(c.dir, at)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func globs(r domain.Report) domain.Count {
	for _, c := range r.Counts {
		if c.Class == domain.UnquotedOptionPattern {
			return c
		}
	}
	return domain.Count{}
}

func TestCountsAddUpOverRunsWithoutDoubling(t *testing.T) {
	c := counter(t, "o/x")
	const g = domain.UnquotedOptionPattern
	first := [][]agentdx.Record{calls("a", 1, 4, g), calls("b/agent1", 2, 4, g), calls("b", 3, 1, domain.None)}
	run(t, c, now, first...)
	if got := globs(run(t, c, now, first...)); got.Failures != 8 || got.Sessions != 2 || got.Calls != 9 || got.Repositories["o/x"] != 8 {
		t.Errorf("counted twice: %+v", got)
	}
	// Nine days on, the first days are out of the read and kept.
	later := now.AddDate(0, 0, 9)
	if got := globs(run(t, c, later, calls("d", -8, 3, g))); got.Failures != 11 || got.Sessions != 3 || got.Days != 3 || !got.Qualifies {
		t.Errorf("after a later run: %+v", got)
	}
	// And past the window they no longer count, then leave the file.
	if got := globs(run(t, c, now.AddDate(0, 0, 100))); got.Failures != 0 {
		t.Errorf("after the window: %+v", got)
	}
	if days, _ := Read(c.dir); len(days) != 0 {
		t.Errorf("%d days kept past %d", len(days), keepDays)
	}
}

// The read starts within a day; that day's rows would be a part of it.
func TestAPartlyReadDayIsNotCounted(t *testing.T) {
	c := counter(t, "")
	run(t, c, now, calls("a", 7, 2, domain.UnquotedOptionPattern), calls("a", 6, 1, domain.UnquotedOptionPattern))
	if days, _ := Read(c.dir); len(days) != 1 {
		t.Errorf("%d days, want the one read whole", len(days))
	}
}

func TestOtherClientsAreNotCounted(t *testing.T) {
	recs := calls("a", 1, 2, domain.UnquotedOptionPattern)
	for i := range recs {
		recs[i].Harness = agentdx.SourceCodex
	}
	if r := run(t, counter(t, ""), now, recs); len(r.Counts) != 0 {
		t.Errorf("counts = %+v", r.Counts)
	}
}

func TestASessionKeepsItsRepository(t *testing.T) {
	c := counter(t, "o/x")
	run(t, c, now, calls("a", 1, 1, domain.DeniedByRule))
	c.repoOf = func(context.Context, string) string { return "" } // its worktree is gone
	r := run(t, c, now, calls("a", 1, 1, domain.DeniedByRule))
	if len(r.Counts) != 1 || r.Counts[0].Repo != "o/x" {
		t.Errorf("counts = %+v", r.Counts)
	}
}

// A real transcript, read by the real reader: the file holds counts, class
// and repository names and digests, and nothing the calls carried.
func TestTheFileHoldsNoCallText(t *testing.T) {
	const canary = "CANARY7f3a"
	root := t.TempDir()
	work := filepath.Join(t.TempDir(), canary, "wt")
	if err := os.MkdirAll(work, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"init", "-q"}, {"remote", "add", "origin", "git@example.com:own/repo.git"}} {
		if out, err := exec.Command("git", append([]string{"-C", work}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	var body bytes.Buffer
	line := func(kind string, block map[string]any) {
		b, err := json.Marshal(map[string]any{"type": kind, "sessionId": "session-id-1", "cwd": work,
			"timestamp": now.Add(-time.Hour).Format(time.RFC3339Nano), "message": map[string]any{"role": kind, "content": []any{block}}})
		if err != nil {
			t.Fatal(err)
		}
		body.Write(append(b, '\n'))
	}
	line("assistant", map[string]any{"type": "tool_use", "id": "c1", "name": "Bash",
		"input": map[string]any{"command": "grep " + canary + " --include=*." + canary + " . | head"}})
	line("user", map[string]any{"type": "tool_result", "tool_use_id": "c1", "content": "(eval):1: no matches found: --include=*." + canary})
	line("assistant", map[string]any{"type": "tool_use", "id": "c2", "name": "mcp__" + canary + "__x", "input": map[string]any{"q": canary}})
	line("user", map[string]any{"type": "tool_result", "tool_use_id": "c2", "content": canary, "is_error": true})
	path := filepath.Join(root, "proj", "session-id-1.jsonl")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, body.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	recs, err := agentdx.ExtractAll(agentdx.ExtractOptions{Root: root})
	if err != nil {
		t.Fatal(err)
	}
	c := &Counter{dir: t.TempDir(), repoOf: sessionRepo(root, gitlog.NewRepos())}
	r := run(t, c, now, recs)
	if got := globs(r); got.Failures != 1 || got.Repositories["own/repo"] != 1 || len(r.Counts) != 2 {
		t.Fatalf("counts = %+v", r.Counts)
	}
	b, err := os.ReadFile(filepath.Join(c.dir, file))
	if err != nil {
		t.Fatal(err)
	}
	for _, private := range []string{canary, "session-id-1", "eval", "mcp", "c1"} {
		if strings.Contains(string(b), private) || strings.Contains(fmt.Sprintf("%+v", r), private) {
			t.Errorf("%q is in the counts: %s", private, b)
		}
	}
	info, err := os.Stat(filepath.Join(c.dir, file))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("mode = %v, %v", info.Mode(), err)
	}
}

// A transcript that could not be read this time keeps what it was counted
// at; the other sessions of the day are counted again.
func TestAnUnreadSessionKeepsItsCounts(t *testing.T) {
	c := counter(t, "o/x")
	const g = domain.UnquotedOptionPattern
	run(t, c, now, calls("bad", 1, 6, g), calls("half", 1, 3, g), calls("good", 1, 2, g), calls("gone", 1, 1, g))
	c.Observe(context.Background(), now, 7, func(_ int, _ time.Duration, err error) {
		if err != nil {
			t.Error(err)
		}
	})(append(append(calls("half", 1, 1, g), calls("good", 1, 4, g)...), calls("new", 1, 1, g)...),
		[]string{"/r/p/bad.jsonl", "/r/p/half/subagents/agent-1.jsonl", "/r/p/new.jsonl"})
	r, err := Report(c.dir, now)
	if err != nil {
		t.Fatal(err)
	}
	// bad 6 and half 3 as before, good 4 as read, new 1.
	if got := globs(r); got.Failures != 14 || got.Sessions != 4 || got.Calls != 14 {
		t.Errorf("count = %+v", got)
	}
}

func TestWithAddsTheCounts(t *testing.T) {
	c := counter(t, "o/x")
	c.Observe(context.Background(), time.Now(), 7, func(int, time.Duration, error) {})(nil, nil)
	if in := With(findings.Inputs{}, c.dir); in.Friction == nil || len(in.Friction.Counts) != 0 {
		t.Errorf("friction = %+v", in.Friction)
	}
	if in := findings.Gather(nil, nil, nil, c.dir); in.Friction != nil {
		t.Error("Gather, which the OpenTelemetry export uses, read the counts")
	}
}

func TestADamagedFileIsCountedAgain(t *testing.T) {
	c := counter(t, "")
	if err := os.WriteFile(filepath.Join(c.dir, file), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := globs(run(t, c, now, calls("a", 1, 2, domain.UnquotedOptionPattern))); got.Failures != 2 {
		t.Errorf("count = %+v", got)
	}
}
