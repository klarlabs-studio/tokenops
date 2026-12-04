package story

import (
	"strings"
	"time"

	"go.klarlabs.de/tokenops/internal/contexts/governance/agentdx"
)

type intentKind int

const (
	intentNone intentKind = iota
	intentInferred
	intentStated
	intentRevision
	intentSwitch
)

// Intent is the operator's inferred or directly stated task and subsequent
// corrections. Text is local transcript material for display only.
type Intent struct {
	Initial   *Instruction  `json:"initial,omitempty"`
	Revisions []Instruction `json:"revisions,omitempty"`
	Current   *Instruction  `json:"current,omitempty"`
}

// Instruction is a bounded excerpt and its origin in the transcript.
type Instruction struct {
	Text   string    `json:"text"`
	At     time.Time `json:"at"`
	Source string    `json:"source"`
}

// IntentOf reconstructs intent without interpreting acknowledgments or the
// agent's own reports as an operator's instruction or judgment.
func IntentOf(t Task) Intent {
	var out Intent
	for _, u := range t.Units {
		c := readIntent(u)
		if c.kind == intentNone || (c.kind == intentInferred && out.Initial != nil) {
			continue
		}
		source := "inferred"
		if c.kind == intentStated || c.kind == intentSwitch {
			source = "stated"
		}
		instruction := Instruction{Text: truncate(c.text, 120), At: u.Start, Source: source}
		if out.Initial == nil {
			out.Initial = &instruction
		} else {
			out.Revisions = append(out.Revisions, instruction)
		}
		out.Current = &instruction
	}
	return out
}

type intentCandidate struct {
	kind intentKind
	text string
}

func readIntent(u agentdx.Unit) intentCandidate {
	prompt := strings.TrimSpace(u.Prompt)
	if prompt == "" || carriesNoWork(prompt) {
		return intentCandidate{}
	}
	first := strings.TrimSpace(firstLine(prompt))
	lower := strings.ToLower(first)
	for _, marker := range []struct {
		prefix string
		kind   intentKind
	}{
		{"new task:", intentSwitch}, {"new intent:", intentSwitch}, {"switch tasks:", intentSwitch},
		{"intent:", intentStated}, {"goal:", intentStated}, {"/goal ", intentStated},
		{"actually ", intentRevision}, {"actually,", intentRevision},
		{"instead ", intentRevision}, {"instead,", intentRevision},
		{"correction:", intentRevision}, {"to clarify,", intentRevision}, {"i meant ", intentRevision}, {"no,", intentRevision},
	} {
		if !strings.HasPrefix(lower, marker.prefix) {
			continue
		}
		text := strings.TrimSpace(first[len(marker.prefix):])
		if text == "" {
			text = strings.TrimSpace(strings.TrimPrefix(prompt, first))
			text = strings.TrimSpace(firstLine(text))
		}
		if text != "" && !ContinuesText(text) {
			return intentCandidate{marker.kind, text}
		}
		return intentCandidate{}
	}
	if lower == "/goal" || IsContinuation(u) || ContinuesText(first) || vagueStart(first) {
		return intentCandidate{}
	}
	return intentCandidate{intentInferred, first}
}

// vagueStart recognizes a start signal that leaves the work unspecified.
func vagueStart(text string) bool {
	text = strings.TrimSpace(strings.TrimPrefix(normalise(text), "hey,"))
	switch text {
	case "let's get this going", "lets get this going", "let's get started", "lets get started":
		return true
	default:
		return false
	}
}
