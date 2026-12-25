// Package friction recognises the small mistakes agents repeat across
// sessions: a shell pattern left unquoted, a program this machine does not
// have, a command a rule denies (ADR 0023). It names each failed tool call
// with a class from a closed list and never guesses: what it does not
// recognise is Unknown, and what may be quoted text is Doubtful.
//
// A call's command and output are read here and go no further. All that
// comes out is a Class, a number.
package friction

import (
	"regexp"
	"strconv"
	"strings"
)

// Class is what kind of failure a tool call was.
type Class uint8

const (
	// None is a call that did not fail, or whose failure is part of the
	// work: a red test, an empty search, a call the operator rejected.
	None Class = iota

	// The classes that can become a finding.

	// UnquotedOptionPattern is an option such as --include=*.go that zsh
	// tried to match against files; it then did not run the command.
	UnquotedOptionPattern
	// DeniedByRule is a command a permission rule denies.
	DeniedByRule
	// MissingGNUTool is a GNU program macOS does not have, such as timeout.
	MissingGNUTool
	// BlockedWait is a sleep the harness refused to run in the foreground.
	BlockedWait
	// EditBeforeRead is an edit of a file not read since it last changed.
	EditBeforeRead
	// InvalidToolArguments is a call that did not fit the tool's schema.
	InvalidToolArguments
	// UnsplitVariable is a command kept in a variable, which zsh, unlike
	// other shells, runs as one word.
	UnsplitVariable

	// The classes that are only counted.

	// Doubtful is a shell error in the output that the command does not
	// account for: probably text it printed, such as a log.
	Doubtful
	// OtherShellSyntax is any other error of the shell itself.
	OtherShellSyntax
	// EmptyPathPattern is a path pattern that matched no file.
	EmptyPathPattern
	// MissingPath is a file or folder that is not there.
	MissingPath
	// MissingProgram is a missing program not on the GNU list.
	MissingProgram
	// EditTextNotFound is an edit whose old text is not in the file.
	EditTextNotFound
	// ToolTimeout is a tool that did not answer in time.
	ToolTimeout
	// WorktreeIsolation is a command refused for reaching outside its
	// worktree.
	WorktreeIsolation
	// AutoModeDenied is an action the harness's safety check refused.
	AutoModeDenied
	// Unknown is a failure no rule recognises.
	Unknown

	numClasses
)

var classNames = [numClasses]string{
	None:                  "none",
	UnquotedOptionPattern: "unquoted_option_pattern",
	DeniedByRule:          "denied_by_rule",
	MissingGNUTool:        "missing_gnu_tool",
	BlockedWait:           "blocked_wait",
	EditBeforeRead:        "edit_before_read",
	InvalidToolArguments:  "invalid_tool_arguments",
	UnsplitVariable:       "unsplit_variable",
	Doubtful:              "doubtful",
	OtherShellSyntax:      "other_shell_syntax",
	EmptyPathPattern:      "empty_path_pattern",
	MissingPath:           "missing_path",
	MissingProgram:        "missing_program",
	EditTextNotFound:      "edit_text_not_found",
	ToolTimeout:           "tool_timeout",
	WorktreeIsolation:     "worktree_isolation",
	AutoModeDenied:        "auto_mode_denied",
	Unknown:               "unknown",
}

// String is the class's stable name.
func (c Class) String() string {
	if c >= numClasses {
		return classNames[Unknown]
	}
	return classNames[c]
}

// Reportable reports whether the class can become a finding. The others
// are only counted.
func (c Class) Reportable() bool { return c >= UnquotedOptionPattern && c <= UnsplitVariable }

// Call is one tool call and its result, as Claude Code recorded them.
type Call struct {
	Tool string
	// Command is what a Bash call ran; empty when it is not known.
	Command string
	Result  string
	// Failed is whether the harness marked the result as an error.
	Failed bool
}

const bashTool = "Bash"

