package agentdx

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"time"

	"go.klarlabs.de/tokenops/internal/claudehome"
	"go.klarlabs.de/tokenops/internal/contexts/coaching/friction"
	"go.klarlabs.de/tokenops/internal/infra/scanscope"
)

// Source selects which client's transcripts to read.
type Source string

// Known sources. SourceAuto reads every client present on the machine,
// which is what an operator running more than one actually wants: the
// experience is theirs, not one tool's.
const (
	SourceAuto       Source = "auto"
	SourceClaudeCode Source = "claude-code"
	SourceCodex      Source = "codex"
	SourceCursor     Source = "cursor"
	SourceOpencode   Source = "opencode"
	SourceCopilot    Source = "copilot"
	SourceGeminiCLI  Source = "gemini-cli"
	SourcePi         Source = "pi"
)

// ExtractOptions selects which transcripts to read.
type ExtractOptions struct {
	// Source picks the client. Empty means SourceAuto.
	Source Source
	// Root is the Claude Code projects directory. Empty resolves the
	// conventional ~/.claude/projects.
	Root string
	// Since drops entries older than this. Zero reads everything.
	Since time.Time
	// Until drops entries at or after this, and skips the transcripts
	// that began after it. Zero reads up to now.
	Until time.Time
	// WithPromptText carries each instruction's text into Record.Text.
	// Off by default: the metrics never needed the words, and a scan
	// that does not carry them cannot leak them. The narrative surfaces
	// opt in explicitly.
	WithPromptText bool

	// IncludeScratch keeps sessions run in throwaway directories — a
	// benchmark harness, a temporary clone, anything under /tmp.
	//
	// They are excluded by default because these metrics claim to
	// describe how the operator works, and a simulated session has no
	// operator. On one real machine leaving them in made 94% of a 7-day
	// window synthetic and graded it: 2 turns per instruction against
	// the operator's real 20, and every dimension an A.
	IncludeScratch bool

	// Unread, when set, is told each Claude Code transcript in the window
	// that could not be read, whose records are then missing.
	Unread func(path string)

	// Cache, when set, keeps what each Claude Code and Codex transcript
	// yielded between scans, so a repeated scan reads only what changed.
	// It is not used when WithPromptText is set.
	Cache *TranscriptCache
}

func (o ExtractOptions) unread(path string) {
	if o.Unread != nil {
		o.Unread(path)
	}
}

// cache returns the cache this scan may use: none when it carries prompt
// text, which must not outlive the scan.
func (o ExtractOptions) cache() *TranscriptCache {
	if o.WithPromptText {
		return nil
	}
	return o.Cache
}

// scanCache is the cache a Claude Code or Codex scan reads through, and
// the facts a scan that reads the files itself derives. A shared cache
// that does not keep the scan's window is not read through: it would
// read every file again and then hold the longer window for every reader
// (the daemon's oldest weekly figures pulled months of transcripts into
// it). Such a scan reads the files and still derives the cache's facts,
// so it yields what a read through the cache would.
func (o ExtractOptions) scanCache() (*TranscriptCache, PromptFactsFunc) {
	c := o.cache()
	if c == nil || c.keeps(o.Since) {
		return c, nil
	}
	return nil, c.facts
}

// DefaultRoot returns the conventional Claude Code projects directory.
func DefaultRoot() (string, error) {
	return claudehome.Join("projects"), nil
}

