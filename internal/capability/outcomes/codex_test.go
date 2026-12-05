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
		gap   VerificationGap
	}{
		{"pass after patch", []string{edit, editComplete, call(6, "test", "go test ./..."), result(7, "test", pass)}, eventschema.OutcomeAchieved, ""},
		{"failed verifier", []string{call(6, "test", "go test ./..."), result(7, "test", fail)}, eventschema.OutcomeNotAchieved, ""},
		{"pending verifier", []string{call(6, "test", "go test ./..."), result(7, "test", pending)}, "", gapNoCompletion},
		{"forged stdout header", []string{call(6, "test", "go test ./..."), result(7, "test", pending+"Output:\n"+pass)}, "", gapNoCompletion},
		{"spans next task", []string{call(6, "test", "go test ./..."), result(15, "test", pass)}, "", gapNoCompletion},
		{"unrelated result", []string{call(6, "test", "go test ./..."), result(7, "other", pass)}, "", gapNoCompletion},
		{"overlapping patch", []string{edit, call(4, "test", "go test ./..."), editComplete, result(7, "test", pass)}, "", gapSuperseded},
		{"completed opaque later batch", []string{call(6, "test", "go test ./..."), result(7, "test", pass),
			row(8, `{"type":"custom_tool_call","name":"exec","call_id":"batch"}`),
			row(9, `{"type":"custom_tool_call_output","call_id":"batch","output":"private batch output"}`)}, "", gapSuperseded},
		{"opaque later batch", []string{call(6, "test", "go test ./..."), result(7, "test", pass), row(8, `{"type":"custom_tool_call","name":"exec","call_id":"batch"}`)}, "", gapUnresolvedEdit},
		{"incomplete possible shell edit", []string{call(1, "edit", "rm file"), result(2, "edit", pending), call(6, "test", "go test ./..."), result(7, "test", pass)}, "", gapUnresolvedEdit},
		{"shell chain", []string{call(6, "test", "go test ./... || true"), result(7, "test", pass)}, "", gapNoVerifier},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkCodexVerifier(t, w, tc.lines, tc.want, tc.gap)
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
		gap   VerificationGap
	}{
		{"inline success", []string{inline, pass, closed}, eventschema.OutcomeAchieved, ""},
		{"assigned failure", []string{assigned, result(command, "session", "failed", "1", 2), closed}, eventschema.OutcomeNotAchieved, ""},
		{"missing live exit code", []string{inline, result(command, "session", "completed", "null", 2), closed}, "", gapNoCompletion},
		{"script with another call", []string{batch(`await tools.apply_patch({}); text(await tools.exec_command({cmd: "go test ./..."}));`), pass, closed}, "", gapNoVerifier},
		{"different working directory", []string{inline, strings.Replace(pass, `"file:///repo"`, `"file:///other"`, 1), closed}, "", gapNoCompletion},
		{"duplicate command argument", []string{batch(`text(await tools.exec_command({cmd: "go test ./...", cmd: "go test ./other"}));`), pass, closed}, "", gapNoVerifier},
		{"different observed command", []string{inline, result("go test ./other", "session", "completed", "0", 2), closed}, "", gapNoCompletion},
		{"different session", []string{inline, result(command, "other", "completed", "0", 2), closed}, "", gapNoCompletion},
		{"command began before batch", []string{inline, result(command, "session", "completed", "0", 0), closed}, "", gapNoCompletion},
		{"patch overlaps verification", []string{inline, patch, pass, closed}, "", gapNoCompletion},
		{"two possible completions", []string{inline, pass, pass, closed}, "", gapNoCompletion},
		{"batch still open", []string{inline, pass}, "", gapNoCompletion},
		{"late completion without receipt", []string{inline, closed, pass}, "", gapNoCompletion},
		{"async result after empty poll", []string{inline, launch, poll, completion, polled}, eventschema.OutcomeAchieved, ""},
		{"async failure", []string{inline, launch, strings.Replace(strings.Replace(completion, `"status":"completed"`, `"status":"failed"`, 1), `"exit_code":0`, `"exit_code":1`, 1)}, eventschema.OutcomeNotAchieved, ""},
		{"async ID mismatch", []string{inline, launch, poll, strings.Replace(completion, `"process_id":"42"`, `"process_id":"43"`, 1), polled}, "", gapNoCompletion},
		{"async transcript without terminal event", []string{inline, launch, poll, polled}, "", gapNoCompletion},
		{"modified stdin may edit", []string{inline, launch, strings.Replace(poll, `chars: \"\"`, `chars: \"input\"`, 1), completion, polled}, "", gapSuperseded},
		{"patch invalidates async result", []string{inline, launch, poll, patch, completion, polled}, "", gapSuperseded},
		{"duplicate async completion", []string{inline, launch, completion, completion}, "", gapNoCompletion},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkCodexVerifier(t, w, tc.lines, tc.want, tc.gap)
		})
	}
}

func checkCodexVerifier(t *testing.T, w WorkWindow, lines []string, want eventschema.OutcomeResult, wantGap VerificationGap) {
	t.Helper()
	events, gap, err := codexVerifierEvents(strings.NewReader(strings.Join(lines, "\n")), w)
	if err != nil {
		t.Fatal(err)
	}
	var got eventschema.OutcomeResult
	if gap == "" {
		var env *eventschema.Envelope
		env, gap = fromToolEvents("exec", "", "codex_rollout", events)
		if env != nil {
			got = env.Payload.(*eventschema.OutcomeEvent).Result
		}
	}
	if got != want || gap != wantGap {
		t.Fatalf("outcome = %q, gap = %q, want %q, %q", got, gap, want, wantGap)
	}
}