// Classify names the call's failure. A Bash call that did not fail is
// read too: a pipe hides the exit status of a command the shell dropped.
func Classify(c Call) Class {
	if c.Failed {
		if class, ok := harnessClass(c.Result); ok {
			return class
		}
	}
	if c.Tool != bashTool {
		if c.Failed {
			return Unknown
		}
		return None
	}
	if class := shellClass(c.Command, c.Result); class != None {
		return class
	}
	if c.Failed && strings.Contains(c.Result, ": No such file or directory") {
		return MissingPath
	}
	return None
}

// harnessRules are the starts of the messages Claude Code and MCP servers
// write as a failed call's result, in the order they are tried.
var harnessRules = []struct {
	start, contains string
	class           Class
}{
	{"The user doesn't want to", "", None},
	{"[Request interrupted", "", None},
	{"[Tool call ", "", None},
	{"The command was not started", "", None},
	{"The server-side auto mode classifier gave no verdict", "", None},
	{"Permission to use ", " has been denied", DeniedByRule},
	{"Permission for this ", " was denied", AutoModeDenied},
	{"This agent is isolated in the worktree", "", WorktreeIsolation},
	{"<tool_use_error>Blocked: sleep", "", BlockedWait},
	{"<tool_use_error>File has not been read", "", EditBeforeRead},
	{"<tool_use_error>File has been modified", "", EditBeforeRead},
	{"<tool_use_error>String to replace not found", "", EditTextNotFound},
	{"<tool_use_error>InputValidationError", "", InvalidToolArguments},
	{"input validation failed", "", InvalidToolArguments},
	{"MCP error -32602", "", InvalidToolArguments},
	{"MCP error -32001", "", ToolTimeout},
	{"context deadline exceeded", "", ToolTimeout},
}

func harnessClass(result string) (Class, bool) {
	for _, r := range harnessRules {
		if strings.HasPrefix(result, r.start) && strings.Contains(result, r.contains) {
			return r.class, true
		}
	}
	return None, false
}

// shellError is an error of the shell Claude Code runs a command in: at
// the start of a line, "(eval):", for some errors the builtin, the line of
// the command, and the message.
var shellError = regexp.MustCompile(`(?m)^\(eval\):(?:\w+:)?(\d+): (.+)$`)

// gnuTools are GNU programs macOS does not have.
var gnuTools = map[string]bool{
	"flock": true, "free": true, "gawk": true, "ldd": true, "nproc": true, "numfmt": true,
	"setsid": true, "shuf": true, "strace": true, "tac": true, "timeout": true,
}

// shellClass is the class of the shell errors in result: the first that
// can become a finding, else the first that is counted, else Doubtful when
// there are only doubtful ones.
func shellClass(command, result string) Class {
	if !strings.Contains(result, "(eval):") {
		return None
	}
	if command == "" {
		return Doubtful // nothing to check the error against
	}
	found := None
	lines := strings.Count(command, "\n") + 1
	bare := unquoted(command)
	for _, m := range shellError.FindAllStringSubmatch(result, -1) {
		class := Doubtful
		// An error on a line the command does not have is not its own.
		if n, err := strconv.Atoi(m[1]); err == nil && n <= lines {
			class = messageClass(m[2], command, bare)
		}
		switch {
		case class.Reportable():
			return class
		case found == None, found == Doubtful:
			found = class
		}
	}
	return found
}

// messageClass is the class of one shell message. One that names a word
// counts only when the command ran that word, outside quotes.
func messageClass(msg, command, bare string) Class {
	if word, ok := strings.CutPrefix(msg, "no matches found: "); ok {
		switch {
		case !strings.HasPrefix(word, "-"):
			// Often built from variables, so not looked for in the command.
			return EmptyPathPattern
		case !hasWord(bare, word):
			return Doubtful
		}
		return UnquotedOptionPattern
	}
	if word, ok := strings.CutPrefix(msg, "command not found: "); ok {
		switch {
		case strings.Contains(word, " "):
			if !strings.Contains(command, `="`+word) && !strings.Contains(command, `='`+word) {
				return Doubtful
			}
			return UnsplitVariable
		case !hasWord(bare, word):
			return Doubtful
		case gnuTools[word]:
			return MissingGNUTool
		}
		return MissingProgram
	}
	if strings.HasPrefix(msg, "no such file or directory: ") {
		return MissingPath
	}
	return OtherShellSyntax
}

