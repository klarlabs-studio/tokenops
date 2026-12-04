// Package sessiondirs maps agent sessions to the directory they ran in,
// using checkout metadata from the clients' local records. Attributing cost
// to a repository, and from there to a commit, starts here.
package sessiondirs

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"

	"go.klarlabs.de/tokenops/internal/config"
	"go.klarlabs.de/tokenops/internal/contexts/spend/vendorusage/claudecodejsonl"
	"go.klarlabs.de/tokenops/internal/contexts/spend/vendorusage/codexjsonl"
	"go.klarlabs.de/tokenops/internal/contexts/spend/vendorusage/codexrollout"
	"go.klarlabs.de/tokenops/internal/contexts/spend/vendorusage/copilotcli"
	"go.klarlabs.de/tokenops/internal/contexts/spend/vendorusage/geminicli"
	"go.klarlabs.de/tokenops/internal/contexts/spend/vendorusage/pisessions"
	"go.klarlabs.de/tokenops/internal/contexts/telemetry/opencodedb"
	opencodestore "go.klarlabs.de/tokenops/internal/infra/opencodedb"
)

// Dir is where a session ran.
type Dir struct {
	CWD string
	// Branch is the git branch the client recorded, when it did.
	Branch string
}

// Roots are where each client keeps its sessions; zero values read the
// defaults.
type Roots struct {
	Claude, Codex, Opencode, Copilot, Gemini, Pi string
}

// ConfiguredRoots uses the same local paths as the usage pollers.
func ConfiguredRoots(cfg config.VendorUsageConfig) Roots {
	return Roots{
		Claude:   cfg.ClaudeCodeJSONL.Root,
		Codex:    cfg.CodexJSONL.Root,
		Opencode: cfg.OpenCode.Root,
		Copilot:  cfg.CopilotCLI.Root,
		Gemini:   cfg.GeminiCLI.Root,
		Pi:       cfg.Pi.Root,
	}
}

// claudeHeadLines is how far into a Claude Code transcript the working
// directory is looked for: it appears on the first line that carries
// context, a handful of lines in.
const claudeHeadLines = 200

// Find maps every session changed since since to its directory. A client
// whose records cannot be read is left out.
func Find(roots Roots, since time.Time) map[string]Dir {
	out := map[string]Dir{}
	if root := orDefault(roots.Claude, claudecodejsonl.DefaultRoot); root != "" {
		if files, err := claudecodejsonl.FindSessionFiles(root); err == nil {
			for _, f := range changedSince(files, since) {
				// A subagent runs in its session's directory.
				if claudecodejsonl.IsSubagentTranscript(f) {
					continue
				}
				if id, d, ok := ClaudeTranscript(f); ok {
					out[id] = d
				}
			}
		}
	}
	if root := orDefault(roots.Codex, codexjsonl.DefaultRoot); root != "" {
		if files, err := codexjsonl.FindSessionFiles(root); err == nil {
			for _, f := range changedSince(files, since) {
				if id, d, ok := codexDir(f); ok {
					out[id] = d
				}
			}
		}
	}
	if root := orDefault(roots.Copilot, copilotcli.DefaultRoot); root != "" {
		if files, err := copilotcli.FindSessionFiles(root); err == nil {
			for _, f := range changedSince(files, since) {
				if id, w, ok := copilotcli.SessionHead(f); ok {
					out[id] = Dir{CWD: w.CWD, Branch: w.Branch}
				}
			}
		}
	}
	if root := orDefault(roots.Gemini, geminicli.DefaultRoot); root != "" {
		addSessionHeads(out, root, since, geminicli.FindSessionFiles, geminicli.SessionHead)
	}
	piRoots := []string{roots.Pi}
	if roots.Pi == "" {
		piRoots, _ = pisessions.DefaultRoots()
	}
	for _, root := range piRoots {
		addSessionHeads(out, root, since, pisessions.FindSessionFiles, pisessions.SessionHead)
	}
	if path := orDefault(roots.Opencode, opencodedb.DefaultPath); path != "" {
		if dirs, err := opencodestore.SessionDirs(path, since); err == nil {
			for id, cwd := range dirs {
				out[id] = Dir{CWD: cwd}
			}
		}
	}
	return out
}

func addSessionHeads(out map[string]Dir, root string, since time.Time, list func(string) ([]string, error), head func(string) (string, string, bool)) {
	files, err := list(root)
	if err != nil {
		return
	}
	for _, path := range changedSince(files, since) {
		if id, cwd, ok := head(path); ok {
			out[id] = Dir{CWD: cwd}
		}
	}
}

// FindArchivedCodex reads the directory of an archived Codex session.
func FindArchivedCodex(sessionID string) (Dir, bool) {
	root, err := codexjsonl.DefaultRoot()
	if err != nil {
		return Dir{}, false
	}
	files, err := codexjsonl.FindSessionFiles(filepath.Join(filepath.Dir(root), "archived_sessions"))
	if err != nil {
		return Dir{}, false
	}
	for _, path := range files {
		name := strings.TrimSuffix(filepath.Base(path), ".zst")
		if !strings.HasSuffix(name, "-"+sessionID+".jsonl") {
			continue
		}
		if id, dir, ok := codexDir(path); ok && id == sessionID {
			return dir, true
		}
	}
	return Dir{}, false
}

func orDefault(root string, def func() (string, error)) string {
	if root != "" {
		return root
	}
	r, err := def()
	if err != nil {
		return ""
	}
	return r
}

func changedSince(files []string, since time.Time) []string {
	out := files[:0:0]
	for _, f := range files {
		if st, err := os.Stat(f); err == nil && !st.ModTime().Before(since) {
			out = append(out, f)
		}
	}
	return out
}

// ClaudeTranscript reads a Claude Code transcript's session and directory.
func ClaudeTranscript(path string) (string, Dir, bool) {
	f, err := os.Open(path) //nolint:gosec // a transcript under Claude Code's projects directory
	if err != nil {
		return "", Dir{}, false
	}
	defer func() { _ = f.Close() }()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 1<<16), 16<<20)
	for i := 0; i < claudeHeadLines && sc.Scan(); i++ {
		var line struct {
			SessionID string `json:"sessionId"`
			CWD       string `json:"cwd"`
			GitBranch string `json:"gitBranch"`
		}
		if json.Unmarshal(sc.Bytes(), &line) != nil || line.CWD == "" {
			continue
		}
		id := line.SessionID
		if id == "" {
			id = strings.TrimSuffix(filepath.Base(path), ".jsonl")
		}
		return id, Dir{CWD: line.CWD, Branch: line.GitBranch}, true
	}
	return "", Dir{}, false
}

// codexDir reads a Codex rollout's session_meta line.
func codexDir(path string) (string, Dir, bool) {
	f, err := codexrollout.Open(path)
	if err != nil {
		return "", Dir{}, false
	}
	defer func() { _ = f.Close() }()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 1<<16), 16<<20)
	if !sc.Scan() {
		return "", Dir{}, false
	}
	var meta struct {
		Type    string `json:"type"`
		Payload struct {
			ID  string `json:"id"`
			CWD string `json:"cwd"`
			Git struct {
				Branch string `json:"branch"`
			} `json:"git"`
		} `json:"payload"`
	}
	if json.Unmarshal(sc.Bytes(), &meta) != nil || meta.Type != "session_meta" || meta.Payload.ID == "" || meta.Payload.CWD == "" {
		return "", Dir{}, false
	}
	return meta.Payload.ID, Dir{CWD: meta.Payload.CWD, Branch: meta.Payload.Git.Branch}, true
}
