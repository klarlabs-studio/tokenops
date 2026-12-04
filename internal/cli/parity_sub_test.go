package cli

import (
	"strings"
	"testing"
)

// subToMCP maps each subcommand to the tool(s) that do the same thing.
//
// The top-level check reads `plan` as covered because tokenops_plan_headroom
// exists, while `plan set` had no agent equivalent at all — a Claude
// Enterprise user could read headroom from an agent but not bind the plan
// it measures. The comparison has to happen where the verbs are.
var subToMCP = map[string][]string{
	"budget set":            {"tokenops_configure"},
	"budget unset":          {"tokenops_configure"},
	"coach prompts":         {"tokenops_sessions"},
	"coach lint-context":    {"tokenops_rules"},
	"coach autonomy":        {"tokenops_coach"},
	"coach verbosity":       {"tokenops_coach"},
	"coach set":             {"tokenops_coach"},
	"coach off":             {"tokenops_coach"},
	"coach tip":             {"tokenops_coach"},
	"coach holdout":         {"tokenops_coach"},
	"coach headroom-note":   {"tokenops_coach"},
	"coach preset":          {"tokenops_coach"},
	"config show":           {"tokenops_status"},
	"experiment start":      {"tokenops_experiment"},
	"task quote":            {"tokenops_prepare_work"},
	"experiment status":     {"tokenops_experiment"},
	"experiment stop":       {"tokenops_experiment"},
	"fmt analyze":           {"tokenops_fmt"},
	"fmt experiment":        {"tokenops_fmt", "tokenops_experiment"},
	"fmt learn":             {"tokenops_fmt"},
	"plan headroom":         {"tokenops_glance"},
	"plan advise":           {"tokenops_glance"},
	"plan list":             {"tokenops_configure"},
	"plan set":              {"tokenops_configure"},
	"plan unset":            {"tokenops_configure"},
	"plan history":          {"tokenops_configure"},
	"plan observed":         {"tokenops_glance"},
	"outcome record":        {"tokenops_outcome"},
	"outcome detect":        {"tokenops_outcome"},
	"preferred-model list":  {"tokenops_configure"},
	"preferred-model set":   {"tokenops_configure"},
	"preferred-model unset": {"tokenops_configure"},
	"pricing show":          {"tokenops_pricing"},
	"routing proposals":     {"tokenops_routing"},
	"routing decide":        {"tokenops_routing"},
	"boundaries status":     {"tokenops_boundaries"},
	"routing rule":          {"tokenops_routing"},
	"rules analyze":         {"tokenops_rules"},
	"spend units":           {"tokenops_spend"},
	"spend claude-code":     {"tokenops_spend"},
	"spend waste":           {"tokenops_spend"},

	"rules compress":      {"tokenops_rules"},
	"rules conflicts":     {"tokenops_rules"},
	"rules inject":        {"tokenops_rules"},
	"vendor-usage setup":  {"tokenops_configure"},
	"vendor-usage status": {"tokenops_status"},
}

