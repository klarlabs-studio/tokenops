package friction

// promoted are the classes that may show as a finding: those that met
// ADR 0005's bar when real cases were judged by hand (ADR 0023's notes).
var promoted = map[Class]bool{
	UnquotedOptionPattern: true,
	DeniedByRule:          true,
	MissingGNUTool:        true,
	BlockedWait:           true,
}

// Promoted reports whether c may show as a finding.
func (c Class) Promoted() bool { return promoted[c] }

// The kinds of fix.
const (
	// FixInstruction is a line for the agent's instructions file.
	FixInstruction = "instruction"
	// FixSetup is a change to the machine, or a line saying what it lacks.
	FixSetup = "setup"
)

// Fix is the one lasting fix suggested for a class. TokenOps writes it
// nowhere by itself.
type Fix struct {
	ID   string `json:"id"`
	Kind string `json:"kind"`
	Text string `json:"text"`
}

// fixes holds one fix for every class that can become a finding. The fix
// for a denial never suggests loosening the rule.
var fixes = map[Class]Fix{
	UnquotedOptionPattern: {"quote-option-patterns", FixInstruction,
		"Add a line to your agent's instructions: quote patterns in options, as in --include='*.go'. Unquoted, zsh drops the whole command, and the empty output can read as \"no matches\"."},
	DeniedByRule: {"name-the-allowed-way", FixInstruction,
		"Add a line to this repository's agent instructions that says what to use instead of the denied command. The rule stays as it is."},
	MissingGNUTool: {"missing-gnu-tools", FixSetup,
		"Add a line to your agent's instructions that this Mac lacks GNU tools such as timeout, shuf and tac, and what to use instead; or install them (these three are in Homebrew's coreutils)."},
	BlockedWait: {"wait-in-background", FixInstruction,
		"Add a line to your agent's instructions: wait for something with a background task or a monitor, not with a sleep in front of the next command."},
	EditBeforeRead: {"read-before-edit", FixInstruction,
		"Add a line to your agent's instructions: read a file before editing it, and again after a formatter or script may have changed it."},
	InvalidToolArguments: {"check-tool-parameters", FixInstruction,
		"Add a line to your agent's instructions: look up a tool's parameters before its first call in a session."},
	UnsplitVariable: {"no-command-in-variable", FixInstruction,
		"Add a line to your agent's instructions: do not keep a command with arguments in a variable, since zsh runs it as one word; write it out or use a function."},
}

// Fix is the fix suggested for c; the zero Fix for a class that cannot
// become a finding.
func (c Class) Fix() Fix { return fixes[c] }
