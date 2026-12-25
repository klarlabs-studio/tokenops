// Package agentdx measures what an agent session is like to work with,
// as opposed to what it costs.
//
// The wedge scorecard answers "how efficiently were tokens spent". These
// metrics answer a different question: how many turns did a request take,
// how often did the agent redo its own work, how often did the operator
// have to stop it. Cost metrics can look healthy while the experience is
// poor, and nothing in the product measured the second thing.
//
// Every metric here is derived from transcripts the client already writes.
// One deliberate omission: time-to-first-token. PromptEvent carries the
// field, but no passive reader can populate it — a transcript records when
// a turn finished, never when it started streaming — and inventing a value
// is the failure this package exists downstream of. TTFT stays proxy-only.
package agentdx

import (
	"math"
	"sort"
	"strings"
	"time"

	"go.klarlabs.de/tokenops/internal/contexts/coaching/friction"
)

// RecordKind classifies one transcript entry.
type RecordKind string

// Record kinds.
const (
	// KindPrompt is an instruction the operator typed. It opens a unit of
	// work: everything until the next prompt is the agent answering it.
	KindPrompt RecordKind = "prompt"
	// KindAssistantTurn is one model response.
	KindAssistantTurn RecordKind = "assistant_turn"
	// KindToolUse is one tool invocation.
	KindToolUse RecordKind = "tool_use"
	// KindInterrupt is the operator stopping the agent mid-flight.
	KindInterrupt RecordKind = "interrupt"
	// KindCompaction is a context compaction.
	KindCompaction RecordKind = "compaction"
	// KindToolResult is a tool call's result arriving back, matched to
	// its call by CallID. Only Claude Code and Codex record one.
	KindToolResult RecordKind = "tool_result"
	// KindTurnEnd is the harness recording that a turn finished: Claude
	// Code's turn_duration entry, Codex's task_complete event. It is the
	// only explicit completion evidence a transcript carries.
	KindTurnEnd RecordKind = "turn_end"
	// KindModelError records a failed request without counting it as an assistant turn.
	KindModelError RecordKind = "model_error"
)

const httpStatusTooManyRequests = 429

// ResponseStatus is the structured result of a primary model request.
type ResponseStatus uint8

const (
	ResponseUnobserved ResponseStatus = iota
	ResponseReceived
	ResponseRateLimited
	ResponseAPIError
)

// Record is one transcript entry, flattened to what the metrics need.
type Record struct {
	At        time.Time
	SessionID string
	Kind      RecordKind
	// ToolName is set for KindToolUse.
	ToolName string
	// FilePath is the file a tool acted on, when it acted on one.
	FilePath string
	// InputTokens is the context size at this turn, for KindAssistantTurn.
	InputTokens int64
	// ResponseStatus is set when the transcript identifies the primary request result.
	ResponseStatus ResponseStatus
	// Provider is which upstream served the turn, when the client records
	// it. OpenCode and Pi record a provider for multi-provider sessions.
	Provider string
	// Model and Effort are what served an assistant turn, when the client
	// records them: the model id and its reasoning effort ("low",
	// "medium", "high", …), as the client names it.
	Model  string
	Effort string
	// Command is a read-only shell command's normalised form, for
	// recognising it run again; empty for anything else. Mutates marks a
	// tool call that may change the working tree: an edit, or a shell
	// command that is not read-only.
	Command string
	Mutates bool
	// Failure is how the call failed, for a Claude Code KindToolResult:
	// a class, never the command or its output (ADR 0023).
	Failure friction.Class
	// CallSignature identifies a tool call by name and arguments, so a
	// call the agent has already made can be recognised. Empty when the
	// client does not record arguments.
	CallSignature string
	// Rejects marks a prompt in which the operator rejected what they had
	// just been given. It is the closest thing to a quality verdict a
	// transcript holds: they read the reply and said it was wrong.
	Rejects bool
	// Text is the operator's instruction, for KindPrompt only, and only
	// when the extraction was asked to carry it
	// (ExtractOptions.WithPromptText). The narrative surfaces need the
	// words; the metrics never did, so this stays opt-in and off by
	// default.
	//
	// Record has no struct tags and is never serialised. Prompt text
	// lives in memory for the length of a scan and is not written to the
	// event store — the rule every coaching surface here follows.
	Text string
	// Facts are what a cache built with prompt facts derived from Text
	// before dropping it; zero otherwise.
	Facts PromptFacts

	// Harness is the client that wrote the record (claude-code, codex,
	// cursor, opencode), stamped by ExtractAll.
	Harness Source
	// Role is set on a prompt the harness, not the operator, sent on the
	// operator's behalf: RoleAutoReview for an automatic review session,
	// RoleSubagent for a delegated one. Empty is the operator's own.
	Role string
	// CallID pairs a KindToolUse with its KindToolResult.
	CallID string
	// RequestID groups the assistant entries one model request wrote:
	// Claude Code writes one per content block, each repeating the
	// request's usage, so a reader that counts turns or sums tokens takes
	// a request at its first entry. It is Claude Code's requestId, or the
	// message id when an entry has none. Empty when the client records
	// neither, and such an entry is a turn of its own.
	RequestID string
	// DurationMs is the turn's duration as the harness measured it, for
	// KindTurnEnd. Zero when it was not recorded.
	DurationMs int64
	// TTFTMs is the time to first token the harness recorded for the
	// turn, for KindTurnEnd; meaningful only when TTFTRecorded. No reader
	// infers it from timestamps: a transcript line is written when a
	// block finishes, never when it started streaming.
	TTFTMs       int64
	TTFTRecorded bool
}

