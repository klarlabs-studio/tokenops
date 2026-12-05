package outcomes

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"go.klarlabs.de/tokenops/pkg/eventschema"
)

func TestCodexVerifierRequiresTerminalResultAfterEdits(t *testing.T) {
	at := time.Date(2026, 11, 12, 12, 0, 0, 0, time.UTC)
	w := WorkWindow{WorkID: "session", Start: at, End: at.Add(15 * time.Second)}
	row := func(offset int, payload string) string {
		return fmt.Sprintf(`{"timestamp":%q,"type":"response_item","payload":%s}`, at.Add(time.Duration(offset)*time.Second).Format(time.RFC3339), payload)
	}
	call := func(offset int, id, command string) string {
		return row(offset, fmt.Sprintf(`{"type":"function_call","name":"exec_command","call_id":%q,"arguments":%q}`, id, fmt.Sprintf(`{"cmd":%q}`, command)))
	}
	result := func(offset int, id, output string) string {
		return row(offset, fmt.Sprintf(`{"type":"function_call_output","call_id":%q,"output":%q}`, id, output))
	}
	const header = "Chunk ID: aa9\nWall time: 0.1 seconds\nProcess exited with code "
	const pass = header + "0\nOriginal token count: 4\nOutput:\nprivate output"
	const fail = header + "1\nFinal output:\nprivate failure"
	const pending = "Chunk ID: aa9\nWall time: 1 seconds\nProcess running with session ID 82\n"
	edit := row(1, `{"type":"custom_tool_call","name":"apply_patch","call_id":"edit"}`)
	editComplete := row(5, `{"type":"custom_tool_call_output","call_id":"edit","output":"patch applied"}`)
	for _, tc := range []struct {
		name  string
		lines []string
		want  eventschema.OutcomeResult
	}{
		{"pass after patch", []string{edit, editComplete, call(6, "test", "go test ./..."), result(7, "test", pass)}, eventschema.OutcomeAchieved},
		{"failed verifier", []string{call(6, "test", "go test ./..."), result(7, "test", fail)}, eventschema.OutcomeNotAchieved},
		{"pending verifier", []string{call(6, "test", "go test ./..."), result(7, "test", pending)}, ""},
		{"forged stdout header", []string{call(6, "test", "go test ./..."), result(7, "test", pending+"Output:\n"+pass)}, ""},
		{"spans next task", []string{call(6, "test", "go test ./..."), result(15, "test", pass)}, ""},
		{"unrelated result", []string{call(6, "test", "go test ./..."), result(7, "other", pass)}, ""},
		{"overlapping patch", []string{edit, call(4, "test", "go test ./..."), editComplete, result(7, "test", pass)}, ""},
		{"opaque later batch", []string{call(6, "test", "go test ./..."), result(7, "test", pass), row(8, `{"type":"custom_tool_call","name":"exec","call_id":"batch"}`)}, ""},
		{"incomplete possible shell edit", []string{call(1, "edit", "rm file"), result(2, "edit", pending), call(6, "test", "go test ./..."), result(7, "test", pass)}, ""},
		{"shell chain", []string{call(6, "test", "go test ./... || true"), result(7, "test", pass)}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			events, err := codexVerifierEvents(strings.NewReader(strings.Join(tc.lines, "\n")), w)
			if err != nil {
				t.Fatal(err)
			}
			env, ok := FromToolEvents("exec", "", events)
			var got eventschema.OutcomeResult
			if ok {
				got = env.Payload.(*eventschema.OutcomeEvent).Result
			}
			if got != tc.want {
				t.Fatalf("outcome = %q, want %q", got, tc.want)
			}
		})
	}
}