// Extract walks the transcripts and flattens them into Records.
//
// Malformed lines are skipped rather than failing the scan: transcripts
// are appended live, so the final line of an active session is routinely
// half-written.
func Extract(opts ExtractOptions) ([]Record, error) {
	root := opts.Root
	if root == "" {
		r, err := DefaultRoot()
		if err != nil {
			return nil, err
		}
		root = r
	}
	files, err := filepath.Glob(filepath.Join(root, "*", "*.jsonl"))
	if err != nil {
		return nil, fmt.Errorf("agentdx: glob transcripts: %w", err)
	}
	// A subagent's entries are in its own transcript beside the
	// session's: <project>/<session>/subagents/agent-<id>.jsonl.
	subagents, err := filepath.Glob(filepath.Join(root, "*", "*", "subagents", "agent-*.jsonl"))
	if err != nil {
		return nil, fmt.Errorf("agentdx: glob subagent transcripts: %w", err)
	}
	files = append(files, subagents...)
	if !opts.IncludeScratch {
		files = scanscope.Keep(files)
	}
	var out []Record
	cache, facts := opts.scanCache()
	kept := make(map[string]bool, len(files))
	for _, path := range files {
		info, fresh := writtenSince(path, opts.Since)
		if !fresh || begunAfter(path, opts.Until, false) {
			// Outside this scan's window but within what the cache keeps
			// for another: it stays cached.
			if cache.holds(path, opts.Since) {
				kept[path] = true
			}
			continue
		}
		if cache != nil {
			kept[path] = true
			recs, err := cache.claudeCode(path, info, opts.Since)
			if err != nil {
				opts.unread(path)
			}
			out = append(out, before(asSubagent(path, recs), opts.Until)...)
			continue
		}
		f, err := os.Open(path) //nolint:gosec // operator's own transcript dir
		if err != nil {
			opts.unread(path)
			continue
		}
		out = append(out, before(asSubagent(path, readTranscriptWith(f, opts.Since, opts.WithPromptText, facts)), opts.Until)...)
		_ = f.Close()
	}
	if cache != nil {
		cache.retain(sourceClaudeCode, kept)
	}
	return out, nil
}

// asSubagent keys a subagent's records as a session of their own,
// <session>/<agent id>, as Codex keeps a delegated thread in its own
// rollout: they carry the parent's session id, and read under it a
// subagent's prompt would cut the operator's unit in two. Records from
// a session's own transcript are returned as they are. The records are
// copied, so a cached slice is never rewritten.
func asSubagent(path string, recs []Record) []Record {
	if filepath.Base(filepath.Dir(path)) != "subagents" || len(recs) == 0 {
		return recs
	}
	id := strings.TrimPrefix(strings.TrimSuffix(filepath.Base(path), ".jsonl"), "agent-")
	out := make([]Record, len(recs))
	for i, r := range recs {
		r.SessionID += "/" + id
		r.Role = RoleSubagent
		out[i] = r
	}
	return out
}

// rawEntry is the subset of a transcript line these metrics need.
type rawEntry struct {
	Type      string `json:"type"`
	Subtype   string `json:"subtype"`
	Timestamp string `json:"timestamp"`
	SessionID string `json:"sessionId"`
	IsCompact bool   `json:"isCompactSummary"`
	// IsSidechain marks an entry a subagent wrote.
	IsSidechain bool            `json:"isSidechain"`
	RequestID   string          `json:"requestId"`
	IsAPIError  bool            `json:"isApiErrorMessage"`
	APIError    json.RawMessage `json:"error"`
	// DurationMs is set on a system turn_duration entry: the harness's
	// own measure of the turn that just ended.
	DurationMs int64 `json:"durationMs"`
	// Effort is the session's effort level when this entry was written;
	// Claude Code stamps it on assistant entries.
	Effort  string `json:"effort"`
	Message struct {
		// ID is the same on every entry Claude Code writes for one
		// message: one per content block, each repeating the usage.
		ID      string          `json:"id"`
		Role    string          `json:"role"`
		Model   string          `json:"model"`
		Content json.RawMessage `json:"content"`
		Usage   struct {
			InputTokens          int64 `json:"input_tokens"`
			CacheReadInputTokens int64 `json:"cache_read_input_tokens"`
			CacheCreationTokens  int64 `json:"cache_creation_input_tokens"`
		} `json:"usage"`
	} `json:"message"`
}