// subCLIOnly are subcommands with no tool, each with the reason. Entries
// starting "GAP:" are not deliberate — they are recorded so the asymmetry
// is visible, and closing one means moving it to subToMCP.
var subCLIOnly = map[string]string{
	"boundaries promote":        "making a rule bind is the operator's act; an agent must not be able to change the limits set on it",
	"boundaries demote":         "loosening a rule is the operator's act; an agent must not be able to change the limits set on it",
	"boundaries headroom-pause": "setting a limit on the agent and installing its hook is the operator's act, as promote is",
	"boundaries loop-breaker":   "setting a limit on the agent is the operator's act, as promote is",
	"boundaries extra":          "lifting a boundary for a while is the operator's word; an agent must never grant itself an allowance (tokenops_boundaries answers only on the operator's word); status and the glance show it",
	"boundaries presence":       "enrolling this Mac's approval key raises the Touch ID dialog and requiring it tightens what approves; both are the operator's acts, as promote is (ADR 0015)",
	"statusline install":        "edits the operator's Claude Code settings; init runs it",
	"spend export":              "writes a billing file for FinOps tools, not an answer an agent reasons over; GET /api/spend/export serves it",
	"spend pr-batch":            "the operator supplies a local Git checkout, verified merge IDs, and timestamps for shared work",
	"coach stats":               "reads the hooks' local ledgers on this machine; GET /api/findings serves what they show",
	"statusline uninstall":      "restores the operator's own status line",
	"fmt hook":                  "is a hook entry point invoked by a client, not a user",
	"fmt recover":               "prints a stored full output by recovery id, which the agent already receives inline",
	"fmt bench":                 "measures formatters over a corpus of captured outputs — a contributor tool",
	"fmt eval":                  "scores this build's formatters against a labeled corpus — a fixed property of the binary, not the operator's state, and a CI gate for labeled captures",
	"rules bench":               "benchmarks rule profiles against scenarios — a tool for working on TokenOps itself",
	"pricing refresh":           "fetches and snapshots the rate card — catalog maintenance, not a question",
	"pricing diff":              "diffs rate-card snapshots — catalog maintenance",
	"pricing lint":              "lints rate-card snapshots — catalog maintenance",
	"outcome check-json":        "verifies a local response file that is intentionally unavailable to remote MCP clients",
	"budget list":               "GAP: tokenops_budget_set writes budgets but cannot list them; tokenops_config shows them",
	"plan catalog":              "GAP: no tool lists the plan catalog; an invalid name in tokenops_plan_set is refused with the reason",
	"coach delivery":            "superseded by tokenops_coach (ADR 0006); kept for existing configs",
	"coach migrate":             "rewrites the operator's config from older keys once; an operator decision, not an agent's",
	"coach reinstate":           "restores a model move the coach retracted after its quality dropped; only the operator or new evidence may (moveverdict)",
	"coach accept":              "the developer's yes to a compaction proposal at the ask rung; an approval is the developer's, not an agent's (ADR 0021)",
	"coach decline":             "the developer's no to a compaction proposal at the ask rung; an approval is the developer's, not an agent's (ADR 0021)",
	"coach replies":             "GAP: reply-compression detection has no tool",
	"task start":                "GAP: marking a task boundary has no tool; tokenops_story reads inferred tasks",
	"task done":                 "GAP: marking a task boundary has no tool",
	"task list":                 "GAP: tokenops_story reads tasks back, but not this recorded list",
	"vendor-usage enable":       "GAP: sources other than the Claude usage meter cannot be enabled from an agent",
	"vendor-usage backfill":     "GAP: backfill has no tool",
	"vendor-usage dismiss":      "saying a plan is not to be read is the operator's answer to a suggestion made to them; the agent only relays it (tokenops_glance, tokenops_status)",
}

func TestCLISubcommandParity(t *testing.T) {
	tools := mcpToolNames(t)
	for _, parent := range NewRoot().Commands() {
		if _, local := cliOnly[parent.Name()]; local {
			continue
		}
		for _, sub := range parent.Commands() {
			name := parent.Name() + " " + sub.Name()
			if reason, ok := subCLIOnly[name]; ok {
				if strings.TrimSpace(reason) == "" {
					t.Errorf("%q is CLI-only without a reason", name)
				}
				continue
			}
			mapped, ok := subToMCP[name]
			if !ok {
				t.Errorf("subcommand %q has no MCP mapping and is not in subCLIOnly.\n"+
					"  Map it to the tool that does the same thing, or record why it is CLI-only.", name)
				continue
			}
			for _, want := range mapped {
				if !tools[want] {
					t.Errorf("%q maps to %q, which does not exist", name, want)
				}
			}
		}
	}
	// Stale entries rot into a list nobody trusts.
	live := map[string]bool{}
	for _, parent := range NewRoot().Commands() {
		for _, sub := range parent.Commands() {
			live[parent.Name()+" "+sub.Name()] = true
		}
	}
	for name := range subToMCP {
		if !live[name] {
			t.Errorf("subToMCP lists %q, which is no longer a command", name)
		}
	}
	for name := range subCLIOnly {
		if !live[name] {
			t.Errorf("subCLIOnly lists %q, which is no longer a command", name)
		}
	}
}
