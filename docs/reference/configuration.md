# Configuration

The daemon reads `config.yaml` (path via `--config`) merged with
`TOKENOPS_*` environment variables; CLI flags win last.

A command or tool that changes a setting writes that setting into the
file and leaves the rest as it is: your comments, the order, and any key
this version of TokenOps does not know. The CLI, the MCP server and the
daemon take a lock (`.config.yaml.lock`, beside the file) for the write
and replace the file in one step, so two changes at once are both kept.
Where both changed the same setting, the second is refused and asks to be
run again.

## Operating modes

`mode` decides how TokenOps helps you optimize:

| Mode | What runs |
|---|---|
| `passive` (default) | Collect + analyze on demand. Proxy observes traffic and stamps costs; pollers ingest vendor usage; `spend` / `optimizations` / `coach` answer when asked. Nothing is altered, nothing fires on its own. |
| `active` | Everything in passive, plus interventions: the proxy **applies `optimizer.routing_rules` to live traffic** (requests for `from_model` are rewritten to `to_model` before reaching the upstream, recorded as applied optimization events), and the daemon runs a **background spend watcher** that evaluates `budgets` every `watch.interval` and warns about budget threshold/forecast breaches and unpriced models. |

Recommended path: run passive, read what each routing rule would have
saved on the live traffic it saw (`tokenops optimizations`), then flip
`mode: active` to enforce it.

### The coach: who decides, and how much it says

**Start with a preset.** One choice sets every power and how much the coach
says, installs the coach's hooks on every agent installed here (Claude
Code, Codex, Cursor, opencode, as far as each supports them), and sets or
restores where agents compact:

```bash
tokenops coach preset            # list them; * marks yours
tokenops coach preset guided     # set one
tokenops init --preset autopilot # on a new machine (a new config gets advise)
```

| Preset | inform | waste | models | context | verbosity | In short |
|---|---|---|---|---|---|---|
| `observe` | off | off | off | off | quiet | records what it would say or do; says and does nothing |
| `advise` | advise | advise | advise | advise | normal | tells you what you could do better; changes nothing |
| `guided` | advise | autonomous | ask | advise | normal | refuses redundant re-reads, asks before moving subagents |
| `autopilot` | advise | autonomous | autonomous | autonomous | quiet | acts on its own, says each thing it did in a line, and gives no other advice |

Asking an agent works the same way: the `tokenops_coach` tool takes
`preset` and runs the same command. Tuning one power afterwards is fine;
`tokenops coach` then shows the coach as *tuned*.

