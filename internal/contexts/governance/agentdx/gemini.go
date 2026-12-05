package agentdx

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"go.klarlabs.de/tokenops/internal/contexts/spend/vendorusage/geminicli"
	"go.klarlabs.de/tokenops/internal/infra/scanscope"
)

type geminiMessage struct {
	ID             string          `json:"id"`
	Type           string          `json:"type"`
	Timestamp      time.Time       `json:"timestamp"`
	Content        json.RawMessage `json:"content"`
	DisplayContent json.RawMessage `json:"displayContent"`
	Model          string          `json:"model"`
}

type geminiPatch struct {
	ID      string          `json:"id"`
	Content json.RawMessage `json:"content"`
}

type geminiSession struct {
	ID       string          `json:"sessionId"`
	Kind     string          `json:"kind"`
	Messages []geminiMessage `json:"messages"`
}

// ExtractGemini reads Gemini CLI's legacy documents and append-only chats.
// The saved error entries are display messages and carry no typed API status.
func ExtractGemini(opts ExtractOptions) ([]Record, error) {
	root := opts.Root
	if root == "" {
		var err error
		root, err = geminicli.DefaultRoot()
		if err != nil {
			return nil, err
		}
	}
	files, err := geminicli.FindSessionFiles(root)
	if err != nil {
		return nil, err
	}
	var out []Record
	for _, path := range files {
		if _, fresh := writtenSince(path, opts.Since); !fresh {
			continue
		}
		if filepath.Base(filepath.Dir(path)) != "chats" {
			continue
		}
		if !opts.IncludeScratch {
			_, cwd, known := geminicli.SessionHead(path)
			if known && scanscope.EphemeralWorkingDir(cwd) {
				continue
			}
		}
		session, err := readGeminiSession(path)
		if err != nil || session.ID == "" || session.Kind == "subagent" {
			continue
		}
		for _, message := range session.Messages {
			if message.Timestamp.IsZero() || message.Timestamp.Before(opts.Since) {
				continue
			}
			record := Record{At: message.Timestamp, SessionID: session.ID}
			switch message.Type {
			case "user":
				prompt, ok := transcriptPrompt(record, geminiPromptText(message), opts.WithPromptText)
				if ok {
					out = append(out, prompt)
				}
			case "gemini":
				record.Kind, record.Model, record.RequestID = KindAssistantTurn, message.Model, message.ID
				out = append(out, record)
			}
		}
	}
	return out, nil
}

func geminiPromptText(message geminiMessage) string {
	content := message.DisplayContent
	if len(content) == 0 || string(content) == "null" {
		content = message.Content
	}
	var parts []json.RawMessage
	if json.Unmarshal(content, &parts) != nil {
		parts = []json.RawMessage{content}
	}
	var words []string
	for _, part := range parts {
		var value string
		if json.Unmarshal(part, &value) != nil {
			var block struct {
				Text string `json:"text"`
			}
			_ = json.Unmarshal(part, &block)
			value = block.Text
		}
		if value != "" {
			words = append(words, value)
		}
	}
	return strings.Join(words, "\n")
}

func readGeminiSession(path string) (geminiSession, error) {
	file, err := os.Open(path) //nolint:gosec // a recording discovered under the Gemini CLI data directory
	if err != nil {
		return geminiSession{}, err
	}
	defer func() { _ = file.Close() }()
	if filepath.Ext(path) == ".json" {
		var session geminiSession
		err := json.NewDecoder(file).Decode(&session)
		return session, err
	}
	var session geminiSession
	var order []string
	messages := make(map[string]geminiMessage)
	add := func(message geminiMessage) {
		if _, present := messages[message.ID]; !present {
			order = append(order, message.ID)
		}
		messages[message.ID] = message
	}
	scan := bufio.NewScanner(file)
	scan.Buffer(nil, 64<<20)
	for scan.Scan() {
		var entry struct {
			geminiSession
			Set    *geminiSession `json:"$set"`
			Rewind string         `json:"$rewindTo"`
			Patch  *struct {
				geminiPatch
				Updates   []geminiPatch `json:"updates"`
				RemoveIDs []string      `json:"removeIds"`
				OrderIDs  []string      `json:"orderIds"`
			} `json:"$patch"`
		}
		if json.Unmarshal(scan.Bytes(), &entry) != nil {
			continue
		}
		switch {
		case entry.ID != "":
			session.ID, session.Kind = entry.ID, entry.Kind
			for _, message := range entry.Messages {
				add(message)
			}
		case entry.Set != nil:
			session.Kind = firstNonEmpty(entry.Set.Kind, session.Kind)
			if entry.Set.Messages != nil {
				order = order[:0]
				clear(messages)
				for _, message := range entry.Set.Messages {
					add(message)
				}
			}
		case entry.Rewind != "":
			if index := slices.Index(order, entry.Rewind); index >= 0 {
				for _, id := range order[index:] {
					delete(messages, id)
				}
				order = order[:index]
			}
		case entry.Patch != nil:
			patch := entry.Patch
			for _, update := range append([]geminiPatch{patch.geminiPatch}, patch.Updates...) {
				if message, present := messages[update.ID]; present && update.Content != nil {
					message.Content = update.Content
					messages[message.ID] = message
				}
			}
			for _, id := range patch.RemoveIDs {
				delete(messages, id)
			}
			reordered := make(map[string]bool, len(patch.OrderIDs))
			var suffix []string
			for _, id := range patch.OrderIDs {
				if _, present := messages[id]; present && !reordered[id] {
					suffix = append(suffix, id)
					reordered[id] = true
				}
			}
			order = slices.DeleteFunc(order, func(id string) bool {
				_, present := messages[id]
				return !present || reordered[id]
			})
			order = append(order, suffix...)
		default:
			var message geminiMessage
			if json.Unmarshal(scan.Bytes(), &message) == nil && message.ID != "" && message.Type != "" {
				add(message)
			}
		}
	}
	for _, id := range order {
		session.Messages = append(session.Messages, messages[id])
	}
	return session, scan.Err()
}

func transcriptPrompt(record Record, text string, withText bool) (Record, bool) {
	if strings.TrimSpace(text) == "" || IsInjected(text) {
		return Record{}, false
	}
	record.Kind, record.Rejects = KindPrompt, IsRejection(text)
	if withText {
		record.Text = text
	}
	return record, true
}
