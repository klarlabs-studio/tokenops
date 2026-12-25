package friction

import (
	"encoding/json"
	"fmt"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

func bash(cmd, result string) Call { return Call{Tool: "Bash", Command: cmd, Result: result} }

func failed(tool, result string) Call { return Call{Tool: tool, Result: result, Failed: true} }

func failedBash(cmd, result string) Call {
	return Call{Tool: "Bash", Command: cmd, Result: result, Failed: true}
}

const globLine = "(eval):1: no matches found: --include=*.go"

func TestClassify(t *testing.T) {
	for _, tc := range []struct {
		name string
		call Call
		want Class
	}{
		// The shell drops the command, and what follows the pipe hides it.
		{"pattern hidden by a pipe", bash("grep -rn foo . --include=*.go | head", globLine), UnquotedOptionPattern},
		{"pattern marked failed", failedBash("grep -rn foo . --include=*.go", "Exit code 1\n"+globLine), UnquotedOptionPattern},
		{"pattern among other output", bash("ls; grep -rn foo . --include=*.go; ls", "a\nb\n"+globLine+"\na"), UnquotedOptionPattern},
		{"pattern after a heredoc with an apostrophe",
			bash("cat > n.txt <<'EOF'\ndon't\nEOF\ngrep -r x --include=*.go . | head", "(eval):4: no matches found: --include=*.go"), UnquotedOptionPattern},
		{"pattern after a comment with an apostrophe",
			bash("# don't stop\ngrep -r x --include=*.go . | head", "(eval):2: no matches found: --include=*.go"), UnquotedOptionPattern},
		{"path pattern", bash("ls dist/*.tgz | head", "(eval):1: no matches found: dist/*.tgz"), EmptyPathPattern},
		{"gnu tool", bash("timeout 60 make test 2>&1 | tail", "(eval):1: command not found: timeout"), MissingGNUTool},
		{"other program", bash("frobnicate --now | tail", "(eval):1: command not found: frobnicate"), MissingProgram},
		{"unsplit variable", bash(`K="kubectl --context dev"; $K get pods | head`, "(eval):1: command not found: kubectl --context dev"), UnsplitVariable},
		{"a reportable class wins over a counted one",
			bash("ls x/*.tgz; timeout 5 ls | cat", "(eval):1: no matches found: x/*.tgz\n(eval):1: command not found: timeout"), MissingGNUTool},
		{"shell syntax", failedBash("echo `", "Exit code 1\n(eval):1: unmatched `"), OtherShellSyntax},
		{"missing folder", bash("cd nowhere; ls", "(eval):cd:1: no such file or directory: nowhere\na"), MissingPath},
		{"missing file", failedBash("cat nowhere", "Exit code 1\ncat: nowhere: No such file or directory"), MissingPath},

		{"denied by a rule", failed("Bash", "Permission to use Bash with command rm -rf x\ny has been denied."), DeniedByRule},
		{"denied by auto mode", failed("Bash", "Permission for this action was denied by the Claude Code auto mode classifier. Reason: [X]."), AutoModeDenied},
		{"blocked wait", failed("Bash", "<tool_use_error>Blocked: sleep 30 followed by: ls"), BlockedWait},
		{"edit unread", failed("Edit", "<tool_use_error>File has not been read yet. Read it first"), EditBeforeRead},
		{"write after a change", failed("Write", "<tool_use_error>File has been modified since read, either by"), EditBeforeRead},
		{"edit text not found", failed("Edit", "<tool_use_error>String to replace not found in file."), EditTextNotFound},
		{"built-in tool arguments", failed("Monitor", "<tool_use_error>InputValidationError: Monitor failed"), InvalidToolArguments},
		{"mcp tool arguments", failed("mcp__x__y", "input validation failed: q: required field is missing"), InvalidToolArguments},
		{"tool timeout", failed("mcp__x__y", "context deadline exceeded"), ToolTimeout},
		{"worktree isolation", failed("Bash", "This agent is isolated in the worktree /x, but"), WorktreeIsolation},
		{"unrecognised", failed("mcp__x__y", "something else"), Unknown},

		// Work, not friction.
		{"red test", failedBash("go test ./...", "Exit code 1\n--- FAIL: TestX"), None},
		{"empty search", failedBash("grep foo bar.txt", "Exit code 1"), None},
		{"rejected by the user", failed("Edit", "The user doesn't want to proceed with this tool use."), None},
		{"cut off", failed("Bash", "[Tool call interrupted: the session ended"), None},
		{"success", bash("ls", "a\nb"), None},
		{"a harness message read back", Call{Tool: "Read", Result: "Permission to use Bash with command x has been denied."}, None},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := Classify(tc.call); got != tc.want {
				t.Errorf("Classify = %d (%s), want %d (%s)", got, got, tc.want, tc.want)
			}
		})
	}
}

