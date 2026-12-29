package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"time"

	"go.klarlabs.de/tokenops/internal/hookconfig"
)

// A bare entry runs tokenops with no subcommand: what is left of a TokenOps
// hook once another program has rewritten the settings file and dropped its
// args. It runs no guard. Where it sits (event and matcher) still says which
// hook it was.

// brokenHook is one bare entry.
type brokenHook struct {
	Event   string `json:"event"`
	Matcher string `json:"matcher,omitempty"`
	Command string `json:"command"`
}

// bareHooks lists the bare entries of a hooks map, in a stable order.
func bareHooks(hooks map[string]any) []brokenHook {
	found := hookconfig.Bare(hooks)
	out := make([]brokenHook, 0, len(found))
	for _, l := range found {
		out = append(out, brokenHook{Event: l.Event, Matcher: l.Matcher, Command: l.Command})
	}
	return out
}

// at reports whether the spec is installed under matcher, today or by an
// earlier install it supersedes.
func (sp hookSpec) at(matcher string) bool {
	return matcher == sp.matcher || slices.Contains(sp.supersedes, matcher)
}

// removeBare deletes the bare entries at the places the specs are installed,
// and returns how many it removed. Entries elsewhere stay: nothing says
// TokenOps wrote them.
func removeBare(hooks map[string]any, specs []hookSpec) int {
	removed := 0
	for _, sp := range specs {
		list, _ := hooks[sp.event].([]any)
		kept := make([]any, 0, len(list))
		n := 0
		for _, elem := range list {
			group, matcher, entries := eventEntries(elem)
			if !sp.at(matcher) {
				kept = append(kept, elem)
				continue
			}
			rest := slices.DeleteFunc(slices.Clone(entries), hookconfig.IsBare)
			n += len(entries) - len(rest)
			switch {
			case len(rest) == len(entries):
				kept = append(kept, elem)
			case len(rest) > 0:
				group["hooks"] = rest
				kept = append(kept, group)
			}
		}
		if n == 0 {
			continue
		}
		removed += n
		if len(kept) == 0 {
			delete(hooks, sp.event)
			continue
		}
		hooks[sp.event] = kept
	}
	return removed
}

// repairFlags are the install flags that put back the hooks the bare entries
// were.
func repairFlags(broken []brokenHook, provider string) []string {
	var out []string
	for _, f := range []struct {
		flag  string
		specs []hookSpec
	}{
		{"--coach", specsForModeWithRoute(true, false, false, false, 0, "", provider)},
		{"--read-guard", specsForModeWithRoute(false, true, false, false, 0, "", provider)},
		{"--route-guard", specsForModeWithRoute(false, false, true, false, 0, "", provider)},
		{"--boundary", specsForModeWithRoute(false, false, false, true, 0, "", provider)},
	} {
		if slices.ContainsFunc(broken, func(b brokenHook) bool {
			return slices.ContainsFunc(f.specs, func(sp hookSpec) bool { return sp.event == b.Event && sp.at(b.Matcher) })
		}) {
			out = append(out, f.flag)
		}
	}
	return out
}

// repairCommand is the command that repairs the broken entries of the file
// status read, "" when none of them sits where TokenOps installs.
func repairCommand(broken []brokenHook, client, settingsPath string) string {
	flags := repairFlags(broken, providerForClient(client))
	if len(flags) == 0 {
		return ""
	}
	if client != "" && !strings.EqualFold(client, hookClientClaudeCode) {
		flags = append(flags, "--client", client)
	}
	if settingsPath != "" {
		flags = append(flags, "--settings", shellQuote(settingsPath))
	}
	return "tokenops hooks install " + strings.Join(flags, " ")
}

// brokenHookWarnings says which of Claude Code's guards do not run because
// their hooks lost their args. It reads the operator's settings file, which
// the repair it names rewrites, and counts entries where TokenOps installs.
func brokenHookWarnings() []string {
	settings, ok, err := loadSettings(resolveSettingsPath(""))
	if err != nil || !ok {
		return nil
	}
	provider := providerForClient(hookClientClaudeCode)
	ours := slices.DeleteFunc(bareHooks(hooksMap(settings)), func(b brokenHook) bool { return len(repairFlags([]brokenHook{b}, provider)) == 0 })
	repair := repairCommand(ours, hookClientClaudeCode, "")
	if repair == "" {
		return nil
	}
	return []string{fmt.Sprintf("%d Claude Code hooks call tokenops with no subcommand, so their guards do not run. Another program dropped their args; repair with: %s", len(ours), repair)}
}

// hookStdinWait bounds the wait for a hook's JSON: a hook's client writes it
// at once, and a pipe nobody writes to must not hang bare tokenops.
const hookStdinWait = 300 * time.Millisecond

// hookEventOn is the hook event named by the JSON on in, "" when in is a
// terminal or carries no hook call.
func hookEventOn(in io.Reader) string {
	if f, ok := in.(*os.File); ok {
		if st, err := f.Stat(); err != nil || st.Mode()&os.ModeCharDevice != 0 {
			return ""
		}
	}
	event := make(chan string, 1)
	go func() {
		var call struct {
			Event string `json:"hook_event_name"`
		}
		if json.NewDecoder(io.LimitReader(in, 1<<20)).Decode(&call) != nil {
			call.Event = ""
		}
		event <- call.Event
	}()
	select {
	case e := <-event:
		return e
	case <-time.After(hookStdinWait):
		return ""
	}
}

// answerBareHook answers a hook that called bare tokenops. The usage screen
// would go into the model's context, so it says what is wrong instead: once
// per prompt, to the operator, and nothing on the other events.
func answerBareHook(out io.Writer, event string) error {
	if event != "UserPromptSubmit" {
		return nil
	}
	return json.NewEncoder(out).Encode(map[string]string{
		"systemMessage": "TokenOps: a hook lost its subcommand, so its guard does not run. `tokenops hooks status` shows which and how to repair it.",
	})
}
