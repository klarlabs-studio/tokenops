package agentdx

import (
	"bufio"
	"encoding/json"
	"io"
	"os"
	"slices"
	"strings"
	"time"

	"go.klarlabs.de/tokenops/internal/contexts/spend/vendorusage/pisessions"
	"go.klarlabs.de/tokenops/internal/infra/scanscope"
)

type piTranscriptEntry struct {
	Type      string          `json:"type"`
	ID        string          `json:"id"`
	ParentID  json.RawMessage `json:"parentId"`
	Timestamp time.Time       `json:"timestamp"`
	Message   json.RawMessage `json:"message"`
}

// ExtractPi reads Pi's active conversation branch. The session header
// supplies the working directory for the usual scratch-session filter.
func ExtractPi(opts ExtractOptions) ([]Record, error) {
	root := opts.Root
	if root == "" {
		var err error
		root, err = pisessions.PiRoot()
		if err != nil {
			return nil, err
		}
	}
	files, err := pisessions.FindSessionFiles(root)
	if err != nil {
		return nil, err
	}
	var out []Record
	for _, path := range files {
		if _, fresh := writtenSince(path, opts.Since); !fresh {
			continue
		}
		id, cwd, ok := pisessions.SessionHead(path)
		if !ok || (!opts.IncludeScratch && scanscope.EphemeralWorkingDir(cwd)) {
			continue
		}
		file, err := os.Open(path) //nolint:gosec // a recording discovered under Pi's data directory
		if err != nil {
			continue
		}
		out = append(out, readPiSession(file, id, opts)...)
		_ = file.Close()
	}
	return out, nil
}

func readPiSession(reader io.Reader, session string, opts ExtractOptions) []Record {
	var entries []piTranscriptEntry
	byID := make(map[string]int)
	hasParents := false
	scan := bufio.NewScanner(reader)
	scan.Buffer(nil, 16<<20)
	for scan.Scan() {
		var entry piTranscriptEntry
		if json.Unmarshal(scan.Bytes(), &entry) != nil || entry.Type == "session" || entry.Type == "" {
			continue
		}
		if entry.ID != "" {
			byID[entry.ID] = len(entries)
		}
		hasParents = hasParents || entry.ParentID != nil
		entries = append(entries, entry)
	}
	if hasParents && len(entries) != 0 {
		entries = piBranch(entries, byID)
	}

	var out []Record
	for _, entry := range entries {
		if entry.Type != "message" || entry.Timestamp.IsZero() || entry.Timestamp.Before(opts.Since) {
			continue
		}
		var message struct {
			Role     string          `json:"role"`
			API      string          `json:"api"`
			Provider string          `json:"provider"`
			Model    string          `json:"model"`
			Stop     string          `json:"stopReason"`
			Error    string          `json:"errorMessage"`
			Content  json.RawMessage `json:"content"`
		}
		if json.Unmarshal(entry.Message, &message) != nil {
			continue
		}
		record := Record{At: entry.Timestamp, SessionID: session}
		switch message.Role {
		case "user":
			_, words := decodeContent(message.Content)
			if prompt, ok := transcriptPrompt(record, words, opts.WithPromptText); ok {
				out = append(out, prompt)
			}
		case "assistant":
			record.Kind, record.Model, record.Provider = KindAssistantTurn, message.Model, message.Provider
			record.RequestID = entry.ID
			record.ResponseStatus = piResponseStatus(message.Stop, message.API, message.Error)
			out = append(out, record)
		}
	}
	return out
}

func piBranch(entries []piTranscriptEntry, byID map[string]int) []piTranscriptEntry {
	var branch []piTranscriptEntry
	for i := len(entries) - 1; i >= 0; {
		entry := entries[i]
		branch = append(branch, entry)
		var parentID string
		_ = json.Unmarshal(entry.ParentID, &parentID)
		parent, ok := byID[parentID]
		if !ok || parent >= i {
			break
		}
		i = parent
	}
	slices.Reverse(branch)
	return branch
}

func piResponseStatus(stop, api, errorMessage string) ResponseStatus {
	switch stop {
	case "stop", "length", "toolUse":
		return ResponseReceived
	case "error":
		// These adapters preserve an SDK status prefix or emit their
		// own usage-limit notice. A diagnostic from a transport retry
		// cannot establish the final result.
		switch api {
		case "openai-responses", "openai-completions", "anthropic-messages":
			if strings.HasPrefix(errorMessage, "429 ") || strings.HasPrefix(errorMessage, "429: ") {
				return ResponseRateLimited
			}
		case "openai-codex-responses":
			const notice = "You have hit your ChatGPT usage limit"
			if strings.HasPrefix(errorMessage, notice+".") || strings.HasPrefix(errorMessage, notice+" (") {
				return ResponseRateLimited
			}
		}
		return ResponseAPIError
	default:
		return ResponseUnobserved
	}
}