// sortedByTime returns records in chronological order without mutating
// the caller's slice.
func sortedByTime(records []Record) []Record {
	out := make([]Record, len(records))
	copy(out, records)
	sort.SliceStable(out, func(i, j int) bool { return out[i].At.Before(out[j].At) })
	return out
}

// Metrics is the agent-experience roll-up.
type Metrics struct {
	Sessions int `json:"sessions"`
	Prompts  int `json:"prompts"`
	// MedianTurnsPerPrompt is how many model turns a typical instruction
	// costs. The median rather than the mean: a handful of very long
	// units would otherwise hide what most requests feel like.
	MedianTurnsPerPrompt float64 `json:"median_turns_per_prompt"`
	// P90TurnsPerPrompt is the tail — the requests that drag.
	P90TurnsPerPrompt float64 `json:"p90_turns_per_prompt"`
	// ReworkRatePct is the share of edits that touch a file already
	// edited while answering the same instruction: the agent revising
	// itself rather than getting it right first.
	ReworkRatePct float64 `json:"rework_rate_pct"`
	// EscalationRatePct is the share of instructions that spawned a
	// subagent.
	EscalationRatePct float64 `json:"escalation_rate_pct"`
	// MedianContextGrowthTokens is the typical context increase between
	// consecutive turns — what eventually forces a compaction.
	MedianContextGrowthTokens int64 `json:"median_context_growth_tokens"`
	// CompactionsPerSession counts context compactions per session, over
	// the CompactionSessions sessions whose client records compactions.
	CompactionsPerSession float64 `json:"compactions_per_session"`
	CompactionSessions    int     `json:"compaction_sessions"`
	// InterruptRatePct is the share of instructions the operator had to
	// interrupt, over the InterruptPrompts instructions whose client
	// records interrupts.
	InterruptRatePct float64 `json:"interrupt_rate_pct"`
	InterruptPrompts int     `json:"interrupt_prompts"`
	// MedianSecondsPerPrompt is the wall-clock a typical instruction
	// takes from being typed to the agent's last turn. Turns measure
	// effort; this measures waiting, and they diverge when turns are slow.
	MedianSecondsPerPrompt float64 `json:"median_seconds_per_prompt"`
	// P90SecondsPerPrompt is the waiting tail.
	P90SecondsPerPrompt float64 `json:"p90_seconds_per_prompt"`
	// MedianTokensPerPrompt is what a typical instruction costs in
	// context, summed across its turns.
	MedianTokensPerPrompt int64 `json:"median_tokens_per_prompt"`
	// MedianToolCallsPerPrompt is how much machinery a typical
	// instruction sets in motion.
	MedianToolCallsPerPrompt float64 `json:"median_tool_calls_per_prompt"`
	// FirstTryRatePct is the share of instructions the agent completed
	// without reworking a file, being interrupted, or delegating. The
	// closest single number to "it just worked".
	FirstTryRatePct float64 `json:"first_try_rate_pct"`
	// ReadOnlyCommands counts the shell commands that only read
	// (git status, ls, grep, …); RepeatedCommands those run again in the
	// same session with nothing changed since, whose answer was already
	// in context; RepeatedCommandRatePct the share.
	ReadOnlyCommands       int     `json:"read_only_commands,omitempty"`
	RepeatedCommands       int     `json:"repeated_commands,omitempty"`
	RepeatedCommandRatePct float64 `json:"repeated_command_rate_pct,omitempty"`
	// TotalEdits is the denominator behind ReworkRatePct, exposed so a
	// caller can tell "no rework" from "no edits".
	TotalEdits int `json:"total_edits"`
	// ByEffort splits instructions by the model and reasoning effort that
	// served them, where the client records effort.
	ByEffort []EffortRow `json:"by_effort,omitempty"`
	// ByProvider breaks the same metrics down per upstream, for clients
	// that route to more than one. Empty when nothing recorded a
	// provider — which is every client except opencode.
	ByProvider map[string]Metrics `json:"by_provider,omitempty"`
}