// contentPart is one block of a structured message content array.
type contentPart struct {
	Type string `json:"type"`
	Name string `json:"name"`
	Text string `json:"text"`
	// ID is a tool_use block's id; ToolUseID is the tool_result's
	// reference back to it.
	ID        string `json:"id"`
	ToolUseID string `json:"tool_use_id"`
	// IsError and Content are a tool_result's.
	IsError bool            `json:"is_error"`
	Content json.RawMessage `json:"content"`
	Input   struct {
		FilePath string `json:"file_path"`
		Path     string `json:"path"`
	} `json:"input"`
	// RawInput keeps the arguments verbatim so an identical call can be
	// recognised, which the typed fields above cannot do.
	RawInput json.RawMessage `json:"-"`
}

// rawToolUse mirrors contentPart for the second decode pass that keeps
// tool arguments intact.
type rawToolUse struct {
	Type  string          `json:"type"`
	Name  string          `json:"name"`
	Input json.RawMessage `json:"input"`
}

// callSignature identifies a tool call by name and arguments. Truncated
// because a signature only has to be distinctive, not complete, and some
// tool inputs run to megabytes. The arguments are kept only as a digest:
// a signature is only ever compared, and the transcript cache, which a
// daemon saves across restarts, holds no tool's arguments.
func callSignature(name string, input json.RawMessage) string {
	if name == "" {
		return ""
	}
	arg := input
	if len(arg) > 400 {
		arg = arg[:400]
	}
	sum := sha256.Sum256(arg)
	return name + "|" + hex.EncodeToString(sum[:12])
}

// interruptMarker is what the client writes into the transcript when the
// operator stops a turn.
const interruptMarker = "[request interrupted"

// maxTranscriptLine is the longest transcript line read. A longer one
// ends the file's scan, as bufio.Scanner's limit does.
const maxTranscriptLine = 8 << 20

func readTranscript(r io.Reader, since time.Time, withText bool) []Record {
	return readTranscriptWith(r, since, withText, nil)
}

// readTranscriptWith reads a whole transcript, deriving each instruction's
// facts with facts when it is set.
func readTranscriptWith(r io.Reader, since time.Time, withText bool, facts PromptFactsFunc) []Record {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 1<<20), maxTranscriptLine)
	var out []Record
	running := runningCalls{}
	for sc.Scan() {
		out = appendTranscriptLine(out, sc.Bytes(), since, withText, facts, running)
	}
	return out
}

// runningCall is a tool call whose result has not been read yet.
type runningCall struct {
	tool, command string
	at            time.Time
}

// maxRunningCommand is the longest command kept. A longer one is not, and
// its result cannot be checked against it.
const maxRunningCommand = 64 << 10

// runningCalls are a transcript's running calls by id. A result is
// classified against the command that gave it, which is on an earlier
// line; the command is kept in memory until then and never saved.
type runningCalls map[string]runningCall

func (rc runningCalls) start(id, tool, command string, at time.Time) {
	if id == "" {
		return
	}
	if len(command) > maxRunningCommand {
		command = ""
	}
	// Cloned: the command may share memory with its whole line.
	rc[id] = runningCall{tool: tool, command: strings.Clone(command), at: at}
}

// dropBefore forgets the calls from before since: a session that was
// interrupted never answers them.
func (rc runningCalls) dropBefore(since time.Time) {
	maps.DeleteFunc(rc, func(_ string, c runningCall) bool { return c.at.Before(since) })
}

// failure is how the call that p answers failed. A result whose call was
// not read has no command to be checked against.
func (rc runningCalls) failure(p contentPart) friction.Class {
	call := rc[p.ToolUseID]
	delete(rc, p.ToolUseID)
	// Most results are not decoded to find that nothing failed.
	if !p.IsError && !bytes.Contains(p.Content, []byte("(eval):")) {
		return friction.None
	}
	parts, text := decodeContent(p.Content)
	if len(parts) > 0 {
		texts := make([]string, len(parts))
		for i, q := range parts {
			texts[i] = q.Text
		}
		text = strings.Join(texts, "\n")
	}
	if call.tool == "" && (!p.IsError || strings.HasPrefix(text, "Exit code ")) {
		// Only Bash has a shell's errors in its output, or an exit code.
		call.tool = "Bash"
	}
	return friction.Classify(friction.Call{Tool: call.tool, Command: call.command, Result: text, Failed: p.IsError})
}

