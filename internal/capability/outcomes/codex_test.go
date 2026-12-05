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

func TestCodexBatchRequiresMatchingStructuredCompletion(t *testing.T) {
	at := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	w := WorkWindow{WorkID: "session", Start: at, End: at.Add(15 * time.Second)}
	row := func(offset int, kind, payload string) string {
		return fmt.Sprintf(`{"timestamp":%q,"type":%q,"payload":%s}`, at.Add(time.Duration(offset)*time.Second).Format(time.RFC3339), kind, payload)
	}
	batch := func(script string) string {
		return row(1, "response_item", fmt.Sprintf(`{"type":"custom_tool_call","name":"exec","call_id":"batch","input":%q}`, script))
	}
	result := func(command, thread, status, code string, start int) string {
		return row(8, "event_msg", fmt.Sprintf(`{"type":"item_completed","thread_id":%q,"started_at_ms":%d,"completed_at_ms":%d,"item":{"type":"CommandExecution","id":"shell-id","source":"unified_exec_startup","cwd":"file:///repo","status":%q,"command":["/bin/zsh","-lc",%q],"exit_code":%s,"aggregated_output":"private stdout"}}`, thread, at.Add(time.Duration(start)*time.Second).UnixMilli(), at.Add(7*time.Second).UnixMilli(), status, command, code))
	}
	const command = "go test ./..."
	inline := batch(`text(await tools.exec_command({cmd: "go test ./...", workdir: "/repo", yield_time_ms: 1000, sandbox_permissions: "require_escalated", justification: "test", prefix_rule: ["go", "test"]}));`)
	assigned := batch(`const shell = await tools.exec_command({"cmd": "go test ./..."}); text(shell);`)
	closed := row(9, "response_item", `{"type":"custom_tool_call_output","call_id":"batch","output":"private batch text"}`)
	pass := result(command, "session", "completed", "0", 2)
	patch := row(6, "event_msg", `{"type":"item_completed","thread_id":"session","item":{"type":"FileChange"}}`)
	launch := row(3, "response_item", `{"type":"custom_tool_call_output","call_id":"batch","output":[{"type":"input_text","text":"{\"chunk_id\":\"abc\",\"session_id\":42,\"output\":\"untrusted stdout\"}"},{"type":"input_text","text":"additional runtime output"}]}`)
	poll := row(5, "response_item", `{"type":"custom_tool_call","name":"exec","call_id":"poll","input":"text(await tools.write_stdin({session_id: 42, chars: \"\", yield_time_ms: 1000}));"}`)
	polled := row(9, "response_item", `{"type":"custom_tool_call_output","call_id":"poll","output":"untrusted poll result"}`)
	completion := strings.Replace(pass, `"id":"shell-id"`, `"id":"shell-id","process_id":"42"`, 1)

	for _, tc := range []struct {
		name  string
		lines []string
		want  eventschema.OutcomeResult
	}{
		{"inline success", []string{inline, pass, closed}, eventschema.OutcomeAchieved},
		{"assigned failure", []string{assigned, result(command, "session", "failed", "1", 2), closed}, eventschema.OutcomeNotAchieved},
		{"missing live exit code", []string{inline, result(command, "session", "completed", "null", 2), closed}, ""},
		{"script with another call", []string{batch(`await tools.apply_patch({}); text(await tools.exec_command({cmd: "go test ./..."}));`), pass, closed}, ""},
		{"different working directory", []string{inline, strings.Replace(pass, `"file:///repo"`, `"file:///other"`, 1), closed}, ""},
		{"duplicate command argument", []string{batch(`text(await tools.exec_command({cmd: "go test ./...", cmd: "go test ./other"}));`), pass, closed}, ""},
		{"different observed command", []string{inline, result("go test ./other", "session", "completed", "0", 2), closed}, ""},
		{"different session", []string{inline, result(command, "other", "completed", "0", 2), closed}, ""},
		{"command began before batch", []string{inline, result(command, "session", "completed", "0", 0), closed}, ""},
		{"patch overlaps verification", []string{inline, patch, pass, closed}, ""},
		{"two possible completions", []string{inline, pass, pass, closed}, ""},
		{"batch still open", []string{inline, pass}, ""},
		{"late completion without receipt", []string{inline, closed, pass}, ""},
		{"async result after empty poll", []string{inline, launch, poll, completion, polled}, eventschema.OutcomeAchieved},
		{"async failure", []string{inline, launch, strings.Replace(strings.Replace(completion, `"status":"completed"`, `"status":"failed"`, 1), `"exit_code":0`, `"exit_code":1`, 1)}, eventschema.OutcomeNotAchieved},
		{"async ID mismatch", []string{inline, launch, poll, strings.Replace(completion, `"process_id":"42"`, `"process_id":"43"`, 1), polled}, ""},
		{"async transcript without terminal event", []string{inline, launch, poll, polled}, ""},
		{"modified stdin may edit", []string{inline, launch, strings.Replace(poll, `chars: \"\"`, `chars: \"input\"`, 1), completion, polled}, ""},
		{"patch invalidates async result", []string{inline, launch, poll, patch, completion, polled}, ""},
		{"duplicate async completion", []string{inline, launch, completion, completion}, ""},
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
