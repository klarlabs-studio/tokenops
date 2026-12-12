package cli

import (
	"strings"

	"github.com/spf13/cobra"
)

// examples lead each command's help, as clig.dev asks: a person usually
// wants to see the command run before reading what it does. A test parses
// every line against the real command tree, so an example cannot drift
// from the flags it shows.
var examples = map[string]string{
	"story": `tokenops story                   # the last week, task by task
tokenops story --days 1 --json`,
	"explain": `tokenops explain                 # every term
tokenops explain wall-clock
tokenops explain decision:6f1c…  # why TokenOps decided what it did`,
	"init": `tokenops init                    # set up this machine
tokenops init --yes              # take every default`,
	"detect":     `tokenops detect`,
	"statusline": `tokenops statusline install      # Claude Code runs it on every turn`,
	"plan set": `tokenops plan set anthropic claude-ultra
tokenops plan set openai gpt-pro-5x --price 229 --currency EUR`,
	"spend claude-code": `tokenops spend claude-code              # the last 7 UTC days, from every configured key
tokenops spend claude-code --days 30 --json`,
	"spend units": `tokenops spend units                # the last 7 days against the 4 weeks before
tokenops spend units --since 30d --json`,
	"spend pr-batch": `tokenops spend pr-batch codex:workflow --repo . --merge 1111111111111111111111111111111111111111 --merge 2222222222222222222222222222222222222222 --window 2026-10-10T09:00:00Z/2026-10-10T10:00:00Z`,
	"spend waste": `tokenops spend waste                # the last 7 days
tokenops spend waste --since 30d --json`,
	"spend export": `tokenops spend export --format focus -o month.csv   # this month so far
tokenops spend export --since 2026-09-01T00:00:00Z --until 2026-10-01T00:00:00Z -o september.csv`,
	"provider set":        `tokenops provider set openai https://api.openai.com`,
	"vendor-usage enable": `tokenops vendor-usage enable codex-jsonl`,
	"coach preset":        `tokenops coach preset advise`,
	"coach autonomy":      `tokenops coach autonomy ask`,
	"coach delivery":      `tokenops coach delivery advise`,
	"routing rule set":    `tokenops routing rule set anthropic claude-opus-5 claude-sonnet-5 --quality 0.9`,
	"fmt": `tokenops fmt -- go test ./...
tokenops fmt --level aggressive -- git log`,
	"fmt bench": `tokenops fmt bench --corpus ./captured`,
	"fmt eval": `tokenops fmt eval                    # what fmt never drops, recall and savings per formatter
tokenops fmt eval --corpus ./labeled # your own labeled captures; fails on a lost critical item`,
	"fmt hook":    `tokenops fmt hook --shell zsh`,
	"fmt recover": `tokenops fmt recover 01J9Z…`,
	"fmt learn":   `tokenops fmt learn --apply`,
	"fmt analyze": `tokenops fmt analyze --top 10`,
	"fmt experiment": `tokenops fmt experiment on        # half the sessions get raw command output
tokenops fmt experiment --days 14 # compare the arms on outcomes`,
	"glance": `tokenops glance                  # every plan as a card, with the coach's findings
tokenops glance --brief          # a table instead
tokenops glance --findings       # only the findings, all of them`,
	"spend": `tokenops spend                   # the last 7 days
tokenops spend --since 24h --by provider
tokenops spend --forecast --json
tokenops spend --by commit --since 30d   # what each of your commits cost`,
	"dx": `tokenops dx                      # the last week, from the daemon's analysis
tokenops dx --fresh --days 30`,
	"status": `tokenops status
tokenops status --json`,
	"daemon install": `tokenops daemon install
tokenops daemon install --dry-run   # print the unit, write nothing`,
	"daemon uninstall": `tokenops daemon uninstall`,
	"daemon status":    `tokenops daemon status --json`,
	"daemon restart":   `tokenops daemon restart`,
	"daemon reconcile": `tokenops daemon reconcile
tokenops daemon reconcile --json`,
	"hooks install": `tokenops hooks install --coach --read-guard
tokenops hooks install --client codex --coach`,
	"hooks uninstall":      `tokenops hooks uninstall --read-guard`,
	"hooks status":         `tokenops hooks status --client opencode --json`,
	"statusline install":   `tokenops statusline install`,
	"statusline uninstall": `tokenops statusline uninstall`,
	"statusline subagents": `tokenops statusline subagents`,
	"menubar":              `tokenops menubar`,
	"plan list":            `tokenops plan list --json`,
	"plan headroom":        `tokenops plan headroom`,
	"plan advise": `tokenops plan advise             # the last 30 days
tokenops plan advise --days 60 --json`,
	"plan catalog": `tokenops plan catalog`,
	"plan unset":   `tokenops plan unset anthropic`,
	"plan history": `tokenops plan history --json`,
	"budget list":  `tokenops budget list`,
	"budget set": `tokenops budget set monthly --limit-usd 200
tokenops budget set weekly-tokens --basis tokens --limit-tokens 50000000 --window weekly`,
	"budget unset":          `tokenops budget unset monthly`,
	"provider list":         `tokenops provider list`,
	"provider unset":        `tokenops provider unset openai`,
	"vendor-usage status":   `tokenops vendor-usage status --json`,
	"vendor-usage backfill": `tokenops vendor-usage backfill --hours 72 --dry-run`,
	"vendor-usage setup": `tokenops vendor-usage setup claude-subscription
tokenops vendor-usage setup claude-subscription --paste`,
	"pricing refresh": `tokenops pricing refresh --dry-run`,
	"pricing show":    `tokenops pricing show --json`,
	"pricing diff":    `tokenops pricing diff --from baseline --to latest`,
	"pricing lint":    `tokenops pricing lint`,
	"config show":     `tokenops config show`,
	"otel": `tokenops otel                    # every figure the daemon pushes, computed now
tokenops otel --json`,
	"team join": `tokenops team join https://team.example.eu tot_inv_… --name "Ada Lovelace"`,
	"team status": `tokenops team status             # who may see your figures, and who looked
tokenops team status --json`,
	"team preview": `tokenops team preview            # the next upload, computed now; nothing is sent
tokenops team preview --json`,
	"team sync": `tokenops team sync`,
	"team web":  `tokenops team web                # a single-use sign-in link to the web view`,
	"team leave": `tokenops team leave               # revoke this machine, erase its figures
tokenops team leave --keep-history`,
	"team create":            `tokenops team create --server https://team.example.eu --name "Ada Lovelace"`,
	"team admin login":       `tokenops team admin login --server https://team.example.eu`,
	"team admin logout":      `tokenops team admin logout`,
	"team admin teams":       `tokenops team admin teams --json`,
	"team admin create-team": `tokenops team admin create-team platform`,
	"team admin invite": `tokenops team admin invite --team platform              # a member
tokenops team admin invite --team platform --email ada@example.com
tokenops team admin invite --team platform --role lead --ttl 48h`,
	"team admin members": `tokenops team admin members`,
	"team admin remove":  `tokenops team admin remove "Ada Lovelace" --yes`,
	"team admin role":    `tokenops team admin role "Ada Lovelace" lead`,
	"team admin grants":  `tokenops team admin grants --all`,
	"team admin grant":   `tokenops team admin grant "Lars" --team platform --reason "1:1 coaching, agreed with the works council"`,
	"team admin revoke":  `tokenops team admin revoke 7d1c…`,
	"team admin billing": `tokenops team admin billing              # trial, subscription, seats
tokenops team admin billing --checkout   # subscribe
tokenops team admin billing --portal     # invoices, payment details, cancel`,
	"team admin audit":      `tokenops team admin audit --limit 20`,
	"team admin boundaries": `tokenops team admin boundaries --set org-boundaries.yaml`,
	"team admin approvals":  `tokenops team admin approvals --all`,
	"team admin approve":    `tokenops team admin approve bnd-1a2b3c4d5e6f --session`,
	"team admin deny":       `tokenops team admin deny bnd-1a2b3c4d5e6f`,
	"team admin caps":       `tokenops team admin caps --github-org acme --gh`,
	"version":               `tokenops version --json`,
	"coach": `tokenops coach                   # the dials, what the coach did, what came of it
tokenops coach preset advise`,
	"coach stats":         `tokenops coach stats --json`,
	"coach verbosity":     `tokenops coach verbosity quiet`,
	"coach set":           `tokenops coach set waste autonomous`,
	"coach off":           `tokenops coach off`,
	"coach tip":           `tokenops coach tip snooze --for 2h`,
	"coach holdout":       `tokenops coach holdout off`,
	"coach headroom-note": `tokenops coach headroom-note off`,
	"coach migrate":       `tokenops coach migrate`,
	"coach prompts":       `tokenops coach prompts --since 7d`,
	"coach replies":       `tokenops coach replies --since 24h --json`,
	"coach lint-context": `tokenops coach lint-context              # this project, your files and hooks
tokenops coach lint-context --transcripts - --json`,
	"mode": `tokenops mode                    # print the mode
tokenops mode active`,
	"routing proposals":    `tokenops routing proposals --json`,
	"routing decide":       `tokenops routing decide "anthropic|claude-sonnet-5|claude-opus-5" approve`,
	"routing rule list":    `tokenops routing rule list`,
	"routing rule unset":   `tokenops routing rule unset anthropic claude-opus-5`,
	"preferred-model list": `tokenops preferred-model list`,
	"boundaries": `tokenops boundaries               # each rule, how often it matched, where it binds
tokenops boundaries promote session-spend`,
	"boundaries status": `tokenops boundaries status        # each rule, how often it matched, where it binds
tokenops boundaries status --json`,
	"boundaries promote": `tokenops boundaries promote session-spend`,
	"boundaries headroom-pause": `tokenops boundaries headroom-pause
tokenops boundaries promote headroom-pause`,
	"boundaries loop-breaker": `tokenops boundaries loop-breaker
tokenops boundaries promote loop-breaker`,
	"boundaries demote": `tokenops boundaries demote session-spend`,
	"boundaries extra": `tokenops boundaries extra 30m --why "finish the release"   # lift the headroom pause for 30 minutes
tokenops boundaries extra --until 18:00
tokenops boundaries extra 2h --rule session-spend
tokenops boundaries extra --end`,
	"boundaries presence enroll": `tokenops boundaries presence enroll             # one Touch ID or password dialog
tokenops boundaries presence enroll --replace   # new Mac or lost key: approvals held 15 minutes`,
	"boundaries presence enforce": `tokenops boundaries presence enforce            # boundary_approval: presence
tokenops boundaries presence enforce --strict   # Claude Code's prompt no longer approves
tokenops boundaries presence enforce --off`,
	"boundaries presence status": `tokenops boundaries presence status
tokenops boundaries presence status --json`,
	"boundaries presence rotate": `tokenops boundaries presence rotate`,
	"approve": `tokenops approve bnd-1a2b3c4d5e6f            # the agent's next step
tokenops approve bnd-1a2b3c4d5e6f --session  # the rest of the session`,
	"deny":                  `tokenops deny bnd-1a2b3c4d5e6f --session`,
	"preferred-model set":   `tokenops preferred-model set anthropic claude-sonnet-5`,
	"preferred-model unset": `tokenops preferred-model unset anthropic`,
	"experiment start": `tokenops experiment start anthropic claude-opus-5 claude-sonnet-5 \
  --objective tokens --min-improvement-pct 10 --guardrail quality`,
	"experiment status":  `tokenops experiment status experiment:6f1c…`,
	"experiment stop":    `tokenops experiment stop experiment:6f1c…`,
	"rules analyze":      `tokenops rules analyze --root .`,
	"rules conflicts":    `tokenops rules conflicts --root .`,
	"rules compress":     `tokenops rules compress --root . --json`,
	"rules inject":       `tokenops rules inject --root . --file internal/cli/root.go --token-budget 2000`,
	"rules bench":        `tokenops rules bench --spec bench.yaml`,
	"task start":         `tokenops task start "price the Codex models"`,
	"task done":          `tokenops task done`,
	"task list":          `tokenops task list --since 7d --metrics`,
	"outcome record":     `tokenops outcome record exec-42 --result achieved`,
	"outcome detect":     `tokenops outcome detect exec-42 --session-id 9420028c`,
	"outcome check-json": `tokenops outcome check-json exec-42 --file response.json --pointer /status --equals ok`,
	"scorecard":          `tokenops scorecard --days 30`,
	"optimizations":      `tokenops optimizations --since 24h --json`,
	"verify":             `tokenops verify --days 30 --each`,
	"audit":              `tokenops audit --since 7d --action config_change`,
	"events":             `tokenops events --since 24h`,
}

// applyExamples sets each command's example from examples.
func applyExamples(root *cobra.Command) {
	var walk func(c *cobra.Command)
	walk = func(c *cobra.Command) {
		for _, s := range c.Commands() {
			path := strings.TrimPrefix(s.CommandPath(), root.Name()+" ")
			if ex, ok := examples[path]; ok && s.Example == "" {
				s.Example = indent(ex)
			}
			walk(s)
		}
	}
	walk(root)
}

// indent sets each example line in by two spaces, as cobra prints them.
func indent(s string) string {
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = "  " + l
	}
	return strings.Join(lines, "\n")
}
