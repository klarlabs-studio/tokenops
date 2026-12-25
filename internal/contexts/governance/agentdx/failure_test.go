package agentdx

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.klarlabs.de/tokenops/internal/contexts/coaching/friction"
)

var failAt = time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)

func bashCall(t *testing.T, id, command string) string {
	t.Helper()
	return failLine(t, "assistant", map[string]any{"type": "tool_use", "id": id, "name": "Bash", "input": map[string]any{"command": command}})
}

func callResult(t *testing.T, id string, content any, isError bool) string {
	t.Helper()
	return failLine(t, "user", map[string]any{"type": "tool_result", "tool_use_id": id, "content": content, "is_error": isError})
}

func failLine(t *testing.T, kind string, block map[string]any) string {
	t.Helper()
	b, err := json.Marshal(map[string]any{"type": kind, "sessionId": "s1", "timestamp": failAt.Format(time.RFC3339Nano),
		"message": map[string]any{"role": kind, "content": []any{block}}})
	if err != nil {
		t.Fatal(err)
	}
	return string(b) + "\n"
}

const dropped = "(eval):1: no matches found: --include=*.go"

func failures(recs []Record) map[string]friction.Class {
	out := map[string]friction.Class{}
	for _, r := range recs {
		if r.Kind == KindToolResult {
			out[r.CallID] = r.Failure
		}
	}
	return out
}

func TestAResultCarriesItsCallsFailureClass(t *testing.T) {
	text := []any{map[string]any{"type": "text", "text": dropped}}
	body := bashCall(t, "silent", "grep -r x --include=*.go . | head") + callResult(t, "silent", dropped, false) +
		bashCall(t, "blocks", "grep -r x --include=*.go . | head") + callResult(t, "blocks", text, false) +
		bashCall(t, "quoted", "cat build.log") + callResult(t, "quoted", dropped, false) +
		bashCall(t, "denied", "rm -rf x") + callResult(t, "denied", "Permission to use Bash with command rm -rf x has been denied.", true) +
		callResult(t, "red test, call not read", "Exit code 1\n--- FAIL: TestX", true) +
		bashCall(t, "fine", "ls") + callResult(t, "fine", "a", false)
	got := failures(readTranscript(bytes.NewBufferString(body), time.Time{}, false))
	want := map[string]friction.Class{"silent": friction.UnquotedOptionPattern, "blocks": friction.UnquotedOptionPattern,
		"quoted": friction.Doubtful, "denied": friction.DeniedByRule, "fine": friction.None,
		"red test, call not read": friction.None}
	for id, c := range want {
		if got[id] != c {
			t.Errorf("%s: %s, want %s", id, got[id], c)
		}
	}
}

// The command is on an earlier line than its result. A scan that ends
// between the two still knows it on the next one.
func TestTheCacheKeepsARunningCallsCommandUntilItsResult(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "proj", "s1.jsonl")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	result := callResult(t, "c1", dropped, false)
	c := NewTranscriptCache()
	scan := func() map[string]friction.Class {
		t.Helper()
		recs, err := Extract(ExtractOptions{Root: root, Cache: c, Since: failAt.Add(-time.Hour)})
		if err != nil {
			t.Fatal(err)
		}
		return failures(recs)
	}
	appendTo(t, path, bashCall(t, "c1", "grep -r x --include=*.go . | head"))
	scan()
	// The result's line is still being written: read now, and again once
	// it is whole.
	appendTo(t, path, result[:len(result)-1])
	if got := scan()["c1"]; got != friction.UnquotedOptionPattern {
		t.Errorf("unterminated result: %s", got)
	}
	appendTo(t, path, "\n")
	if got := scan()["c1"]; got != friction.UnquotedOptionPattern {
		t.Errorf("result on a later scan: %s", got)
	}
	if n := len(c.claude[path].running); n != 0 {
		t.Errorf("%d commands kept after their results", n)
	}
}