// hasWord reports whether s holds word on its own, not as part of a
// longer one.
func hasWord(s, word string) bool {
	for from := 0; ; {
		i := strings.Index(s[from:], word)
		if i < 0 {
			return false
		}
		start, end := from+i, from+i+len(word)
		if (start == 0 || !wordByte(s[start-1])) && (end == len(s) || !wordByte(s[end])) {
			return true
		}
		from = start + 1
	}
}

func wordByte(b byte) bool {
	return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9' || strings.IndexByte("_-./*\x00", b) >= 0
}

// quotedMark stands in unquoted's answer for quoted or escaped text.
const quotedMark = '\x00'

// unquoted is a shell command without its comments and heredoc bodies,
// and with a mark for each quoted or escaped part: the text the shell
// itself expands. It reads as much of the grammar as that takes; what is
// inside $(…) or `…` within double quotes counts as quoted.
func unquoted(cmd string) string {
	var out strings.Builder
	var ends []heredoc
	for i := 0; i < len(cmd); {
		switch c := cmd[i]; {
		case c == '\\':
			if i+1 < len(cmd) && cmd[i+1] == '\n' {
				out.WriteByte(' ')
			} else {
				out.WriteByte(quotedMark)
			}
			i += 2
		case c == '\'' || c == '"':
			escapes := c == '"' || i > 0 && cmd[i-1] == '$'
			i = afterQuote(cmd, i+1, c, escapes)
			out.WriteByte(quotedMark)
		case c == '#' && (i == 0 || strings.IndexByte(" \t\n;", cmd[i-1]) >= 0):
			for i < len(cmd) && cmd[i] != '\n' {
				i++
			}
		case strings.HasPrefix(cmd[i:], "<<<"):
			out.WriteString("<<<")
			i += 3
		case strings.HasPrefix(cmd[i:], "<<"):
			m := heredocStart.FindStringSubmatch(cmd[i:])
			if m == nil {
				out.WriteString("<<")
				i += 2
				continue
			}
			ends = append(ends, heredoc{end: m[2], tabs: m[1] == "-"})
			i += len(m[0])
		case c == '\n' && len(ends) > 0:
			out.WriteByte('\n')
			i++
			for _, h := range ends {
				i = h.after(cmd, i)
			}
			ends = nil
		default:
			out.WriteByte(c)
			i++
		}
	}
	return out.String()
}

// afterQuote is where the quote opened before i ends.
func afterQuote(s string, i int, quote byte, escapes bool) int {
	for ; i < len(s); i++ {
		switch {
		case escapes && s[i] == '\\':
			i++
		case s[i] == quote:
			return i + 1
		}
	}
	return len(s)
}

// heredocStart is a heredoc's operator and its end word, quoted or not.
var heredocStart = regexp.MustCompile(`^<<(-?)[ \t]*['"\\]?([\w.-]+)['"]?`)

type heredoc struct {
	end string
	// tabs is whether the end word may be indented with tabs (<<-).
	tabs bool
}

// after is where the line after the heredoc's end starts, its body
// starting at i.
func (h heredoc) after(s string, i int) int {
	for i < len(s) {
		line, _, more := strings.Cut(s[i:], "\n")
		i += len(line)
		if more {
			i++
		}
		if h.tabs {
			line = strings.TrimLeft(line, "\t")
		}
		if line == h.end {
			break
		}
	}
	return i
}