The coach has two dials ([ADR 0006](https://github.com/klarlabs-studio/tokenops/blob/main/docs/adr/0006-one-coach.md)):

```yaml
coach:
  autonomy: advise     # off | advise | ask | autonomous   (who decides)
  verbosity: normal    # quiet | normal | verbose          (how much it says)
  powers:              # optional: override autonomy for one power
    waste: autonomous
```

`autonomy` applies to four powers: **inform** (tips on your plan's quota
window), **waste** (redundant re-reads), **models** (moving work to a
cheaper model that fits it), and **context** (when the agent compacts).

| `autonomy` | The coach… |
|---|---|
| `off` | records what it would say or do, and does neither |
| `advise` | tells you what you could do better; changes nothing |
| `ask` | steps in with a concrete change and waits for your approval |
| `autonomous` | makes the change itself |

`verbosity` is independent of who decides:

| | `quiet` | `normal` (default) | `verbose` |
|---|---|---|---|
| Quota tips | a run-out warning and a used-up window, once per window. On Claude Code the used-up tip [stands down](#the-coach-stands-down-where-the-vendor-speaks) unless another plan has room | the same | the same, plus each look-back's pace and every window listed; nothing stands down |
| Dollar tips (pay-per-token) | only past the budget | each tier once per session | each tier once per session |
| The read-guard case | never | once per session | once per session |
| Model advice | only when the model is two tiers or more above the work | once per kind of work per session | every applicable turn |
| Compact tip (20 turns above the compaction line) | never | once until the next compaction | once until the next compaction, with what compacting would keep context near |
| A model TokenOps changed (a subagent moved, new sessions' default set or restored) | one line, each time | one line, each time | the line with its reason and how to stop it |

#### The coach stands down where the vendor speaks

A tip that only says what the harness's own surface says is noise, and
noise is what makes the tips that add something go unread. As with routers
([ADR 0009](https://github.com/klarlabs-studio/tokenops/blob/main/docs/adr/0009-routes-routers-billers.md)),
the coach stands down there and records each time, with the reason:

| Tip | On Claude Code | Why | Elsewhere |
|---|---|---|---|
| Window used up (`quota_100`) | Not given unless another bound plan has at least 25% of its window left; then the tip names it ("move the work there") | Claude Code answers a used-up window with its own limit-reached, resets-at message. Only the move to another plan is new | Codex and every other harness: given as before |
| Run-out warning (`quota_burn`) | Given. Once a day interrupts; the rest that day wait on the status line, and only while the last week's run-out warnings were mostly unseen (at least 5 settled, half or more unseen) | Claude's weekly pace banner says the same, but was seen only in the Claude desktop app. It is **not verified in Claude Code**, so it stands nothing down | Given as before |
| Compact tip, session and spend budgets, model advice | Unchanged | `/usage` (2.1.299 to 2.1.307) has no warning of the same class; ours fire live, at a context line or a specific call | Unchanged |

TokenOps does not record which Claude Code version a session runs, so no
rule is gated on one; the only gate is that the plan is Claude's, which in
the Stop hook means Claude Code. Setting `verbosity` to `verbose` turns every
stand-down off, the same way it brings back tips that were quieted for being
ignored. `tokenops coach stats` shows how many tips of each kind were given
per day over the last 7 days, how many went unseen, and how often the coach
stood down and for which vendor surface.

#### Tips at decision points

The tips the coach gives the agent at a decision point (a tool call, a
subagent launch, the turn's model choice, `tokenops_prepare_work`) are
throttled:

```yaml
coach:
  tips:
    per_hour: 6      # most decision-point tips one session hears in any hour (1-60)
    cooldown: 1h     # before the same tip (kind and what it names) is given again in a session
```

Unset keys are the defaults shown. A kind ignored at least 80% of the 20 or
more times it was seen in the last 30 days is retired until
`tokenops coach reinstate <kind>`; see the
[CLI reference](./cli.md#tips-at-decision-points).

For **context**, `advise` is the compact tip (20 turns above the
compaction line without compacting). `autonomous` sets where each agent
compacts on its own, at the same line (600k on Claude Code, 150k on Codex,
60% of each opencode model's window; `compact_at_tokens` moves it):

| Agent | What tokenops sets |
|---|---|
| Claude Code | `env.CLAUDE_CODE_AUTO_COMPACT_WINDOW` in `~/.claude/settings.json` (the line + 33k: Claude Code compacts ~33k below it) |
| Codex | `model_auto_compact_token_limit` in `~/.codex/config.toml` |
| opencode | `provider.<id>.models.<id>.limit.input` in `opencode.json`, keeping the model's own context and output limits, for the models you ran in the last 30 days |
| Gemini CLI | `model.compressionThreshold` in `~/.gemini/settings.json` (`$GEMINI_CLI_HOME/.gemini` when set): the measured line as a fraction of the window of the model `model.name` names. Only from a measured context line, and only for a model whose window TokenOps knows. A value under this key or the older `model.chatCompression.contextPercentageThreshold` / `chatCompression.contextPercentageThreshold` is yours |
| Pi | `compaction.modelOverrides["provider/modelId"].reserveTokens` in `~/.pi/agent/settings.json` (`$PI_CODING_AGENT_DIR` when set): the model's window less the measured line, for the models Pi ran in the last 30 days. Only from a measured context line, and only for models whose window TokenOps knows. Your own override, a global `compaction.reserveTokens`, or `compaction.enabled: false` is left alone |
| Cursor | nothing: Cursor has no setting for when it summarises, so it stays advised |
| Copilot CLI | nothing: its threshold is only an environment variable (`COPILOT_BACKGROUND_COMPACTION_THRESHOLD`), which tokenops cannot set for it and restore |

The window TokenOps knows is the Claude table's for Claude models, and for any
other model the LiteLLM catalog's `max_input_tokens`, matched by the model's bare
name (a provider prefix such as `google/` or `openrouter/z-ai/` is ignored). A
model in neither source gets no Gemini CLI or Pi setting.

A value you set yourself is never overwritten, and one you change after
tokenops set it is left as you have it. Lowering `context` restores every
file exactly as it was, byte for byte when nothing else has touched it
since. `tokenops coach` shows each agent's setting. At `ask` the coach
proposes the line measured from your own instructions and writes it only
when you run `tokenops coach accept`; before that, and while the
compaction guardrail has not graduated, it records what it would set
without writing it. Setting
`context` to `autonomous` in `config.yaml` by hand does not edit the
agents' files; `tokenops coach set context autonomous` (or the
`tokenops_coach` tool) does.

For **models**, `ask` puts the same move to you first, in interactive
Claude Code sessions: the permission prompt for the subagent says which
model the coach proposes instead. **Yes** runs it there. **No** pauses the
agent. Tell it to continue and the subagent runs as planned, without being
asked about again. When nobody is attending (a headless run), `ask` stays
silent, because an unanswered question would stall the agent. Declines
count in the follow-through record, so a kind of move you keep declining
stops being proposed. `inform` and `waste` have nothing to approve and
report `ask` as `advise`.

For **models**, `autonomous` moves a subagent the agent launches to a
cheaper model that fits its work (Claude Code's Agent tool; the subagent's
short description is classified first). It only ever moves down, and the
session's own model is advised, never changed. It needs the route guard's
subagent hook: `tokenops hooks install --route-guard` adds it, and
`tokenops coach` says when it is missing.

**Priced by the plan's quota** (ADR 0017), the move can go one tier
further, for `ask` and `autonomous` alike. The plan's windows (the 5-hour
and the weekly one) each get a price of quota, λ from 0 to 1, and the
highest binds:

- once a tenth of the window has gone by, λ = 1 − left ÷ wanted, where
  *wanted* is the share the rest of the window uses at the pace so far.
  It is 0 while the window lasts to its reset and nearer 1 the longer it
  would stand empty before it resets;
- earlier, or with no reset known (the daemon's figures), λ = 1 − left ÷
  33%: 0 at a third left or more;
- a used-up window is 1.

Edit work then weighs the default tier (Opus) against the balanced one
(Sonnet), and deep work the deep tier against the default one. The tier
the work fits is kept only while its quality gain (0.12 of the work's
value for an edit, 0.20 for deep work) exceeds λ × its extra plan use (the
share of its plan use the tier below saves, from the rate card: 60% for
Opus over Sonnet). With Claude's prices an edit steps down past λ 0.2 and
deep work past λ 0.4. Lookups and research never go below what they
need, nothing moves up, and the model policy filters the models first, so
a priced move never lands on a model it rules out. The reason says why
("Claude weekly runs out ~4d 6h before it resets at this pace (54% left,
~212% wanted; quota price 0.74); edit work moved from claude-opus-5 to
claude-sonnet-5, as claude-opus-5's 0.12 quality gain does not exceed its
quota cost 0.45"), the follow-through record keeps the price and the
weighing as the move's evidence, and `tokenops explain price` shows the
price now and which way each kind of work goes. The randomized holdout is
drawn the same way for a priced move as for any other. The reading comes
from local files only: the status line's plan limits (refreshed every
turn, counted for 30 minutes), or the daemon's figures. With no fresh
reading, routing goes by the work alone.

**New sessions under plan pressure.** A hook cannot change a running
session's model, but Claude Code reads the `model` key of
`~/.claude/settings.json` when a session starts. With `models` at
`autonomous` and the plan pressed by the same rule, the coach's Stop hook
sets that key one tier down (Opus to Sonnet; never below Sonnet, never to
a model the policy rules out), records it as a move with its evidence and
says so, with `/model sonnet` for the session you are in. It removes the
key again once a fresh reading finds the plan back on pace, once the
pressed window resets, or at the next turn end after you lower `models`.
A `model` you set yourself, with `/model` or by hand, is yours: it is
never overwritten or removed, and changing the key after the coach set
it makes it yours too. There, and at `ask` or `advise`, the coach tells
you once per pressed window that `/model sonnet` moves the session down a
tier. The glance (`tokenops_glance`, `/api/glance`) carries the same
pressure as a one-line `routing` hint telling the agent to pass a cheaper
`model` on subagent calls for work that fits, for harnesses the hook
cannot rewrite.

**Verified, and retracted when quality drops.** Every model move is
judged on its outcome. For a subagent moved to a cheaper model, the coach
compares it with subagents of the same task kind that were not moved, in
the same project, on the model it was moved from, within 7 days of it. A
run counts as bad when its call came back as an error, the agent launched
the same work again within 30 minutes, the parent then edited a file the
subagent's brief or report named, or the operator interrupted the turn or
rejected the result with the next instruction. For the default model, it
compares sessions started on the lowered default with sessions on your own
model, same project, on the agent DX signals of their first 20
instructions on that model (rework, interrupt, rejection; up to a `/model`
switch). A verdict needs a minimum sample: 8 moved and 8 comparable
subagent runs, or 4 sessions and 20 instructions a side. A move kind is
**retracted** when its bad rate is at least 15 points worse than the
comparable work and the gap is significant (one-sided two-proportion z of
1.645 or more, 95%). A retracted kind is no longer made on its own, nor
proposed at `ask`: it goes back to advice for that kind of work only, a
default model the coach set is removed at once, and the move is recorded
as undone with the reason. The coach says so once. Finding no drop is
not the same as quality holding: each verdict states the smallest drop
its sample could detect (80% power at the same z, counted in runs, or in
sessions for the default model), and a move kind **holds** only when that
is 15 points or less. Until then it reads *not enough evidence yet*, with
the runs on each side and the drops they could detect; at a 20% failure
rate that takes about 100 runs a side. Autonomous moves continue while
the evidence is short; only a confident drop stops them. A retracted kind
is restored when work of that kind run on the cheaper model since the
retraction (by the agent's or your own choice) holds quality on the same
rule, or when you say so: `tokenops coach reinstate <kind|all>`. Evidence older than 28
days is not judged, and evidence that ages out never restores a move.
`tokenops explain moves` shows per move kind the moves made, the outcomes
judged, the verdict and why; `tokenops coach` and `tokenops_coach` show
the same. The Stop hook notes each session in under a millisecond and
reads transcripts and judges at most every 10 minutes; nothing leaves the
machine, and the evidence (`~/.tokenops/coach/move-verify/`) holds task
kinds, model families, times and counts, never prompt text.

The coach keeps a **follow-through record** in
`~/.tokenops/coach/followthrough.jsonl`: whether each piece of model advice
was followed (a later turn, or a subagent the agent launched, ran below the
tier it was given on) or ignored (four turns later, still on the same
tier), whether each quota or budget tip was followed (within three turns
the context shrank to half or less, the model changed, or the session
ended) or ignored (only when the status line showed it; a tip given only
as the Stop hook's message counts as unseen, neither followed nor
ignored), and whether each subagent move stood or was undone (you
lowered `models` within 24 hours). Advice for a kind of work, or an early
tip (50% or 75% of the session budget), that you ignore
five times in a row within 14 days goes quiet for that kind; it is offered
again once that evidence ages out, and `verbose` always shows it. Quota
tips and tips past the budget never go quiet. `tokenops coach` lists
the record per kind.

**Quota tips** on a flat-rate plan come from the window's burn rate, not
from how much of it is used. The coach measures how fast each window has
been used over the last hour and over the last 15 minutes, and warns only
when both would use it up before it resets: "at the last hour's rate your
5-hour Claude limit runs out in ~1h 20m, 40m before it resets (40% left)". 10%
left ten minutes before the reset lasts and says nothing; 50% left half an
hour into a five-hour window does not last and is said. A burst that has
stopped (a quiet last 15 minutes) or a short spike in a slow hour says
nothing either. A reading more than 15 minutes old forecasts nothing,
since vendor meters lag. A window younger than the hour is measured from
its own start. Each window gets one warning, and one note when it is used
up. Once a window resets, the coach records whether it was forecast to run
out and whether it did; `tokenops coach stats` shows how many forecasts
came true (their precision) and how many windows ran out unforecast.

A rung the coach cannot deliver yet is shown one rung lower, with the
reason. `tokenops coach` (or the `tokenops_coach` MCP tool) shows each
power's configured and effective rung and the setting it came from:

```bash
tokenops coach                         # the whole picture
tokenops coach autonomy autonomous     # every power's default
tokenops coach set models ask          # one power
tokenops coach verbosity quiet         # how much it says
tokenops coach off                     # records, says and does nothing
tokenops coach migrate                 # write a coach block from the keys below
```

Without a `coach` block, the older keys keep meaning what they meant:
`coaching.delivery` sets inform and waste, and
`optimizer.smart_routing` sets models. A `coach` key wins where present.
The coach's hooks never read `mode`; `coach off` is the coach's off switch.

### `mode` is about traffic; `coaching.delivery` is about your session

These are two axes, and they are deliberately separate. `mode` decides
whether TokenOps rewrites **traffic** — routing rules on the proxy, the
spend watcher. `coaching.delivery` decides how much of your **session**
the coach may take. Wanting live routing without a coach that interrupts
is a reasonable position, and so is the reverse.

`coaching.delivery` is a ladder graded by interference, each rung adding
a channel to the one below:

| Level | What the coach does |
|---|---|
| `observe` | Records everything, answers when asked — `tokenops coach prompts`, `coach replies`, `dx`, and the MCP coaching tools. The hooks stay installed but say nothing, while still keeping their ledgers: `tokenops coach stats` shows what you are missing before you let them speak. |
| `advise` (default) | Observe, plus the coach speaks unprompted but never blocks — `coach-hook` nudges as session cost crosses a budget fraction. Advice you can ignore. |
| `intervene` | Advise, plus the coach acts — `read-guard` refuses a redundant re-read before it costs a token. |

The rungs are graded by interference rather than by who started the
exchange, because that is the question you actually have. "Does it speak
without being asked" would put a non-blocking nudge and a refused tool
call on the same rung, and those are not remotely the same imposition.

```bash
tokenops coach delivery              # print the current level
tokenops coach delivery intervene    # let the guard start blocking
tokenops coach delivery advise       # back it out
```

It takes effect immediately. The hooks resolve this on every invocation,
so there is nothing to re-install. `--mode` on `read-guard` still pins a
behaviour against the config when you want one hook to differ.

`advise` is the default because it is what the hooks already did before
this setting existed — upgrading changes nothing until you say so.

#### The coach argues for `intervene`; it never takes it

`read-guard` keeps a ledger of the redundant re-reads it *would* have
blocked. Once that evidence crosses the bar, the coach makes the case
during an ordinary session — with your own numbers and the one command
that acts on them:

```
tokenops: read-guard has watched ~397k tokens of redundant re-reads go by
across 22 sessions — 225 reads it would have refused, and did not.
`tokenops coach delivery intervene` lets it refuse them before they cost
anything.
```

Who pulls the trigger follows `coaching.delivery` itself rather than a
second knob, because it is the same question that ladder already answers:

| Level | What happens with the evidence |
|---|---|
| `observe` | Recorded. Nothing is said. |
| `advise` | The case is made, once per session. The decision stays yours. |
| `intervene` | Already there — the guard is refusing re-reads, so there is nothing to ask for. |

It never promotes itself. Flipping a hook from observing to refusing the
agent's reads is exactly what `intervene` exists to gate, and a tool that
crosses that line on its own has decided the question the gate was there
to ask. A guard that has already blocked something is never argued with
again, whether it got there by `coach delivery intervene` or a pinned
`--mode=active`.

#### `coaching.quiet` — how often the coach may speak

Every finding the coach can raise already latches: a budget tier fires
once per session and then stays quiet, and so does the read-guard case
above. `coaching.quiet` exists for the case a latch cannot see — two
*different* findings landing back to back, which reads as nagging however
reasonable each one was on its own.

The coach also says at most one thing per Stop, and the budget tier goes
first: it is about the session in flight, while the read-guard case will
be just as true next turn.

| Key | Meaning |
|---|---|
| `min_interval` | A floor between two proactive nudges in one session. A nudge held back by the floor is **deferred, not dropped**: its finding stays unlatched and speaks at the next opportunity past the floor. |
| `max_per_session` | A cap on how many proactive nudges one session may carry. Unlike the floor this **drops** — a cap that queues what it refused is not a cap. Zero means no cap. |
| `max_per_day` | The daily interruption budget: how many tips may interrupt a session in one day, across all sessions. Past it, a tip is not dropped; it waits on the status line as the session's open tip, and `tokenops glance` says how many waited. Tips about work about to stop (the session budget spent, a plan window about to run out or used up) still speak. Zero means the default of 6; `-1` turns the budget off. |

`min_interval` and `max_per_session` default to zero, which means the
per-finding latches are the whole policy, exactly what the hooks did
before the key existed. It only bites
at `delivery: advise` and `intervene`, where something speaks at all;
neither knob touches anything you ask for, because a direct question is
never an interruption.

`coach stats` counts what the policy held back, by rule:

```
  budget alerts fired: 2
  held back by coaching.quiet: 1
    min_interval    1
```

That line is the point. A rate limit you cannot see working is
indistinguishable from one that does nothing.

Two more things keep a tip from being said twice. Past the session budget
the coach speaks once; each further step over it (200%, 300%, …) only
updates the status line. And a tip you answer with `tokenops coach tip`
(`ack`, `expected`, `snooze`) closes its episode: see
[`tokenops coach tip`](./cli.md#tokenops-coach-tip-ack-expected-snooze).

Mode, budgets, and routing rules are also editable through the MCP
server — `tokenops_configure` with `setting` mode, budget, and
`tokenops_routing (action=set_rule)` write the same `config.yaml` the CLI verbs
manage (validated before every write). The daemon picks the changes up
on its next restart.

Setting `mode: active` via `tokenops_configure (setting=mode)` also **ensures a daemon is
running** — active mode's interventions (live routing, spend watcher)
live in the daemon, so activating without one would be a silent no-op.
If no daemon answers on its advertised URL, one is started detached
with the active config (logs land next to `events.db` in
`daemon.log`); if one is already running, the response reminds you to
restart it so it picks up the new mode.

## Reference

```yaml
mode: passive                 # passive | active (see Operating modes)

listen: 127.0.0.1:7878        # bind address
allowed_hosts: []             # extra Host names to answer (see Network exposure)
log:
  level: info                 # debug | info | warn | error
  format: text                # text | json
shutdown:
  timeout: 15s                # graceful shutdown grace period

storage:
  enabled: true               # open the local sqlite store
  path: ~/.tokenops/events.db
  incremental_reads: true     # periodic jobs read only what changed; restart to apply
  derived_max_age: 5m         # longest the glance and boundary figures are kept unchanged

retention:                    # opt-in; empty keep deletes nothing
  interval: 1h
  keep:                       # by event type
    prompt: 30d
    workflow: 90d
  keep_by_source:             # by reader; overrides the type window
    opencode: forever         # never prune this source
    codex-jsonl: forever
    read-guard: 7d            # may also be shorter than the type window

tls:
  enabled: false              # serve HTTPS with auto-minted cert
  cert_dir: ~/.tokenops/certs
  hostnames: []               # extra SANs

providers:                    # upstream URL overrides
  openai: https://api.openai.com
  anthropic: https://api.anthropic.com
  gemini: https://generativelanguage.googleapis.com

otel:
  enabled: false              # push derived metrics to an OTLP collector (see below)
  endpoint: http://localhost:4318
  headers:
    x-honeycomb-team: ...
  interval: 1m                # how often metrics are pushed
  metrics: true               # derived figures only; the default
  events: false               # also forward every event (redacted); opt-in
  service_name: tokenops
  redact: true                # applies to events

pricing:
  path: ~/.tokenops/pricing.yaml  # optional rate overrides (see below)

model_policy:                 # models no route may land on (see below)
  allow: ["anthropic/*"]      # optional; when set, only these
  deny: ["*opus*"]            # always wins over allow

optimizer:
  routing_min_quality: 0.7    # skip rules below this quality floor
  smart_routing:              # decide per turn, with no rules (see below)
    enabled: false
    window_pct_above: 70      # conserve only once the window is this full
    quality: 0.75             # confidence a mechanical turn survives it
    models:                   # the models on offer; routing picks among these
      anthropic: [claude-opus-5-5, claude-sonnet-5, claude-haiku-4-5]
  routing_rules:              # model-routing optimizer (see below)
    - provider: anthropic
      from_model: "claude-fable-5*"
      to_model: claude-opus-4-8
      quality: 0.9
      fallbacks: [claude-sonnet-4-6]
  command_fmt:                # deterministic command-output compression (see below)
    default: balanced         # conservative | balanced | aggressive
    overrides:                # per-command loss level
      kubectl: aggressive
    emit_events: false        # append command_fmt OptimizationEvents to the store
    experiment: 0             # percent of sessions given raw output to judge fmt on outcomes (0-50, 0 = off)
    formatters:               # user-defined formatters (no recompile)
      - command: mytool
        critical: ["(?i)error", "FAILED"]
        drop:
          balanced: ["^DEBUG ", "^TRACE "]
          aggressive: ["^INFO "]

coaching:
  delivery: advise            # observe | advise | intervene
  quiet:                      # rate-limits the *proactive* channel only
    min_interval: 30m         # floor between two nudges in one session
    max_per_session: 3        # cap; 0 defers to the per-finding latches
    max_per_day: 6            # daily interruption budget; past it tips wait on the status line; -1 = off
  context_limits:             # waste-detector threshold overrides
    - workflow_prefix: "claude-code:"
      max_context_tokens: 500000
      context_growth_limit_tokens: 1000000

budgets:                      # evaluated by the active-mode watcher
  - name: weekly-all
    window: weekly            # daily | weekly | monthly (calendar, UTC)
    limit_usd: 50
    warn_at: 0.75             # optional; fraction of limit_usd
    crit_at: 0.95             # optional
    basis: spend              # spend (real billed cost, default) |
                              # equivalent (API list-price value incl.
                              # plan-covered usage — use on flat plans)
    # workflow_id / agent_id optionally scope the limit;
    # tag: client=acme scopes it to one allocation tag;
    # provider: fireworks to what one provider billed.
    # Scopes narrow together (a tag and a provider: that tag's
    # work the provider billed).
  - name: team                # several windows at once
    windows:
      - window: daily
        limit_usd: 10
        mode: hard            # soft (notify, default) | hard (enforced)
        require: ask          # ask (default) | deny, at the limit
        # stage: enforce      # set by `tokenops boundaries promote`
      - window: monthly
        limit_usd: 100        # soft: the coach tells you as it fills

allocation:                   # file work under a project, client, cost centre
  rules:
    - dir: ~/clients/acme     # this directory and everything under it
      tags: {client: Acme Corp, project: storefront}
    - repo: "globex/*"        # origin owner/name, or the directory's name
      tags: {client: globex}
    - branch_prefix: spike/
      tags: {project: research}
    - harness: codex          # claude-code, codex, opencode, cursor, ...
      tags: {cost_center: cc-42}

watch:
  interval: 15m               # watcher cadence (default 15m, min 1m)
```

### Figures that follow the event log (`storage.derived_max_age`)

The glance's figures (plan headroom, session budgets, plan use and advice,
the prompt cache, each provider's costs) are computed from weeks of
events, so the daemon keeps the last ones and computes them again only
when something they read changed: an event was added, corrected or
deleted, the observed limits or the plan history were written, or a new
rate card was applied. A window reading its reader stores again only
because ten minutes passed with nothing changed (the attribute
`repeat: "true"`) is not such a change. It also computes them again at the first boundary
they show (a window's reset, a reading's freshness limit, an expiry, the
prompt cache turning to expiring, midnight), and at the latest once they
are `derived_max_age` old (default `5m`, at most `1h`). The coach, the
findings, the spend budgets and the signed-in accounts are read for every
glance, as before.

A kept glance is what a fresh computation gives at the same moment except
for what moves with the clock alone, which lags by at most
`derived_max_age`: a window's "resets in", its pace and days of headroom,
a rolling window easing as old work leaves it, a reading turning stale,
the time a window was read (`observed_at`, which a repeated reading moves),
which of two sources reporting the same window read it last, and the end
of the periods plan use and the plan advice replay. The
glance's `computed_at` is when its figures were computed for, so the menu
bar's "Updated" line says how old they are.

The figures boundary rules compare (each plan window's share left, each
budget's share used) follow the same rule. The daemon still writes them
every minute while a rule compares one, so the pause point never finds
them stale, but it reads plan headroom and the budget windows from events
again only when something they read changed, a window they hold reset, or
they are `derived_max_age` old. The file says both times: `observed_at`,
when the daemon last stood by them, and `computed_at`, when they were
computed for.

## Allocation rules (`allocation`)

Allocation rules file your work under a `project`, a `client` and a
`cost_center` — virtual tags, in FinOps terms: nothing is tagged where the
work happens, the daemon derives the tags afterwards, so editing a rule
re-files past work too.

A rule matches by any of:

| Key | Matches |
|---|---|
| `repo` | a glob over the repository's names: `owner/name` from its origin remote, and its top-level directory's name (`acme/*`, `storefront`); case-insensitive |
| `dir` | an absolute directory glob (`~` is your home); work in a directory under one it matches matches too (`~/clients/acme`, `~/src/*/infra`) |
| `branch_prefix` | the start of the branch the client recorded for the session |
| `harness` | the client the work ran in: `claude-code`, `codex`, `opencode`, `cursor`, ... |

Every key a rule names must hold. Each tag is decided on its own: the
first rule, top to bottom, that matches and sets it gives its value, so a
broad rule further down fills what a narrow one left unset. Values are at
most 64 characters.

Sessions are placed from Claude Code's and Codex's transcripts and
opencode's sessions; a session whose directory no client recorded can only
be matched by `harness`. The tags show in `tokenops spend --by project`
(or `client`, `cost_center`), the FOCUS export's `Tags` column, a budget's
`tag` scope and the scorecard. They stay on this machine: the team plane's
upload has no field for them, so `tokenops team preview` never shows them.

## Model routing rules

`optimizer.routing_rules` feeds the proxy's model router. Each rule says
"traffic asking for `from_model` could run on `to_model`"; `quality` is
your confidence (0–1] that the cheaper model preserves task quality.
In passive mode the proxy changes nothing: for each request a rule
matches it records what the rule would have saved, as a skipped
optimization event, which `tokenops optimizations` lists. That is how a
rule's savings are read before it changes any request.

With `mode: active`, the same rules are **enforced on live proxied
traffic**: the proxy rewrites the request's model before forwarding,
logs the intervention, and records an applied optimization event
(listed by `tokenops optimizations`). The observation keeps
the originally requested model, so you can always audit what clients
asked for versus what was served. Routing never breaks a request — any
parse failure forwards the original body untouched.

## Smart routing (`optimizer.smart_routing`)

A routing rule is a decision you made once, in advance, about a pair of
model names. That is a reasonable thing to be *able* to write and a poor
thing to *have* to write: the rule cannot see the turn it is deciding
about, so it is either too broad to be safe or too narrow to fire, and it
goes stale the moment a model is renamed.

`smart_routing` is the same decision made per turn, from signal that is
actually measured:

| Signal | Where it comes from |
|---|---|
| What kind of work this turn is | the task classifier — a terse instruction over mostly tool traffic reads as mechanical; a long specifying one, or one that rejects the last answer, reads as reasoning |
| How full the plan's rate-limit window is | the vendor's own meter where one exists, the plan-consumption heuristic otherwise |
| What is cheapest right now | the live pricing table, not a model name written into config |

Nobody writes a `from`/`to` pair, so nobody has to maintain one. A
configured rule always wins where one matches; the policy only decides
turns no rule covers.

**It is deliberately narrow, and every narrowing is deliberate:**

- **Downwards only.** The preferred-model ceiling outranks it, so it can
  never raise a bill.
- **Mechanical work only.** Routing a reasoning turn down is the quality
  trade you did not ask for. When the classifier abstains, so does the
  policy.
- **Only while the window is tight.** There is no "conserve always"
  setting. On a flat-rate plan a request costs nothing at the margin, so
  routing down while you have headroom trades quality for a saving that
  does not exist.
- **An unmeasured window is not a full one.** If the meter is not
  reporting, the policy stays put and says so. This meter read 0/200 for
  months on a real machine; acting on that would have degraded quality to
  relieve a shortage that was not happening.

Cheapest is not the same as best, and that is the honest limit of a
policy with no rules in it. List the models actually on offer under
`smart_routing.models` and it picks only among them; otherwise it ranks
the whole rate card, retired models included. Rule out anything you would
never want with `model_policy`, and if you want a specific target, write
a rule.

### Where routing bites, and the way round it

Enforcement means rewriting the model in the request, which needs the
proxy: `mode: active` plus a base-URL override. Most operators never wire
that, and on those machines the optimizer holds an opinion nobody can
hear.

So the same policy is also reachable as **advice**, through the MCP tool
`tokenops_routing (action=advise)`. An agent hands it the instruction it is about
to act on and the model it would otherwise use, and gets back `stay` or
`switch` with the reason, the class, and the window reading. It
recommends and never applies — the model stays the caller's choice, and
ultimately yours.

That path needs no proxy and no base-URL override, which makes it the one
routing surface available on every client that speaks MCP. It runs the
same policy the request path runs, deliberately: advice that disagreed
with enforcement would be worse than no advice, because you would be
surprised twice.

## Model policy (`model_policy`)

A person or a company may rule models out: a vendor with no agreement
in place, a model too expensive for the team, one that has not passed
review. `model_policy` is two lists of patterns that every routing
decision honours — routing rules and smart routing on the proxy,
`tokenops_routing (action=advise)`, the coach's advice, and its subagent moves:

```yaml
model_policy:
  allow: ["anthropic/*", "openai/gpt-5*"]
  deny: ["*opus*"]
```

- **Deny always wins.** A model matching any deny pattern is never a
  target.
- **An allow list is exclusive.** When it is set, only the models it
  names are targets; when it is empty, everything not denied is.
- **Patterns** match the bare model id (`claude-opus-5`) and the
  provider-qualified one (`anthropic/claude-opus-5`), ignoring case.
  `*` matches any run of characters, `/` included; `?` matches one. So
  `openai/*` rules out a vendor and `*opus*` a family wherever it is
  served.

A rule whose target is ruled out falls through to its first permitted
fallback, and routes nowhere when there is none. `tokenops coach status`
shows the policy in force.

A request that *asks* for a forbidden model is moved off it. This holds
whatever the coach's dials say, because it is your rule, not the coach's
advice:

- **Claude Code subagents** (needs `tokenops hooks install --route-guard`)
  run on the permitted model closest in tier to the one requested: the
  same tier first, then the nearest below, then the nearest above. When
  the Agent tool can name none, the call is refused with the permitted
  models listed, so the agent can choose again.
- **Requests through the proxy** go to the permitted model in
  `smart_routing.models` closest in price. `optimizer.mode` still decides
  whether that is observed, proposed, or applied. Without
  `smart_routing.models` there is nothing safe to move to, and the
  request is reported, not guessed at. The proxy never fails a request
  over the policy.

A hook cannot change a session's own model, so a forbidden session model
is only enforced on its subagents and on proxied requests. See
[ADR 0007](https://github.com/klarlabs-studio/tokenops/blob/main/docs/adr/0007-model-policy.md).

A company that wants the same policy on every machine ships it in the
configuration file through its device management, like any other
setting.

## Command-output compression (`command_fmt`)

`optimizer.command_fmt` configures `tokenops fmt` — the deterministic
compressor that shrinks a shell command's stdout **before** it enters an
agent's context, keeping every line the formatter classifies as critical
(errors, failures, changed state) and dropping noise. 46 commands ship
built in (git, go/pytest/jest/vitest/rspec/playwright, npm/pip/uv/…,
mvn/gradle/bazel/dotnet/cmake/…, docker/kubectl/helm, terraform/pulumi/
ansible, aws/gcloud/az, and more).

- `default` — loss level for any command without an override:
  - `conservative` — strip only unambiguous noise (ANSI, blank runs,
    duplicate lines). Nothing semantic dropped.
  - `balanced` (recommended) — also drop command-specific noise
    (progress, banners, up-to-date chatter).
  - `aggressive` — additionally collapse repetitive state (e.g.
    "+142 unchanged files") into a summary.
- `overrides` — per-command loss level (a noisy command can be dialed
  up without loosening the global default).
- `emit_events` — append a `command_fmt` OptimizationEvent per compressed
  run so telemetry and scorecard count the savings.
- `experiment` — the share of sessions, in percent (0–50), whose command
  output fmt passes through raw while recording what it would have saved,
  so `tokenops fmt experiment` can compare the arms on outcomes rather
  than bytes saved. The arm is drawn from the session id. 0, the default,
  is off.

Two invariants hold at **every** level, for built-in and user formatters
alike: **determinism** (pure function of input + level) and
**critical-line survival** (a formatter that would drop a critical line
falls back to the raw output instead). The full output is always kept in
`~/.tokenops/recovery/` for retrieval.

### User-defined formatters

`command_fmt.formatters` extends or overrides the catalog for any command
**without recompiling**. Declare the regexes that mark critical lines
(always preserved) and the noise regexes to drop per loss level:

```yaml
optimizer:
  command_fmt:
    formatters:
      - command: mytool
        aliases: [mt]
        critical: ["(?i)error", "FAILED", "^\\s*modified:"]
        drop:
          balanced:   ["^DEBUG ", "^\\s*at "]   # dropped at balanced + aggressive
          aggressive: ["^INFO "]                 # dropped at aggressive only
```

User rules run through the same critical-line guard as built-ins, so an
overly broad drop rule can never remove a line you marked critical — it is
preserved and the formatter falls back safely.

`tokenops fmt learn` mines usage telemetry to suggest which commands need a
formatter and which are over-compressing; `tokenops fmt learn --apply`
writes the safe loss-level tuning back to this config locally. The
`tokenops_fmt (view=learn)` MCP tool exposes the same report to agents. See the
[CLI reference](./cli.md#command-output-compression-fmt).

## Budgets and the spend watcher

`budgets` define calendar-window (UTC) spend limits. In `mode: active`
the daemon evaluates them every `watch.interval` against actual spend
plus a forecast of what is left of the window, logging
`threshold_reached` and `forecast_breach` alerts (deduplicated per
window). The forecast is the rest of today and each day up to the
window's end, nothing past it. A day is expected to bring the average
day of the last 30, a day with no spend counting as zero. When spend
follows the week, a day is expected to bring what its day of the week
brought instead, so a weekend that is always quiet forecasts nothing;
that needs two weeks of history and days of the week that fit the days
better than the average day does.
Today so far is not part of that history. A budget whose window reaches its limit also raises one
`budget.exceeded` domain event for that window, recorded in the audit
log; warnings and forecasts do not, and a restart does not record it
again. The watcher
also flags models missing from the pricing table. In passive mode
budgets are inert — define them ahead of time and flip the mode when
you want enforcement-grade visibility.

On flat-rate plans (Claude Max, ChatGPT Plus) real spend is ~$0 — a
`basis: spend` budget guards nothing. Use `basis: equivalent` to watch
the **API-equivalent value** instead: what the window's usage would
have billed at list prices, including plan-covered traffic. The same
figure appears as `api equivalent` in `tokenops spend` and
`api_equivalent_usd` in the `tokenops_spend` MCP tool.
Equivalent-basis budgets get threshold alerts only (no forecast).

Plan-covered traffic is identified centrally: every event written to
the store for a provider with a plan bound in `plans:` is stamped
`plan_included` at the storage sink, regardless of which poller or
proxy produced it.

## Waste-detector context limits

The workflow waste detector (the `tokenops_records (view=workflow)` MCP
tool, `GET /api/workflows/{id}` and `tokenops spend waste`)
ships built-in thresholds per workflow type: `claude-code:` sessions
flag context above 900k tokens, `codex:` above 250k, everything else
above 32k. `coaching.context_limits` overrides them per workflow-ID
prefix — a matching entry replaces the built-in profile, and fields you
omit keep the detector defaults:

```yaml
coaching:
  context_limits:
    - workflow_prefix: "claude-code:"
      max_context_tokens: 500000          # flag earlier than the 900k default
      context_growth_per_step_tokens: 3000  # mean growth per step (default 5k)
      max_consecutive_agent_loops: 4
      system_redundancy_min: 3
      compact_at_tokens: 400000           # compact_earlier line (default 600k)
```

**Compacting late** (`compact_earlier`) reports a session that ran 20 or
more steps in a row above `compact_at_tokens` without compacting: 600k for
`claude-code:`, 150k for `codex:`, off elsewhere. It prices the stretch
against compacting at that line, where context grows back and is compacted
again and so averages halfway between the session's post-compaction size
and the line. The excess is each step's context above that average, at API
rates; on a flat plan it is the share of the plan's allowance those steps
used. An entry that omits `compact_at_tokens` keeps the built-in line.

Context growth is judged **per step** by default: 5k tokens per step for
`claude-code:`, 15k for `codex:`, and 8k elsewhere, over sessions of at
least 10 steps. A long agent session grows a steady amount per turn and
compacts now and then, so a limit on its total growth flags every session
past a certain length. `context_growth_limit_tokens` still sets a total
limit for a prefix that wants one; setting it switches that prefix to the
total rule.

The repeated-agent-loop check (`max_consecutive_agent_loops`) applies only
to workflows with more than one agent. In a single-agent session every turn
belongs to the same agent, so a consecutive-run count is the session
length; repetition there is caught by the identical-prompt check instead.

## Automatic rate-card refresh

A rate card goes stale on its own. A model released after your binary was
built prices at **zero**, so a session that cost real money reports as
free — the exact failure this tool exists to find. So the daemon refreshes
the card itself rather than waiting for someone to remember
`tokenops pricing refresh`.

**This is one of two outbound calls tokenops makes on its own** (the other
is the [exchange rate](#switching-plans), only when your currency is not
USD). It fetches two public price lists, LiteLLM's
`model_prices_and_context_window.json` for the model vendors and
models.dev's catalog for gateways such as Fireworks and OpenRouter, whose
own rate is what they bill. It sends nothing: no prompt, no file, no identifier, no usage figure. The
privacy claim is about content and no content is involved — but a tool
that starts talking to the network without saying so has spent trust it
cannot buy back, which is why it is documented here and switchable:

```yaml
pricing:
  refresh:
    disabled: true      # off
    interval: 24h       # default 24h, floor 1h
```

Three things about how it behaves:

- **It applies what it fetches.** The spend engine is built once at
  startup, so a refresh hands the new cards to the *running* engine rather
  than leaving them on disk for the next restart. A refresh that writes a
  snapshot the live process never reads is a no-op wearing the clothes of
  an update.
- **It does not write when nothing changed.** Rate cards move on the order
  of weeks; a daily unconditional write would leave a year of
  near-identical snapshots and make `pricing diff` useless. A separate
  marker records that a check happened, so a no-change check still counts
  and a restart does not re-fetch.
- **It fails quiet and soft.** No network, a bad payload, a source outage:
  it logs and keeps the card already in force. Pricing is never the reason
  ingestion stops.

Your `verified: true` rows and your `pricing.path` overrides both outrank
anything fetched, so a refresh cannot regress a rate you hand-checked or
one you negotiated.

## Pricing overrides

TokenOps ships an embedded list-price catalog (USD per million tokens)
used to cost every request. When a vendor releases a model the catalog
doesn't know yet, `tokenops spend` and the `tokenops_spend` MCP
tool flag it:

```
⚠ no pricing for 1 model(s) — total spend is underestimated:
    anthropic/claude-fable-5[1m] (213 requests)
```

Add a rate without waiting for a TokenOps release — or apply negotiated
rates — via `pricing.path`. The file layers on top of the built-in
catalog; fields you omit inherit from the matching built-in row:

```yaml
# ~/.tokenops/pricing.yaml
currency: USD
rates:
  anthropic:
    "claude-fable-5*":            # trailing * = prefix match, covers
      input_per_million: 10.00    #   suffixed variants like [1m]
      output_per_million: 50.00
      cached_input_per_million: 1.00
```

## Network exposure

The provider routes (`/anthropic/...`, `/openai/...`) carry no TokenOps
credential — your client sends its own vendor key — so the daemon decides
who may use them by where a request comes from:

- **Host.** A request must be addressed to a loopback name (`127.0.0.0/8`,
  `::1`, `localhost`), the `listen` host, a `tls.hostnames` entry, the
  advertised `tokenops.local`, or an `allowed_hosts` entry. When `listen`
  binds a wildcard (`0.0.0.0`, `::`, `:7878`) any IP address and the
  machine's own name (`laptop`, `laptop.local`) are accepted too. Anything
  else gets `403`, which is what stops a DNS-rebinding web page.
- **Browser origin.** A request carrying an `Origin` that is not one of the
  names above, or `Sec-Fetch-Site: cross-site` without one, gets `403`. A
  page on `http://localhost:3000` may still call the daemon.

CLI tools, SDKs and `tokenops anthropic-bridge` send no `Origin` and are
unaffected. `/healthz`, `/readyz` and `/version` answer whatever the `Host`.

```yaml
allowed_hosts:
  - tokenops.internal        # a name a reverse proxy forwards
  - gateway.lan:7878         # a port is accepted and ignored
```

Binding beyond loopback is allowed — LAN access, a container port mapping —
but on plain HTTP the daemon logs a warning at startup: any peer that can
reach the port can relay requests through it, and vendor keys cross the
network in clear text. Prefer `127.0.0.1`, or set `tls.enabled: true`.

## mDNS (`mdns`)

The daemon can advertise itself as `tokenops.local` so local API clients have a
memorable URL. By default it advertises **only when the LAN can actually
reach it** — on the default loopback bind the record would point at
`127.0.0.1`, which no peer can use, while the machine's hostname still went
out on every interface.

```yaml
mdns:
  enabled: true              # force on or off; omit to follow the bind
  instance_name: workstation # replaces the hostname in the advertised name
```

`instance_name` is for operators who want `tokenops.local` without
publishing what their laptop is called.

## Keychain (`keychain`)

On macOS TokenOps can read two kinds of Keychain item: a browser's
`… Safe Storage` key, to read claude.ai's session cookies, and Claude
Code's `Claude Code-credentials`. Only a setup command you run can make
macOS ask; the daemon reads quietly and skips a read macOS would ask about.
To turn every Keychain read off:

```yaml
keychain:
  disabled: true
```

Firefox, which keeps its cookies outside the Keychain, and Claude Code's
`~/.claude/.credentials.json` still work. The [CLI guide](./cli.md) lists
when each item is read.

## Release checks (`updates`)

`tokenops version` asks the public TokenOps GitHub Releases API for the
latest stable release tag. The request uses HTTPS and honors `HTTP_PROXY`,
`HTTPS_PROXY`, and `NO_PROXY`. It sends the same request for every build,
with no installed version, credentials, usage, or project data. The check
only reports a release number and does no installation.

The check runs at most once every 24 hours, even if the request fails.
The result is kept in `~/.tokenops/release-check.json` and used only for the
version that made the request. Failed, slow, or unreadable replies leave the
check status as `not_checked`. Checks are skipped in CI, without a terminal,
and for development builds and prereleases. Usage collection does not run
this check.

Set `TOKENOPS_UPDATES_DISABLED=1` or put this in `config.yaml` to stop both
requests and notices from the cache.

```yaml
updates:
  disabled: true
```

## Daemon version reconciliation (`daemon`)

The daemon, the CLI and the MCP server your client runs upgrade
separately: a package manager replaces the binary on disk, and each
running process keeps the old one until it restarts. A supervised daemon
notices within about a minute and restarts itself onto the installed
version. Until then `tokenops status` names both versions and the
command that does it now, `tokenops daemon reconcile`.

To have `tokenops status` run that reconciliation itself when the daemon
is older than the CLI:

```yaml
daemon:
  auto_reconcile: true
```

It restarts only a daemon on this machine that a launchd or systemd unit
supervises, waits until it answers ready and checks the version it
reports. It never restarts a daemon newer than the CLI or a remote one,
never reinstalls or re-points the unit, and leaves config and data as
they are. It makes at most two restarts, and tries once per pair of
versions a day (recorded in `~/.tokenops/reconcile.json`), so a daemon
that cannot come up on the new version is reported rather than restarted
in a loop. Off by default.

## Plan limits (`plan_limits`)

Figures only you can supply, for plans whose limit this tool cannot know.
A spend-denominated plan — usage-based Enterprise — is billed at API rates
from the first token, so headroom is measured against the org spend limit
your admins set in the vendor console.

```yaml
plans:
  anthropic: claude-enterprise
plan_limits:
  anthropic:
    spend_limit_usd: 5000
    window: monthly     # monthly (default), weekly or daily
    rate_factor: 0.8    # optional: scale to a negotiated rate
```

These figures are the fallback. When Claude subscription telemetry is set up
(`tokenops vendor-usage setup claude-subscription`), Anthropic reports both
the month's spend and the limit, and headroom uses those instead — what
the vendor bills outranks a recomputation from a rate card, so neither
`spend_limit_usd` nor `rate_factor` applies to them.

Binding such a plan with neither the meter nor `spend_limit_usd` is refused
rather than defaulted: a percentage measured against a number nobody chose
reads exactly as authoritative as a real one.

`rate_factor` exists because enterprise rates are frequently negotiated
off list while TokenOps costs from the public rate card. Without it your
console limit is compared against an overstatement, and the error is
invisible.

Unlike a subscription, a spend-denominated plan covers nothing: its usage
is recorded as billed and priced at API rates, so `spend` shows what it
costs and headroom counts it against the limit. Before v0.86.1 such usage
was recorded as covered, at $0, which read the limit as 0% used. The
daemon corrects that on its own at start: the plan history says which
stretches were on a plan billed at API rates, and only those are
re-marked. Each correction is in `tokenops audit` as `cost_correction`.

## Gateways, routers and who bills what

TokenOps records, for every request, who bills it (ADR 0009). That used
to be the client: every Claude Code turn was Anthropic's, every Codex
turn OpenAI's. With a gateway in front, such as Fireworks through
Nexus CLI, z.ai's coding plan, opencode Go or OpenRouter, one session
can have several billers. TokenOps works them out on its own:

- **Claude Code**: from the endpoint in Claude Code's settings
  (`ANTHROPIC_BASE_URL`), kept as a dated route history in
  `~/.tokenops/route-history.jsonl`. When Nexus CLI (or FireConnect)
  switched it, its settings backup dates the switch.
- **Codex**: from each session's `model_provider` and its `base_url` in
  `$CODEX_HOME/config.toml` (`~/.codex/config.toml` when unset).
- **opencode**: from the provider it records on every message.

A gateway's own models are billed by the gateway, at its own rates
(Fireworks' prices are built in; others refresh daily from models.dev).
Through Fireworks' FireRouter, Claude turns run on the Anthropic API key
Nexus CLI passes along, so Anthropic bills them per token: your Max
plan does not cover them, and they do not count against a claude.ai
Enterprise limit. **A plan covers only turns through its vendor's own
endpoint.**

<!-- begin generated: provider-plan-catalog -->
Coding plans are in the catalog: Alibaba Coding, Cerebras Code, MiniMax Token Plan, opencode Go, Synthetic and z.ai GLM Coding.
<!-- end generated: provider-plan-catalog -->

A provider billed per token with an account cap can be measured against it:

```bash
tokenops plan set fireworks pay-as-you-go --spend-limit 200
```

Usage recorded before TokenOps knew this is corrected by the daemon at
start, without asking. Each correction is in `tokenops audit` as
`cost_correction`.

## Switching plans

`plans:` holds the plan you are on now. TokenOps also keeps a history of
switches in `~/.tokenops/plan-history.jsonl`, so reports over a past
period use the plan that was in force then.

```bash
tokenops plan set openai gpt-pro-5x                     # from now on
tokenops plan set openai gpt-pro-5x --since 2026-09-01  # you were on it since then
tokenops plan history                                   # list the switches
tokenops plan catalog                                   # plans and their list prices
```

TokenOps decides whether a call was covered by a plan when it records the
call. Usage recorded while no plan was set counts as billed per token,
and setting a plan later does not change that. `--since` is how you
correct it: it re-marks that provider's billed usage since the date as
plan-covered and tells you how many calls it changed. Trial usage and
other providers are left alone, and the change is written to the audit
log. `plan unset` is never backdated, because that would turn covered
usage into charges the vendor may never have made.

### When your client reports a new plan

Claude Code records the plan you are signed in with (its account type
and rate-limit tier, in `~/.claude.json`) and Codex records its
`plan_type` in every session. When either names a plan other than the
one bound, TokenOps switches to it on its own, so the limits it derives
are right without you noticing first. `tokenops init` does this, and so
does the daemon: it reads those two files at start and every 15 minutes,
then restarts itself (when supervised) so the new limits apply.

- The switch takes effect from when the client first reported the new
  plan, never earlier.
- It is recorded in `tokenops plan history` and in `tokenops audit` as a
  `plan_change` whose actor is the client (`claude_code`, `codex`), with
  what the client reported (account type, rate-limit tier, `plan_type`).
- It is said once, in `init`'s output and the daemon log, and noted on
  `tokenops glance` for a week, each time with the command that undoes
  it, for example `tokenops plan set anthropic claude-ultra`.
- If you set a plan yourself after the client started reporting its
  plan, yours is kept until the client reports a different plan. TokenOps
  does not switch back and forth.
- A report that fits two plans (a Max account without its tier, a Team
  seat without its tier) or names none TokenOps knows changes nothing.
  Nothing else (spend, message counts, estimates) ever switches a plan.

`~/.tokenops/plan-reports.json` keeps the plan each client last reported
and since when.

`tokenops spend` prices the plans in force over its window, prorated by
day across switches, and shows the list-price value of your usage per
unit of plan cost. It uses what you told it you pay, and the catalog's
US list price (monthly billing, before tax) where you gave nothing.
Per-seat plans are priced for one seat, and a plan with no flat price,
such as Enterprise, is left out and flagged.

Record what your bill says, in your currency, with `--price`:

```bash
tokenops plan set anthropic claude-ultra --price 214.60 --currency EUR
```

```yaml
money:
  currency: EUR      # set by `tokenops init` from your system region
  # per_usd: 0.88    # optional: pin a rate instead of the ECB's
  # fetch_rate: false  # optional: never fetch the ECB rate
```

Every total `tokenops spend` prints is in your currency, with the dollar
figure beside the summary lines and the rate named underneath:

```
  api equivalent:  9397.12 EUR (10670.04 USD) (plan-covered usage at list price)
  plans:           242.96 EUR (your prices, prorated)
  value per plan EUR: 38.7x (api equivalent / plans)
  rate:            1 EUR = 1.1355 USD (ECB reference rate, 2026-09-30); converted amounts move with it
```

Usage is priced in US dollars, because vendors publish rate cards in
dollars, so a euro figure moves with the exchange rate even when your usage
does not. The rate is the European Central Bank's daily reference rate,
fetched at most once a day and cached in `~/.tokenops/fx-ecb.json`. The fetch
downloads a public file and sends nothing. If it fails, the last cached rate
is used and its date says how old it is. Pin `per_usd` to use a rate of your
own, or set `fetch_rate: false` to keep this off the network.

`tokenops init` records your currency once, from `--currency` or your
system region. On macOS it reads the region setting, so an English-language
system in Germany is billed in euros. See
[ADR 0008](https://github.com/klarlabs-studio/tokenops/blob/main/docs/adr/0008-plan-history.md).

## Incremental reads (`storage.incremental_reads`)

The daemon's periodic jobs (the hourly team upload, the waste report it
carries, the anomaly read) each read weeks of session turns from the event
store. With `incremental_reads` on, the default, the daemon keeps what it
read in memory and on each run reads only the events stored, changed or
deleted since. The waste report also reads its plan window readings from
the glance's event cache, and keeps each workflow it reconstructs until one
of that workflow's events changes or the rate card is refreshed. Every
figure is the same as a full read gives. Reads reaching back further than
40 days, and reads narrowed by provider, model, workflow or agent, still go
to the store. The daemon drops what it holds after two hours without a
read.

Set `incremental_reads: false` (or `TOKENOPS_STORAGE_INCREMENTAL_READS=false`)
to read the store in full on every run, as before. The daemon reads the
setting at start: restart it (`tokenops daemon restart`) after changing it.
The glance's own event cache is not affected by this setting; off, the
waste report no longer reads through it.

## Tools you said not to read (`vendor_usage.dismissed`)

When TokenOps sees you use a tool, or finds it installed, whose plan it
cannot read yet, glance, status, the menu bar and the agent tools name it
with the one command that connects it ([Connect a tool TokenOps
found](cli.md#connect-a-tool-tokenops-found)). The providers you said not
to read are listed here, by ID, and are not suggested again:

```yaml
vendor_usage:
  dismissed: [cursor]
```

`tokenops vendor-usage dismiss <id>` and the menu bar's **Don't show** add
one; `--undo` takes it off.
`tokenops vendor-usage enable <source> --disable` on a plan source
(`claude-subscription`, `cursor`, `github-copilot`, `fireworks`,
`anthropic-admin`) adds its provider too, and enabling it again takes it
off. The daemon reads the list from the file
each time it computes the glance, so no restart is needed.

## Environment variables

| Variable                             | Maps to                     |
|--------------------------------------|-----------------------------|
| `TOKENOPS_LISTEN`                    | `listen`                    |
| `TOKENOPS_LOG_LEVEL`                 | `log.level`                 |
| `TOKENOPS_LOG_FORMAT`                | `log.format`                |
| `TOKENOPS_SHUTDOWN_TIMEOUT`          | `shutdown.timeout`          |
| `TOKENOPS_TLS_ENABLED`               | `tls.enabled`               |
| `TOKENOPS_TLS_CERT_DIR`              | `tls.cert_dir`              |
| `TOKENOPS_STORAGE_ENABLED`           | `storage.enabled`           |
| `TOKENOPS_STORAGE_PATH`              | `storage.path`              |
| `TOKENOPS_STORAGE_INCREMENTAL_READS` | `storage.incremental_reads` |
| `TOKENOPS_STORAGE_DERIVED_MAX_AGE`   | `storage.derived_max_age`   |
| `TOKENOPS_OTEL_ENABLED`              | `otel.enabled`              |
| `TOKENOPS_OTEL_ENDPOINT`             | `otel.endpoint`             |
| `TOKENOPS_OTEL_SERVICE_NAME`         | `otel.service_name`         |
| `TOKENOPS_PROVIDER_OPENAI_URL`       | `providers.openai`          |
| `TOKENOPS_PROVIDER_ANTHROPIC_URL`    | `providers.anthropic`       |
| `TOKENOPS_PROVIDER_GEMINI_URL`       | `providers.gemini`          |
| `TOKENOPS_PRICING_PATH`              | `pricing.path`              |
| `TOKENOPS_KEYCHAIN_DISABLED`         | `keychain.disabled`         |
| `TOKENOPS_UPDATES_DISABLED`          | `updates.disabled`          |
| `TOKENOPS_TEAM_ENABLED`              | `team.enabled`              |
| `TOKENOPS_TEAM_INTERVAL`             | `team.interval`             |
| `TOKENOPS_TEAM_DAYS`                 | `team.days`                 |
| `TOKENOPS_TEAM_REPO_NAMES`           | `team.repo_names`           |
| `TOKENOPS_TEAM_STATE`                | `team.state_path`           |
| `TOKENOPS_TEAM_EXPLICIT_PR_ATTRIBUTION` | `team.explicit_pr_attribution` |

## Team plane (`team`)

Nothing is uploaded until `tokenops team join` enrols this machine with the
hosted [team plane](https://team.klarlabs.de/guide/team); there is no default server, the invite
names it. These keys only shape what is sent and how
often; the enrolment (server URL, device token) is kept in
`~/.tokenops/team.json`, mode 0600, not here.

```yaml
team:
  enabled: true        # false pauses uploads while staying joined
  interval: 1h         # how often the daemon uploads; at least 5m
  days: 14             # UTC days each upload recomputes and replaces (max 62)
  repo_names: remote   # remote (owner/name from origin) | directory | hidden
  state_path: ""       # default ~/.tokenops/team.json
  shared_plans: []     # providers whose subscription you share with someone else, e.g. [openai]
  explicit_pr_attribution: false  # use human-linked pull requests for team cost totals
```

`shared_plans` names the providers whose subscription this machine's member
shares with someone else, such as one ChatGPT account two people use. Each
plan the upload lists (upload schema 6) then carries `shared: true`, a yes or
no and never who, so the team view does not count one subscription as two
seats. Default: none.

Set `explicit_pr_attribution: true` on a pilot machine to use local
human-recorded merge links when computing the team's cost per merged PR.
`tokenops team preview` shows the resulting totals. The upload carries
aggregate counts and costs by day and repository.

`repo_names: hidden` files every repository's work under `hidden`; work
outside a git repository is always filed under `none`. Allocation tags are
never uploaded.

## OpenTelemetry export

With `otel.enabled`, the daemon pushes TokenOps' derived metrics to an
OTLP/HTTP collector every `otel.interval` — the bridge into a monitoring
stack a company already runs. Figures only: no event, prompt, transcript,
file or commit subject leaves the machine.

| Metric | Attributes | What it is |
|---|---|---|
| `tokenops.plan.window.utilization` (%) | provider, plan, window | Share of a plan window used, as the vendor reports it |
| `tokenops.plan.window.pace` (%) | provider, plan, window | Share used minus share of the window gone by |
| `tokenops.plan.window.runs_out_in` (s) | provider, plan, window | When a window ahead of pace runs out |
| `tokenops.plan.spend.utilization` (%) | provider, plan | Spend against a plan's limit |
| `tokenops.usage.tokens`, `.api_equivalent` (USD), `.cost` (USD), `.unpriced_share` (%) | provider, period (24h, 30d) | Usage and its value |
| `tokenops.sessions.dx` | measure | Turns per instruction, first-try, rework, interrupt and escalation rates, compactions |
| `tokenops.sessions.grade` | dimension | Grades as A=4, B=3, C=2, F=0 |
| `tokenops.coach.findings` | level, kind | The coach's current findings |
| `tokenops.commits.cost` (USD), `.count`, `.attributed_share` (%) | statistic | Cost per commit over the last week (refreshed every 30 minutes) |

`tokenops otel` prints every one of these figures, computed now from this
machine's data, with whether and where they are pushed: the way to check
what leaves the machine.

`otel.events: true` also forwards every event as an OTLP log record,
redacted when `otel.redact` is on. That carries far more detail than the
metrics and is off by default.