// An error line in the output may be text the command printed: a log, a
// transcript, a test fixture. It counts only when the command itself ran
// the word it names.
func TestQuotedShellErrorsAreDoubtful(t *testing.T) {
	for _, tc := range []struct {
		name string
		call Call
		want Class
	}{
		{"a log", bash("cat build.log", "start\n"+globLine), Doubtful},
		{"a log of a missing tool", bash("tail -5 task.output", "(eval):1: command not found: timeout"), Doubtful},
		{"a search for the pattern", bash(`grep -h -- "--include=*.go" notes.txt`, globLine), Doubtful},
		{"a printed fixture", bash("echo '"+globLine+"'", globLine), Doubtful},
		{"a fixture in a heredoc", bash("cat <<'EOF'\n"+globLine+"\nEOF", globLine), Doubtful},
		{"a heredoc with tab-stripped end", bash("cat <<-EOF\n"+globLine+"\n\tEOF", globLine), Doubtful},
		{"an escaped pattern", bash(`grep -r x --include=\*.go . ; cat log`, globLine), Doubtful},
		{"a word only in a comment", bash("cat log # --include=*.go", globLine), Doubtful},
		{"part of a longer word", bash("cat timeouts.log", "(eval):1: command not found: timeout"), Doubtful},
		{"a line the command does not have", bash("timeout 5 ls | cat", "(eval):9: command not found: timeout"), Doubtful},
		{"an unknown command", bash("", "(eval):1: no matches found: x/*.tgz"), Doubtful},
		{"a failed command that printed a log", failedBash("cat log; false", "Exit code 1\n"+globLine), Doubtful},

		// Not at the start of a line, or without the shell's prefix: no
		// shell error at all.
		{"indented", bash("cat log", "  "+globLine), None},
		{"with a file name before it", bash("grep -rn matches .", "log:3:"+globLine), None},
		{"without the prefix", bash("cat log --include=*.go", "no matches found: --include=*.go"), None},
		{"another tool's output", Call{Tool: "Read", Result: globLine}, None},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := Classify(tc.call); got != tc.want {
				t.Errorf("Classify = %d (%s), want %d (%s)", got, got, tc.want, tc.want)
			}
		})
	}
}

func TestReportableClasses(t *testing.T) {
	want := map[Class]bool{UnquotedOptionPattern: true, DeniedByRule: true, MissingGNUTool: true, BlockedWait: true,
		EditBeforeRead: true, InvalidToolArguments: true, UnsplitVariable: true}
	for c := None; c <= numClasses; c++ {
		if c.Reportable() != want[c] {
			t.Errorf("%s: Reportable = %v, want %v", c, c.Reportable(), want[c])
		}
	}
}

// A class is all that leaves the classifier: a number, and a name from a
// fixed list. Nothing a call carried can be in it.
func TestNoCallTextLeavesTheClassifier(t *testing.T) {
	if k := reflect.TypeFor[Class]().Kind(); k != reflect.Uint8 {
		t.Fatalf("Class is a %s: it could carry text", k)
	}
	name := regexp.MustCompile(`^[a-z]+(_[a-z]+)*$`)
	seen := map[string]bool{}
	for c := None; c < numClasses; c++ {
		if s := c.String(); !name.MatchString(s) || seen[s] {
			t.Errorf("class %d is named %q", c, s)
		}
		seen[c.String()] = true
	}

	const canary = "CANARY7f3a"
	path := "/home/" + canary + "/secret.txt"
	for _, call := range []Call{
		bash("grep "+canary+" --include=*."+canary+" | cat", "(eval):1: no matches found: --include=*."+canary),
		bash(canary+" | cat", "(eval):1: command not found: "+canary),
		bash("cat log", "(eval):1: command not found: "+canary),
		failedBash("cat "+path, "Exit code 1\ncat: "+path+": No such file or directory"),
		failed("Bash", "Permission to use Bash with command cat "+path+" has been denied."),
		failed("mcp__"+canary+"__x", canary),
	} {
		c := Classify(call)
		if c == None {
			t.Errorf("a call of %s was not classified", call.Tool)
		}
		j, err := json.Marshal(c)
		if err != nil {
			t.Fatal(err)
		}
		if out := fmt.Sprintf("%v %+v %#v %s %s", c, c, c, c, j); strings.Contains(out, canary) {
			t.Errorf("the call's text is in the class: %s", out)
		}
	}
}

// A command cut anywhere, in a quote or a heredoc, is still read.
func TestClassifyReadsUnfinishedCommands(t *testing.T) {
	cmd := "a=\"x \\\" y\" # it's\ncat <<'EOF' <<-X\nb'\nEOF\n\tX\ngrep \\\n --include=*.go <<< 'z' $'q\\'r'\n"
	for i := range len(cmd) + 1 {
		Classify(bash(cmd[:i], globLine))
	}
}