// unrecorded are the record kinds a client's transcripts never carry,
// so their absence there says nothing: Cursor and opencode do not record
// an interrupt, and neither Cursor nor Codex a compaction (opencode
// records them explicitly). A rate over such a client's instructions
// counted the missing record as a clean run and graded it A.
var unrecorded = map[Source]map[RecordKind]bool{
	SourceCursor:   {KindInterrupt: true, KindCompaction: true},
	SourceOpencode: {KindInterrupt: true},
	SourceCodex:    {KindCompaction: true},
}

// carries reports whether a client's transcripts can carry a kind of
// record. A record whose client is not known is taken to.
func carries(h Source, k RecordKind) bool { return !unrecorded[h][k] }

// escalationTools are the tools that hand work to a subagent. Names are
// compared lower-cased: the clients spell them differently (Claude Code
// "Task", opencode "task") and a case-sensitive match silently reported
// zero delegation for every client but one.
var escalationTools = map[string]bool{"task": true, "agent": true}

// editTools are the tools that modify a file, for the rework signal.
// str_replace and create are Copilot CLI's.
var editTools = map[string]bool{
	"edit": true, "write": true, "notebookedit": true,
	"multiedit": true, "patch": true, "apply_patch": true,
	"str_replace": true, "create": true,
}

// isEscalation and isEdit compare tool names without regard to case.
func isEscalation(name string) bool { return escalationTools[strings.ToLower(name)] }
func isEdit(name string) bool       { return editTools[strings.ToLower(name)] }

// ComputeByProvider rolls the records up overall and again per upstream.
//
// Only a multi-provider client records which upstream served a turn, so
// this is the only way to ask whether one provider is a worse experience
// than another — the same instruction, the same operator, a different
// model behind it.
func ComputeByProvider(records []Record) Metrics {
	overall := Compute(records)
	overall.ByEffort = ByEffort(records)
	byProvider := map[string][]Record{}
	for _, r := range records {
		if r.Provider == "" {
			continue
		}
		byProvider[r.Provider] = append(byProvider[r.Provider], r)
	}
	if len(byProvider) == 0 {
		return overall
	}
	overall.ByProvider = make(map[string]Metrics, len(byProvider))
	for provider, recs := range byProvider {
		m := Compute(recs)
		// A provider with almost no traffic yields percentages that swing
		// on single events; reporting them next to a provider with
		// thousands would invite a comparison the data cannot support.
		if m.Prompts < minPromptsPerProvider {
			continue
		}
		overall.ByProvider[provider] = m
	}
	if len(overall.ByProvider) == 0 {
		overall.ByProvider = nil
	}
	return overall
}

// minPromptsPerProvider is the floor for reporting a provider separately.
const minPromptsPerProvider = 20