// appendTranscriptLine appends what one transcript line yields. A line
// stands alone but for the calls in running, so a file read in pieces
// with the same running yields what it yields read whole.
func appendTranscriptLine(out []Record, line []byte, since time.Time, withText bool, facts PromptFactsFunc, running runningCalls) []Record {
	var e rawEntry
	if json.Unmarshal(line, &e) != nil {
		return out
	}
	at, err := time.Parse(time.RFC3339Nano, e.Timestamp)
	if err != nil {
		return out
	}
	at = at.UTC()
	if !since.IsZero() && at.Before(since) {
		return out
	}
	base := Record{At: at, SessionID: e.SessionID}
	switch strings.ToLower(e.Type) {
	case "user":
		// The client writes the compaction summary as a user entry.
		// It is not an instruction the operator typed, so it must be
		// classified before the prompt check or it both under-counts
		// compactions and inflates the per-instruction denominator.
		if e.IsCompact {
			base.Kind = KindCompaction
			return append(out, base)
		}
		parts, text := decodeContent(e.Message.Content)
		if strings.Contains(strings.ToLower(text), interruptMarker) {
			base.Kind = KindInterrupt
			return append(out, base)
		}
		// Most user rows are tool results the agent fed back to
		// itself. Only a typed instruction opens a unit of work.
		if isOperatorPrompt(parts, text) {
			if withText {
				base.Text = text
			}
			if facts != nil {
				base.Facts = facts(text)
			}
			base.Kind = KindPrompt
			base.Rejects = IsRejection(text)
			if e.IsSidechain {
				base.Role = RoleSubagent
			}
			return append(out, base)
		}
		// A result's arrival closes the span its call opened; the
		// pairing is by id, so parallel calls each get their own span.
		for _, p := range parts {
			if p.Type == "tool_result" && p.ToolUseID != "" {
				res := base
				res.Kind = KindToolResult
				res.CallID = p.ToolUseID
				res.Failure = running.failure(p)
				out = append(out, res)
			}
		}
	case "system":
		if e.Subtype == "turn_duration" {
			end := base
			end.Kind = KindTurnEnd
			end.DurationMs = e.DurationMs
			out = append(out, end)
		}
	case "assistant":
		turn := base
		turn.Kind = KindAssistantTurn
		if !e.IsSidechain {
			switch {
			case !e.IsAPIError:
				turn.ResponseStatus = ResponseReceived
			case string(e.APIError) == `"rate_limit"`:
				turn.ResponseStatus = ResponseRateLimited
			default:
				turn.ResponseStatus = ResponseAPIError
			}
		}
		turn.RequestID = firstNonEmpty(e.RequestID, e.Message.ID)
		turn.Model = e.Message.Model
		turn.Effort = normEffort(e.Effort)
		turn.InputTokens = e.Message.Usage.InputTokens +
			e.Message.Usage.CacheReadInputTokens +
			e.Message.Usage.CacheCreationTokens
		out = append(out, turn)

		parts, _ := decodeContent(e.Message.Content)
		var raws []rawToolUse
		_ = json.Unmarshal(e.Message.Content, &raws)
		for i, p := range parts {
			if p.Type != "tool_use" {
				continue
			}
			tu := base
			tu.Kind = KindToolUse
			tu.ToolName = p.Name
			tu.CallID = p.ID
			tu.FilePath = firstNonEmpty(p.Input.FilePath, p.Input.Path)
			if i < len(raws) {
				tu.CallSignature = callSignature(p.Name, raws[i].Input)
			}
			var command string
			switch {
			case strings.EqualFold(p.Name, "bash") && i < len(raws):
				command = bashCommand(raws[i].Input)
				if cmd, ok := readOnlyCommand(command); ok {
					tu.Command = cmd
				} else {
					tu.Mutates = true
				}
			case isEdit(p.Name):
				tu.Mutates = true
			}
			running.start(p.ID, p.Name, command, at)
			out = append(out, tu)
		}
	}
	return out
}

