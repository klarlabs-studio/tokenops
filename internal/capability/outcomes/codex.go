package outcomes

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	toolcoach "go.klarlabs.de/tokenops/internal/contexts/coaching/tools"
	"go.klarlabs.de/tokenops/internal/contexts/spend/vendorusage/codexhome"
	"go.klarlabs.de/tokenops/internal/contexts/spend/vendorusage/codexrollout"
	"go.klarlabs.de/tokenops/pkg/eventschema"
)

// DetectCodexWindow reads verified Codex shell results from one bounded rollout
// window. When evidence is insufficient, it explains the gap instead.
func DetectCodexWindow(executionID, decisionID, root string, w WorkWindow) (*eventschema.Envelope, VerificationGap, error) {
	if root == "" {
		var err error
		root, err = codexhome.SessionsDir()
		if err != nil {
			return nil, "", err
		}
	}
	path, err := findCodexRollout(root, w.WorkID)
	if err != nil {
		return nil, "", err
	}
	if path == "" {
		return nil, gapNoRollout, nil
	}
	f, err := codexrollout.Open(path)
	if err != nil {
		return nil, "", err
	}
	defer func() { _ = f.Close() }()
	events, gap, err := codexVerifierEvents(f, w)
	if err != nil || gap != "" {
		return nil, gap, err
	}
	env, gap := fromToolEvents(executionID, decisionID, "codex_rollout", events)
	return env, gap, nil
}

func findCodexRollout(root, session string) (string, error) {
	if session == "" {
		return "", nil
	}
	var plain, compressed string
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !entry.Type().IsRegular() || !codexrollout.IsRolloutName(path) {
			return nil
		}
		id, ok := codexrollout.SessionID(path)
		if !ok || (id != session && !strings.HasSuffix(id, "-"+session)) {
			return nil
		}
		candidate := &plain
		if codexrollout.IsCompressed(path) {
			candidate = &compressed
		}
		if *candidate != "" {
			return fmt.Errorf("multiple Codex rollouts match this task's session")
		}
		*candidate = path
		return nil
	})
	if err != nil {
		return "", err
	}
	if plain != "" && compressed != "" && strings.TrimSuffix(compressed, ".zst") != plain {
		return "", fmt.Errorf("multiple Codex rollouts match this task's session")
	}
	if plain != "" {
		return plain, nil
	}
	return compressed, nil
}

// Match the runner's terminal envelope from its first line. Output may
// contain arbitrary text, including lines resembling the runner's header.
var codexExitHeader = regexp.MustCompile(`\AChunk ID: [0-9a-f]+\r?\nWall time: [0-9]+(?:\.[0-9]+)? seconds?\r?\nProcess exited with code (0|[1-9][0-9]{0,2})\r?\n(?:(?:Original token count: [0-9]+\r?\n)?Output:|Final output:)\r?\n`)

type codexVerifierLine struct {
	Timestamp time.Time `json:"timestamp"`
	Type      string    `json:"type"`
	Payload   struct {
		Type      string          `json:"type"`
		ID        string          `json:"id"`
		Name      string          `json:"name"`
		Namespace string          `json:"namespace"`
		CallID    string          `json:"call_id"`
		Arguments string          `json:"arguments"`
		Input     string          `json:"input"`
		ThreadID  string          `json:"thread_id"`
		Started   int64           `json:"started_at_ms"`
		Completed int64           `json:"completed_at_ms"`
		Item      json.RawMessage `json:"item"`
		Output    json.RawMessage `json:"output"`
	} `json:"payload"`
}

