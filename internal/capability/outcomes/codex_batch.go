package outcomes

import (
	"encoding/json"
	"net/url"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	toolcoach "go.klarlabs.de/tokenops/internal/contexts/coaching/tools"
)

// A Code Mode batch is opaque unless its entire script is a single awaited
// call with literal arguments. The script identifies the command, while the
// runner's CommandExecution event supplies its result and timing.
const (
	codexBatchArguments = `\{\s*(.+?)\s*\}`
	codexBatchString    = `"(?:[^"\\\r\n]|\\.)*"`
	codexBatchStrings   = `\[\s*(?:` + codexBatchString + `(?:\s*,\s*` + codexBatchString + `)*)?\s*\]`
)

var (
	codexBatchInline   = regexp.MustCompile(`(?s)^\s*text\(\s*await\s+tools\.(exec_command|write_stdin)\(\s*` + codexBatchArguments + `\s*\)\s*\)\s*;?\s*$`)
	codexBatchAssigned = regexp.MustCompile(`(?s)^\s*const\s+([A-Za-z_][A-Za-z0-9_]*)\s*=\s*await\s+tools\.(exec_command|write_stdin)\(\s*` + codexBatchArguments + `\s*\)\s*;\s*text\(\s*([A-Za-z_][A-Za-z0-9_]*)\s*\)\s*;?\s*$`)
	codexBatchArgument = regexp.MustCompile(`^\s*([a-z_]+|"[a-z_]+")\s*:\s*(` + codexBatchString + `|` + codexBatchStrings + `|[0-9]+|true|false)\s*(,|$)`)
)

func codexBatchTool(script string) (string, string) {
	if match := codexBatchInline.FindStringSubmatch(script); match != nil {
		return match[1], match[2]
	}
	if match := codexBatchAssigned.FindStringSubmatch(script); match != nil && match[1] == match[4] && match[1] != "text" && match[1] != "tools" {
		return match[2], match[3]
	}
	return "", ""
}

func codexBatchVerifier(script string) (codexVerifierBatch, bool) {
	var batch codexVerifierBatch
	name, args := codexBatchTool(script)
	if name != "exec_command" || !decodeCodexBatchArguments(args, map[string]any{
		"cmd": &batch.command, "workdir": &batch.workdir, "max_output_tokens": new(int), "yield_time_ms": new(int),
		"justification": new(string), "sandbox_permissions": new(string), "shell": new(string),
		"prefix_rule": new([]string), "login": new(bool), "tty": new(bool),
	}) {
		return batch, false
	}
	return batch, isVerifier(toolcoach.ToolEvent{Name: "bash", RawCommand: batch.command})
}

func codexBatchPoll(script string) string {
	var processID int64
	var chars string
	name, args := codexBatchTool(script)
	if name != "write_stdin" || !decodeCodexBatchArguments(args, map[string]any{
		"session_id": &processID, "chars": &chars, "yield_time_ms": new(int), "max_output_tokens": new(int),
	}) || processID <= 0 || chars != "" {
		return ""
	}
	return strconv.FormatInt(processID, 10)
}

func decodeCodexBatchArguments(args string, targets map[string]any) bool {
	for strings.TrimSpace(args) != "" {
		match := codexBatchArgument.FindStringSubmatch(args)
		if match == nil {
			return false
		}
		key := strings.Trim(match[1], `"`)
		target := targets[key]
		if target == nil || json.Unmarshal([]byte(match[2]), target) != nil {
			return false
		}
		delete(targets, key)
		args = args[len(match[0]):]
	}
	return true
}

// Read the process identifier from the literal tool result printed by the
// wrapper. The exit status must still come from a CommandExecution item.
func codexBatchProcess(output json.RawMessage) string {
	var content []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if json.Unmarshal(output, &content) != nil {
		return ""
	}
	var processID int64
	for _, block := range content {
		if block.Type != "input_text" {
			continue
		}
		var receipt struct {
			ChunkID   string `json:"chunk_id"`
			ProcessID int64  `json:"session_id"`
			ExitCode  *int   `json:"exit_code"`
		}
		if json.Unmarshal([]byte(block.Text), &receipt) != nil || receipt.ChunkID == "" || receipt.ProcessID <= 0 || receipt.ExitCode != nil {
			continue
		}
		if processID != 0 {
			return ""
		}
		processID = receipt.ProcessID
	}
	if processID == 0 {
		return ""
	}
	return strconv.FormatInt(processID, 10)
}