// decodeContent returns the structured parts and the concatenated text of
// a message's content, handling both the string and array shapes.
func decodeContent(raw json.RawMessage) ([]contentPart, string) {
	if len(raw) == 0 {
		return nil, ""
	}
	var asString string
	if json.Unmarshal(raw, &asString) == nil {
		return nil, asString
	}
	var parts []contentPart
	if json.Unmarshal(raw, &parts) != nil {
		return nil, ""
	}
	var b strings.Builder
	for _, p := range parts {
		if p.Text != "" {
			b.WriteString(p.Text)
			b.WriteByte(' ')
		}
	}
	return parts, strings.TrimSpace(b.String())
}

// isOperatorPrompt distinguishes a typed instruction from the tool
// results the client writes back under the same "user" type. In real
// sessions the echoes outnumber the prompts by roughly 44 to 1.
func isOperatorPrompt(parts []contentPart, text string) bool {
	if isInjected(text) {
		return false
	}
	if len(parts) == 0 {
		return strings.TrimSpace(text) != ""
	}
	for _, p := range parts {
		if p.Type != "tool_result" {
			return true
		}
	}
	return false
}

// injectedPrefixes open a user-role entry the harness wrote, not one the
// operator typed: a slash command being expanded, a background task
// reporting back, a reminder injected into the turn.
//
// They arrive in the transcript as user messages because that is the only
// role available to them, so nothing but their shape distinguishes them
// from an instruction. Counting them inflates every per-instruction
// figure and puts "<task-notification>" in a story where a title should
// be.
var injectedPrefixes = []string{
	"<task-notification>",
	"<command-name>",
	"<system-reminder>",
	"<local-command-stdout>",
	"<local-command-stderr>",
	"caveat: the messages below were generated by the user while running",
}

// isInjected reports whether a user-role entry was written by the harness
// rather than typed by the operator.
// IsInjected reports whether a user-role entry's text was written by the
// harness (a slash command, a task notification, a reminder) rather than
// typed by the operator.
func IsInjected(text string) bool { return isInjected(text) }

func isInjected(text string) bool {
	t := strings.ToLower(strings.TrimSpace(text))
	for _, p := range injectedPrefixes {
		if strings.HasPrefix(t, p) {
			return true
		}
	}
	return false
}

func firstNonEmpty(vs ...string) string {
	for _, v := range vs {
		if v != "" {
			return v
		}
	}
	return ""
}