// A saved cache holds no command, so a result after a restart cannot be
// checked against its own: it is doubtful, never a guess.
func TestASavedCacheHoldsNoRunningCommand(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "proj", "s1.jsonl")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	const canary = "CANARY7f3a"
	appendTo(t, path, bashCall(t, "c1", "grep -r "+canary+" --include=*.go . | head"))
	opts := ExtractOptions{Root: root, Cache: NewTranscriptCache(), Since: failAt.Add(-time.Hour)}
	if _, err := Extract(opts); err != nil {
		t.Fatal(err)
	}
	saved := filepath.Join(t.TempDir(), "cache.gob")
	if err := opts.Cache.Save(saved, "k"); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(saved)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(b, []byte(canary)) {
		t.Error("the saved cache holds a command")
	}
	opts.Cache = NewTranscriptCache()
	if err := opts.Cache.Load(saved, "k"); err != nil {
		t.Fatal(err)
	}
	appendTo(t, path, callResult(t, "c1", dropped, false))
	recs, err := Extract(opts)
	if err != nil {
		t.Fatal(err)
	}
	if got := failures(recs)["c1"]; got != friction.Doubtful {
		t.Errorf("after a restart: %s, want doubtful", got)
	}
}

func appendTo(t *testing.T, path, s string) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(s); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

// A command too long to keep leaves its result doubtful, whatever the
// shell said.
func TestALongCommandIsNotKept(t *testing.T) {
	long := "timeout 5 ls | cat # " + strings.Repeat("x", maxRunningCommand)
	rc := runningCalls{}
	rc.start("c1", "Bash", long, failAt)
	if got := rc["c1"]; got.command != "" || got.tool != "Bash" {
		t.Errorf("kept %d bytes for %q", len(got.command), got.tool)
	}
	body := bashCall(t, "c1", long) + callResult(t, "c1", "(eval):1: command not found: timeout", false) +
		bashCall(t, "c2", long) + callResult(t, "c2", "(eval):1: no matches found: x/*.tgz", false)
	for id, got := range failures(readTranscript(bytes.NewBufferString(body), time.Time{}, false)) {
		if got != friction.Doubtful {
			t.Errorf("%s: %s, want doubtful", id, got)
		}
	}
}

// An interrupted session leaves calls without a result. They go once they
// are older than what the cache keeps, and with the transcript's entry.
func TestCallsWithoutAResultAreDropped(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "proj", "s1.jsonl")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	appendTo(t, path, bashCall(t, "c1", "sleep 100"))
	c := NewTranscriptCache()
	scan := func(since time.Time) {
		t.Helper()
		if _, err := Extract(ExtractOptions{Root: root, Cache: c, Since: since}); err != nil {
			t.Fatal(err)
		}
	}
	scan(failAt.Add(-time.Hour))
	if n := len(c.claude[path].running); n != 1 {
		t.Fatalf("%d calls running, want 1", n)
	}
	scan(failAt.Add(time.Hour))
	if n := len(c.claude[path].running); n != 0 {
		t.Errorf("%d calls kept past the window", n)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	scan(failAt.Add(time.Hour))
	if len(c.claude) != 0 {
		t.Error("the entry of a deleted transcript is kept")
	}
}

func TestAnUnreadableTranscriptIsReported(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root reads every file")
	}
	root := t.TempDir()
	good, bad := filepath.Join(root, "proj", "good.jsonl"), filepath.Join(root, "proj", "bad.jsonl")
	if err := os.MkdirAll(filepath.Dir(good), 0o700); err != nil {
		t.Fatal(err)
	}
	appendTo(t, good, bashCall(t, "c1", "ls"))
	appendTo(t, bad, bashCall(t, "c2", "ls"))
	if err := os.Chmod(bad, 0); err != nil {
		t.Fatal(err)
	}
	for name, cache := range map[string]*TranscriptCache{"cached": NewTranscriptCache(), "not cached": nil} {
		var unread []string
		recs, err := Extract(ExtractOptions{Root: root, Cache: cache, Unread: func(p string) { unread = append(unread, p) }})
		if err != nil || len(recs) == 0 {
			t.Fatalf("%s: %d records, %v", name, len(recs), err)
		}
		if len(unread) != 1 || unread[0] != bad {
			t.Errorf("%s: unread = %v", name, unread)
		}
	}
}