// Compute rolls transcript records into agent-experience metrics.
//
// Records are grouped into prompt units: an operator instruction and
// everything the agent did before the next one. Entries before the first
// prompt belong to no unit and are ignored rather than attributed to an
// invented one.
func Compute(records []Record) Metrics {
	var m Metrics
	if len(records) == 0 {
		return m
	}

	// Sessions and compactions are counted over every record, not over
	// units: a compaction happens between instructions, and a session
	// exists whether or not anyone typed into it.
	sessions := map[string]bool{}
	compacting := map[string]bool{}
	compactions := 0
	for _, r := range records {
		if r.SessionID != "" {
			sessions[r.SessionID] = true
			if carries(r.Harness, KindCompaction) {
				compacting[r.SessionID] = true
			}
		}
		if r.Kind == KindCompaction {
			compactions++
		}
	}

	units := Units(records)

	var (
		turnsPerPrompt  []float64
		growths         []float64
		durations       []float64
		tokensPer       []float64
		toolsPer        []float64
		totalEdits      int
		reworkEdits     int
		promptsWithTask int
		interrupted     int
		interruptible   int
		firstTry        int
	)
	for _, u := range units {
		turnsPerPrompt = append(turnsPerPrompt, float64(u.Turns))
		toolsPer = append(toolsPer, float64(u.ToolCalls))
		if u.Tokens > 0 {
			tokensPer = append(tokensPer, float64(u.Tokens))
		}
		if d := u.Duration(); d > 0 {
			durations = append(durations, d.Seconds())
		}
		growths = append(growths, u.Growths...)
		totalEdits += u.Edits
		reworkEdits += u.ReworkEdits
		if u.Escalated {
			promptsWithTask++
		}
		if carries(Source(u.Harness), KindInterrupt) {
			interruptible++
			if u.Interrupted {
				interrupted++
			}
		}
		if u.FirstTry() {
			firstTry++
		}
	}

	m.Sessions = len(sessions)
	m.Prompts = len(units)
	m.MedianTurnsPerPrompt = round1(percentile(turnsPerPrompt, 0.5))
	m.P90TurnsPerPrompt = round1(percentile(turnsPerPrompt, 0.9))
	m.MedianContextGrowthTokens = int64(percentile(growths, 0.5))
	m.MedianSecondsPerPrompt = round1(percentile(durations, 0.5))
	m.P90SecondsPerPrompt = round1(percentile(durations, 0.9))
	m.MedianTokensPerPrompt = int64(percentile(tokensPer, 0.5))
	m.MedianToolCallsPerPrompt = round1(percentile(toolsPer, 0.5))
	m.TotalEdits = totalEdits
	if totalEdits > 0 {
		m.ReworkRatePct = round1(float64(reworkEdits) / float64(totalEdits) * 100)
	}
	if m.Prompts > 0 {
		m.EscalationRatePct = round1(float64(promptsWithTask) / float64(m.Prompts) * 100)
		m.InterruptPrompts = interruptible
		m.FirstTryRatePct = round1(float64(firstTry) / float64(m.Prompts) * 100)
	}
	if interruptible > 0 {
		m.InterruptRatePct = round1(float64(interrupted) / float64(interruptible) * 100)
	}
	m.CompactionSessions = len(compacting)
	if m.CompactionSessions > 0 {
		m.CompactionsPerSession = round1(float64(compactions) / float64(m.CompactionSessions))
	}
	m.ReadOnlyCommands, m.RepeatedCommands = repeatedCommands(records)
	if m.ReadOnlyCommands > 0 {
		m.RepeatedCommandRatePct = round1(float64(m.RepeatedCommands) / float64(m.ReadOnlyCommands) * 100)
	}
	return m
}

// percentile returns the p-th percentile of vs (0 when empty) by linear
// interpolation between ranks.
//
// Interpolating rather than taking the nearest observed value matters at
// small sample sizes: the median of two units costing 3 turns and 1 turn
// is 2, not whichever of them the rounding happens to land on.
func percentile(vs []float64, p float64) float64 {
	if len(vs) == 0 {
		return 0
	}
	s := make([]float64, len(vs))
	copy(s, vs)
	sort.Float64s(s)
	if len(s) == 1 {
		return s[0]
	}
	rank := p * float64(len(s)-1)
	lo := int(math.Floor(rank))
	hi := int(math.Ceil(rank))
	if hi >= len(s) {
		hi = len(s) - 1
	}
	if lo == hi {
		return s[lo]
	}
	return s[lo] + (rank-float64(lo))*(s[hi]-s[lo])
}

func round1(v float64) float64 { return math.Round(v*10) / 10 }

// PromptFacts are what the work-classifying surfaces derive from an
// instruction's words: whether it continues the work in flight, and the
// kind of work it starts. A reader that cannot keep the words (the
// transcript cache holds no prompt text) keeps these instead, so a
// surface that needs only them reads through the cache.
type PromptFacts struct {
	// Known is set when the facts were derived; the zero value says
	// nothing about the instruction.
	Known bool
	// Continues is whether the words continue the work in flight.
	Continues bool
	// Kind is the kind of work the words start on their own; empty when
	// they keep the kind in flight.
	Kind string
}

// PromptFactsFunc derives an instruction's facts from its words. It must
// be a pure function of them: a cache reuses what it derived.
type PromptFactsFunc func(text string) PromptFacts