func codexVerifierEvents(f io.Reader, w WorkWindow) ([]toolcoach.ToolEvent, VerificationGap, error) {
	var events []toolcoach.ToolEvent
	calls := make(map[string]toolcoach.ToolEvent)
	batches := make(map[string]*codexVerifierBatch)
	processes := make(map[string]*codexVerifierBatch)
	pendingEdits := make(map[string]struct{ name, outputType string })
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 64<<10), 8<<20)
	for scanner.Scan() {
		var row codexVerifierLine
		if err := json.Unmarshal(scanner.Bytes(), &row); err != nil {
			return nil, "", fmt.Errorf("invalid JSON in Codex verifier transcript")
		}
		p := row.Payload
		if row.Type == "session_meta" && p.ID != "" && p.ID != w.WorkID {
			return nil, "", fmt.Errorf("task session does not match the Codex rollout")
		}
		if !w.Includes(row.Timestamp) {
			continue
		}
		if row.Type == "event_msg" && p.Type == "item_completed" && (len(batches) > 0 || len(processes) > 0) {
			if observeCodexBatchCompletion(batches, processes, row, w) {
				events = append(events, toolcoach.ToolEvent{Timestamp: row.Timestamp, Name: "edit"})
			}
		}
		if row.Type != "response_item" || p.CallID == "" {
			continue
		}
		switch p.Type {
		case "function_call", "custom_tool_call":
			event, ok := row.verifierCall()
			if !ok {
				continue
			}
			if _, exists := calls[p.CallID]; exists {
				return nil, "", fmt.Errorf("duplicate call in Codex verifier transcript")
			}
			calls[p.CallID] = event
			if p.Type == "custom_tool_call" && p.Name == "exec" {
				if batch, ok := codexBatchVerifier(p.Input); ok {
					batch.id, batch.start = p.CallID, row.Timestamp
					batches[p.CallID] = &batch
					continue
				}
				if processes[codexBatchPoll(p.Input)] != nil {
					continue
				}
			}
			events = append(events, event)
			if event.Name == "edit" {
				pendingEdits[p.CallID] = struct{ name, outputType string }{p.Name, p.Type + "_output"}
			}
		case "function_call_output", "custom_tool_call_output":
			call, found := calls[p.CallID]
			if !found || row.Timestamp.Before(call.Timestamp) {
				continue
			}
			if batch := batches[p.CallID]; batch != nil && p.Type == "custom_tool_call_output" {
				delete(batches, p.CallID)
				processID := codexBatchProcess(p.Output)
				switch {
				case batch.valid && !batch.result.Timestamp.After(row.Timestamp):
					events = append(events, batch.use, batch.result)
				case !batch.seen && processID != "" && processes[processID] == nil:
					batch.receipt = row.Timestamp
					processes[processID] = batch
				default:
					events = append(events, toolcoach.ToolEvent{Timestamp: batch.start, ToolUseID: batch.id, Name: "bash", RawCommand: batch.command},
						toolcoach.ToolEvent{Timestamp: row.Timestamp, Name: "edit"})
				}
			} else if edit, pending := pendingEdits[p.CallID]; pending && edit.outputType == p.Type {
				// A possibly mutating call overlaps any verifier that
				// started before it returned.
				if edit.name == "exec_command" {
					if _, completed := row.verifierResult(); !completed {
						continue
					}
				}
				delete(pendingEdits, p.CallID)
				events = append(events, toolcoach.ToolEvent{Timestamp: row.Timestamp, Name: "edit"})
			} else if call.Name == "bash" {
				if result, ok := row.verifierResult(); ok {
					events = append(events, result)
				}
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, "", fmt.Errorf("read Codex verifier transcript: %w", err)
	}
	if len(pendingEdits) > 0 {
		return nil, gapUnresolvedEdit, nil
	}
	if len(batches) > 0 {
		return nil, gapNoCompletion, nil
	}
	for _, batch := range processes {
		if !batch.valid {
			return nil, gapNoCompletion, nil
		}
		events = append(events, batch.use, batch.result)
	}
	return events, "", nil
}

func (row codexVerifierLine) verifierCall() (toolcoach.ToolEvent, bool) {
	p := row.Payload
	ev := toolcoach.ToolEvent{Timestamp: row.Timestamp, ToolUseID: p.CallID}
	switch p.Name {
	case "exec_command":
		if p.Type != "function_call" || (p.Namespace != "" && p.Namespace != "functions") {
			return ev, false
		}
		var args struct {
			Command string `json:"cmd"`
		}
		if json.Unmarshal([]byte(p.Arguments), &args) == nil {
			ev.Name, ev.RawCommand = "bash", args.Command
		}
		if !isVerifier(ev) {
			// An arbitrary shell command may have edited files.
			ev.Name, ev.RawCommand = "edit", ""
		}
	case "apply_patch", "exec":
		// A patch or an opaque batch may have edited files.
		ev.Name = "edit"
	default:
		return ev, false
	}
	return ev, true
}

func (row codexVerifierLine) verifierResult() (toolcoach.ToolEvent, bool) {
	p := row.Payload
	if p.Type != "function_call_output" || (p.Name != "" && p.Name != "exec_command") ||
		(p.Namespace != "" && p.Namespace != "functions") {
		return toolcoach.ToolEvent{}, false
	}
	var output string
	if json.Unmarshal(p.Output, &output) != nil {
		return toolcoach.ToolEvent{}, false
	}
	match := codexExitHeader.FindStringSubmatch(output)
	if match == nil {
		return toolcoach.ToolEvent{}, false
	}
	return toolcoach.ToolEvent{Timestamp: row.Timestamp, ToolUseID: p.CallID, IsResult: true, IsError: match[1] != "0"}, true
}