type codexVerifierBatch struct {
	id      string
	start   time.Time
	receipt time.Time
	command string
	workdir string
	seen    bool
	valid   bool
	use     toolcoach.ToolEvent
	result  toolcoach.ToolEvent
}

type codexCompletedItem struct {
	Type      string   `json:"type"`
	ID        string   `json:"id"`
	ProcessID string   `json:"process_id"`
	Source    string   `json:"source"`
	Status    string   `json:"status"`
	Command   []string `json:"command"`
	Cwd       string   `json:"cwd"`
	ExitCode  *int     `json:"exit_code"`
}

func observeCodexBatchCompletion(batches, processes map[string]*codexVerifierBatch, row codexVerifierLine, w WorkWindow) bool {
	var item codexCompletedItem
	if json.Unmarshal(row.Payload.Item, &item) == nil {
		switch item.Type {
		case "Reasoning", "AgentMessage", "UserMessage", "ContextCompaction":
			return false
		}
	}
	if item.Type == "CommandExecution" && processes[item.ProcessID] != nil {
		processes[item.ProcessID].observe(item, row, w)
		return false
	}
	for _, batch := range batches {
		if len(batches) > 1 {
			batch.seen = true
		}
		batch.observe(item, row, w)
	}
	return len(processes) > 0 && item.Type == "FileChange"
}

func (batch *codexVerifierBatch) observe(item codexCompletedItem, row codexVerifierLine, w WorkWindow) {
	p := row.Payload
	started, ended := time.UnixMilli(p.Started), time.UnixMilli(p.Completed)
	batch.valid = !batch.seen && p.ThreadID == w.WorkID && item.ID != "" &&
		item.Type == "CommandExecution" && item.Source == "unified_exec_startup" &&
		codexBatchShellCommand(item.Command) == batch.command && matchesCodexBatchWorkdir(batch.workdir, item.Cwd) &&
		item.ExitCode != nil && ((item.Status == "completed" && *item.ExitCode == 0) || (item.Status == "failed" && *item.ExitCode > 0)) &&
		p.Started > 0 && !started.Before(batch.start) && !ended.Before(started) && !ended.After(row.Timestamp) &&
		(batch.receipt.IsZero() || (!started.After(batch.receipt) && !ended.Before(batch.receipt.Truncate(time.Millisecond)))) &&
		w.Includes(started) && w.Includes(ended)
	batch.seen = true
	if batch.valid {
		batch.use = toolcoach.ToolEvent{Timestamp: started, ToolUseID: batch.id, Name: "bash", RawCommand: batch.command}
		batch.result = toolcoach.ToolEvent{Timestamp: ended, ToolUseID: batch.id, IsResult: true, IsError: *item.ExitCode != 0}
	}
}

func matchesCodexBatchWorkdir(want, got string) bool {
	if want == "" {
		return true
	}
	if !filepath.IsAbs(got) {
		uri, err := url.Parse(got)
		if err != nil || uri.Scheme != "file" || uri.Host != "" || uri.User != nil ||
			uri.RawQuery != "" || uri.ForceQuery || uri.Fragment != "" || uri.Opaque != "" {
			return false
		}
		got = filepath.FromSlash(uri.Path)
	}
	return filepath.IsAbs(got) && filepath.IsAbs(want) && filepath.Clean(got) == filepath.Clean(want)
}

func codexBatchShellCommand(args []string) string {
	if len(args) != 3 || !filepath.IsAbs(args[0]) || (args[1] != "-c" && args[1] != "-lc") {
		return ""
	}
	switch filepath.Base(args[0]) {
	case "bash", "zsh", "sh":
		return args[2]
	default:
		return ""
	}
}