// ExtractAll reads whichever clients the options select.
//
// Auto mode means "discover what is on this machine", which is inherently
// about default locations. A caller supplying an explicit Root is not
// discovering anything — they are pinning one tree — so a Root narrows
// auto to a single source rather than being ignored while the readers
// wander off to the real home directory. Without that rule a caller who
// pinned a directory would still get whatever the machine happened to
// hold, which is how a test ends up asserting against someone's real
// transcripts.
//
// A missing client is not an error. Most operators run one; reporting a
// failure because the other is absent would make the common case look
// broken.
func ExtractAll(opts ExtractOptions) ([]Record, error) {
	switch {
	case opts.Source == SourceClaudeCode:
		return stamped(SourceClaudeCode)(Extract(opts))
	case opts.Source == SourceCodex:
		return stamped(SourceCodex)(ExtractCodex(opts))
	case opts.Source == SourceCursor:
		return stamped(SourceCursor)(withFacts(opts, ExtractCursor))
	case opts.Source == SourceOpencode:
		return stamped(SourceOpencode)(withFacts(opts, ExtractOpencode))
	case opts.Source == SourceCopilot:
		return stamped(SourceCopilot)(withFacts(opts, ExtractCopilot))
	case opts.Source == SourceGeminiCLI:
		return stamped(SourceGeminiCLI)(withFacts(opts, ExtractGemini))
	case opts.Source == SourcePi:
		return stamped(SourcePi)(withFacts(opts, ExtractPi))
	case opts.Root != "":
		// Pinned tree, unnamed source: read it as Claude Code, the
		// historical meaning of Root.
		return stamped(SourceClaudeCode)(Extract(opts))
	}

	var out []Record
	if cc, err := stamped(SourceClaudeCode)(Extract(opts)); err == nil {
		out = append(out, cc...)
	}
	if cx, err := stamped(SourceCodex)(ExtractCodex(opts)); err == nil {
		out = append(out, cx...)
	}
	if cp, err := stamped(SourceCopilot)(withFacts(opts, ExtractCopilot)); err == nil {
		out = append(out, cp...)
	}
	// A schema failure is not a silent skip. Auto mode swallowing it would
	// put these readers back in the class of bugs they were written to
	// avoid: an unreadable store reported as an idle one. Nor does it stop
	// the others: every source that can be read still is, and the error
	// names each one that could not.
	var errs []error
	cu, err := stamped(SourceCursor)(withFacts(opts, ExtractCursor))
	switch {
	case err == nil:
		out = append(out, cu...)
	case errors.Is(err, ErrCursorSchema), errors.Is(err, ErrNoCursorStore):
		errs = append(errs, err)
	}
	oc, err := stamped(SourceOpencode)(withFacts(opts, ExtractOpencode))
	switch {
	case err == nil:
		out = append(out, oc...)
	case errors.Is(err, ErrOpencodeSchema), errors.Is(err, ErrNoOpencodeStore):
		errs = append(errs, err)
	}
	return out, errors.Join(errs...)
}

// withFacts reads a source the transcript cache does not hold. When the
// scan's cache keeps prompt facts, the source is read with the words, each
// instruction's facts are derived from them, and the words are dropped, so
// every source answers a facts scan alike.
//
// These readers know no Until; the records at or after it are dropped
// here.
func withFacts(opts ExtractOptions, read func(ExtractOptions) ([]Record, error)) ([]Record, error) {
	c := opts.cache()
	if !c.HasPromptFacts() {
		recs, err := read(opts)
		return before(recs, opts.Until), err
	}
	o := opts
	o.WithPromptText = true
	recs, err := read(o)
	for i := range recs {
		if recs[i].Kind == KindPrompt {
			recs[i].Facts, recs[i].Text = c.facts(recs[i].Text), ""
		}
	}
	return before(recs, opts.Until), err
}

// stamped marks every record a reader returned with the harness that
// wrote it, so a unit can say which client it came from. The records are
// the reader's own (a cached read hands out a copy), so stamping them in
// place changes nothing another scan holds.
func stamped(h Source) func([]Record, error) ([]Record, error) {
	return func(recs []Record, err error) ([]Record, error) {
		for i := range recs {
			recs[i].Harness = h
		}
		return recs, err
	}
}

// rejectionMarkers are short, unambiguous ways an operator says the last
// answer was wrong. Deliberately narrow: a false positive here inflates
// the one signal that resists the session-position confound, so the cost
// of over-matching is higher than the cost of missing a rephrasing.
var rejectionMarkers = []string{
	"no,", "nope", "wrong", "try again", "that's not", "thats not",
	"incorrect", "revert", "undo", "not what i", "still broken",
	"doesn't work", "doesnt work", "redo", "no that",
}

// IsRejection reports whether an instruction rejects what preceded it.
func IsRejection(text string) bool {
	t := strings.ToLower(strings.TrimSpace(text))
	if t == "" {
		return false
	}
	for _, m := range rejectionMarkers {
		if strings.Contains(t, m) {
			return true
		}
	}
	return false
}

// normEffort canonicalises an effort level for grouping.
func normEffort(s string) string { return strings.ToLower(strings.TrimSpace(s)) }
