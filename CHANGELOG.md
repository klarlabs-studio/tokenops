# Changelog

## 0.131.0 - 2027-01-01

### Added

- **version:** `tokenops version` says when a newer stable release is out.
  The check runs in a terminal at most once a day. Turn it off with
  `updates.disabled` or `TOKENOPS_UPDATES_DISABLED=1` (#1120).

### Fixed

- **menu bar:** a single plan opens at its header, and approvals for all
  plans appear first with program names and clear instructions. The top
  model has a readable name with its full ID on hover and in VoiceOver.
  The 30-day chart summarizes usage and offers a keyboard-accessible daily
  table, with missing days marked as not read. Amber meters are easier to
  see in light mode, and the ring control says **Show tightest plan instead**.

## 0.130.4 - 2027-01-01

### Fixed

- **prices, long prompts (Claude Haiku 5.5):** the higher price for a prompt
  over 100,000 tokens belongs to one request, but the Anthropic Admin API
  usage report gives only sums per time bucket. A bucket over 100,000 input
  tokens was priced as one long prompt, at five times the price. Such a bucket
  now has no price: it is left out of the money figures and listed as
  unpriced because its prompt lengths are unknown, so totals read lower than
  before and say what they leave out. A bucket of 100,000 tokens or fewer is
  priced as before.
- **FOCUS export:** the long-prompt cost of a day was spread over every kind
  of token, short requests included. Long prompts now have rows of their own
  at their own prices (the price id ends in `/long-prompt`), and tokens with
  unknown prompt lengths have rows with no price.
- **OpenCode budgets:** where OpenCode reports no cost, cache writes were
  priced as ordinary input. They are now priced as cache writes, so these
  estimates go up for models that charge more for a write.
- **headroom:** a spend estimate made only from requests without a price
  showed 0. It now says the spend is unknown, and one that leaves some
  requests out says how many.
- **pricing:** a dated model id added by a fetched price list lost the
  long-prompt price. `tokenops pricing show` now states the long-prompt
  multiplier next to the price.

Usage saved without a cost is priced when it is read, so the new figures apply
to past days too. A cost that was stored with a request is not recalculated.

## 0.130.3 - 2026-12-30

### Fixed

- **headroom:** a usage window that had just started showed no percentage, as
  if it could not be read. It now shows 0 in `tokenops glance --json` and the
  MCP answers, and a window that really could not be read no longer shows as
  `100% left` (#1131).
- **status:** when a usage source did not answer in time, TokenOps said it was
  being refused and asked you to sign in again. It now says the source timed
  out, and only a real refusal asks you to sign in or check your key. The
  warning also names the source that still reads your plan and how old its
  last reading is, or says that there is no current reading (#1112).
- **daemon, hooks (Linux, installed with Homebrew):** the daemon and the hooks
  could be set up with a path that holds the version number
  (`Caskroom/tokenops/<version>/tokenops`). The next upgrade deleted that
  file, so the old daemon kept running and could not be started again.
  `daemon install` and `hooks install` now write Homebrew's `bin/tokenops`
  link, and TokenOps no longer stops a daemon it could not start again. If
  you set TokenOps up before this release, run these two commands once after
  upgrading (#1082):

  ```bash
  tokenops daemon install
  tokenops hooks install
  ```

  Give them the same options as the first time, if you gave any. A plain
  `hooks install` sets up the coaching nudge and the read guard. If you also
  use the model-fit guard or the action boundary, name each hook you use
  (`--coach`, `--read-guard`, `--route-guard`, `--boundary`), and add
  `--client` for a client other than Claude Code. `tokenops hooks status`
  shows which hooks are installed.

## 0.130.2 - 2026-12-29

### Fixed

- **coach:** the weekly waste finding listed abandoned sessions under a total
  that does not count them, so one part could read many times larger than the
  whole. The list now names only counted classes; `tokenops spend waste` still
  shows abandoned sessions, marked as not counted (#1127).
- **hooks:** another program that rewrites the settings file can drop the
  `args` of a hook, which leaves bare `tokenops`: no guard runs, and on a
  prompt hook the usage screen went into the model's context. `hooks status`
  now names such entries and the command that repairs them, `install` replaces
  them, `uninstall` removes them, and a hook that calls bare `tokenops` gets no
  usage screen. `tokenops status` warns about them instead of saying `clear`,
  and the glance, the menu bar and the findings show them as a warning
  (#1128).

## 0.130.1 - 2026-12-29

### Fixed

- **pricing:** Claude Haiku 5.5 was unpriced until a price list had been
  fetched, and then priced long requests too low. It now has a built-in price
  and costs five times as much for a prompt over 100,000 tokens.
- **scorecard:** `tokenops scorecard` said session quality was not graded
  while `tokenops dx` graded it, when the daemon had no recent analysis. It
  now reads the transcripts as `dx` does, which takes longer.
- **docs:** the README said "about 90 more" providers; there are 110+.
- **integrations:** `tokenops-langchain` could not be installed next to the
  current `langchain-openai`. It now takes `langchain-core` 0.3.85 up to 1.x.

## 0.130.0 - 2026-12-28

### Added

- **daemon:** the session analysis counts the tool calls that fail in the same way across Claude Code sessions, such as a pattern zsh dropped or a command a rule denied, per day and repository (ADR 0023). It reads no transcript twice and keeps class names and counts only: no command, output or path. The counts stay on this machine, in `~/.tokenops/cache/friction-days.json`, and are in neither the team upload nor the OpenTelemetry export. The glance, the menu bar and `GET /api/findings` show the largest repeated mistake as a `friction` finding with one suggested fix, for four classes so far: an unquoted pattern in an option, a command a rule denies, a GNU tool the Mac lacks and a blocked sleep. An agent reading it through MCP, or through the CLI in its session or a hook, is told how many repositories it concerns, not which (#1115).
- **coach:** `tokenops coach tip fixed --id friction:…` says a repeated mistake was fixed. TokenOps then compares the failures per 1,000 calls in the two weeks before with the two after, says whether they fell, and brings the finding back when they did not. `ack`, `expected` and `snooze` answer it too, as do the menu bar and `POST /api/findings/act` (`tip.fixed`); an answered mistake gives its place to the next one. `tokenops coach tip` on its own lists the answers and the fixes being followed (#1115).

### Changed

- **docs:** install the Python integrations from the repository at a release tag; there are no PyPI packages.
- **team:** update the team server to see the new models by name. A server built before this release files Opus 5.6 under Opus 5, Sonnet 5.5 and 5.6 under Sonnet 5, and Fable and Mythos 5.1 and 5.2 under Fable 5 and Mythos 5, as uploads did before. No upload is refused and the money figures are the same. Days a machine uploads again after the update carry their proper names (#1121).
- **deps:** `golang.org/x/crypto` 0.60.0, `golang.org/x/net` 0.64.0, `golang.org/x/sys` 0.50.0, `golang.org/x/term` 0.48.0 and `golang.org/x/text` 0.44.0, and newer pinned GitHub Actions (#1113).

### Security

- **build:** the CLI, the daemon and the menu bar app are built with Go 1.26.12, which fixes GO-2026-7049, GO-2026-7051 and GO-2026-7052 and earlier standard-library advisories the menu bar app, built with Go 1.26.2, still carried.

### Fixed

- **pricing:** a model missing from the rate card was priced as an older one, without saying so: Claude Opus 5.6 as Opus 5 (nearly twice its price, and the coach then named the model as the cause of a rise), Sonnet 5.5 and 5.6 at double their cache-read price, Fable 5.1 and 5.2 as Fable 5. A `*` row on the card covered every ID that began with its name, and the price refresh folded a new version into the older row the same way. A row now covers only that model's own spellings (release dates, `-latest`, `-preview`, `[1m]` and cloud version tags), so a newer version or another product (`o1-mini`, `gpt-4o-audio-preview`) takes its own fetched price or none. Opus 5.6, Sonnet 5.5 and 5.6, Fable and Mythos 5.1 and 5.2 are on the card at Anthropic's list prices. Free `-free` variants are no longer charged at their paid model's price. Past records are recalculated when they are read; nothing is rewritten. `spend`, the glance and the coach name a model without a price and call the totals estimates, and the coach no longer counts its tokens into the price a model is compared with (#1121).

## 0.129.5 - 2026-12-17

### Fixed

- **vendor-usage:** the claude.ai meter sent a `cf_clearance` from Arc or Firefox with a User-Agent that browser does not send, so Cloudflare refused a valid clearance. The agent was built from the app's own version, which gave Arc (app 1.x) `Chrome/1.0.0.0`; Firefox got none, and the client fell back to its built-in Chrome 124 agent beside a Firefox clearance; Edge's lacked its `Edg/` token. A Chromium browser's agent (Chrome, Arc, Brave, Edge, Chromium) now names the Chromium major of the browser's bundled framework (Arc's `ArcCore.framework`), Edge's adds `Edg/`, and Firefox sends a Firefox agent built from its version. A clearance is never sent with the built-in agent: when TokenOps cannot tell a browser's agent, setup says the clearance was found but not sent and why, the daemon logs it, and both point to `--paste-request`, which carries the browser's own (#1099).
- **menubar:** a spend limit with nothing spent read "NaN% left", its bar drawn at whatever width "NaN%" leaves it. Headroom left `spend_pct` out when it was 0, so $0.00 of a $100 limit sent no share at all. The share is now sent whenever a limit is known, 0 included, and whenever it is not 0 (nothing spent against a current limit is low risk, not unknown; against a stale prepaid balance it stays unknown), and the panel draws every share (windows, spend limits, budgets, pace ticks, the tabs' bars) as a number: a missing one is nothing used, and a limit of 0 or one not read says so instead of drawing a bar (#1100).
- **menubar:** "Today tokens" could exceed "Last 30 days tokens" (7M against 6M on Fireworks). Today was read every minute and the 30 days every ten, so today ran ahead of a 30-day figure up to ten minutes old. The 30 days are now three reads that meet exactly: the days before today, read every ten minutes; the span from where those end to the start of today (at most ten minutes, read on every refresh); and today from the same refresh. They always hold today and every request since; when the span cannot be read the 30 days show as not read rather than short (#1100).
- **menubar:** a cost tile read "—" (or "on the bill above", or "not read in time") when most requests used a model without a list price or the 30 days were not read. Every tile now shows a figure or a plain unknown, **Not priced** or **Not read**, with the reason on hover: the tooltip names the model ("No price for qwen9-coder and 1 more"), and the note under the tiles lists the unpriced models by their full IDs, three at most and how many more, and says when the provider's own bill above is what that usage cost (#1100).
- **menubar:** a Laws-of-UX review of the panel, and fixes for what it found. The usage tiles line up as a table (the last 24 hours on the left, the last 30 days on the right, money above tokens); they are labelled "Last 24h", because the figure is a rolling 24 hours, not the calendar day, and "at API prices" when a plan covers the usage. Plan-use tiles say what was left at the last reset ("36% left"), like every other share, and coverage is a figure ("90%") with its unit in the label. A tab whose plan has no current reading (no window, no limit, a stopped reader) shows a dot for its bar, as the icon does, instead of a full bar. Amounts are written one way ("$40 of $100 used", not "$40.00 of $100"; "used" for every limit and budget), and the tooltip names windows and rounds shares as the panel does ("Claude · Weekly 85% left", "Fireworks · spend 59% left · $41.50 of $100 used"). Warning text (a stopped reader's age, "Blocked until", the ▲ marks) uses the darker warning colour, 7:1 on white instead of 2.2:1; the pace tick is a neutral mark instead of the alarm red on every bar; buttons are at least 24px tall (WCAG 2.2 target size). The plan tabs are a proper tab list for VoiceOver and the keyboard (arrow keys, Home, End; each tab says its share left), and the pane no longer re-announces itself every minute. "Updated 135m ago" reads "Updated 2h 15m ago" and stands out once a reading is ten minutes old.
- **vendor-usage:** `tokenops vendor-usage setup claude-subscription` blamed every 403 from claude.ai on a missing or expired `cf_clearance` cookie and said to reload claude.ai, which could not help an operator who was signed in. A 403 is now classified by its cause: Cloudflare's bot check with no clearance sent, the bot check refusing a clearance that was sent (stale, which one page load renews, or bound to another browser or connection, such as a VPN or proxy only the browser uses or a client told apart by its TLS fingerprint; running the browser's request as cURL from the same terminal tells the causes apart), Cloudflare's firewall block, or any other 403. A bare mention of Cloudflare no longer counts as a bot check. Setup, MCP `tokenops_vendor_usage_setup` and the daemon's log each give the cause's own fix. Setup prints whether a `cf_clearance` was found and where, when the browser last set it (Chromium browsers), and the User-Agent's browser and major version, without any value. It says when an organization reports no 5-hour or 7-day windows and is billed only by usage (#1092).
- **menubar:** an upgrade brings the menu bar app back when you keep it in the menu bar. The daemon reopened it only while replacing the installed copy; when the copy was already current (another refresh had replaced it first, or the daemon restarted with nothing new to copy) it returned without looking at the app, so an app the upgrade or a restart had stopped stayed closed and had to be started by hand. Every daemon start now reopens an app you keep in the menu bar that is not running, and never installs one you did not install. An app you quit stays closed on every start and upgrade, now also with Launch at Login on (an upgrade used to reopen it then); Launch at Login decides only for an app too old to record whether you quit it. `tokenops status` notes "the menu bar app is enabled but not running" without marking the daemon degraded, and leaves it out with `--addr`. The refresh looks for and stops only your own user's app, and a daemon shutting down no longer waits for it (#1094).
- **connections:** Grok used only through its Mac app was never suggested: Grok was found only by the Grok CLI's `~/.grok`. `Grok.app` in `/Applications` or `~/Applications` (xAI's iPhone and iPad app, bundle `ai.x.GrokApp`, as an Apple silicon Mac installs it, or a grok.com wrapper) now lists Grok under "Also in use". Without the Grok CLI's sign-in on the machine, the hint is `tokenops vendor-usage setup grok` with your grok.com browser session (the same account and credit window), with `GROK_OAUTH_TOKEN` still offered beside it, not the CLI's token alone, which an app user does not have. The app's own sign-in is not read (#1093).
- **connections:** Grok Bot and Grok Build on a Mac were never suggested. `Grok Build.app` (Cursor renamed, same bundle ID and local data) and `Grok Bot.app` (`com.anysphere.sand`) sign in with a cursor.com account, so they now list that account under "Also in use" as "Grok Build (Cursor account)" or "Grok Bot (Cursor account)" when nothing of Cursor itself is on the machine (with `Cursor.app`, `~/.cursor` or `cursor-agent` it stays "Cursor"), with Cursor's connect command: the app-login grant where Cursor's or Grok Build's sign-in is on the machine, else the cursor.com session. Cursor's reader already reads Grok Bot's weekly allowance (`get-sand-usage-status`). Grok Bot's own sign-in is not read (#1093).

## 0.129.4 - 2026-12-11

### Fixed

- **menubar:** a pay-as-you-go plan's tab (Fireworks, OpenRouter and the other spend readers) could show only its header. A report with no windows, no limit read and no spend this month had no view, and the panel never drew the report's note. The pane now always says something true: spend against the limit, with "Blocked until …" when the vendor blocks at it; spend without a limit, with whether the limit was not read or is not set, and the reading's age when its reader has stopped; or "No spend read yet" with what reads it. A plan with nothing else to show says so. When a plan source is failing, its tab says why and how to reconnect it.
- **plans:** a spend plan with no limit told every provider to set up Claude subscription telemetry. The note now names the provider's own spend reader (`tokenops vendor-usage enable fireworks`, `tokenops vendor-usage setup openrouter`, …) and the `plan_limits.<provider>.spend_limit_usd` key with the provider filled in.
- **connections:** a provider with a plan report was listed as "plan read" while its plan source was failing. A plan bound by hand is reported whether or not its reader reads, so a failing source is now listed as failing, with its problem and reconnect command.

## 0.129.3 - 2026-12-09

### Fixed

- **plans:** `tokenops plan headroom` took 12–14 seconds on a ready daemon. The daemon recomputed headroom from a month of events on every request, beside the glance that already holds the same answer. `/api/plans/headroom` (and so the CLI, MCP `tokenops_plan_headroom` and task quotes) now answers from a glance computed within the last two minutes, in under a millisecond against about 200 ms on a synthetic store of a million events, and says when in `computed_at`. With no recent glance it computes headroom alone, as before, and starts no glance. When the CLI computes headroom itself because the daemon did not answer, a note on stderr says so and why (#1086).

## 0.129.2 - 2026-12-09

### Fixed

- **plans:** `tokenops plan headroom` asks the running daemon first and computes it itself only when the daemon does not answer or a store is named, and a timeout says what to do (#1085).

## 0.129.1 - 2026-12-08

### Added

- **daemon:** `tokenops daemon reconcile` brings a local supervised daemon that runs an older release than the CLI onto the installed version: it restarts the unit, waits until the daemon is ready and checks the version it reports. It makes at most two restarts, never restarts a newer or a remote daemon, never reinstalls or re-points the unit, and leaves config and data as they are. `daemon.auto_reconcile: true` has `tokenops status` do it, at most once per version pair a day (#1082).
- **status:** `tokenops status` compares the CLI with the daemon's version, however each was installed, and says which side is behind and what to do (`version_skew` in `--json`). MCP `tokenops_status` compares this MCP server, the installed tokenops and the daemon (`version_skew`), logs the comparison to stderr at startup, and names the reconnect for a stale server and the reconcile for a stale daemon (#1082).

### Fixed

- **daemon:** right after a Homebrew upgrade, `tokenops status` showed the supervised daemon's old version as current and nothing pending: the daemon only looked at its binary every 30 seconds, and switches about a minute after the upgrade. Its `/version` now checks on every request, so status says at once that the new version waits and that the daemon restarts itself onto it. The cask caveat says how long that takes and how to do it at once (#1082).

## 0.129.0 - 2026-12-07

### Added

- **story:** `tokenops story --intent` shows the task inferred from local coding-session activity, its revisions and any assessed outcome; a vague start can stay unknown. It covers Codex, Claude Code, OpenCode, GitHub Copilot CLI, Cursor, Gemini CLI and Pi. `tokenops outcome record` and `tokenops outcome check-json` accept the execution ID it shows.
- **verify:** `tokenops verify --intent` (and MCP `tokenops_records` with `{"view":"verify","intent":true}`) compares assessed session tasks: native usage and session-linked interventions are joined to the observed task window, and an outcome counts only when its work, execution and transcript scope match. Missing, stale or ambiguous assessments stay unknown. Prepared workflows and model changes link to explicit outcomes, with randomized holdout counts and sequential bounds.
- **outcomes:** `tokenops outcome detect <execution-id>` records a verifier result for a bounded Claude Code or Codex task. The verifier must run inside the task, after its last edit, and its result must pair with the call; Codex batched and asynchronous shell results count when the runner's structured record agrees. When the evidence is not enough it says why (no rollout, unrecognized verifier, unmatched result, a later possible edit). `--dry-run` prints a JSON preview without opening the outcome database, and MCP `tokenops_sessions` offers the same preview as the `outcome_preview` view. Command text and output are never stored.
- **spend:** PR batch usage: verify named pull request merges, bound attribution to a work window and report shared batch usage through the CLI, MCP and the daemon API. Checkouts resolve for Pi, Oh My Pi and Gemini CLI as well. An opt-in team projection carries explicitly linked PR outcomes; repository inference stays local.
- **benchmark:** a repeatable local coding-agent benchmark runs stock Codex, stock Claude Code and guarded Claude Code against the same fixture and checks each task independently of the agent.
- **story:** `tokenops story --intent` shows when a task's last recorded model request hit a rate limit (Claude Code, Codex, OpenCode, GitHub Copilot CLI and Pi), alongside the separately assessed outcome.
- **plans:** headroom answers (MCP and `/api`) now say which figures are unknown. Claude and Codex publish shares, not absolute caps, so `quota_tokens`, `consumed_pct`, `headroom_days`, `window_cap` and `headroom_until_cap` came back as bare zeros. A new `unknown` list names the fields that are not measurements, and `consumed_pct_source` / `window_pct_source` say whether a share is the vendor's own meter or an estimate. The zeros stay for compatibility.

### Changed

- **daemon:** the observed-limits cache compresses its daily inputs on disk. Compatible older cache files are read and compressed on the next pass that loads them. An unreadable day is rebuilt from the event store.

### Fixed

- **status:** a plan source that goes quiet while another source of the same provider still reads the same windows is now a note, not degraded health. The note names the source's own reconnect command. A quiet source with its own connect command now names that command instead of suggesting a daemon restart.
- **findings:** the weekly waste finding leads with the class it lists first. It ranked classes by plan-window share but picked the fix to lead with by API-equivalent dollars, so a week listing over-tiering at 3.9% led with the idle-rebuild fix at 0.8%. The action names the class and its figure and says the figures are estimates. The idle-rebuild advice no longer suggests keeping a session warm, which spends usage to save usage.
- **findings:** the shadow headroom pause finding says what enforcing it would change: how many tool calls ran past the threshold, one question per session if enforced, and that no saving is measured, since a pause only asks.
- **outcomes:** compile-only, test-listing, help and dry-run Go commands (`go test -c`, `-list`, `-n`) no longer count as verification, and whole-session detection applies the bounded task rules, so a pipeline such as `go test ./... | tail` cannot mask a failure.
- **verify:** read-guard interventions are attributed to the session actor (older events recovered from their session metadata), experiment-tagged evidence needs an explicit execution link, and read-guard blocks without a savings estimate are kept as applied interventions instead of being dropped.
- **status line:** Claude's five-hour share no longer swings between an old and a current figure with several Claude Code sessions open. A session whose last request came before the current five-hour window reports no five-hour window at all, and that cleared the stored one. The next idle session's older, lower share then took its place, and the active session's figure put it back: the share swung between 7% and 15% for hours. A session that reports no window now leaves the stored one in place until it resets.

## 0.128.2 - 2026-12-01

### Fixed

- **status line:** Claude's share no longer jumps down and back up when more than one Claude Code session is open. Each session reports the figures from its own last request, and an idle one kept repeating its old, lower share between the fresh readings. Claude's weekly share swung between 20% and 50% that way. A lower share on the same schedule, repeated unchanged by the session that sent it, now leaves the newer reading in place. A real reset still shows at once, because the reporting session's own figure changes.
- **plans:** plan advice now accounts for every early reset in the period, not only those in the last 8 days. It also recognises Claude's reset, which empties the window but keeps its reset time, and it no longer treats a reset as a free fresh window for a larger plan. A larger plan would not have needed your reset credit, so it is now judged on your full demand: the usage before each reset counts on top of the usage after it, on the original schedule. On a month with four Codex credits redeemed, Pro 200 had read as never running out; it now runs out once, at 142%, and only Pro 500 covers every week. The plan you are on keeps the windows as they happened.
  - A reset paid for with a banked credit is named as yours ("you reset the weekly window early with a reset credit") and is no longer reported as the vendor's. The "reset early" finding leaves it out.
  - A stale reading from an idle Claude Code session, which repeats an old lower share between fresh ones, is not taken for a reset.

## 0.128.1 - 2026-11-30

### Fixed

- **Keychain:** **Always Allow** now lets the daemon read the item. Setup asked macOS through `/usr/bin/security`, so Always Allow trusted that program, not TokenOps, and the daemon's own quiet read was refused from then on. The panel showed no plan and gave no reason. This hit Cursor's "Cursor Safe Storage" (Cursor connected but never got a menu bar tab), Claude Code's Keychain sign-in (`setup claude-code --keychain`) and browser cookies. TokenOps now asks in its own process, so the prompt names TokenOps and Always Allow covers the daemon, which runs the same signed binary. If you allowed it before, run the setup again (`tokenops vendor-usage setup cursor --use-app-login`) and choose **Always Allow**. A refused read now says so and names that command.

## 0.128.0 - 2026-11-29

### Added

- **menu bar:** **Connect…** on a tool TokenOps can read with that tool's own sign-in, such as Cursor's desktop app, now connects it for you. It shows what would be read, the one host it is sent to and that nothing secret is stored, the same words `tokenops vendor-usage setup cursor --use-app-login` prints, and says beforehand when macOS will ask about Cursor's "Cursor Safe Storage" Keychain item. **Allow** connects it: the row says "Connected — reading Cursor's plan" and becomes the plan within a minute, or says in plain words why not ("Sign in to Cursor, then try again"). The daemon does the work (`POST /api/connections/connect`, audited); the CLI flow is unchanged.
- **menu bar:** the panel's footer shows which TokenOps version is running, and the menu bar app's own when it differs. Right after an upgrade it says "updating to 0.128.0" until the daemon has switched. `/version` says so too (`updating`, `installed`).

### Fixed

- **plans:** a usage-based Claude Enterprise seat's spend limit is shown as its plan, not as "Extra usage": the card, `tokenops status`, the menu bar and `tokenops_glance` title it "Monthly spend limit" with "$125 of $500 used · resets 1 Dec" and its pace, and "Covered by plan" counts the usage within the limit (all of it while under it) instead of reading "0% of tokens". Extra usage on Pro or Max is unchanged.
- **vendor-usage:** connecting Cursor with its own sign-in (`setup cursor --use-app-login`) failed with "the sign-in query failed" on any Mac where Cursor is used a lot: its `state.vscdb` also holds the chats and runs to gigabytes, and TokenOps read a copy cut off at 256 MB. Sign-ins kept in an app's SQLite database are now read in place, read-only, without copying; a copy is made only when the database cannot be opened read-only in place, and a database too large to copy whole is refused with its size instead of being cut off. The error now says why SQLite refused.
- **menu bar:** a tool's details under **Connect…** no longer open out of sight. A row near the bottom of the panel opened its command and buttons below the fold, with no scrollbar to show they were there, so Connect… seemed only to change into Close. The opened details now scroll into view, the panel keeps its scroll position as it refreshes, and the details area shows a thin scrollbar. **Copy command** is the row's main button and says "Copied".

## 0.127.0 - 2026-11-26

### Added

- **vendor-usage:** Cursor's plan can be read with the sign-in Cursor's desktop app already keeps: `tokenops vendor-usage setup cursor --use-app-login` shows the database and column it reads, the Keychain item that opens it, and the host it sends the token to, then asks first. It reads a copy of the database, so Cursor is not disturbed. On macOS the setup asks once to allow access to Cursor's "Cursor Safe Storage" Keychain item; the daemon then reads it quietly and never prompts. The cookie stays as the alternative.

## 0.126.0 - 2026-11-25

### Added

- **providers:** the Gemini app's own 5-hour and weekly limits for Google AI Pro and Ultra (`tokenops vendor-usage setup gemini`, with your Google browser session), and Xiaomi MiMo's Token Plan with its API key (`MIMO_API_KEY`), both following CodexBar. Neither is verified against a live account yet.
- **providers:** apps and platforms from CodexBar: OpenDesign (the Coding Plan's 5-hour and weekly windows, from its dashboard session), Chatbox AI (a licence's plan quota to its next refresh, and top-up credits), Future AGI (AI credits and gateway requests against the billing period's free allowances), Trae CN (credits used across its packs), Cosmic AI and Aerostack (AI tokens against the plan's allowance), FLORA (a workspace's balance and this month's spend) and Sofya (credits left). None is verified against a live account yet.
- **providers:** search, data and media APIs from CodexBar: Tavily (the plan's monthly credits used), Exa (one API key's spend this month, with a Team Management service key), Linkup, fal and Parallel (credit balance; Parallel's from its dashboard session), Soniox (prepaid balance and this month's spend against the organisation's budget), and TinyApi and Tripo (credits left, kept in credits). None is verified against a live account yet.
- **providers:** from CodexBar: the Claude Console's prepaid API credit and spend this month (`tokenops vendor-usage setup anthropic`, with its platform.claude.com browser session), the Google Developer Program's monthly Cloud credit that Google AI Pro and Ultra include, SiliconFlow (an international key's balance, or a China account's console balance in CNY), TrustedRouter (a key's spend against its limit), abliteration.ai and Sail Research (credit balance; Sail's spend over the last 30 days too) and Munito (the organisation's spend against its monthly and daily limits, with an admin key). Wayfinder and llmman are listed in the catalog only: one is a self-hosted router whose savings are its own estimate, the other a local model server that reports memory, not usage. None is verified against a live account yet.
- **connections:** TokenOps now says when you use a tool whose plan it cannot read yet, with the one thing to do. A plan card exists only for a plan TokenOps reads, so Cursor used every day showed nothing at all. Now, for every provider in the registry, requests in the event log over the last 7 days, or the tool installed on this machine (its app, its directory or its CLI on `PATH`; only whether the path exists is checked, no file or credential is read), make it listed as not connected, with the command, what it needs and where to find that: a line under `tokenops glance` (`Also in use: Cursor (not connected — TOKENOPS_CURSOR_COOKIE=… tokenops vendor-usage enable cursor)`), a section in `tokenops status`, a muted row under the plans in the menu bar with **Connect…** (Copy command, Docs) and **Don't show**, and `connections` on the glance for agents (`tokenops_glance`, `tokenops_status` as `not_connected`) and the API (`GET /api/connections`). A source you switched on that is refused or has gone quiet is listed as failing, with the command to connect it again. It is said in place, never as an alert or a notification, and is computed with the glance, not per request.
- **vendor-usage:** `tokenops vendor-usage dismiss <id>` (and the menu bar's **Don't show**, `POST /api/connections/dismiss`) stops a tool being suggested; `--undo` brings it back. `vendor-usage enable <source> --disable` on a plan source does the same for its provider. The list is `vendor_usage.dismissed` in the config, read without a restart.
- **vendor-usage:** `tokenops vendor-usage enable cursor` needs only the `WorkosCursorSessionToken` cookie: the user ID is read from its start, so `TOKENOPS_CURSOR_COOKIE=… tokenops vendor-usage enable cursor` works as printed; `--user-id` is still taken when the cookie does not start with it. A cookie pasted as `WorkosCursorSessionToken=…` is accepted too.
- **status:** `tokenops status` warns when a Homebrew download has been stuck unpacking for more than two minutes (a macOS 27.0 bug, Homebrew/brew#24235). It only reads the process table and says that updating macOS or restarting the Mac clears it.

### Fixed

- **providers:** Grok keeps its weekly window at the start of a week with no use (the CLI proxy omits the share; grok.com is asked with the same sign-in), and the Alibaba Token Plan's Bailian CLI reads a Team plan's seats' credits page by page and a Personal plan through `bl console call`, as `bl usage token-plan` no longer matches, following CodexBar.

- **providers:** readers follow what changed at the vendors since October, as CodexBar found it: one malformed entry in claude.ai's limits no longer hides every window; Notion's migrated Business workspaces, Synthetic's weekly plan limit, TypeSafe's new billing endpoint, Charm Hyper's team dashboard, MuseAI's new chunks, Helmcode tenants on credits, the Ollama settings page's credit wallet and its older 5-hour and weekly balance answer are read; kiro-cli is asked for its report with `--v2`; WorkBuddy's reset follows the paid cycle, not a trial's; an ended Copilot subscription and an Amp seat paid by its enterprise say so; and Bedrock and Synthetic answers with no data are errors rather than $0 or an empty reading.

## 0.125.0 - 2026-11-23

### Fixed

- **daemon:** measured on a running daemon this time. 0.124.0's figures came from a copy of the store with the team upload and the weekly refreshes not running, and did not hold on the machine they were taken from: there the memory in use climbed from under 1 GB to over 2 GB within the first hour after a restart, with a footprint of 2.4–3.7 GB. With the three fixes below, the same daemon on the same machine settles at about 700 MB in use and stays flat, with a footprint of 1.5–1.9 GB; the daily waste report takes about 5 minutes instead of 20. The first 20 minutes after a restart, when the 14-day team upload and the waste report run together, still peak near 3 GB.
- **daemon:** the daemon's memory no longer climbs past 3 GB for half an hour after a restart and once a day. After the daily waste report it brings two weekly series up to date, the compaction weeks and the effort weeks, and computed each finished week by reading every transcript from that week's start to now: the oldest of the 16 effort weeks read and held four months of Claude Code and Codex transcripts, pulled them into the transcript cache every reader shares, and every week was computed again whenever retention pruned an old event. A week now reads only the transcripts that can hold its own entries (a transcript begun a day or more after the week is not opened), holds only that week's, and reads them without the shared cache when the cache does not keep that far back. A change to an event older than 45 days recomputes only the weeks that reach back that far. On a copy of a busy machine's transcripts (2.5 GB Claude Code, 8.1 GB Codex) computing both series from nothing peaked at 450 MB live instead of 1.6 GB, 240 MB above the daemon's transcript cache instead of 1.4 GB, with a 1.5 GB footprint instead of 3.9 GB, and the daily refresh after a prune took 5 seconds instead of 76. The effort weeks are unchanged. The compaction weeks' reject rate is now each week's own: it pooled every instruction from the week's start to the day it was computed, so stored compaction weeks are rebuilt once.
- **statusline:** the pace forecast is kept fresh while nothing asks the daemon for the glance. The daemon wrote `~/.tokenops/statusline.json` only when the glance was computed, so with no menu bar running the line showed no forecast for hours. The daemon now writes it at start and every five minutes, from the same plan headroom the glance forecasts from. A write that fails is logged once, not silently dropped.
- **team:** the team upload no longer lifts the daemon's memory as high while it runs. An upload held, at the same time, every prompt event of the plan days' three weeks built out in full and the turns of the waste report's six weeks, each turn with its own copies of the strings its session repeats, and handed the waste report a further copy of those turns. It now reads the plan days first and keeps only what plan use, lockouts and plan value need of each event; the turns share their repeated strings and are read into one slice that every part reads without copying. On a copy of a busy machine's store (1.3 GB of events), one upload's peak above the daemon's caches fell from 515–550 MB to 335–380 MB, for the daily 14-day upload and the hourly 2-day one alike. What an upload leaves behind is unchanged and does not grow from one upload to the next. The uploaded figures are unchanged.

## 0.124.0 - 2026-11-22

### Added

- **statusline:** the line shows when a plan window runs out before its reset, on the forecast the glance shows: `wk 26% left ↻Sat · out ~Wed 15:36`, amber, or red within two hours; only the soonest. The daemon writes its forecast to `~/.tokenops/statusline.json` (0600: providers, windows, times and the rate's words, nothing else) each time it computes the glance, and the status line reads that file, never the daemon: it uses a forecast under ten minutes old for a window with the same reset, and shows nothing when the file is stale, missing or about another window, or the window lasts to its reset.

### Fixed

- **daemon:** the daemon's memory no longer grows with a month of your events. It kept every prompt event of the last month decoded in memory for the glance, about 640 bytes each, and the waste report kept every step of a fortnight's workflows, each with its own copy of the step's attributes, for two hours: on a busy machine (560,000 prompt events a month) that was about 700 MB live after the hourly team upload, 1 GB at its peak and a 1.4–1.6 GB footprint. Both now keep events packed, an event's own time and counts in a small record and what its session's turns repeat once, and build the events from it when they are read; reads that overlap share them. The plan headroom the boundary rules check every minute now reads the events one at a time from that store instead of building a month of them each minute, and the waste report no longer copies the month of turns it is handed. The heap now grows to half again the live heap before a collection, not twice it (`GOGC` 50), and the soft memory limit is twice the live heap with a 256 MiB floor instead of at least 1 GiB; `GOGC` and `GOMEMLIMIT` still override both. On a copy of that machine's store the daemon holds about 320 MB live after the team upload instead of 720 MB, peaks at 550 MB instead of 970 MB, and its footprint settles at 750–900 MB instead of 1.1–1.4 GB. The glance, spend and waste figures are unchanged.

## 0.123.0 - 2026-11-21

### Added

- **coach:** a lower default reasoning effort is suggested where your own instructions show it did as well. Within one model in one client, a lower level than the one you use most is suggested when both have 30 or more instructions, its first-try, rejected and interrupted rates are within 5 points, and an instruction costs at least 25% less; of several, the cheapest. The monthly saving is an estimate, and every suggestion says that effort is raised for harder work, so this is an observation, not an experiment. It names the setting where the client has one (Claude Code's `modelSettings.<model>.effortLevel` or `/effort`, Codex's `model_reasoning_effort`). TokenOps never writes it. It shows as a coach finding while the `models` power is not `off`, beneath the `tokenops dx` table, and in `tokenops explain effort-suggestion`. `tokenops dx` effort rows now split by client as well as model and level.
- **coach:** a change of effort level is judged on your own weeks. Per client and model, the four counted weeks before the change are compared with the first four after it: cost per instruction and the first-try, rejected and interrupted rates, each with a 95% interval. The change counts as realized when the cost fell beyond its usual week-to-week variation and no outcome rate worsened by more than 5 points. `tokenops coach` shows it with the intervals and the verdict, the coach report carries it as `effort`, and a realized saving joins the waste report's prevented figures as an estimate. A week counts with 10 or more instructions of the model. `tokenops explain effort-change`; ADR 0022.
- **spend:** Copilot CLI sessions are read from `~/.copilot/session-state` (or `$COPILOT_HOME`), as source `copilot-cli`. Tokens per model come from the session's shutdown record, so a running session shows none until it ends, and a resumed session counts only what grew since. They are priced at list rates. `tokenops dx --source copilot` reads its sessions, instructions, models, effort, tools and interrupts. The reader turns on when the directory exists (`vendor_usage.copilot_cli`). No prompt or reply text is stored. VS Code Copilot Chat is not read yet.
- **work:** a price before the work. `tokenops_prepare_work` returns a quote, and `tokenops task quote "<instruction>" --model M [--effort] [--client]` prints one: the p50 and p90 cost of a task like it, from your own instructions of the last 30 days matched on model and, where 20 or more match, effort and kind of work; the share of each plan window that cost would take; and the boundaries a p90 task would meet, with `needs_approval` when it would pass one. Approval stays advisory and goes through the boundaries flow; an agent never approves its own. `tokenops_review_work` checks the quote against the actual cost and window share and, once 10 tasks are reviewed, reports how many came in within their p90. Below 20 matching instructions there is no number, only the count. The instruction's words are classified in memory and never stored. `tokenops explain quote`.
- **team:** `pkg/teamwire` exports `AcceptableLockoutsPerMonth` and `AcceptableBlockedMinutesPerMonth`, the rate of running out the plan advice accepts, so a team server judges a plan mix as the client does.
- **team:** `teamwire.CatalogModels()` lists every model ID an upload can carry, in normal form and sorted, with `other` last, so a team server can show a model that has no spend yet.

### Fixed

- **menubar:** an upgrade no longer leaves the menu bar empty. The daemon reopened the app after refreshing it only when the app happened to be running at the moment the new daemon started; once it was not (it had exited, or macOS had not started it after a restart), every later upgrade logged `relaunched=false` and left it closed. The app now records in its preferences that it is open, and that you quit it when you use Quit, with its Launch at Login setting; an upgrade reopens it on the new version unless you quit it and Launch at Login is off. `tokenops menubar` always ends with the app open: it replaces the installed copy only when it differs, does not quit an app that is already current, waits for a quit app to exit before reopening it, and confirms the app is running after opening it (asking once more if not).

## 0.122.0 - 2026-11-17

### Added

- **plans:** `tokenops plan advise` shows two lines about you above the options. **Value** is the usage your plan covered at API list price as a multiple of what the plan cost for the same days (a floor: only usage TokenOps sees counts). **This week** projects the plan's longest window to its reset on the forecast the glance shows, at this pace or at the last hour's rate, and says when it runs out before then. `--json` and `GET /api/plans/advice` carry them as `value_multiple` and `at_reset`.
  - **plans:** a plan whose windows no meter read in the period, but whose usage can be priced, gets a fee-versus-API recommendation at `low` confidence instead of none. Tiers are not compared, since how often they would have run out is unknown.
- **team:** `pkg/teamwire` maps a plan advice row to a seat action (keep, move down, upgrade, cancel), with the plan's allowance multiple and list price from the catalog, retired plan names included. Cancel needs a material saving on the API, a limit measured below 10% used and a seat marked company-paid; otherwise the seat is kept.

- **team:** upload schema 6, seat value. `tokenops team preview` shows it and a server that accepts schema 6 gets it: the plans bound on the machine (even one never used), each plan day's plan-covered usage at API list price, every option the plan advice priced, and each plan's weekly window projected to its reset (whole points, the shortfall in 6-hour steps, the reset as a date; never a 5-hour window or a time of day). The new `team.shared_plans` setting marks a subscription you share with someone else. A server below schema 6 gets schema 5 as before. ADR 0012 has the amendment.
- **team:** upload schema 6 also splits spend by model and agent: per day, repository and provider, each model's turns, tokens and cost on each coding agent. A model is sent only as its ID in the pricing catalog TokenOps ships, normalised (`claude-opus-4-8-20261001` is sent as `claude-opus-4-8`); a fine-tune, a custom or local model, or any other model the catalog does not list is sent as `other`. The split adds up to the spend rows, which are unchanged. `pkg/teamwire` adds `ValidModel` and `CatalogModel` so a server checks the model against the same catalog. ADR 0012 has the amendment.
- **team:** schema 6's spend by model also splits by reasoning effort: each row carries the effort of the instruction its turns answered, as one of `none`, `minimal`, `low`, `medium`, `high`, `xhigh`, `max`, `other` for a client's label outside that set (never the label itself) or `unknown` when none was recorded. The rows still add up to the spend rows. A split by effort that would pass the row bound is sent with effort as `other`. `pkg/teamwire` adds `EffortLevel`, `ValidEffort` and `Efforts`. ADR 0012's amendment is extended.
- **team:** under an owner's grant, the grant holder also sees the seat recommendation and its monthly effect for each member the grant covers; the advice's wording still stays on the machine, and a seat's effect may be repriced at the organisation's contract price on the server. `pkg/teamwire` exports `LapseMinLeftPct` and `SpendDenominated(plan)` from the plan catalog so the server calls a lapse and a per-token seat as the client does. ADR 0012 is amended.
- **plans:** a plan whose tiers the catalog states no usage multiple between (Cursor, GitHub Copilot, ChatGPT Pro with no tier named) is now valued instead of skipped with a note: `tokenops plan advise` shows its plan-covered usage at the underlying models' API list price and that as a multiple of the fee, labelled an estimate, and recommends keeping it: no tier move and no cancellation. `--json` and `GET /api/plans/advice` mark it `value_only`. Under upload schema 6 such a seat carries its plan days' value and its list value like any other, and `teamwire.SeatAction` reads it as keep. Plans billed per token are still only noted.

### Fixed

- **plans:** `tokenops plan advise` prices the API option, the metered overflow options and the value multiple over the days the window readings cover, the days the tiers are replayed on. The usage was priced over the whole period but spread over the readings' days, so when the readings started later than the period and there was usage before them, those figures came out too high. Recommendations can change for you when your readings start late: the API and overflow options get cheaper, so they are recommended more often, and the value multiple drops.
- **plans:** with no window readings, `tokenops plan advise` weighs the fee against the API over the days of the period the event history covers. A period reaching back before the first stored event (`--days 60` with 28 days of events) spread the usage over days nothing was recorded on, so the API option per month came out too low and the value multiple too low with it. The history starts at the first event of any provider; when events from before the period are stored, the whole period is priced as before.

### Upgrade

- Team members' uploads use schema 6 only against a team server that advertises it. A server below schema 6 gets schema 5, without the seat value and the spend by model, agent and effort. The hosted team plane runs schema 6.

## 0.121.0 - 2026-11-16

### Added

- **spend:** `tokenops spend export --focus-version 1.5` (or `GET /api/spend/export?version=1.5`) writes FOCUS 1.5, the candidate recommendation. The default stays FOCUS 1.4 until 1.5 is ratified.
  - **tokens:** each kind of token is its own SKU (`claude-opus-5/cache-read`) with a `SkuMeter`. `SkuPriceDetails` names the model (`ModelId`, and `ModelDeveloper` where it is known) and the tokens' `TokenDirection` and `TokenCacheAction`, so a FinOps tool can group AI spend by model, direction and cache use across vendors.
  - **plans:** usage a plan covered is contracted at its list rate, as 1.5 requires when no negotiated price applies; what the plan was worth is `ListCost` against `x_EstimatedCost`. A plan's `Purchase` rows carry how its windows were used in the charge period: `x_PlanWindowName`, `x_PlanWindowCount`, `x_PlanUtilization`, `x_PlanCoverage` and `x_PlanLapsedValue`, the part of the fee that paid for window capacity that reset unused. The columns are documented under `tokenops spend export`.
  - 1.5's requester columns are not written; FOCUS 1.4 and 1.2 output is unchanged.
- **coach:** `tokenops coach accept` and `tokenops coach decline` answer the compaction-line proposal the coach makes at its ask rung: the context size past which your instructions get worse, measured from your own instructions. Accepting writes the line; declining turns it down. Lowering the coach's power from ask restores what an accepted line set. Before acceptance, and while the compaction guardrail has not graduated, the line that would be set is recorded as a shadow in the savings ledger and nothing is written.
- **compact:** Gemini CLI and Pi get a compaction line. Gemini CLI takes `model.compressionThreshold`, a fraction of its model's context window; Pi takes `compaction.modelOverrides[provider/modelId].reserveTokens`, the tokens kept free below the window. Both are sized from the context window TokenOps knows for the model and written only from the measured context line; a model it cannot size is reported as unavailable. Values you set yourself, under current or older keys, are left alone, and a revert restores each file byte for byte.
- **spend:** context windows for models outside the Claude table come from the LiteLLM catalog, which states `max_input_tokens` for Gemini CLI and Pi models. The Claude table keeps precedence, `max_tokens` is not read (LiteLLM documents it as the output limit), and a model in neither source stays unknown.
- **waste:** `spend waste`, the glance's waste line and the MCP `tokenops_waste` tool show what was prevented beside what is found. Prevented covers read-guard refusals, `fmt` compressions, model moves the holdout verified, boundary holds, loop-breaker stops and a realized compaction saving, each with its count, its basis and its dollars when they can be priced. Prevented is never added into found.
  - **plans:** a plan lockout that a pause or route avoided counts as prevented. A window counts once when, at the pace recorded before the first pause or route in it, it would have run out before its reset. It is priced in the minutes it would have stayed used up, labelled a counterfactual estimate.
- **team:** upload schema 5 carries the prevented figures per finished week: per mechanism, a count, tokens and dollars when priced, keyed by the week's Monday. A week is listed only once final, three days after it ended, and a lockout window counted on two days counts once. A lockout row also carries `blocked_minutes`, the minutes of plan window the avoided lockouts would have blocked, each window counted once in its week.

### Changed

- **plans:** ChatGPT Pro 100, 200 and 500 (`gpt-pro-5x`, `gpt-pro-20x`, `gpt-pro-500`, and `gpt-pro` for an unknown tier) have only a weekly window: OpenAI lifted their five-hour limit in Work and Codex. Their weekly allowances are 10x, 20x and 50x Plus, as OpenAI states them, so plan advice now replays Codex usage across Plus and the Pro tiers. The plans show under OpenAI's names (Pro 100, Pro 200, Pro 500); the catalog names are unchanged, so existing configs keep working. The replay leaves out Codex limits other than the default one, and with no readings it names Codex's readers instead of the Claude meter.
- **waste:** the report names three waste patterns with their fixes. Idle-gap cache rebuilds are their own class, split from cache rebuilds, and stopped turns are a new class: the instruction's turn in flight when it was stopped, priced as stopped work only when its send time is known. Each class names the setting or habit that prevents it and the fewest sessions carrying half its dollars. The oversized class is read at the context line your own context bands show, when they show quality falling past a size, and at the default otherwise. The weekly finding's action names the fix of the largest class that acts.
  - **dx:** each model and effort level shows what its instructions cost at list price, beside its first-try success, with its share of all costed instructions and the cost of one.
  - **cache:** the report, the team upload and the API share the daemon's transcript cache, so a report with nothing changed since the last one opens no transcript.
- **compact:** Claude Code and Codex compact at the developer's own measured context line when the last avoidable snapshot measured one (at least 20k tokens, and not stale), instead of the configured plan value. Values you set yourself are still left alone.
  - **compact:** a compaction setting is judged on the developer's own weeks. The daemon keeps a rollup of finished weeks (ADR 0019), and the context carried above the line and the reject rate must both fall beyond the baseline's own week-to-week movement before the setting counts as realized (ADR 0021).

### Upgrade

- Team members' uploads use schema 5 only against a team server that advertises it. A server below schema 5 gets schema 4, without the prevented keys. The hosted team plane already runs schema 5.

## 0.120.1 - 2026-11-15

### Changed

- **daemon:** more of the daemon's background work follows changes in the event store instead of the clock (ADR 0019).
  - **observed limits:** the observed plan limits follow the event store within the hour, where they could lag it by up to a day. The daemon checks hourly whether anything moved and re-reads only the hours that changed, keeping each hour's inputs in its cache directory; a change it cannot place (an edit to an event older than 45 days) reads the 90 days again. A pass with an hour of new events costs a sixth of a full read. The first pass after an upgrade reads the 90 days once.
  - **budgets:** the budget check answers every budget from the kept turns, including budgets scoped to a provider, workflow or agent, instead of summing the window from the store each minute. Budgets filtered by model still read the store.
  - **plans:** following the plan a client reports reads only what each Codex session gained since the last pass, not the five newest sessions again.
  - **storage:** an event that arrives late is merged into the kept turns instead of the month being reloaded and sorted.

### Fixed

- **storage:** an update or delete of an event older than 45 days, including a retention pass, now counts as a change to the event store. Figures reading further back than that could miss it. The store gains a migration (version 9); older releases keep working against it.

## 0.120.0 - 2026-11-14

### Changed

- **daemon:** an idle daemon does close to no work (ADR 0019). Figures derived from events used to be recomputed on a timer, whether or not anything had changed: the hourly team upload rebuilt the same days overnight for minutes at a time, and the glance and boundary figures were recomputed every 30 seconds and every minute. Each job now notes where the event store stood when it last ran and runs again only when an event was added, updated or deleted, a time its figures show passes (a window reset, an expiry, midnight), or a maximum age runs out. A plan-window reading that only repeats the previous one no longer counts as a change.
  - **team:** an hourly upload is skipped while no event changed since the last one the server accepted, for at most six hours, so what it reads outside the store (transcripts, git, a provider's cost API) still arrives. A failed or unsent upload is never skipped.
  - **storage:** the turns, prices, plan-window readings and workflow traces that the upload, the waste report and the anomaly check read are kept between reads and refreshed with only what changed. Turn these caches off with `storage.incremental_reads: false` (env `TOKENOPS_STORAGE_INCREMENTAL_READS`; the daemon reads it at start).
  - **glance and boundaries:** the glance's and the boundary figures' event-derived parts are kept until the store moves, a time they show passes, or `storage.derived_max_age` (default 5m, at most 1h; env `TOKENOPS_STORAGE_DERIVED_MAX_AGE`) runs out. Countdowns and pace in a kept glance can lag by up to that age. The glance's `computed_at` is now when its figures were computed, so the menu bar's "Updated" line shows their real age. The boundary figures file is still written every minute and gains `computed_at`; `observed_at` keeps advancing.
  - **status:** the source-freshness check re-reads only the transcript directories that changed, with a full walk every ten minutes.
  - The per-minute plan headroom no longer copies and sorts a month of events, the latest event per source is an index seek, and `verify` filters its read in SQL.
- **outcomes:** an outcome an agent records is the agent's report, not your judgement. `tokenops_outcome` over MCP asks you to confirm or correct the report; only a confirmed one is recorded as yours (`human`). Without a confirmation it is stored as `self_report`, which learning does not count as strong evidence, and it keeps no attention minutes. `tokenops outcome record` and `POST /api/outcomes` still record `human`. Each outcome names the channel it came through (`recorded_via`). Outcomes recorded over MCP before this release cannot be told apart and still count as yours.
- **coach:** a model move "holds" only when its sample could have seen a drop. A verdict used to read "holds" once eight runs a side showed no 15-point drop, though so few runs could only detect a drop of about 55 points. A move kind now holds only when the drop its sample could detect is 15 points or less; otherwise it reads "not enough evidence yet", with the runs moved and held out and the smallest drop it could detect. A retracted move needs a verdict that holds to come back. Expect most move kinds to read "not enough evidence yet" for a long time on one developer's volume (ADR 0020, proposed, describes how evidence could conclude).
- **coach:** a subagent moved off Fable is judged like the others; its move kind was empty, so it was reported as standing and never judged. Fable ranks above Opus in boundary rules, so a rule such as `model_tier > sonnet` now also covers Fable, which it let through.
- **coach:** `tokenops coach` says when autopilot has nowhere to act, why, and the command that wires the missing hooks, as the menu bar does.
- **boundaries:** a pace reason names the rate its run-out was forecast at ("at the last hour's rate" or "at this pace"), and so does the menu bar's run-out alert.

### Fixed

- **storage:** a store path holding `#`, `?` or `%` opens the file it names. The path went into SQLite's `file:` URI unescaped, so `x?y.db` and `c%41.db` failed to open and a store at `x#1.db` could share a file with another. Every reader that opens a SQLite file (the event store, opencode, Cursor, Windsurf, browser cookies, app login, harness keys) now escapes it.
- **verify:** a comparison reads every event in its period; it read at most 200,000 and kept the newest, so on a busy store the earliest attempts were compared against none of their events.
- **files:** the saved transcript cache and the readers' checkpoints clear the temp files a killed writer left behind, as every other atomic writer does.

## 0.119.1 - 2026-11-13

### Fixed

- **menu bar:** a provider reached through a router points its turns at the provider's own bill. When a router (FireRouter, for example) picked the model for each turn, the panel showed "—" for today and the last 30 days while the provider's billed spend sat right above it, and named the router as the top model. Turns the provider bills are now marked "on the bill above", the top line reads "Top route: <router>, which picks the model for each turn", and the note on unpriced turns says the provider's own bill is what they cost.

### Changed

- **boundaries:** the help, the README and the CLI reference say plainly what boundaries are: they stop mistakes and drift, not an agent that sets out to get past them. The pause point, the rules and the record of answers run as your user, so an agent with an unrestricted shell can remove the pause point or edit the files; a presence-checked approval proves who approved, not that the agent could not have gone around the rule. `approve --help` no longer says a scripted or hand-written approval "gets an agent nowhere", and names removing the pause point among the routes.

## 0.119.0 - 2026-11-12

### Changed

- **scorecard:** there is one grade, and it grades how the sessions went (ADR 0018). `dx`, `checkup` and `scorecard` each computed a grade of their own, and on the same day could say A, A and C with nothing saying how they related. The scorecard is now the one grade. It grades the session quality of your own instructions over the last seven days, from the daemon's session analysis, beside cache hits, prompts that only confirm, rejected replies, tool success, destructive commands and tokens saved. First-value time and spend attribution are reported, not graded: attribution counts a session id, which every transcript has, so as a grade it could not fail. The grade names the measure that set it, and with nothing graded measured it reads "none yet" instead of an F. The output is grouped into "Graded" and "Reported, not graded", without acronyms on the lines you meet first; the JSON keys stay and gain `sessions`, `overall_driver`, `reported` and `note`. `dx` and `checkup` no longer show a grade of their own and point to the scorecard. The letter can change at the upgrade, and a scorecard over a period other than seven days has no session grade yet and says why. The measure called "optimizer savings" is now "tokens saved": it is what the read guard, `fmt` and the router record, not proxy traffic.
- **plans:** each window has one run-out forecast. The glance's pace projected the average rate since the window opened, the coach's warning the rate of the last hour, so the glance could say "behind, lasts to reset" while the coach said the same week runs out in two days. A window's pace now uses the recent rate wherever it was measured, and the average otherwise, and every surface reads that one forecast: the glance, the cards, the menu bar, findings, prepare-work tips, session budgets, routing's price of quota, the boundaries' pressure rule and `plan_runs_out_early_min`. The hooks forecast from the last two hours of status-line readings without opening the event store. Before a tenth of a window has gone by the pace projects nothing: six minutes into a five-hour window it no longer forecast a run-out from 4% used. The pace reads plainly: "Pace: 42 pts slow · lasts to reset", "Pace: 12 pts fast · too early to tell", "· out in 2h 0m (last hour)", where "behind (-42%)" read as bad news and meant room to spare. Warnings come on any window that runs out, not only one ahead on average. A window that lasts on average but was busy in the last hour is now pressed and priced, so routing may move a subagent sooner; one ahead on average whose last hour was idle no longer is. The API gains `too_early`, `basis` and `pressure.basis`, and `tokenops explain price` describes the `recent_pace` basis.
- **status:** a source this machine no longer uses no longer turns into a critical stale-source warning. When a local reader's data cannot be read, a removed client and a dead reader look the same, so the time since its last event proves nothing; such a source now stays a warning, which says the local data could not be read and tells you to turn the reader off under `vendor_usage` if you no longer use it, or how to get the daemon running. An empty opencode store counts as a source with nothing to read. Remote pollers, readers that stopped or were refused, and sources whose data shows events the check missed still escalate as before. The daemon's freshness report gains `origin_unknown`.
- **cli:** the five commands you use every day lead. The help lists glance, spend, coach, boundaries and status under "Every day" and moves checkup, story, dx, explain and the scorecard under "Look closer"; nothing is removed or renamed. `tokenops status` prints the daemon's state in words (`daemon running, up 12h 22m, version …`, `ready yes`, or `ready no` with the blockers and next actions) instead of its probes' raw JSON; `--json` is unchanged. Bare `tokenops boundaries` shows the rules and where each stands, as `boundaries status` does. `checkup` suggests `tokenops init` only when the coach's hook is not installed, and the coach names every tip kind in words.
- **cli:** `tokenops glance`, `scorecard`, `spend units` and `spend waste` print what the daemon already holds instead of computing it again, which on a busy machine took from seconds to over a minute. With `--local`, `--db`, a scorecard override, or no daemon answering, they compute it themselves as before. The glance shows when the daemon computed it, and `glance --json` prints the daemon's payload, which includes its boundaries, budgets and the providers' costs. The scorecard's JSON now carries `degraded` and `period_days`, so an unreadable store no longer looks like a week with nothing recorded. Commands that only read open the event store read-only: they no longer create an empty store where there was none and report zero from it, but say there is no event store yet and how to start the daemon.
- **sessions:** `dx`, `story`, the `tokenops_sessions` views and `/api/sessions/*` describe your own instructions by default. Automatic reviews and subagent prompts are a different workload, often far more numerous, and pooled with yours they described neither; `--role all` pools every role as before. Interrupts are rated only over clients that record them, and compactions only over clients that record those, so a Cursor-only week no longer grades A on both. The context curve keeps each session's context apart, where a subagent started after a large main-session turn counted as running at that size, and its drift note needs at least 500 calls a side and a rise beyond chance.
- **coach:** savings and harm are concluded from a test, not a difference of means. A comparison of a handful of noisy sessions a side was reported as improved or harmed and as a measured dollar saving. A verdict now needs a 95% interval clear of zero and a material size, and a fall in success rate is harm only when it is beyond chance; the verdict carries its interval. Realized savings are labelled estimates, with the interval. Expect fewer verdicts until the ledger holds enough sessions. A tip replaced by a later one no longer counts as proved right, and the read guard's graduation bar no longer includes a precision it could not fail.
- **waste:** sessions with no commit and no recorded outcome are no longer counted as avoidable. Research, a review or a question leave the same trace, so the "abandoned" class is shown, marked as inferred, and left out of the avoidable total, its share, the headline and the choice of next guardrail.
- **coach:** autopilot says what it does to the model, every time. With `models` at autonomous it sets Claude Code's default model for new sessions a tier down while a plan runs short and moves a subagent to a cheaper model when its work fits; at the quiet verbosity autopilot sets, neither was said, and the MCP instructions told agents TokenOps never changes their model. Each change now gets a line at every verbosity, advice stays silent at quiet, and the MCP instructions say what autonomous `models` does and that a model you chose is never overridden.
- **daemon:** an upgrade keeps the saved transcript cache unless the code that reads transcripts changed, which most releases do not; until now every upgrade read two weeks of transcripts again. A running daemon also saves the cache once a day, so a crash or power cut no longer leaves only an old save. The first start after this upgrade still reads the transcripts once.
- **build:** `make verify` now needs Node and Python 3, as CI does. It checks `go.mod` and formatting instead of rewriting them, and also covers the menu bar module and the integrations (`make integrations`). A new CI job type-checks the VS Code extension and tests the Python adapters.

### Removed

- **cli:** `tokenops replay` and `tokenops eval` are gone, with the optimizer pipeline behind them (prompt compression, deduplication, retrieval pruning, context trimming, tool-output formatting and the quality gate), its eval suites and the `make eval` and `eval-gate` targets. No request ever ran through the pipeline; it was reachable only from those two hidden commands. The VS Code extension's "Open replay for workflow" command goes with them. A workflow is still walked step by step through `GET /api/workflows/{id}` and the `tokenops_records` MCP tool (view=workflow); the runaway-loop finding now points at `tokenops spend waste`; a routing rule's would-be savings show in `tokenops optimizations` once the proxy has seen matching traffic in passive mode, and can no longer be checked offline against history. The proxy's model router, `fmt` and the waste detector stay.
- **proxy:** the response cache is removed. No configuration or command ever installed it, so it did nothing in a running proxy. A client that still sends `X-Tokenops-Cache` never has the header forwarded.
- **vendor-usage:** the Claude Code stats-cache reader is retired. `~/.claude/stats-cache.json` lags by days and the transcript reader replaced it. A config that still has the `vendor_usage.claude_code` block loads; when the block is enabled the daemon logs one warning at start naming the replacement and reads nothing for it. `tokenops vendor-usage status` no longer lists the source, and events it stored keep their tag.

### Fixed

- **codex:** Codex output tokens, totals and costs are Codex's own. Codex reports a turn's reasoning tokens inside its output tokens, and TokenOps added them again, so every Codex turn that reasoned was stored with more output, a larger total and a higher cost than Codex reported. New turns are stored as Codex reports them. At the first daemon start after the upgrade, Codex turns already stored are corrected once, in the background: each kept the reasoning figure it was inflated by, so it is taken back out exactly, nothing estimated, a cost measured by its recorder stays, and each pass that corrects something is audited (`cost_correction`, target `codex`). The pass works in short batches beside the start and can take several minutes on a large store; if the daemon stops first, the next start carries on, and later starts change nothing. Past Codex spend, burn rates, forecasts and plan use drop for the corrected period. Figures already uploaded to a team server or exported are not revisited.
- **coach:** a Claude Code message counts once, and every message counts. Claude Code writes a message as one transcript line per content block, each repeating the message's usage, and the Stop hook's session spend, the DX units and context curve, the `fmt` analyser and the prompt coach's turn statistics counted every line as a turn: a message with a thinking block, text and two tool calls counted four times. The Stop hook also read only the transcript's last 256 KiB, so turns ahead of a large tool result were never counted. It now reads what the transcript gained since the last Stop, and a resumed session is not charged for the history it copied. Session spend can step down or up at the upgrade; amounts recorded before stay as recorded.
- **spend:** usage a provider's spend report records is billed, not covered by a plan. With a subscription and an API key on the same provider, the Anthropic Admin API's usage was stamped as covered by the subscription, counted against the plan's windows and left out of billed spend. Stored rows are corrected once at daemon start, so for past periods plan use drops and billed spend rises by what the report recorded.
- **plans:** `tokenops plan set --since <date>` re-marks only what the plan covers. A backdated switch re-marked every billed turn of the provider as covered and cleared its cost, including usage through a gateway, spend-report buckets and turns whose recorder stated the cost, figures that cannot be worked out again. It now follows the rule used when usage is recorded. A backdated switch to a plan outside the catalog is recorded and re-marks nothing, and says so.
- **plans:** a window that has reset since its reading is no longer shown as current. Once the reading's reset had passed, the reset was dropped and the old share kept, so a five-hour window left nearly full before a weekend still stood nearly full after it, and set overage risk, session advice, routing pressure, findings and menu bar alerts. Such a window is now marked `lapsed`, shown without its old share, and decides nothing until the next reading; the status line leaves it out.
- **plans:** a reading says how long it stands. A window from a reader that had stopped stood as current for up to two weeks, while a healthy poller for an idle account read as stopped after half an hour, because it stored a reading only when it changed. Polled readers now store an unchanged reading again every ten minutes, each reading carries how long it stands (`fresh_for_min`), and one rule decides staleness everywhere. A vendor's spend figure or prepaid balance whose reader has stopped is shown as last read, with its age, and sets no risk, block or alert (`spend_stale`, `spend_read_at`). A reading the store refused is offered again instead of being remembered as stored.
- **accounts:** a figure a vendor left out of its answer is no longer read as zero. Readers stored a missing field as 0% used, a $0.00 balance or a window at its limit; Fireworks reported a spend limit it could not read as "no limit", and a Copilot budget without an amount read as a $0 cap. A missing figure now makes no window and no limit; readers whose one figure is missing fail the poll, so the last good reading stands until it goes stale; and Fireworks says "limit not read" (`spend_limit_unknown`).
- **forecast:** the spend forecast is made from whole days. Its daily series left out days with no spend and took today, still running, as a whole day, so a steady $20 a day with $1 spent this morning forecast $5, then $2, then nothing. Days with no spend now count as zero, today is left out, and a day ahead is forecast at the mean of its weekday once two weeks of history are there, and of all days before that. A budget's breach forecast counts only what is left of today and of the window: it added a whole day for today on top of what today had spent, and a day past the window's end, so a steady $6 a day against a $10 daily budget forecast a breach once $5 was spent. Sparse, bursty spend is forecast at the mean of all days: five $100 days on five different weekdays forecast nothing on two weekdays and $25 on the rest, and now forecast about $18 every day. Per-weekday means are used only when they fit the history better, so a quiet weekend still forecasts a quiet weekend, and no forecast goes below zero. Unusual-spend detection uses the same forecast: it smoothed a trend, so after one large day a second one was not flagged.
- **boundaries:** a rule that matched keeps its verdict when its record cannot be written. Failing open was meant for a check that cannot decide, but it covered every error, so with an unwritable boundary ledger every call went ahead whatever the rule required. Now a rule that decided holds, an approval that cannot be read or spent is not an approval, and failed checks show in `tokenops boundaries status` (and on Claude Code at the call). A check that cannot decide still lets the call through.
- **boundaries:** under presence enforcement an answer's word for its channel is no longer taken as proof. An unsigned answer naming the permission prompt or the team plane was honoured; now a prompt answer counts only in an attended session, for the tool call the ask was raised on, and a team answer only on a rule routed to the team plane. A prompt approval written by an earlier version is asked again once.
- **budgets:** a budget name with surrounding spaces no longer gets past the check that leaves changing or removing a hard budget to the terminal.
- **config:** `config.yaml` is changed, not rewritten. Each writer wrote the whole file back with no lock, so a write cut off half way left it truncated, two writers at once undid each other, and keys the writing version did not know were dropped with every comment. A write now applies only what it changed to the file as it is on disk, under a lock, through a temp file and a rename; unknown keys, comments and order stay, and a conflicting change to the same key is refused. A config kept as a symlink stays one.
- **team:** an upload is sent whole or not at all. When one of its local reads failed, the upload still went out and the server replaced good days with the part that could be read. Now nothing is sent, `tokenops team status` names the part that could not be read, the next tick tries again, and `team preview --json` exits with an error instead of printing a partial upload.
- **daemon:** `tokenops daemon install`, `restart` and `uninstall` act only on their own unit. launchd and systemd keep one tokenops job per user, and a command about a unit elsewhere replaced, restarted or unloaded the daemon you were running; it now leaves that job alone and says which command removes it. The unit records which config its daemon reads: `tokenops --config FILE daemon install` starts the daemon with that file, a custom `XDG_CONFIG_HOME` is carried into the unit, and `daemon status` shows `Config:`. A config change restarts the daemon only when the daemon reads the file changed, and otherwise says the change is not live.
- **daemon:** a scorecard reads the transcripts once, keeps what it counted between scorecards (times and flags, no prompt text), and reads its events from the daemon's event cache, which now holds 36 days. Unit costs keep each repository's commits and merged pull requests until a ref or the configured user changes, and a directory that was not a repository is asked about again after ten minutes. The event cache also empties after its idle time when a slow read outlasted it.
- **units:** `tokenops spend units` and the avoidable report read every event in their period. They stopped at 50,000 without saying so, which on a busy machine dropped most plan-window readings and the oldest windows.
- **files:** temp files a killed writer left behind are cleared. The status-line hook is short-lived and gets killed, so `claude-limits.json.<n>` files piled up in `~/.tokenops`; the next write of the same file now removes leftovers older than a minute.
- **copilot:** a token GitHub refused is not sent again. The poller kept the first token it found until the daemon restarted, sending a revoked or rotated token every two minutes and missing a fresh sign-in. It now drops a refused token, picks up a new one at the next poll, and status tells you to sign in again.
- **first contact:** the README and SECURITY.md describe the current release (the latest release is the supported one), and a `go install …@latest` build reports its module version instead of `dev`. The VS Code extension reads the running daemon's address and token from its discovery file when none is configured, where every request failed out of the box. The LangChain callback sent no attribution headers at all: `tokenops-langchain` 0.2.0 hands them over with `headers()` for the model's `default_headers` or `bind(extra_headers=...)`, `new_run()` starts a fresh session, and `new_session_per_run` is deprecated.

### Security

- **opencode:** opencode's OAuth sign-in token is no longer read. The opencode 2 database query loaded it along with the `opencode-go` key, though no reader used it.

## 0.118.18 - 2026-11-10

### Fixed

- **daemon:** the daemon holds about a quarter less memory, and its garbage collector walks millions fewer objects. The glance's event cache gave each of a month's prompt events its own attribute map and strings, though a session's turns repeat the same plan and window readings: on a busy machine 350,000 events carry fewer than 70,000 different sets. Events with the same attributes now share one map and one copy of each string, taking the cache from 443 MB to 246 MB. A transcript cache restored at start shares its records' strings the same way a fresh read does, from 215 MB to 177 MB.

## 0.118.17 - 2026-11-09

### Fixed

- **mcp:** an agent's glance and plan views come from the daemon. `tokenops serve` lives as long as the MCP client that started it, through every upgrade, and computed them with that release's code: days after a fix, agents still read the figures it fixed, while the menu bar showed them right. The glance, headroom, session budget, plan advice and findings now come from the daemon, which also leaves out the findings you dismissed; with no daemon answering, `serve` computes them as before. Sessions started before this release pick it up when their MCP client restarts the server.

## 0.118.16 - 2026-11-09

### Fixed

- **team:** a plan day no longer counts hours blocked after a reset credit opened a fresh window. A lockout ran from the moment a window ran out to the reset it named, but Codex grants credits that open the next window early; the plan days a team saw marked whole days blocked while the operator worked on the new window. A lockout now ends when the next window of that limit has room. The next full upload corrects the days the server holds.
- **claude.ai meter:** a browser session that does not decrypt is no longer reported as no session at all. The meter logged that the browser had no claude.ai cookie while it held a fresh one, and its advice, to open claude.ai again, could not help; the log now names the cookie and why it could not be read.

## 0.118.15 - 2026-11-09

### Fixed

- **daemon:** the glance's event cache holds a month of prompt events in less memory, so the daemon's garbage collector has less to do. It now leaves out nine attributes no reader of the cache asks for (per-turn token splits and record bookkeeping, kept in the payload or never read back); the store keeps them all. A Codex turn's attributes take 696 bytes instead of 1,272, about 160 MB less on a busy machine.

## 0.118.14 - 2026-11-09

### Fixed

- **daemon:** the glance no longer reads a week of events from the store every minute to count them by source. Grouping the week's rows looked up every row for its source, about a second on a busy machine; the counts now come from the source index alone, in milliseconds.
- **waste:** a waste report no longer copies every turn for each of its days to size the plan windows, the largest share of what the daemon allocated during a full team upload (6 GB in ten minutes) and so of its garbage collection. Each provider's turns are kept as times and tokens with running sums, and a window's tokens are two lookups.

## 0.118.13 - 2026-11-09

### Fixed

- **daemon:** the daemon no longer re-reads the same month of events for every surface. The team upload read a month of prompt events from the store and replayed the plan advice on each upload, and the menu bar's glance, the OTel gauges, the boundary figures and the upload each kept their own copy of that advice. They now read through the glance's event cache and share one advice replay, made at most hourly; the upload sends the advice the glance shows. Each glance also parsed every plan-window reading of the last two weeks to keep the newest two per source; it now parses only those.
- **menu bar:** the 30-day spend figures, chart and top model refresh every ten minutes instead of every minute; today's figures still refresh every minute, and Refresh reads everything at once. Each minute the panel had the daemon scan every provider's 30 days three times.
- **plans:** a Codex plan whose windows come from Codex's app server is graded by it. It fell through to the MCP-ping default, so the glance called a vendor-reported weekly reading a low-quality activity proxy that cannot see Claude conversation turns.
- **status:** a client that keeps no store on this machine is no longer reported as a silent source. A missing default store was "unknown", like a mistyped configured path, so an opencode used weeks ago and since removed stayed a critical stale source and marked every spend figure untrusted. A missing default now means nothing to ingest; a missing configured path still warns.

## 0.118.12 - 2026-11-09

### Fixed

- **team:** the hourly upload no longer keeps the daemon busy four to five minutes of every hour. Each upload recomputed all fourteen covered days, though only today and yesterday still change. The first upload after a start, the first of each UTC day and the one after a failure still cover every day; the others cover the last two, which on a busy machine builds in about 20 seconds instead of two and a half minutes. The server replaces only the days an upload names, so the older ones stand. `tokenops team sync` and `team preview` still cover the whole window.
- **anomalies:** the hourly spend anomaly check no longer reads four weeks of turns and prices them again each time, about half a minute of every hour on a busy machine. Its first run of each UTC day reads the four weeks; the others keep the older days and read only yesterday and today, with the same answer.
- **daemon:** a restart no longer runs hot for several minutes. After every start, which every upgrade and login does, the first scans read two weeks of transcripts again. The transcript cache is now saved at shutdown and loaded at the next start of the same version; on a busy machine the first scan after a start takes 5 seconds instead of a minute. The saved cache holds no instruction's words, and a tool call's arguments are now kept only as a digest. An upgrade still reads the transcripts once, since a new version may read them differently.

## 0.118.11 - 2026-11-07

### Fixed

- **team:** the hourly upload reads its transcripts from the shared cache again. The session analysis's week-long scan dropped from the cache every file it skipped, among them the files from 8 to 14 days ago the upload had read, so each upload read them again: 2.5 minutes of a 10-minute upload. Files within the window the cache keeps for the upload now stay cached through the shorter scan; a warm upload reads its two weeks of transcripts in under a second.

## 0.118.10 - 2026-11-07

### Fixed

- **daemon:** the daily comparison of plan tiers no longer holds two cores for minutes. Twenty minutes after a start and once a day after that it read 90 days of prompt events into memory at once (about a million on a busy machine, each decoded with its attributes) to keep a few figures from each, and the collector ran hard until it finished. The store now hands the events over one at a time and only the window readings and request values are kept; the comparison is the same.

## 0.118.9 - 2026-11-07

### Fixed

- **daemon:** the daemon no longer holds two cores on a busy machine. It set a fixed 1 GB soft memory limit, and a month of a busy machine's events in the glance's cache (about 360,000 prompt events with their attributes) and the transcript caches grew the live heap past it, to 1.3 GB. With no headroom left the collector ran back to back, capped by Go at half the CPU: profiles of 0.118.7 and 0.118.8 spent 40–55% of the daemon's CPU collecting. The limit now follows the live heap, at half again what is live when that is more than 1 GB, and comes back down when the heap shrinks; `GOMEMLIMIT` still overrides it.
- **daemon:** the session analysis and the team upload read the transcripts through one cache. 0.118.8 gave the upload its own, so the week both read was held twice; one cache now holds the longer of the two windows once.

## 0.118.8 - 2026-11-06

### Fixed

- **daemon:** the daemon no longer holds two cores around the clock on a machine with heavy Codex use. Every five minutes the session analysis read each changed Codex rollout again from its first byte, and re-read unchanged ones whenever the rolling 7-day cut-off passed their first line, which it does on every scan: with 4 GB of rollouts in a week a run took over three minutes, so the next began soon after. Rollouts are now read from where the last scan stopped and not at all when unchanged; on that machine a rescan after the largest rollout grew took 160 ms instead of 13 seconds. The cut-off now only decides which records count, so a subagent session that started before it no longer reads as one of yours.
- **team:** uploads no longer run out of time on a busy machine. Each hourly upload read two weeks of transcripts from scratch (about 4.5 minutes in the daemon) and, with the daemon busy, ran past its 15-minute limit: one machine logged 99 failed uploads. The upload now reads through its own cache, which keeps only what it derives from each instruction (whether it continues the work in flight, and the kind of work it starts), never the words; a re-read takes under a second, and the upload is identical.
- **glance:** a card whose 30-day cost is not read in time still says what today cost. The glance reads both within 4 seconds, and when the 30 days ran out the time on a busy machine, today's figure, already read, was dropped with them; the card now shows `Today` and `30 days: not read in time`. The menu bar kept a provider's costs only when both reads succeeded, and now keeps today too.
- **glance:** the plan-use lines no longer read as the current window being used up. "Plan used, 7d: 100% of weekly" under "Weekly 6% left" was last week's peak; it now reads "Last weekly peak: 100%" (or "Avg weekly peak, 7d" when several windows ended), and "On the plan: 100% of tokens" reads "Covered by plan: all tokens". The menu bar says the same.

## 0.118.7 - 2026-11-06

### Fixed

- **daemon:** a start no longer reads every Claude Code and Codex transcript again. The transcript pollers kept how far they had read each file in memory only, so every start (an upgrade does one) parsed every transcript from the first byte: on one machine 6 GB, 283,000 events re-published and deduplicated, ~50 seconds of CPU in a terminal and several times that at the daemon's background priority, with every other start-up task waiting. They now save their positions under `~/.tokenops/cache` and resume from them; that start took 2 seconds. The positions are saved two minutes behind the reads, so what the event store may not have written yet is read again rather than skipped, and they hold no transcript text: a file is recognised by a digest of its first bytes, which the reader no longer keeps in memory either.
- **menu bar:** findings no longer take seconds per refresh, and a daemon restart (an upgrade does one) no longer leaves the panel empty for minutes. The daemon runs at background priority, which makes its computations several times slower than the same code in a terminal: the findings were computed on every request, and after a start the first glance took about two minutes. The glance and the findings are now computed together in the background, and each result is saved, so after a start the daemon answers the saved one, under the same config and less than a day old, until its first computation lands. The glance carries `computed_at`, and the menu bar's "Updated" shows that rather than when it asked. A finding you act on leaves the panel at once.
- **daemon:** the window-pressure probe behind model routing reads the glance's event cache instead of the store. It read two weeks of events from the store, every one decoded, once a minute: on a busy store a steady share of a core, more at a start.
- **daemon:** a read of events reaching further back than the glance's cache holds no longer stalls every glance behind it. The cache read the missing weeks from the store while holding its lock; it now reads them outside it, one read per event type at a time, and answers what it already holds meanwhile.

## 0.118.6 - 2026-11-05

### Fixed

- **menu bar:** the panel fills at once even on a store a month of heavy Codex use deep. 0.118.5 brought a glance there down from minutes to 15–30 seconds in a busy daemon, often still longer than the menu bar waits. The daemon now answers `/api/glance` and `/api/findings` from the last glance it computed, and computes a newer one in the background once that is 30 seconds old, so a request never waits for the computation, except the first after a start. The two routes share it, so one menu bar refresh computes the glance once instead of twice.

## 0.118.5 - 2026-11-05

### Fixed

- **menu bar:** the panel no longer stays blank on a busy store. The daemon warms its event cache so a glance answers from memory, but warmed only two weeks back while the glance's plan advice replays 30 days. The advice's first replay then read the missing weeks from the store while holding the cache, and every glance waited behind it: with a month of heavy Codex use (some 33,000 events a day) a glance took longer than the menu bar waits, so it had nothing to show. The cache now warms as far back as the whole glance reads; on that store a glance takes about 3 seconds instead of timing out.

## 0.118.4 - 2026-11-05

### Fixed

- **homebrew:** `brew upgrade` no longer leaves tokenops hanging at launch. The cask cleared the quarantine flag only after Homebrew had linked the new binaries into `bin/`, and the status line, every Claude Code and Codex hook and the daemon run tokenops constantly, so one of them usually ran the new binary while it was still quarantined. When Gatekeeper's first-launch check did not allow it (always for the ad hoc builds, and for a notarized build whenever Apple's online notarization lookup failed), it raised a "Not Opened" prompt and held every launch of that path until the prompt was answered, which nothing headless does: after 0.118.1 and 0.118.3 the status line, hooks and daemon hung until `syspolicyd` was restarted. The flag is now cleared before the binaries are linked, so a quarantined tokenops is never reachable. If an upgrade already hung for you, answer the "tokenops Not Opened" prompt if one is on screen, or run `sudo killall syspolicyd`, then `tokenops daemon restart`.

## 0.118.3 - 2026-11-04

### Fixed

- **release:** the macOS signing step accepts Apple's Developer ID intermediate already installed on the build machine. Its refusal ("already exists") stopped the 0.118.2 release before anything was published, so 0.118.2 exists only as a tag; 0.118.3 ships its changes below.

## 0.118.2 - 2026-11-04 (not published)

### Changed

- **macOS:** the release signs tokenops, tokenopsd, TokenOps.app and the presence helper with a Developer ID (Felix Johannes Geelhaar, URVCPHMPWE), with the hardened runtime, and has Apple notarize them; the app carries its ticket stapled. Until now they were ad hoc signed, and Gatekeeper could refuse an upgraded binary outright: after one `brew upgrade` the daemon and every hook hung at launch until the binary was replaced by hand. A signed binary also keeps the same identity across upgrades, so the Keychain no longer asks again after each one. The cask still clears the quarantine flag for now; that goes once a signed release has been checked to start without it.

### Security

- **python:** the LangChain integration requires `langchain-core` 0.3.81 or later; its floor of 0.3 admitted versions open to GHSA-c67j-w6g6-q2cm (serialization injection in `dumps`/`loads`).

## 0.118.1 - 2026-11-03

### Added

- **checkup:** a finding for what Claude Code loads into every turn and you never use. It reads each session's skill listing, deferred MCP tools and MCP server instructions from the transcript and joins them with the skills invoked and the MCP tools called: a plugin none of whose skills ran and whose tools were never called, a claude.ai connector or an MCP server never called, once loaded in 5 sessions or more, comes out largest first with its tokens a turn and the command that unloads it (`claude plugin disable sales@synced`, `claude mcp remove <name>`, or the connector to turn off on claude.ai). A plugin already turned off in `enabledPlugins` is left out, so acting on it clears the finding at once. Only sizes and names are kept, never the listing's text. On one operator's machine it found ten unused synced plugins and six MCP servers and connectors, 9k tokens on every turn.

### Fixed

- **coach:** the weekly waste finding no longer judges a week of work abandoned when git could not read a repository's history. A failed or timed-out `git log` (a full disk did it) read as "no commits", so every session in that repository counted as abandoned: the glance said ~94.7% of a Codex week was avoidable where the waste report, run again, found 0.8%. A repository whose history could not be read, or with no `user.email` configured, is now left unjudged and listed as "repository history unread" in `spend --by commit`; the savings ledger no longer counts it as work that did not land.
- **hooks:** tokenops' Codex hooks have a name. Codex's `/hooks` listed them as "Unnamed hook", so you could not tell whose hook you were asked to trust; each now carries a title such as "tokenops: action boundaries", which Codex also shows while it runs. Run `tokenops hooks install` again to name hooks already installed; Codex then asks you to trust them once more, since their definition changed.
- **boundaries:** `tokenops boundaries status` says "hook not trusted" for a Codex hook that is written but not yet trusted, instead of "hook not installed".

## 0.118.0 - 2026-11-03

### Added

- **team:** `tokenops team admin caps` shows the spend caps your vendors set beside the team. For Claude Enterprise, each member's spend limit: the cap and its period, where it was inherited from (set for them, a seat tier, a group or the organisation), the spend so far, and any request for a higher limit waiting for an admin, those first, then the fullest caps, marking members at 90% or more. It flags Claude members who are not in the team and team members with no Claude limit. It reads the Spend Limits API with `vendor_usage.anthropic.analytics_key`, which needs the `read:spend_limits` scope (one Enterprise key can carry it beside `read:analytics`); the key stays on the administrator's machine, members are matched by e-mail in memory, and nothing is uploaded. Requests are still answered in claude.ai. With `--github-org <org>` it also lists the organisation's Copilot budgets (on Copilot, premium requests or AI credits; for the organisation, a cost center, a repository or a user) with their spend this month and whether each stops usage or only alerts, read with `GH_TOKEN`/`GITHUB_TOKEN` or, with `--gh`, the GitHub CLI's token. OpenAI's per-seat credit limits have no API to read them.
- **boundaries:** a rule can cap subagent fan-out. `prompt_subagents` counts the subagents started since your last prompt and `session_subagents` those started in the session, each counting the one about to start, so `action: subagent_model`, `when: { prompt_subagents: "> 5" }`, `require: ask` asks before the sixth agent one prompt sends out. Both are read from the Claude Code transcript by the route-guard hook; a launch declined, stopped by Claude Code or refused by a boundary does not count, and slash commands, reminders and interrupts are not prompts. A refusal says "subagent 6 since the last prompt (> 5)". Team plane: crossings with these fields need a server on this module version.
- **boundaries, codex:** boundaries are enforced in Codex. Codex's `PreToolUse` hook can now refuse a tool call (shell, `apply_patch`, MCP and function tools), so `tokenops hooks install --boundary --client codex` writes the pause point to `~/.codex/hooks.json`, and the coach presets and `tokenops boundaries headroom-pause` install it where Codex is installed. Codex refuses but cannot ask, so a rule that asks refuses there with the `tokenops approve` command, as in opencode. The pause point reads the Codex plan, attributes the session to its working directory (`codex:<project>`), and a `claude -p` started from Codex reads the Claude plan. The loop breaker and folder rules work there; `subagent_model` rules stay advice. Codex skips a hook until you trust it in `/hooks`, so `tokenops boundaries status` reads Codex's trust for that hook from `config.toml` and reports one that is written but not trusted as not installed, with the step, never as enforced. Cursor stays advice only.
- **boundaries:** a rule can pause on the pace. `plan_runs_out_early_min` is how many minutes before its reset a plan window runs out at the pace so far, so `when: { plan_runs_out_early_min: ">= 60" }` asks once the tightest window is on course to run out an hour or more early, however much of it is left: a 5-hour window 75% used half way through holds it, while the default headroom pause at 10% left would not yet. `window` names one window. The pace is judged only after a tenth of a window has gone by (until then the rule does not hold), from Claude Code's status line or the daemon's figures, and a call that starts another agent reads that agent's pace too. A refusal says "Claude 5h runs out 1h 40m before its reset at this pace (>= 60m)". Team plane: crossings with this field need a server on this module version.
- **boundaries:** a call that starts another agent reads that agent's plan. A Claude Code session with room that ran `codex exec …` while the Codex plan was used up went ahead, because the headroom pause read only the Claude plan, so an agent could carry on by handing its work to another one. The pause point now reads which agent a shell call starts (`codex`, `gemini`, `cursor-agent`, `copilot`, by its command word, so `brew upgrade codex` or `cat codex.md` start nothing) and compares the tighter of the session's plan and that agent's, window by window; the reason names whose plan it read ("Codex plan left 4.0% <= 10% (week)"). Only the provider's name is kept, never the command. The other plan is read from the daemon's figures, so with the daemon stopped it is unknown and the call goes ahead. opencode already compared the tightest plan of every provider.

### Fixed

- **plans:** a model's own weekly limit could stand in for the account's week. Anthropic can send a model's weekly window as a top-level block (`seven_day_opus`, `seven_day_sonnet`, and on Ultra the separate Fable week) with no scope of its own, and TokenOps read each one as the plain weekly window. They then collided with the account-wide week, and whichever came first in map order became the week the glance showed and the headroom pause compared against: an Ultra account near its Fable limit could pause every session, and one near its account week could look fine. Each is now its own window, `week (Fable)`, `week (Opus)`, `week (OAuth apps)`, beside the account's `week`, and boundaries keep reading only the account's.

## 0.117.1 - 2026-11-02

### Fixed

- **team:** `tokenops team status` said "accepts upload schema 3" to a server that accepts schema 4, and gave the team totals' retention (400 days) as how long the server keeps your own rows. It now names schema 4 and its reverted commits, and, from a server that says so (team plane 0.3.1), how long your own rows are kept after their week is released beside how long the team totals are (`teamwire.Me.PersonalRetentionDays`).

## 0.117.0 - 2026-11-02

### Added

- **boundaries:** `tokenops boundaries extra` now works under `boundary_approval: presence`. The grant is signed with this Mac's presence key, one Touch ID, Apple Watch or password dialog naming what it lifts, until when and why; the signature covers the rules, start and end, granter, reason and the grant's id, and is kept with the grant. The pause point honours a grant under presence only while its signature verifies, so a hand-written or edited `extras.json` lifts nothing, and `boundaries status`, the glance and `GET /api/boundaries` (`presence`, `ignored`) say whether a grant is presence-signed or not honoured. With no enrolled key, no helper or nobody at the screen the grant is refused. Under `channel` nothing changes, and `--end` still needs no presence. See ADR 0015, *Extra allowances*.
- **read-guard:** a read-only command (`git status`, `git diff`, `ls`, `grep`, …) run again in the same directory within 10 minutes, with no edit and no other command in between, is answered by pointing to the earlier run instead of running it again. This follows the read guard's mode: observe mode records it, active mode refuses it. The hook is now installed on Bash too, and a Bash command that may change things resets the search-loop window like an edit. A change made outside the session is invisible to the hook, so the refusal says how to run it anyway. Run `tokenops init` or `tokenops hooks install --read-guard` again to add Bash; the old matcher is replaced, not left beside the new one.
- **team:** upload schema 4 adds the counterweight to the units of work: each row's commits that a revert undid within 14 days, and the value placed on them. Work that did not stand no longer reads as work done. It is sent only to a team server that reads schema 4; older servers get schema 3 as before. `tokenops team preview` shows it in the finished-work table. See ADR 0012, *Upload schema 4*.
- **fmt:** `tokenops fmt eval` publishes how fmt is judged: first what it never drops (every critical line survives at every level, or the raw output is forwarded), then evidence recall, then savings. A corpus of 64 command outputs, covering every built-in formatter and the generic scrub, has the evidence an agent needs labeled by hand (failing tests, file:line of errors, error messages, changed paths, exit status, failed resources, counts), and the command reports the share still found in the compact output at each level with the bytes and tokens saved, per formatter and overall. On it, all 157 critical items survive every level; overall recall is 100% / 97% / 94% for 0% / 50% / 59% saved (conservative / balanced / aggressive). Losing a critical item fails the command and the test suite, so `--corpus <dir>` gates your own labeled captures, and `--json` gives the data. It found the mix formatter dropping a failing ExUnit test's file:line at aggressive, now kept. Outcomes stay with `tokenops fmt experiment`.
- **plans:** limits your own windows show now feed plan advice on this machine. When the catalog-drift finding has enough evidence (the same thresholds), the measured ratio between two tiers is kept in a local overlay of observed limits, and `tokenops plan advise` and the glance's plan advice replay with it in place of the catalog's figure, naming both ("Claude Max weekly: observed 3.0x Claude Pro, catalog 5x"). `tokenops plan observed` lists it, `tokenops plan observed reset` goes back to the catalog and stops observing, `tokenops plan observed on` observes again. `checkup` and the daemon (once a day) keep it; a limit drops out once the catalog changes the figure it was observed against. The shipped catalog still changes only by pull request (ADR 0002), and the finding still asks you to open an issue.
- **boundaries:** `tokenops boundaries extra 30m` (or `--until 18:00`) grants you a temporary extra allowance: the headroom pause, or the rules named with `--rule`, neither ask nor refuse until it ends, at most 24 hours later, and then bind again on their own. `--why` is recorded on the decision with who granted it and until when, each session it lets through records that it did, and status, the glance's findings and `GET /api/boundaries` (`extras`) show it while it holds; `--end` ends it sooner. Only you grant one: no MCP tool or API route does and the command needs a terminal.
- **glance:** a banked allowance about to expire unused is a finding. Codex's app server reports the account's rate-limit reset credits; TokenOps now reads them (with each credit's expiry, asked for at most hourly and only while the account has some) and says "Codex: 1 reset credit expires in 6h 0m unused", with how much of the weekly window redeeming it would give back. It is the same finding as a weekly window about to lapse, so a week and a credit lapsing together are said once. Readers for other vendors report their own allowances in the same reading attributes; Claude, Cursor and opencode report none today. The glance's and `GET /api/plans/headroom`'s plan reports carry them as `allowances`.
- **lint-context:** `tokenops coach lint-context` finds more of what breaks the prompt cache. A `SessionStart` hook running `gh pr list`, `curl`, `wget`, `ps` or `df` is flagged like one running `date`. A `SessionStart` hook whose recorded output differs between sessions only in a JSON value's key order or spacing is named for that, with the fix to sort its keys. From the same transcripts it measures what changed mid-session, the tool or MCP server set and edits to always-loaded files (`CLAUDE.md`, `AGENTS.md`, a session's `MEMORY.md`), by the cache-read share of the turn before each change against the turn after (`mid_session_changes` in the JSON), and raises a finding only when the turn after rebuilt the cached prompt with no idle gap, model switch or compaction to explain it. Claude Code appends these changes after the prefix: on the machine this was built on none of 163 tool set changes and 18 context edits rebuilt anything. The status line's cache warning now says how much a cold cache rewrites, "cache cold in 1m (182k)", and the glance's `prompt_cache` carries it as `cached_tokens`; it never suggests `/compact`, since Claude Code compacts idle sessions itself.
- **checkup:** `tokenops checkup` notices when a vendor's limits stop matching the catalog. When you have been on two tiers of one plan family, it measures how much list value one percent of a window held on each, from the vendor's own window readings and the requests recorded up to them, and compares the ratio with the catalog's (Max five times Pro, Ultra's week ten times). A gap of 25% or more that lies outside the windows' own spread is a finding, with the windows it rests on and the next step: check the vendor's page and open an issue, since the catalog changes by pull request. Only windows spent at least 90% on one model family count, since a percent weighs models differently, and each tier needs 5 of them; with less it says nothing. It reads the event store and the plan history, so it is left out on a machine with neither.
- **units:** `tokenops spend units` says how much of the period went on work that did not stand: work on a commit a revert of yours undid within 14 days, read from the "This reverts commit <sha>" line git revert writes, and work under an execution recorded as not achieved. Each commit in `tokenops spend --by commit --json` says whether it was reverted. A revert someone else made, or one written without that line, is not seen.
- **spend:** `tokenops spend claude-code` reads Anthropic's own Claude Code analytics for your organisation: per UTC day, users, sessions, commits and pull requests Claude Code made, lines added and removed, and the share of its edits accepted. With a Claude Console admin key it reads Claude Code billed through the Console organisation, with tokens and Anthropic's estimated cost by model. With a Claude Enterprise Analytics API key (`vendor_usage.anthropic.analytics_key`, or `tokenops vendor-usage enable anthropic-analytics`) it reads the Enterprise organisation's claude.ai sign-ins. Anthropic reports both per user; TokenOps sums them and keeps no names. Also `GET /api/spend/claude-code` and the MCP tool's spend with `view: claude_code`.
- **coach:** the coach gives its tips where a choice is made, naming the one thing each is about. `tokenops_prepare_work` answers with `coach_tips`: the plan window the task may not fit, or that is nearly used or runs out at its pace, and the cheaper model the work fits. With `models` at `advise`, a subagent launch on Claude Code gets a note naming the subagent type and the model to pass the next one like it, and the per-turn model advice counts as a tip at the turn's model choice. A note never carries a permission decision or changes the call. At most `coach.tips.per_hour` decision-point tips a session an hour (6) and the same tip not again within `coach.tips.cooldown` (1h); none when inform is off or verbosity quiet. What the agent did next settles each tip, and the follow-through ledger keeps the context, without contents: the decision point and what it did instead ("read store.go again", "launched Explore on opus again"). A kind seen and ignored at least 80% of 20 or more times in 30 days is retired, and `tokenops coach` and the glance say which and why; unseen tips never count, and `tokenops coach reinstate <kind>` brings one back.
- **fmt:** fmt can now be judged on outcomes, not only bytes saved. `tokenops fmt experiment on` gives half the sessions, drawn at random from the session id, their command output raw (a percent from 0 to 50 sets another share); fmt forwards it unchanged and records what it would have saved. `tokenops fmt experiment` then compares the two arms on what the transcripts show: first-try and reworked instructions, repeated tool calls, tokens per instruction, and outcomes recorded under the session id, with counts per arm, the difference and a rough interval over sessions. It says "not enough sessions yet" until each arm has 4 sessions and 20 instructions, and a difference is a lead to check, not a finding. Off by default; agents read it with `tokenops_fmt` (view experiment) and turn it on with `tokenops_experiment` (action fmt), which asks the operator first. The session id comes from Claude Code; other clients take part when `TOKENOPS_SESSION_ID` is set.
- **boundaries:** a boundary can be limited to a project folder and a time of day. `when: { folder: "~/clients/acme" }` makes a rule apply only to sessions working in that folder or inside it (several folders separated by commas, globs as in allocation rules), and `hours: "mon-fri 09:00-18:00"` only inside those hours in this machine's time zone (windows across midnight such as `22:00-06:00`, weekdays optional, several separated by commas). A rule applies when all its conditions hold; a rule without them applies as before. `tokenops boundaries status` lists each rule's conditions and whether its hours hold now, and a refusal says which folder and time matched. The working directory is compared and never recorded. Organisation rules take both: a condition only narrows its own rule, so it never loosens a local one.
- **spend:** `tokenops spend --by subagent` splits spend between the sessions' own turns and their subagents, by subagent type, and `--by session` ranks the sessions themselves, subagents included. The MCP tool's `by` takes both too. Calls a client makes on its own behalf without writing them to its transcripts cannot be counted, and the reference says so.
- **spend:** `tokenops spend --by session` and `--by project` (and every other grouping) show each row's cache-read share: how much of its input was read from the prompt cache, cache reads over all input. A session or project that keeps rebuilding its cache stands out, and a row with no input shows `—` rather than 0%. The JSON, `GET /api/spend/top`, `GET /api/spend/tags` and the `tokenops_spend` MCP tool carry the same figure, computed once in the spend capability. Folding a group's days together also kept only the first day's cache counts; they are now summed.
- **spend:** `tokenops spend waste` says what likely broke the cache when a prompt prefix change rebuilt it: under the prompt prefix changes, `likely:` names the context lint's item (a SessionStart hook printing the date, a volatile line in CLAUDE.md or AGENTS.md) found in the prefix those sessions loaded, in your own files or the repository they ran in, with how many rebuilds it was joined to. It says "likely" because the lint reads the files as they are now and no record says which byte changed; the reference says how the join is made. The JSON, `GET /api/spend/waste` and `tokenops_spend` (`view: waste`) carry it as `likely`.
- **coach:** the coach speaks on loops. When the agent reads the same file 3 times in its last 10 tool calls, or runs the same `Grep` or `Glob` 3 times with no edit in between, the read guard adds a short note to that tool call naming the file or the search and suggesting it keep the part it needs or say what it is looking for. The note goes to the agent at the next tool call, not to a line after the turn, never refuses anything, quotes no file contents, and is given once per file or search per session. It follows `coach.powers.inform` and quiet verbosity like the coach's other tips. The read guard is now also installed on `Grep|Glob|Edit|MultiEdit|Write|NotebookEdit` in Claude Code; run `tokenops init` or `tokenops hooks install --read-guard` again to add it.
- **coach:** the coach's own subagent moves are now measured against a randomized holdout. With `coach.models: autonomous`, the same share the coach holdout sets (10% by default, `tokenops coach holdout`) of the moves it would make is held back: the subagent runs on the model the agent asked for, and the move it would have been is recorded. Each kind of move is judged against those held-back runs once 8 have settled, rather than against whatever unmoved work happened nearby, which a study of replayed coding-agent runs found cannot tell what a different model would have done. A kind that does worse than its holdout is retracted as before, and `tokenops explain moves` says which comparison each verdict rests on.
- **sessions:** `tokenops dx` counts the read-only commands an agent ran again in the same session with nothing changed since (`git status`, `git diff`, `ls`, `grep`, … with no edit or other command in between), whose answer was already in its context. A command that chains, pipes or redirects is never counted as read-only. It measures whether intercepting repeated commands, as recent research proposes, would pay before any hook does it: on the machine it was built on, 1 of 296 such commands in a week was a repeat, so no hook does.
- **coach:** the headroom note given to the agent says when a window runs out at the pace so far, not only what is left: "5h window 38% left (runs out ~13:38 at this pace, resets 14:20)". It is said again when a window starts running out before its reset. The per-turn model advice now reads the plan's pace as subagent routing does: while the Claude plan runs short, edits and deep work are advised a tier lower, and the advice names the window.
- **routing:** subagent routing and the per-turn model advice weigh plan headroom as a price of quota instead of a yes/no pressure rule (ADR 0017). Each Claude plan window gets a price λ from 0 to 1, 1 − left ÷ what the rest of the window wants at the pace so far, so it is 0 while the window lasts to its reset and rises as it would run out sooner; the highest window's price binds. An edit or deep work keeps the tier it fits only while that tier's quality gain exceeds λ × its extra plan use, else it goes a tier down: with Claude's prices an edit steps down from Opus past λ 0.2 and deep work past λ 0.4. The reason and the move's record name the price, its window, wanted against left, and why the tier up was or was not taken, and `tokenops explain price` shows it now. The randomized holdout is drawn as before, and the headroom note stays information, never a cap.
- **glance:** a weekly window that resets within a day with 40% or more of it unused is a finding: "Claude's weekly window resets in 14h with 62% unused", with the suggestion to bring forward work kept for later. Unused headroom does not carry over.
- **checkup:** `tokenops checkup` says what a Claude Code session carries before any work: the median context of each fresh session's first turn, which holds Claude Code's system prompt, the tool definitions of every MCP server and skill configured, the instruction files and the first instruction, with how many MCP servers and skills are configured. Every turn reads it again; from 40k tokens it is a notice, with what to remove. Subagents, resumed and compacted sessions are left out. On the machine it was built on, sessions started at 77k tokens with 13 MCP servers and 38 skills.

### Fixed

- **daemon:** the daemon read about a month of events every minute and threw it away, holding a 1.5–2.3 GB heap and using 100–300% CPU in bursts (#825). With a boundary rule that compares plan headroom (such as the default headroom pause), it computed the whole glance each minute, and the glance gave its month-long plan-advice replay 4 seconds. On a busy store the replay took longer, was cut off, and was not kept, so the next minute read it all again. Now the replay that does not fit the glance goes on in the background, once, and serves an hour of glances; while it refreshes the last advice is served. The minute's boundary check computes only the plan headroom it compares (32 MB a minute instead of about 200 MB). The daemon also sets a 1 GiB soft memory limit unless `GOMEMLIMIT` is set, and `TOKENOPS_PPROF_ADDR=127.0.0.1:<port>` serves Go's profiles on a loopback address for diagnosing it.
- **claude-code:** TokenOps did not read what Claude Code's subagents did. Claude Code writes each subagent's turns to its own transcript beside the session's (`<session>/subagents/agent-<id>.jsonl`), and TokenOps read only the session's, so on a machine that runs subagents a week's spend, waste and units of work left out about a quarter of its tokens (27% of them, and 35% of the output, on one machine). Subagent turns are now read, once each, as the session's, and say which subagent made them and what type it was. A session's budget counts its subagents' spend too, and `tokenops sessions` reads each subagent's work as the subagent's, apart from the operator's own instructions, as it already did for Codex. The first start after the upgrade reads the subagent transcripts already on disk, so recent weeks' figures go up.
- **read guard:** after `/compact` the read guard could refuse a re-read the agent needed. A compaction drops the files the agent read from its context, but the guard went on treating them as already read, so an unchanged file read before the compaction was refused after it, and the agent was told to use a copy it no longer had. The guard now notices a compaction in the session's transcript and forgets every read from before it. Nothing to reinstall: the Read hook already installed does it.
- **findings:** a count of one now reads in the singular: "The read guard refused 1 re-read", not "1 re-reads", and likewise for re-read files and sessions past their budget.

## 0.116.6 - 2026-11-01

### Fixed

- **findings:** the coach's findings in `tokenops glance` counted the read guard's and the session budgets' ledgers over their whole history, so a finding could say the read guard refused 259 re-reads when it had refused 3 in the last week, and disagree with the team upload, which counts the last 7 days. The findings on re-read files, refused re-reads and sessions past their budget now count the last 7 days and say so ("in the last 7 days"). The run-out score and the session budget still read the whole history.

## 0.116.5 - 2026-10-31

### Changed

- **plans:** Anthropic renamed its plans on 2026-10-30: Max 5x is now **Max** (`claude-max`) and Max 20x is now **Ultra** (`claude-ultra`), at the same prices. Ultra is not Max 20x under a new name: Anthropic gives it ten times Pro's usage per week and no 5-hour limit for verified accounts, so TokenOps now measures it against the week. `tokenops plan advise` reads each tier's windows by what Anthropic states for them, Max's 5-hour and weekly windows at five times Pro's and Ultra's week at ten. On Ultra its readings say nothing about 5-hour demand, so advice there says so and is low confidence. Preparing work on Ultra measures against the weekly window. `claude-max-5x` and `claude-max-20x` still work everywhere and mean Max and Ultra.
- **plans:** nothing to run after upgrading. Every read of the config already uses the new names, and the daemon writes them into the config file and the plan history at start; only the plan names change, and every other byte of the config, comments included, stays as you left it. Team uploads carry the new names, and an older client's old names are accepted.

## 0.116.4 - 2026-10-31

### Fixed

- **team:** the daemon's team uploads could still run out of their 5-minute deadline. macOS runs the daemon at background priority, where an upload takes about four times as long as in a terminal: about two minutes an hour on a machine with 2,300 sessions, and over four for the first upload after the daemon starts, which is the one that failed. An upload now has 15 minutes, which still stops a hung one well before the next. The first upload after a start is also faster: the repositories, the waste report and the units of work each looked up every session directory's git repository on their own, and now share one lookup, so `tokenops team preview` takes about 53 seconds instead of 83 the first time.

## 0.116.3 - 2026-10-30

### Changed

- **team:** the daemon's log line for each team upload now says how long the upload took and how long each part of it took to read (`took.total`, `took.transcripts`, `took.waste`, …), on success and on failure. An upload that runs out of its 5-minute deadline names the part that used the time.

## 0.116.2 - 2026-10-30

### Fixed

- **team:** about half of the daemon's hourly team uploads gave up at their 5-minute deadline ("context deadline exceeded"), so the team saw figures up to hours old. Each upload repeated work: it read the same weeks of turns from the event store three times, resolved every session directory with git afresh (thousands of `git` runs) for the waste report, and parsed opencode's whole 1.x history to keep two weeks of it. An upload now reads the turns once, keeps the git lookups between uploads, and asks opencode's database only for the window. On a machine with 2,300 sessions an upload's build went from about 90 seconds to about 45 when nothing else is running, with the same figures. `tokenops team preview` and the daemon's own waste report are faster too.

## 0.116.1 - 2026-10-30

### Fixed

- **budgets:** a budget on one provider's bill (`tokenops budget set … --provider`) spoke and bound in sessions that provider does not bill. With that budget spent, a Claude Code session on Anthropic was told the budget was used up and, for a hard budget, asked to continue at every tool call, though none of its turns counted toward it. The coach's budget tips and a hard budget's boundary now count only the budgets the session's turns go to. TokenOps tells who bills a Claude Code session from where Claude Code is pointed (`ANTHROPIC_BASE_URL`, or its settings) and, for an endpoint that bills by model such as Fireworks', from the session's latest model, so Claude through Fireworks counts toward Anthropic and Fireworks' own models toward Fireworks. When it cannot tell (Bedrock, Vertex, a local relay, Codex, opencode, Cursor), every budget still applies, as before.
- **team:** `tokenops team status` said the server accepts upload schema 2 when it accepts schema 3. It now names schema 3 and what it adds, and tells an owner or admin that their machine sends the vendor's daily bill when an admin key is configured. What was uploaded was right; only the message was out of date.

## 0.116.0 - 2026-10-30

### Added

- **team:** upload schema 3, for the team plane's organisation FOCUS dataset, unit economics across members and reconciliation with the vendor's bill (ADR 0016; ADR 0012, amended). Sent only to a team server that accepts it, it adds spend per day, repository and provider (no model names), the tasks, commits and merged pull requests finished per day and repository with the value placed on them, and, from an owner's or admin's machine with an admin key configured, what Anthropic's and OpenAI's cost APIs report the organisation was billed per day. The admin key never leaves that machine. `tokenops team preview` shows the new sections; `--json` prints them as sent.
- **focus:** `pkg/focus`, the client's FOCUS 1.4 writer, for programs outside this module. It adds blended rows: one provider's tokens on a day, priced at the blend of the models used, as the team plane's organisation dataset writes them.

### Fixed

- **pricing:** a model run on your own machine (Ollama, llama.cpp, LM Studio) is priced at $0 instead of unpriced, since no vendor bills it. An Ollama Cloud model (`gpt-oss:120b-cloud`, `glm-4.6:cloud`) is billed, and stays unpriced until a catalog prices it; model tiers no longer count it as a free local model.
- **cursor:** the Cursor hook's tests wrote their fixture turns to `~/.tokenops/cursor-turns`, the ledger the daemon reads as real Cursor usage, so every test run on a developer's machine added phantom `grok-4.6` turns. The tests now run in a throwaway home.

## 0.115.0 - 2026-10-29

### Added

- **sessions:** cost per task. `tokenops story --runtime`, the `tokenops_task_runtime` tool and `GET /api/story/runtime` give each inferred task what its recorded turns used and cost: turns, input, output and cache tokens, what was billed and the API-equivalent value. A turn goes to the task of its session that started last at or before it, so subagent turns count toward their task. The summaries add the median and p90 of value, billed cost and tokens per task, over the tasks that have recorded usage. A task whose session the event store has no turns for has no usage, not zero. Unit costs already gave the cost per commit, merged pull request and recorded outcome; this one needs neither a commit nor an outcome.

### Changed

- **spend:** `tokenops spend export` writes FOCUS 1.4, the current FinOps billing format, by default; `--focus-version 1.2` (or `GET /api/spend/export?version=1.2`) still writes the old file. FOCUS 1.4 requires `BilledCost` to be what the vendor invoiced and 0 on rows from anyone who issues no invoice, so a dataset merged with the vendor's own counts nothing twice. TokenOps issues no invoice, so its 1.4 rows bill 0 and carry its estimate in `x_EstimatedCost`. Each day's usage of a model is a row per kind of token (input, cache read, cache write, output) at its API list rate, which FOCUS 1.4's `SkuPriceId`, `ListUnitPrice` and `ContractedUnitPrice` need. Usage a plan covered has a contracted price of 0, so ListCost against ContractedCost is what the plan was worth. `ServiceProviderName` and `HostProviderName` replace 1.2's `ProviderName` and `PublisherName`. A FinOps tool that reads only 1.2 needs `--focus-version 1.2`.
- **otel:** the OTLP exporter follows the current OpenTelemetry GenAI conventions (`semantic-conventions-genai`). The provider is `gen_ai.provider.name`, with the convention's well-known values (`gcp.gemini`, `x_ai`); `gen_ai.system`, the key it replaced, is still written beside it so collector queries written against it keep working, and goes in a later release. Prompt-cache reads and writes are `gen_ai.usage.cache_read.input_tokens` and `gen_ai.usage.cache_write.input_tokens` (`tokenops.usage.cached_input_tokens` stays). `gen_ai.response.finish_reasons` is sent as the string array the convention defines, not a single string.

### Fixed

- **pricing:** fewer models without a price. On one machine the models with no price fell from 28 to 5 and the unpriced requests from 59,000 to 13,000, which adds their value to the API-equivalent figures.
  - An event is priced by the rate card in force on its day. A model that card did not list was unpriced, even when an earlier or later card listed it, which left older Codex and opencode models unpriced. It now takes the nearest card that lists it (ADR 0002, amended).
  - Free models are priced at $0 instead of unpriced: a model named free (`-free`, `:free`) and opencode Zen's free models such as Big Pickle, which models.dev lists at $0. A router's $0 ("auto") still means its price depends on the model it routes to, and stays unpriced.
  - A router's `:free` variant (OpenRouter, Kilo) costs nothing even when no catalog lists it.
  - GitHub Copilot's models are priced from models.dev's Copilot list, and a Copilot model that list does not carry at its vendor's list price (`claude-opus-4.6` as Anthropic's `claude-opus-4-6`).
  - A `-latest` alias is priced as the version it names (`gpt-5.2-chat-latest` as `gpt-5.2-chat`).
  - `codex-auto-review` stays unpriced: OpenAI publishes no price for the model behind Codex's auto-review.
- **pricing:** most Fireworks models had no price, so their turns showed no cost and no API equivalent. The rate card took Fireworks prices only from models.dev, which lists a few dozen; it now also reads LiteLLM's list of Fireworks' serverless catalog, about 290 models, including the `-us` and `-spot` variants at their own prices. Where both list a model, models.dev's price is used; they agreed on every model they share. The daemon picks the prices up at its next rate-card refresh, with nothing to run.

## 0.114.5 - 2026-10-29

### Fixed

- **budgets:** a monthly budget on one provider's bill counts that provider's own figure for your spend this month when it reports one (Fireworks' usage limits), instead of an estimate from the price list. The estimate leaves out every model without a list price, so a Fireworks budget could read a few dollars while the limit was already spent, and its alert never fired. Budgets narrowed by workflow, agent or tag, on tokens, or over a day or a week keep the estimate; an account-wide figure or a trailing 30 days is not taken as your month.
- **menu bar:** on pay as you go, the spend limit is titled "Monthly spend limit", not "Extra usage": it is the whole plan, not usage on top of one. A budget that is that same limit is not drawn as a second bar; its mode sits under the limit's. "On the plan" is not shown, since no plan carries the tokens.

## 0.114.4 - 2026-10-29

### Fixed

- **codex:** Codex usage that Codex had moved out of its plain files, and a second Codex limit, no longer disappear or overwrite the first. Three things in how TokenOps reads Codex's own files were out of date:
  - Codex compresses a session once it has been idle for a week, into `rollout-….jsonl.zst`, and removes the plain `.jsonl`. TokenOps read only the plain file, so those sessions were skipped without a word: their spend, their agent-DX records and their origin freshness were all missing. The compressed copies are now read, once per change, and a corrupt one is reported as a failure, not read as empty.
  - An account can hold several Codex limits, one per model family, and each reading names its own `limit_id`. TokenOps ignored it, so a second limit's 5-hour or weekly window was filed under the first's name and the newer reading replaced the older one. The session budget could also take its figure from a different limit than the one the session draws on. Each limit is now its own window, named after the limit Codex gives it (`5h (Example Model)`, or its `limit_id` when Codex sends no name), and the session budget keeps reading the default limit. An account with one limit shows exactly what it showed before.
  - Codex's home is `CODEX_HOME` when that is set, and `~/.codex` otherwise. TokenOps always used `~/.codex`, so with `CODEX_HOME` set it read the wrong sessions and config, and its hooks, setup and doctor hints pointed at the wrong place. Every reader, the origin probe and the setup hints now follow `CODEX_HOME`.
  - Not yet: compressed rollouts under `archived_sessions/` are not read. Codex compresses archived sessions too, so a compressed archived session is still skipped; that is a follow-up.
  - A token_count record in a shape TokenOps does not recognise was skipped silently. The Codex JSONL reader now reports it in its source health, so `tokenops status` says the reader is failing rather than quiet.
- **claude code:** TokenOps follows `CLAUDE_CONFIG_DIR` and managed settings. Claude Code keeps its settings, transcripts, credentials and `CLAUDE.md` under `CLAUDE_CONFIG_DIR` when it is set (default `~/.claude`), but TokenOps read `~/.claude` in about twenty places: the transcript reader, the statusline and stats readers, the hooks and statusline installers, the origin freshness probe, the instruction-file checkup and the setup hints. An operator who moved Claude Code's directory saw no sessions and wrong "not installed" answers. Every reader now resolves the directory the way Claude Code does: the environment first, then `env.CLAUDE_CONFIG_DIR` in managed settings, then in the user's `settings.json`, then `~/.claude`.
  - managed settings are read as Claude Code reads them: `managed-settings.json` and the `managed-settings.d/` drop-ins in the system directory (macOS, Linux and WSL, Windows), with the drop-ins overriding the file in alphabetical order and both overriding the user's `settings.json`. TokenOps had read only the one file on macOS and Linux, and it also read a `settings.local.json` in the user directory, which Claude Code does not read.
  - `tokenops hooks status` counts a TokenOps hook wired in managed settings. It reported "no hooks wired" for an organisation that had deployed them, and that hook runs for every session.
- **transcripts:** a Claude Code transcript that is rewritten is read again from its start. TokenOps resumed each transcript from the byte offset it had reached, and a file that was replaced by one of the same or a larger size (a transcript that was restored, moved in or rewritten under the same name) was read from that offset into the new content. Claude Code's `cleanupPeriodDays` deletes old transcripts whole; it does not rewrite them. Its first lines were skipped, or a line was cut in half. A transcript is now read from its start when its inode changes, when it is shorter than the offset, or when its first bytes change. The turns it still holds are not counted again: the event store keeps one row per turn ID.
- **synthetic:** the request quota's reset time is read whether Synthetic sends it as `renewsAt`, the spelling its docs give, or as `renewAt`, which its quota API has been seen to send. Before, a quota sent as `renewAt` showed its usage with no reset time. A quota with neither field still shows its usage, with the reset unknown.
- **attribution:** requests to Together AI's current API host, `api.together.ai`, and to the Azure AI Foundry and AI Services hosts of an Azure OpenAI resource (`*.services.ai.azure.com`, `*.cognitiveservices.azure.com`) are billed to Together AI and Azure OpenAI. The classic hosts, `api.together.xyz` and `*.openai.azure.com`, still are. The `together` proxy route now forwards to `api.together.ai`, Together's documented host, instead of `api.together.xyz`. Before, requests to the new hosts were not attributed to any provider, so their spend was not counted for it.

### Changed

- **antigravity:** an installed Antigravity whose quota cannot be read says why and what to do. When its language server refused the quota request, or did not answer, status and the glance showed only a raw HTTP error or "not listening yet", with nothing about Antigravity or the fix. The error now says Antigravity is installed but its quota cannot be read, gives the reason, and says to keep the app open and signed in. It is still reported as a failing source, never as an empty reading.
- **homebrew:** the cask's install hook moves to GoReleaser v2.19's declarative install steps. Homebrew deprecated the raw Ruby `postflight` that the cask ran, so every `brew install` and `brew upgrade` printed a deprecation warning and asked for a report to the tap. Homebrew runs the new steps in a sandbox with a fake home directory and no localhost, which the old hook never had: it cannot reach the real `~/Library` or launchd. The step still clears Gatekeeper's quarantine flag from the unpacked archive, which the cask needs because the release is not notarized. The rest of the old hook is now done by tokenops itself, and the unit is no longer re-applied on upgrade:
  - the daemon restarts onto the installed binary within about a minute of the upgrade (since 0.113.1);
  - the daemon refreshes `~/Applications/TokenOps.app` when it starts, and the copy has no quarantine flag;
  - the launchd or systemd unit is not rewritten by an upgrade. Its binary path is the stable `bin/tokenops` link, so it changes only in a release that changes the unit template. Such a release says so in its changelog, and the cask's caveats say to run `tokenops daemon install` once after it.

  The release workflows pin GoReleaser v2.19.0 (from v2.18.2).

### Security

- **dependencies:** golang.org/x/net v0.62.0, which fixes GO-2026-6860 and GO-2026-6866 (code scanning VULN-001). The affected HTML packages are not linked into the shipped binaries, so no user-visible behaviour changes.

## 0.114.3 - 2026-10-28

### Added

- **menu bar:** choose which plan the ring shows. The icon always followed the tightest window across every plan, so with Claude, Codex and another plan bound it showed whichever was busiest at the moment, and nothing kept it on the plan you watch. A plan's tab in the panel now has **Show in menu bar**, which pins the ring to that plan however tight the others are; the pinned tab says **In the menu bar · Auto**, and Auto, or **Ring: tightest plan** in the right-click menu, goes back to following the tightest plan, which stays the default. The choice is kept across launches (`ring` in the menu bar's `menubar.json`). A pinned plan with no reading right now shows the tightest plan instead, never an unknown ring, and the tooltip's first line says so. The tooltip still lists every plan's windows, and alerts still fire for every plan.

## 0.114.2 - 2026-10-28

### Fixed

- **status:** source health stays right on a busy machine. To say when each source last produced an event, the daemon grouped the whole event table, about 345,000 rows on one Mac, by an expression no index could answer. Under load that query, and the window count before it, missed the assessment's 5-second deadline, and the error was dropped. Every source then read as never having produced an event, with nothing in the window. Two wrong answers followed:
  - after a restart, `tokenops status` warned that Claude Code and Codex had never been ingested, while the store held thousands of their events, and told the operator to restart a daemon that was running;
  - a reader refused on every poll since the restart (the claude.ai usage meter, after its browser cookie expired) stayed healthy. Its refusal was dated from its last success and its last event, and both were unknown, so it had been refused for no time at all.

  A new index on the event store's source and time (built once, on the first start after upgrading) lets the lookup read only the index. A store query that misses its deadline is now reported as unknown, not as zero: no source is called never seen, and silence is not judged on counts nobody read. The daemon reuses its previous last-event answer when a lookup fails, since those times only move forward. Each reader also keeps when its current run of failures began, so a refusal that started after a restart is counted from then and turns into a warning after 15 minutes. When the stale warning cannot say when a source last produced an event, it names the window it checked instead of saying "never".

- **team:** a team plane that is free during its beta says so. The klarlabs team plane is free while it is in beta, with no trial clock and no checkout, and its server reports such an organisation as `beta`. `tokenops team status` and `tokenops team admin billing` printed no plan line for it, and `billing` still suggested `--checkout`, which the server refuses. They now say "Free during the beta: nothing is billed, and uploads are never paused for billing" and suggest no checkout. `tokenops team create` and `tokenops team` no longer promise a 14-day trial.

## 0.114.1 - 2026-10-28

### Fixed

- **daemon:** `GET /api/sources` and the daemon's status answer at once. Each request reran every store query and origin check, which took 10–15 seconds on a busy machine. `tokenops status` and the MCP status tool wait 2 seconds, so they fell back to the event counts and never saw a refused reader. The daemon now keeps the latest assessment, redoes it every 30 seconds, and never serves one older than 2 minutes: past that, the next reader gets a new one, and readers arriving meanwhile share it.
- **status:** `tokenops status` and the `tokenops_status` tool now judge every provider's reader the same way, by its health, not only by event counts. They warned only about the dozen readers turned on in the config, and only when no events arrived, so a reader whose key was refused looked the same as one with nothing new to read, and both were told to restart the daemon. Both surfaces now ask the daemon how each reader is doing:
  - a reader that is refused says so, with the vendor's reason and how to reconnect it, not a daemon restart;
  - a reader that stopped says it will not come back on its own;
  - a quiet reader with data it should have read keeps the "ingestion stale" warning;
  - a reader that polled successfully and found nothing new says nothing.

  When the daemon cannot answer, the event-count check applies as before. The daemon also stops grading always-on readers that found nothing to read with on this machine (no key, no sign-in, no installed client) as stale: they are not connected, which is no fault. Before, 93 of the 101 readers on one Mac were reported stale for this reason.
- **status:** Gemini CLI and Pi no longer warn "ingestion stale" when there is nothing to read. Only the Claude Code, Codex and opencode readers checked when their client last wrote anything, so an enabled Gemini CLI or Pi reader with no new events always warned, and the warning told the operator to restart the daemon. On a Mac that last used Gemini CLI months ago, where `~/.gemini/tmp` holds only `logs.json` and no chat recordings, `tokenops status` showed this warning on every run. Both readers now get the same check, using the reader's own file finder: Gemini CLI chat recordings under `chats/`, and Pi and OMP transcripts. A reader warns only when its client wrote data in the check window that was not ingested. A missing data directory still counts as unknown, so that case still warns.

## 0.114.0 - 2026-10-27

### Added

- **copilot:** the Copilot reader finds the Copilot CLI's sign-in, and reads GitHub AI Credits. It looked for a token only in the IDE plugins' `apps.json`/`hosts.json`, so an operator who signed in through the Copilot CLI, which now keeps its OAuth token in the macOS Keychain (service `copilot-cli`, plaintext fallback `~/.copilot/config.json`), was read as not signed in. After the IDE files it now tries the Copilot CLI's own order: `COPILOT_GITHUB_TOKEN`, `GH_TOKEN`, `GITHUB_TOKEN` (a classic `ghp_` token, which Copilot refuses, is passed over), the Keychain item read quietly (never a prompt; when macOS would ask, health says so and how to sign in instead; nothing with `keychain.disabled`), then `~/.copilot/config.json`. The GitHub CLI's token is another application's sign-in with scopes beyond Copilot, so `gh auth token` is asked only with `vendor_usage.github_copilot.use_gh_cli: true` (`tokenops vendor-usage enable github-copilot --use-gh-cli`). Since 2026-06-01 monthly Copilot plans bill in GitHub AI Credits: the month's allowance is now a vendor window, "month (AI credits)" (premium requests keep their name on annual plans), with its reset, in `plan headroom`, glance and the API, and the credits used are stored with it. The catalog gains `copilot-pro-plus` ($39, 7,000 credits), `copilot-max` ($100, 20,000) and `copilot-enterprise` ($39 a seat, 3,900); `copilot-individual` is shown as Copilot Pro (1,500).
- **brand, menu bar:** one set of design tokens for every TokenOps surface. The menu bar, the docs site and the team app each carried their own copy of the lime-and-ink palette, and the copies had drifted: the dark lime used for links and text was `#3F6B0B` in the menu bar and `#4D7C0F` on the docs site, which is 4.99:1 on white and so just short of the 5:1 the brand promises; the quietest text was `#70757F`, 4.24:1 on the menu bar panel's grey fills. `assets/brand/tokens.json` now holds the colours (light and dark), type scale and font stacks, spacing, radii, shadows and motion, and `go generate ./internal/tools/gen/designtokens` writes them as CSS custom properties (`assets/brand/tokens.css`, `--tok-` prefixed, following the system appearance or pinned with `data-theme`) and as the token table with measured contrast ratios in `assets/brand/README.md`. A test fails when a generated file is stale or a colour falls below the contrast it names. The menu bar panel reads its colours, fonts, radii, shadows and timings from the tokens; other surfaces copy `tokens.css` as it is. What changes on screen: the faintest text is `#686D77` (5.19:1 on white), hairlines are `#E4E6EA` (`#262C3C` on ink), quiet fills `#F7F8F9` (`#1B2030`), and the bar and select border on the selected lime tab are ink instead of white, which the brand never puts on lime. `#4D7C0F` stays the logo's ring on light grounds and is never text.

### Changed

- **docs:** the documentation site moves to https://team.klarlabs.de/, served from the root of the team service. It is no longer built from this repository: `web/docs` and the GitHub Pages workflow (`pages.yml`) are removed, so the site stops deploying from here. GitHub Pages stays on until the new site is live; the maintainer turns it off afterwards, and old `klarlabs-studio.github.io/tokenops/` links need a redirect then. The CLI, configuration and API reference pages stay in the repository under `docs/reference/`, where the generated provider tables and the tests that check the CLI and API docs read them. Homepage links in the README, the issue template, the goreleaser cask, the npm and Python packages, and the systemd unit point at team.klarlabs.de.

### Fixed

- **antigravity:** a versioned Gemini quota keeps its own name. Antigravity 1.4 reports Gemini 4 Argon as a quota group of its own, next to the Gemini and Claude/GPT groups, but any group whose name contained "gemini" was renamed "Gemini", so the Argon limit showed as a second, unexplained "Gemini weekly" window and the Argon limit looked missing. A Gemini group whose name has a version number now keeps it ("week (Gemini 4 Argon)"); the unversioned Gemini groups read as before.
- **jetbrains:** the JetBrains reader reads the quota that newer IDEs log. AI Assistant 262.x logs it as `Available(quota=JbaiQuota(…))` with a `JbaiQuotaRefill` refill, and Junie logs `quota_update:{…}` records once Air is installed and AI Assistant is disabled. The reader matched only the old `QuotaManager2Impl` line, so on those IDEs it fell back to the quota file, weeks old, and showed a stale percentage and reset without saying so. It now reads all three layouts, and the newest record wins. An AI Assistant disabled by Air logs an error between Junie's updates; that error is skipped rather than hiding Junie's record. A purchased top-up balance is shown as credits, not folded into the monthly percentage. When the newest record is in a layout the reader does not know, the reading uses the quota file and health says so ("using stale quota from …"), and a quota file with no figures in a shape it reads is an error, not an empty reading. The old layout still works.
- **kimi:** the Kimi Code reader reads the monthly Code share and the older response shape. It read only the ratio pools under `usages`, so an operator on the older count-based answer (`usage` and `limits[]`) saw no windows, and an answer with no window at all read as an empty success. It now reads `limit_month_code`, Kimi Code's share of the monthly pool, as a `month_code` window of 30 days, and the legacy counts: `limits[]` by their `window.duration` (a `5h` window from 300 minutes) and `usage` as the weekly quota. A ratio pool wins over a legacy window of the same name. A missing window is still absent, not an error, since newer plans have no weekly window; an answer with no window at all, an unknown time unit, or an unreadable ratio is an error that health shows, never an empty reading.
- **ollama:** Ollama Cloud's allowance and credit balance are read with an API key. The reader scraped only the settings page, which needs the browser session, so an operator who set an API key (`OLLAMA_API_KEY`) had no reading. The key is now read at `GET https://ollama.com/api/balance`: the monthly included allowance used, from `included.allowance_usd` less `included.balance_usd` (what is left of it), resetting at `included.period.until`, and the purchased credit balance, `purchased.balance_usd`, which is never part of the allowance. A zero allowance gives no percentage. The settings-page scrape stays as the other source, and each window keeps its own source tag. An answer with neither figure, or a figure that is not a dollar amount, is an error that health shows.
- **commandcode:** Command Code's usage is read with its API key. The reader took only the browser session, so an operator with `COMMAND_CODE_API_KEY` had no reading, and a key on a headless machine meant copying a cookie by hand. A key is now sent as a Bearer token to the CLI's `/alpha/billing/credits` and `/alpha/billing/subscriptions`, which answer in the shapes the session routes do, and the same parser reads both. A bare value is tried as a key first and, when refused, as the session cookie's value as before; a `Cookie` header is always a session. Both paths report the same windows, and a refused key or cookie is an authentication error that health shows.
- **plan advice:** a vendor's early reset no longer counts against the plan. A vendor sometimes resets a window before its scheduled time (OpenAI's weekly window, most often), so a lockout that ended in an early reset was charged for the time up to the scheduled reset: a plan that ran out for an hour and was reset early after it was charged for the rest of the week. The lockout now ends at the early reset (the first reading after it, so a bound up to one reading interval), and the summary says so when the top tier stays: "Pro is the top tier; it ran out twice, but OpenAI reset the weekly window early both times, so about 3.0h were lost. No larger plan to move to, so it stays." Upgrades still go only to a larger allowance. A top tier that runs out too often with nothing larger to move to now gets that summary too, instead of "fits". The early resets come from the same detection the glance uses, read over the advice period and passed to the replay as plain data.
- **opencode:** opencode 2 sign-in is found. opencode 2 keeps its credentials in `opencode.db` (the active `credential` row of each `opencode-go` and `opencode` integration), not in `auth.json`, so an operator signed in through opencode 2 was read as not signed in for opencode Go, and a plain opencode login was never seen. The keys are read from the database read-only, as the opencode reader opens it, honouring `OPENCODE_DB` and `XDG_DATA_HOME`. An opencode-go key counts as a key; a plain opencode login counts only as an OAuth login, and only until its token expires (a token is never refreshed). `auth.json` remains the fallback for any provider the database does not name. Credential values are never written to a log or an error.
- **fireworks:** your own Fireworks spend is found without `--user-id`, and an account-wide figure says why. Nexus CLI 0.10 keeps no `minted-key.json` and no `ssoAccountId`, so no file named your user: the reader quietly fell back to the whole account's month spend, and nothing said it had. When no file names your user, TokenOps now finds it by email: `--email` (`tokenops vendor-usage enable fireworks --email <you>`, `vendor_usage.fireworks.email`), else whom `nexus status --json` names (a user it names is used as is), else the email in Nexus CLI's files, read only from email fields in `~/.nexus` (then `~/.fireconnect`) — never from key fields. TokenOps never runs `nexus login`. It looks that email up among the account's members (one member, not a service account, or none) and keeps the user in the daemon's memory for a day or until the key changes; your config is not touched, and `--user-id` still wins. When your own figure is still not read (no user found, the lookup or your own read failed with its status, a user you set that the account does not have, an account that is not your key's, or you have no cap), the account's figure says why: the glance card's footer ("account-wide: your user wasn't found — set it with `tokenops vendor-usage enable fireworks --user-id <id>`"), `tokenops vendor-usage status` and `spend_scope_reason` in the API and MCP glance. A member blocked by their cap is shown as blocked: the card says "Blocked until 1 Nov" (local date) and the glance carries `limit_reached` and `blocked_until`. An `exceededUntil` in the past, a null one, or one not enforced no longer reads as blocked, and a null cap is no cap rather than a $0 one.
- **copilot:** an organisation seat no longer reads as unlimited headroom, and one Copilot bucket no longer stands for another. A poll stores one snapshot per bucket at the same moment, and the monthly reading took whichever came first: an unlimited chat bucket at "100% remaining" could stand for a nearly spent premium allowance, and an organisation seat, which reports every bucket unlimited with no personal allowance, showed 0% used and low risk. The monthly reading now takes the busiest bucket with an allowance of its own from the newest poll; a seat with none says the vendor reports no personal allowance, that its limit is the organisation's budget (not reported to members), and the AI credits used this cycle or that none were reported, with the risk unknown. A user record with no buckets, or a capped bucket that reports no share used, is now a failed poll with that reason instead of a successful empty one. The reader also no longer stops for good when no token is found at start: the daemon does not restart readers, so a sign-in made later went unread until a restart, and nothing said why; it now looks again each poll and health names the reason.
- **gemini:** Gemini CLI is described as what it now serves, and a Google AI Pro binding points at Antigravity. Since 2026-06-18 Gemini CLI serves only Gemini Code Assist Standard and Enterprise licences and paid API keys; Google AI Pro, Ultra and the free individual tier moved to Antigravity CLI. TokenOps still presented the Gemini CLI reader as the way to see a Gemini subscription, so an operator on Google AI Pro switched on a reader with nothing new to read, and the plan was still called Google One AI Premium, a name Google retired. The plan is now `gemini-ai-pro`, shown as Google AI Pro; `gemini-ai-premium` keeps working as an alias. With it bound, the Gemini CLI row of `tokenops vendor-usage status` (and the data-sources view over MCP) says Gemini CLI stopped serving Google AI Pro on 2026-06-18 and points at the Antigravity source, with how to connect it or that it is connected. The Gemini CLI source's description and setup text name who it is for. Recordings made before the cutoff are still read.
- **plans:** plan advice no longer says "upgrade" to the plan you already have. On the top tier (Max 20x) with a lockout and nothing larger to move to, the replay recommended the same plan with metered overflow, which costs the same when no window went over its cap, and printed `upgrade` with `$0.00` saved. `tokenops team preview` and the team upload showed it as `upgrade`, recommended `claude-max-20x`. An upgrade now only goes to a larger allowance; with none, the verdict is `stay` and the summary says the plan is the top tier and the lockouts are the price of its allowance. The team wire verdicts are unchanged.
- **daemon:** `tokenops daemon install`, which the Homebrew upgrade runs, restarts the daemon once when it does not answer after starting. On an upgrade to 0.113.1 launchd refused the first start of the new binary (exit reason `OS_REASON_CODESIGNING`, "spawn failed") and the daemon stayed down until restarted by hand, while the next start of the same file worked. The upgrade hook cannot fail the upgrade, so its error went unseen. It now waits five seconds, restarts the unit and checks again, and reports an error only when the retry does not come up either.
- **z.ai, Zhipu AI:** the z.ai reader reads the GLM Coding Plans sold since 2026-07-30. Those plans report their 5-hour and weekly windows as `CREDIT_LIMIT` rows where older plans say `TOKENS_LIMIT`, and the reader kept only `TOKENS_LIMIT`, so on a newer plan `tokenops vendor-usage status` reported z.ai as read with no windows and no headroom was shown. Both row types are now read the same way (a row without a percentage is read from its credits spent and allowance), and an answer with no window TokenOps can read is an error naming the row types it held, never an empty reading. Zhipu AI, z.ai's mainland-China platform, serves the same quota endpoint on `open.bigmodel.cn`, so it has a reader too (`zhipuai-account`), with its own keys.
- **cursor:** the Cursor reader reads the plans Cursor sells now. It read only `/api/usage?user=`, the request counts of the plans Cursor retired, which for every current plan answers with no allowance; `tokenops vendor-usage status` showed Cursor as read while headroom had no real figure (a row without an allowance was stored as a share of -1%), and the catalog offered "Cursor Pro" and "Cursor Business" at 500 requests a month. It now reads `/api/usage-summary` first: the share of the billing cycle's included usage (the plan's own percentage, else its cents, else a team member's cap or the team's pool), resetting when the cycle ends. For the plans sold today, which share a weekly pool across Cursor and Grok and for which usage-summary keeps reporting a stale monthly figure, it reads the pool from `/api/dashboard/get-sand-usage-status` and shows it as a weekly window. The request counts are read only when usage-summary is unavailable, and only an answer with a request allowance counts; any other answer is an error with its reason, never an empty reading. The catalog has Cursor Plus, Premium, Super, Ultra and Teams; `cursor-pro` and `cursor-business` remain, as the legacy plans they are, without the retired request cap.

## 0.113.1 - 2026-10-27

### Changed

- **daemon, menu bar:** an upgrade restarts the daemon and refreshes the menu bar app itself, instead of relying on the Homebrew upgrade hook. Until now the hook was the only thing that moved a running daemon onto a new binary: a daemon started before an upgrade kept running the old code until the hook re-applied its unit, and a daemon installed without the hook kept it until restarted by hand. The daemon now checks every 30 seconds whether its binary has been replaced. A supervised daemon (launchd or systemd) that sees a replacement on two checks in a row stops cleanly and the supervisor starts the installed version, so the switch lands within about a minute of the upgrade. A foreground `tokenops start` logs one warning and keeps running. When the daemon starts, an installed menu bar app that differs from the one shipped with this version is replaced with it, and reopened only if it was open; an app that was never installed is left alone. This prepares moving off Homebrew's deprecated `postflight` cask hook, which Homebrew is replacing with declarative steps that cannot restart services.

## 0.113.0 - 2026-10-27

### Added

- **boundaries:** a loop breaker. An agent stuck in a loop (the same test run again and again, or the same few calls in the same order with nothing changing) went on spending until someone looked, and TokenOps only named it afterwards, as retry-loop waste in the weekly report. A new condition, `loop_calls`, counts the session's latest tool calls that went round a loop with no file changed: the same call (the same tool with the same input) repeated, or the same cycle of two or three calls at least three times. An edit or write not seen before is progress and starts the count again. `tokenops init` writes a `loop-breaker` rule (`loop_calls: ">= 4"`, `require: ask`) on a new config, in shadow: it records each session it would have paused and binds nothing; `tokenops boundaries loop-breaker` adds it to an older config. The findings say "The loop breaker would have paused 2 sessions this week" with the same *Promote* action as the headroom pause; promoted, the next call in a loop asks at Claude Code's prompt or, unattended, is refused with what repeated and a nudge to change approach or ask the user. The pause point now reads each call's tool input, only to hash it: it keeps the tool's name and the hash (the newest 64 calls per session, under `~/.tokenops/boundaries/calls/`, removed once a session has been idle for a day), never the input. It works in Claude Code only, whose hook sends the input; `tokenops boundaries status` shows the rule as not evaluated in opencode, Codex and Cursor. Edits made through a shell are not seen as progress, and polling the same command looks like a loop, which is why it starts in shadow.
- **coach:** `tokenops coach lint-context` finds what in every session's context changes between sessions and so breaks the prompt cache. A provider caches a prompt up to the first byte that differs from an earlier one, so a SessionStart hook that prints the date, or a "Last updated" line near the top of CLAUDE.md, made every session rebuild the cache from that point, and nothing said so. The lint reads Claude Code's CLAUDE.md files and their `@imports` (one level), the SessionStart and UserPromptSubmit hooks in its settings (their command text: hooks are never run), the hook output recent transcripts recorded, and the AGENTS.md files Codex and opencode load. Each finding names its file and line or hook, the matched token only, why it breaks the cache and the fix ("drop it from SessionStart; let the agent run `date` when it needs it"). A hook that puts something new in every session is high; a per-turn hook's output or a line a tool rewrites is medium; a date written in a file is low. Version numbers such as `go 1.26` or a semver are not flagged. A high item from your own files and hooks is also a coach finding in `tokenops glance`, the menu bar and `GET /api/findings`; the report is `tokenops_rules` (`view: lint_context`) over MCP and `GET /api/coach/lint-context` on the daemon. TokenOps' own server instructions and tool descriptions carry nothing volatile, and a test keeps it so.
- **waste, findings:** cache rebuilds say why they happened. The waste report counted "cache-miss rebuilds" as one figure, so it said what a rebuilt prompt cache cost but not what to change. Each rebuild is now classified from token counts, times and model IDs only: a *model switch* (a cache belongs to one model), an *idle gap past the cache lifetime*, measured to when the request went out so a long generation does not count as idle (an hour when the session wrote its cache with the extended lifetime, five minutes otherwise), a *prompt prefix change* after cache hits (a timestamp, the tool set, edited instructions), or *unexplained* when the turn before had no hits. `tokenops spend waste` lists each cause under the class with its tokens, dollars and window share, which add up to the class; `causes` carries them on `--json`, the MCP tools and the API. The week's finding names the top one: "Most cache rebuilds came after idle gaps over 5 minutes." A rebuild on a model switch was left out before and now counts; a compaction's new cache is by design and still does not. A change to the tool or MCP set is not told apart from other prefix changes: Claude Code's transcript records tools it appends after the prefix, not changes to the tool list the prefix starts with. Codex sessions record cached reads but no cache writes, so their misses are not counted
- **status line, glance, coach:** a warning before the prompt cache goes cold. A prompt sent after the cache expired writes the whole context to it again, and nothing said when that would happen. The status line now shows "cache cold in 1m" when under two minutes are left and "cache cold" once the cache has expired, in place of the hit ratio; the rest of the time it is unchanged. It reads the end of the transcript Claude Code hands it for when the last request went out and which lifetime the session's cache has, timestamps and token counts only. `GET /api/glance`, `GET /api/coach` and the glance MCP tool carry `prompt_cache` for the Claude Code session that ran last: when its last request went out, the lifetime, when it expires, the seconds left and `warm`, `expiring` or `cold`, until an hour after it went cold. The menu bar does not show it yet: it refreshes once a minute and has no place for one session's countdown
- **work:** `tokenops_prepare_work` shows how widely tasks of the same kind vary. It gave one range, the middle half of past runs ("typically 15–25% of your 5h window"), and runs of the same task can differ by an order of magnitude, so the range hid the tail a plan has to leave room for. `window_share.spread` now carries the median and the 90th percentile of the same measured runs with their count, and the summary reads "typically 15–25% of your 5h window (p50 20%, p90 28%, n=5)". With fewer than five runs the spread says so (`status: too_few_samples`) and names what the answer falls back to (`fallback: interquartile_estimate`, or `none`). It is read only from measured outcomes, never from an agent's own guess. Existing fields are unchanged.
- **coach, hooks:** the agent sees how much of the plan is left. An agent budgets only what it can see, and nothing put the plan's headroom in front of it. With the route-guard hook installed, the prompt hook now adds one line, "Plan headroom: 5h window 38% left (resets 14:20), week 61% left.", naming only the binding window and another within 25 points of it. It is said at a session's first prompt and again only when a window crosses 50, 25 or 10% left. It travels in `UserPromptSubmit`'s `additionalContext`, after the cached part of the conversation, never in `CLAUDE.md`, `AGENTS.md` or a session-start block, so it never invalidates the prompt cache. On by default; `tokenops coach headroom-note off` (or `coach.headroom_note: false`, or `headroom_note` on the `tokenops_coach` MCP tool) turns it off, as does the inform power being off.

### Fixed

- **hooks:** route-guard's per-session state no longer piles up. `~/.tokenops/route-guard` kept a `session-<id>.json` for every session ever run (and now a `headroom-<id>.json`), and nothing removed them, so the directory held hundreds of files for sessions long over. A file not written for a day is now removed, checked at most once an hour after the guard writes; anything else in the directory is left alone. A session resumed after a day may hear a model case or the headroom note once more.

## 0.112.1 - 2026-10-26

### Fixed

- **fireworks:** the Fireworks reader works with Nexus CLI, the new name of FireConnect. Nexus CLI 0.10.0 moved its files from `~/.fireconnect` to `~/.nexus` and no longer gives Claude Code an `apiKeyHelper`: it puts the Fireworks key in an `X-Fireworks-Api-Key` line of `ANTHROPIC_CUSTOM_HEADERS`. TokenOps looked only for the old helper and the old directory, so on a machine set up with Nexus CLI it found no key from Claude Code and no user, and a company account showed the whole account's spend, or nothing, instead of your own spend against your per-user cap. The key is now read from that header (and `nexus key export` is recognised as the helper), your user and account from `~/.nexus` before `~/.fireconnect`, and Nexus CLI's status line and settings backup are recognised like FireConnect's. Fireworks has no call that names a key's user, so where no file names yours, `tokenops vendor-usage enable fireworks --user-id <id>` sets it (`vendor_usage.fireworks.user_id`).

## 0.112.0 - 2026-10-26

### Changed

- **findings, glance, menu bar:** the week's waste leads with the share of your plan it took, not with API-price dollars. On a flat-rate plan the finding read "Last 7 days: ~$364 avoidable (9.2% of a weekly window), $0.00 realized": dollars nobody paid, beside a zero that read as something broken. It now reads "Last 7 days: ~9.2% of a weekly window avoidable", with each class as its share of the same window ("cache-miss rebuilds 6.4% · over-tiered model 2.2% · …"). Dollars lead only where a provider billed per use (an API key, pay as you go), or follow the plan's share ("…, plus $4.10 billed per use"); with neither reading, they say they are API prices. What the guardrails saved is said in words ("Guardrails already saved ~$41.20 at API prices") and left out while it is nothing. The waste report gains `billed_usd` on the total and on each class: usage stored with a cost, or without one on a provider no plan's windows cover. `tokenops glance`, the MCP tools, `GET /api/findings` and the menu bar share the finding
- **menu bar:** the coach's findings are sorted by where they belong. A warning about a plan window was listed with everything else at the bottom of the panel; it now sits under that window's bar in the plan's tab, and the tab carries a ▲. Findings that need attention or are worth a look stay open and are what the heading counts; information folds behind "N more", closed by default and remembered. Quota findings name their `provider` and `window` on `GET /api/findings` for this
- **plans, menu bar, CLI:** a Codex window that has not started yet reads "starts at your next request" instead of a countdown. Codex reports it at 0% with a reset a full week away from each reading, so the countdown ran forever ("resets in 6d 23h", then 6d 22h). A window is marked not started only when two consecutive readings show 0% with a reset a full window's length from each, and the reset moves between them; the API carries `not_started: true` and no `resets_at` or `resets_in`, and the window has no pace.

### Added

- **coach, menu bar:** what the coach did. `GET /api/coach` (and `tokenops coach --json`) carries `activity` for today and the last 7 days: subagents moved to a cheaper model, new sessions started on one, and re-reads the read guard refused, from the coach's own ledgers, with a one-line summary that is empty when it did nothing. The panel's Coach section opens with it ("Today: moved 3 subagents to a cheaper model · refused 41 re-reads", or the last week's when nothing happened today). The report also lists each preset with what it does, and the panel says that under the preset menu, which offered four names with no explanation
- **plans, glance:** a window that resets early is reported. A vendor can reset a window before the time it had given (a reset on its own side), and the glance went from mostly used to nearly full with no explanation, so it looked like a bug. TokenOps now finds the early reset from the readings it already keeps: a window used by at least 20% whose next reading shows at most 5% and a new reset, with the old reset still more than an hour away when that reading was taken. A normal reset, a usage figure that falls without a reset, a window whose length changed, and a plan switch between the readings (from the plan history, or a change of the plan the vendor reports) are not early resets. Each one is an info finding for a day, *Codex's weekly window reset 5d 12h early*, with the before and after readings and the time the reset fell between. The glance carries `early_resets` on the API and shows the finding in the CLI and the menu bar.

## 0.111.0 - 2026-10-26

### Added

- **menu bar, findings:** the coach's findings can be acted on and hidden from the panel. Every fix a finding suggested was a CLI command in its text (`tokenops boundaries promote headroom-pause`, `tokenops coach tip ack`), which cannot be run from a menu bar, and nothing could be dismissed, so the same list showed at every glance. Each finding now has a stable `key` (its kind and subject, such as `quota:openai:week`, never a figure that changes) and, where the CLI has an operation for it, `actions` from a closed list: `boundary.promote` on the headroom pause in shadow, `tip.ack`, `tip.expected` and `tip.snooze` on unusual spend and on tips that waited. The panel shows them as buttons; promote and expected first open a row inside the finding saying what will change and how to undo it, worded from the rule's own condition rather than an assumed 10%. `POST /api/findings/act` runs an action only while the finding still offers it (409 otherwise), through the same code as the CLI, and audits it; nothing on the API demotes a boundary. *Hide…* hides a finding for a day or a week (`POST /api/findings/dismiss`, kept in `~/.tokenops/findings-dismissed.json`), and it shows again early if it becomes more urgent than when it was hidden; "2 hidden · Show" brings them back. `GET /api/findings` leaves hidden findings out and counts them in `hidden`; `tokenops glance --findings` and the MCP tools still list every finding, and the CLI says how many the menu bar hides.

## 0.110.2 - 2026-10-25

### Changed

- **menu bar:** the panel is plain white in light mode and plain ink in dark mode, without the tinted gradient and the lime glow. Lime stays the accent; text and bars on white keep the dark lime that reads at AA contrast.

## 0.110.1 - 2026-10-25

### Fixed

- **sessions, daemon:** the daemon's session analysis is stored again. The context curve reports a band once a tool call ran in it, even when no instruction started there (one long instruction whose context climbs past a band edge), and that band's rejection rate divided 0 by 0. encoding/json refuses the resulting NaN, so every run since such a week logged `session analysis not stored err="json: unsupported value: NaN"` and kept nothing: the glance said "sessions read 15h ago" and kept saying it, and the coach, `tokenops dx` and move verification read an analysis that only grew older. A band with no instructions now reports a rejection rate of 0 with `prompts: 0` saying why, as the rework rate does with `total_edits`. And one figure can no longer cost the whole analysis: a figure that is not a number is stored as 0 and the daemon warns naming it (`fields=[context_curve[4].reject_rate_pct]`), instead of dropping every other figure beside it.

### Changed

- **brand, menu bar:** the accent is electric lime on ink, in place of cobalt, everywhere: the logo, app icons, favicon and link preview (redrawn by `assets/brand/make.py`), the menu bar panel, the status line and `tokenops` cards, and the docs site. Lime is the accent on dark; on light grounds the ring, links and thin strokes use a dark lime that keeps 5:1 contrast on white, and lime fills carry ink text (white on lime is 1.3:1 and is never used). The amber token and the status colours are unchanged
- **menu bar:** the tray icon is a fuel gauge. It was two rings of the busiest plan's week and session, which read as progress rather than as what is left. It is now the headroom ring with a tank that is full at 100% left and drains in eight steps with the tightest plan window; empty means used up and nothing else (any headroom left shows at least one step), and a stale or unreadable reading draws the ring with a centre dot, never a full or empty tank. Still a template image, so macOS tints it for light and dark menu bars

## 0.110.0 - 2026-10-25

### Added

- **coach, models:** new Claude Code sessions start a tier down while the plan runs short. A hook cannot change a running session's model, so a week running 28 points ahead of pace kept every new session on Opus until it ran out. With `models: autonomous` and the plan pressed (the rule below), the Stop hook now sets the `model` key of `~/.claude/settings.json` one tier down (Opus to Sonnet, never below Sonnet, never to a model the policy rules out), records the move with the pressure as its evidence, and says so with `/model sonnet` for the session already running. It removes the key once a fresh reading finds the plan back on pace, once the pressed window resets, or at the next turn end after `models` is lowered. A model you set yourself, or changed after the coach set it, is never touched; there, and at `ask` or `advise`, the coach advises `/model sonnet` once per pressed window
- **coach, models:** autonomous model moves are verified, and retracted on their own when quality drops. The coach moved subagents to a cheaper model and lowered the default model for new sessions, but nothing checked what that did to the work: a move that made subagents fail or get redone kept being made until you noticed and lowered `models` yourself. The Stop hook now records each subagent's outcome (its call failed, the agent re-ran the same work within 30 minutes, the parent then edited a file the subagent named, the turn was interrupted, or the next instruction rejected it) and each session's agent DX on its first 20 instructions, and compares moved work with like work that was not moved: same task kind, same project, the model it was moved from, within 7 days. With at least 8 runs a side (4 sessions and 20 instructions for the default model), a move kind that does 15 points or more worse at 95% confidence is retracted: the coach stops making it, and stops proposing it at `ask`, for that kind of work only; a default model it set is removed at once and the move is recorded as undone with the reason. You are told once. `tokenops explain moves` shows per move kind the moves made, the outcomes judged, the verdict and why, with the decision and the alternatives it weighed; `tokenops coach` and `tokenops_coach` show it too. A retracted move comes back when work of that kind run on the cheaper model since then holds quality, or with `tokenops coach reinstate <kind|all>`; evidence that ages out (28 days) never restores one. Subagent moves and approvals are now recorded with their Agent call's id so their outcome can be read back. Local files only; the Stop hook notes the session in under a millisecond and reads and judges at most every 10 minutes (about a quarter of a second for a 20 MB transcript)
- **glance:** while a plan runs short, the glance (`tokenops_glance`, `GET /api/glance`) carries a one-line `routing` hint telling the agent why and to pass a cheaper `model` on subagent calls for work that fits, for harnesses where TokenOps cannot rewrite the call. Absent under no pressure

### Changed

- **coach:** the coach no longer restates Claude Code's own limit message, and says how much it says. A used-up Claude window earned a tip that repeated what Claude Code had just told you, and the run-out warning could interrupt on every 5-hour window of a day; many of them were never seen. The used-up tip on Claude Code now stands down unless another bound plan has at least a quarter of its window left, and then it names that plan (the one thing Claude Code does not say). Each stand-down is recorded as `vendor_speaks` with the surface it defers to, as the router stand-down is. The run-out warning interrupts once a day on a plan whose last week of run-out warnings was mostly unseen; the rest wait on the status line. Claude's weekly pace banner was seen only in the desktop app and is not verified in Claude Code, so it stands nothing down, and TokenOps does not record the Claude Code version, so the gate is the plan being Claude's. Codex and other harnesses are unchanged, and `verbosity verbose` turns every stand-down off. `tokenops coach stats` gains *Tip volume*: tips per day by kind over 7 days and the unseen rate. On a replayed week of two run-out windows a day, interruptions went from 28 to 7
- **route guard, models:** subagent routing now reads the plan's pressure. It placed a subagent by its work alone, so implementation and debugging subagents stayed on the Opus-class tier however fast the week was running out: in a real week, with the weekly window 54% left but projected to run out about three and a half days before its reset, autopilot moved one subagent in that time. While the tightest window (5-hour or weekly) is on course to run out at least a tenth of its length before its reset (judged once a tenth of it has gone by), or is down to 25% left before its pace can be judged, edit work moves one tier further down (Opus to Sonnet) and deep work from the deep tier to the default one, for `autonomous` and `ask` alike. Lookups and research never go below what they need, nothing moves up, and the model policy still decides first. The reason, the permission prompt and the verbose message say why ("Claude weekly runs out ~4d 6h before it resets at this pace (54% left); edit work moved from claude-opus-5 to claude-sonnet-5"), and the follow-through record keeps the pressure as the move's evidence. The reading comes from local files only (the status line's limits, else the daemon's figures), so the hook stays fast; with no fresh reading, routing is as before

### Fixed

- **settings, hooks:** TokenOps no longer rewrites your `settings.json` (and `opencode.json`) in alphabetical order with `&&` turned into `\u0026\u0026`. Setting or removing the default model, the compaction window, a hook or the status line decoded the whole file into a map and wrote it back, so every key moved and every `&`, `<` and `>` in a hook command was escaped; Claude Code read it the same, but a person diffing or editing the file could not. The file is now edited in place: your key order, formatting and every value TokenOps did not touch keep their exact bytes, new keys are appended, large integers survive, and the file mode is kept.

## 0.109.1 - 2026-10-25

### Fixed

- **daemon:** a restart answers its health check within moments again, however large the store, and `tokenops daemon restart` no longer calls a normal start a failure. 0.106.1 moved the start-up corrections beside the boot, but the boot still read every stored event id (so the pollers skip history they already recorded) before it opened its port, and that read now competed with the corrections, the glance's warm-up and the other start-up readers for the store's connections. On a 317k-event store on a busy machine the port opened 45 seconds after the start, once 5½ minutes after, while `daemon restart` waits 20 seconds: it reported "Daemon restarted but did not become healthy" for a daemon that was starting normally, and nothing answered in the meantime. The daemon now binds its address first, within milliseconds of reading its config: until it serves everything, `/healthz` answers 200 with `"state": "starting"`, `/readyz` 503 `starting`, `/version` the build, the API 503 `starting` with `Retry-After` instead of waiting, and a provider request waits for the proxy (up to 30 seconds) on the same connection rather than being refused. The stored-id snapshot is read beside the boot over a read-only connection of its own, so it no longer queues behind the store's other readers; pollers that replay history wait for it, so nothing already stored is re-published. Reading the ids also allocates a third less (about 130 ms of CPU for 320k ids). `daemon restart` and `daemon install` say "warming up" when the daemon answered while still starting

- **boundaries:** a plan-headroom reason now says whose plan it read: "Claude plan left 6.0% <= 10% (5h)" instead of "plan left 6.0% <= 10% (5h)". With a Claude plan and a Codex plan side by side, the old wording left the operator to guess which one had run low, and a Codex weekly window that was used up looked like the reason a Claude session would pause. A rule read against the tightest window across every plan keeps the plain wording.

## 0.109.0 - 2026-10-24

### Added

- **menu bar, boundaries:** the menu bar approves a boundary in place, with the presence dialog (ADR 0015 §3). *Approve…* opened a Terminal window running `tokenops approve <id> --confirm`, so approving from the panel meant a second window, a typed yes and then the Touch ID dialog. With a presence key enrolled, **Approve** now shows the dialog straight from the panel and answers with the signed approval; the panel's note says what happened: approved and which key signed, or why nothing was answered (the dialog was cancelled, Touch ID or the password did not match, the screen is locked, nobody could be asked, the key is from another Mac). The daemon builds what is signed, never the app: the new `POST /api/boundaries/statements` (and `POST /api/routing/statements` for a model upgrade) returns the exact statement bytes, the dialog's text naming the rule, action and session, and the unsigned proof, which the app posts back to `POST /api/boundaries/decisions` with only the helper's signature added. Both routes are behind the API token; a machine where no key can sign answers `409 presence_unavailable`. With no key enrolled, a held key, no helper inside `TokenOps.app` or an older daemon, *Approve…* opens the terminal as before. Deny stays one click and never signs. `tokenops menubar --refresh` (the Homebrew upgrade hook) stopped every process under `TokenOps.app/Contents/MacOS/`, which now includes the presence helper: an upgrade during an approval would have killed the dialog. It now stops only the app's own binary
- **boundaries:** presence-checked approval, opt-in (ADR 0015, phase 4). A process running as you could approve a boundary in your place: `script -q /dev/null tokenops approve <id>` gave the command the terminal it checks for, and an answer file written by hand was honoured, because approval rested on the channel an answer arrived on. On a Mac with a Secure Enclave, `tokenops boundaries presence enroll` now creates a key that signs only after Touch ID, a paired Apple Watch or your login password (one dialog to enrol), and `tokenops approve` and `tokenops routing decide <key> approve` show that dialog and sign the approval; a deny never asks. `tokenops boundaries presence enforce` sets `boundary_approval: presence` in config.yaml: an approval then counts only when signed with the key or given at Claude Code's own prompt (labelled harness-attested), and `presence-strict` drops the prompt too, so the pause point refuses there with the `tokenops approve` command instead of asking. With it on, an unsigned approval at the terminal is refused with the reason; a hand-written answer is not honoured, is removed and recorded on the decision as refused (`unsigned_answer_ignored`), and the agent's refusal says why; `POST /api/boundaries/decisions` and `POST /api/routing/decisions` take an approval only with a valid `presence_proof`, the router honours a model upgrade approval only when its signature verifies, and the MCP tools can no longer approve a model upgrade. A key replaced without the old key's signature holds approvals for 15 minutes and is announced; `tokenops boundaries presence rotate` moves to a new key with the old one's signature and holds nothing. With the setting on and no key enrolled, approvals are refused with the enrol command and deny still works. The dialog names the rule, the action and the session, because a paired Watch shows that text and can approve while you reach for Cancel; every signed approval is recorded with the key that signed it (`tokenops explain <id>`: "approved in person: signed with presence key pk-…"), so one you did not intend is visible. Over SSH, from a launchd job, in CI or with the screen locked, the helper refuses at once rather than waiting. Without the setting nothing changes: approvals work as before and, with a key enrolled, are signed and checked in shadow. `tokenops boundaries status`, `GET /api/boundaries`, `tokenops_boundaries` and the glance report the setting, approvals that were not honoured, and enforcement with no key. The helper, `tokenops-presence` (Swift, ad hoc signed), ships in the macOS archives beside `tokenops` and inside `TokenOps.app`; the CLI and daemon stay pure Go, and the Linux archives are unchanged. The menu bar approves inline, below
- **boundaries:** the checking half of presence-checked approval (ADR 0015, phase 3), in shadow. Approval rests on the channel an answer arrives on, and #702 documented that a process running as you can pass that check (`script -q /dev/null tokenops approve <id>`, or writing the answer file). ADR 0015 closes it with an approval signed by a Secure Enclave key that needs Touch ID or your password for every signature. This release adds the pure-Go verifier: a signed statement names the decision, rule, session, scope, a fresh challenge for that raising of the decision, a hash of the crossings you were shown, and when it was signed (`tokenops.approval/v1`, length-prefixed fields); a one-step approval is honoured for 10 minutes and spent once used, a session approval for 24 hours; a key replaced without the old key's signature holds approvals for 15 minutes and is announced, a rotation the old key signed does not. Nothing is refused and nothing enrols a key yet. Each approval the pause point honours is recorded with what the check would have said (`presence`: `signed`, `harness` for Claude Code's prompt, `team`, `unverified` with `would_refuse` and the reason, or `not_enrolled`), the decision's rationale says when enforcement would not have honoured it, and `tokenops boundaries status` (`GET /api/boundaries`, `tokenops_boundaries`) reports the machine's presence state: on every machine today, *presence approval not enrolled*, once rather than on every approval. With a key enrolled, the glance's findings count approvals that would not have been honoured and announce a replaced key. Pending decisions now carry their challenge; `DecisionEvent.approval` gains `presence`, `presence_key` and `would_refuse` (schema 1.6.1). The pause point's 5 ms budget gate now also covers a signed answer (about 0.3 ms)

### Changed

- **plans, coach, budgets:** plan windows and budgets now read one way everywhere: what is left, counting down to "used up" like a fuel gauge. The glance, the status line, the cards and the menu bar already said "% left", but other places counted up, so the same window read 30% in one place and 70% in another: `tokenops plan` ("window: 70% of the week left", was "30% of the week used"), `tokenops coach` ("Claude weekly 55% left", was a bare "45%"), the coach's run-out warning ("(40% left)", was "(60% used)"), the status line's quota tip ("Claude weekly 25% left → /compact", was "75% used"), the session budget tip, provider setup, the usage meter check and the MCP session budget (whose gauge now fills to what is left). Spend budgets lead with money: "budget team (daily): $1.80 of $10.00 left, 82% spent", on the coach's tip and the glance; a boundary on a budget gives what is left beside its own rule ("budget monthly 8.0% left (92.0% spent >= 90%)"), and the menu bar's budget meter says "$8.20 of $10.00 spent". The headroom pause is worded by its rule, `plan_left_pct <= 10`: "once the tightest plan window is down to 10% left". Only the wording changed: config keys, stored figures and the JSON, API and MCP fields (`used_pct` and the rest) are as they were

### Fixed

- **proxy:** a streaming reply to a request with a body is no longer cut after its first event. When the proxy forwarded the body itself (observer, cache and routing off, or a body over the 4 MiB capture limit), it read the body once more after its last byte to confirm the end, from another goroutine, while Go's HTTP server closes the request body as soon as the reply's first bytes go out. When the provider answered before that last read, the read failed and the proxy closed its connection to the provider: the client got one event and then `unexpected EOF`, and the daemon logged `ReverseProxy read error during body copy: ... use of closed network connection`. It happened under load. Once a request body has reached its end, the proxy now answers further reads with the end itself instead of reading the closed body

## 0.108.0 - 2026-10-24

### Added

- **boundaries:** the headroom pause is on by default. A new `tokenops init` writes a `headroom-pause` boundary: once the tightest plan window TokenOps knows is 90% used (`plan_left_pct: "<= 10"`, the 5-hour or weekly window, whichever has less left), the agent's next tool call asks first. It starts in shadow, so it asks nothing and records each session it would have paused, and init installs the pause point (the boundary hook) in Claude Code and opencode so there is something to record; before, a fresh install had no boundary and no pause point, and the pause that shipped in 0.103 did nothing until you wrote a rule yourself. `tokenops boundaries promote headroom-pause` makes it pause
- **boundaries:** the glance's findings (`tokenops glance`, `GET /api/findings`, `tokenops_findings`, the menu bar) say what the headroom pause did: "would have paused 3 sessions this week" in shadow, "paused 2 sessions this week" once promoted, and that it sees no tool calls when no agent has the pause point
- **boundaries:** `tokenops boundaries headroom-pause` adds the pause, in shadow, to a config written before init did, and installs the pause point. An existing config is never changed on its own: re-running init leaves it alone, and the findings suggest the command only when a plan is watched and no `continue` rule on `plan_left_pct` is set

### Changed

- **docs, README:** the landing page's comparison no longer says the vendors' own tools never act and offer no limits, or that only meters show plan windows: Claude Code acts on its own harness, and Claude, OpenAI and GitHub give admins limits on their own seats. The table is dated (checked 2026-10-22) and leads with what no single vendor covers: one set of headroom, budget and session-cost rules across every plan, account and harness, which account paid through a router, agent DX graded across harnesses, and a core that needs no upload at all

### Fixed

- **boundaries:** a call Claude Code stopped itself no longer counts as your approval. When a boundary asked at Claude Code's prompt, TokenOps read the asked call's result back on the next call and took anything but "The user doesn't want to proceed" as a yes. A call stopped by Claude Code's auto mode classifier, a permission rule, a plugin or a PreToolUse hook never reached the prompt, but it still counted: TokenOps recorded you as having approved at the prompt and stopped asking for the rest of the session. The same misreading counted a subagent model move as followed when Claude Code had refused the Agent call. Those stops are now read from Claude Code's own wording (checked against 2.1.307). TokenOps records Claude Code's verdict on the boundary's decision as evidence (`vendor_verdict`: the session and call, when the result was written, what stopped it) and asks at the next call. That is the first time you are asked, not the second. A refused subagent move is dropped unscored, and a person declining at a subagent's prompt now counts as a decline. A hook that refuses with its own free-text reason still reads as a call that ran and failed, because its wording cannot be told apart from one
- **MCP:** the `tokenops` command a settings confirmation shows is now exactly the change the tool applies. `tokenops_configure` (`plan` with a spend limit, window, rate factor, price, currency or `since`), `tokenops_routing set_rule` (with `quality` or `fallbacks`) and a `tokenops_coach` tip answer with `tip_id` or `snooze_minutes` showed the base command followed by "with flags for the other values (see --help)", so you approved, or were asked to run, a command that did not say what would change. `usage_meter` left out `--org`. They now show every flag (`tokenops plan set anthropic claude-enterprise --spend-limit 5000 --limit-window weekly`, `tokenops routing rule set … --quality 0.9 --fallback …`, `tokenops coach tip snooze --id … --for 30m`). A value that starts with a dash, such as a model named `-foo`, would have been read as a flag if you pasted the command; such a command now puts its flags first and `--` before the positional values, and a flag value that starts with a dash is written `--flag=value`. A routing rule the tool would refuse (no target, quality outside (0,1]) is now refused before you are asked. A test pastes every shown command into bash and parses it with tokenops' own command tree, checking that it reaches the same subcommand with the same values, including values with spaces, quotes, `$` and backticks

## 0.107.0 - 2026-10-22

### Added

- **routing:** `tokenops routing decide <key> approve|deny` answers a routing proposal from the terminal, as the menu bar and `POST /api/routing/decisions` do; it is the command a refused `tokenops_routing decide` names

### Security

- **MCP:** the settings tools ask you before they change anything. `tokenops_configure`, `tokenops_routing` (`decide`, `set_rule`), `tokenops_coach` and `tokenops_experiment` carried only a destructive hint, so the client's permission prompt was the only guard, and an operator who allowlisted `mcp__tokenops__*` had none: text the agent read, such as a quoted transcript, a web page or a file, could have it switch TokenOps to active mode, add a routing rule or approve a model upgrade. Every call that changes a setting now sends an MCP elicitation that shows you the exact change, with the agent's values quoted and the equivalent `tokenops` command, and applies it only when you tick *Apply this change* and accept. Declining, dismissing or accepting unticked changes nothing. A client that cannot ask is refused with the command to run yourself (`tokenops mode active`, `tokenops routing rule set …`, `tokenops routing decide <key> approve`). Over stdio a client must speak the stateless `2026-07-28` protocol revision for TokenOps to ask, because the MCP library's stdio transport cannot yet send a request from the server; older clients, which may include yours, are refused for every change until it can. Reading through these tools (listing plans, reading the mode, routing advice, proposals, an experiment's status, the coach's report) asks no one. There is no switch to turn the question off. A route added to a settings tool without a confirmation or a stated reason fails at registration and in a test that enumerates every route
- **proxy:** the TokenOps correlation headers no longer reach the provider. The proxy read `X-Tokenops-Workflow-Id`, `-Agent-Id`, `-Session-Id` and `-User-Id` (which can be an email address) and the `X-Tokenops-Cache` directive, but removed only `X-Tokenops-Execution-Id`, and only while the observer ran; everything else was forwarded to Anthropic, OpenAI and the other providers, and with the observer off the execution id was too. `tokenops anthropic-bridge` said they were stripped. The proxy now removes every `X-Tokenops-*` header from each request it forwards, on every provider route and whatever middleware is on, and a test checks what a real upstream receives with the observer on and off and through the bridge
- **proxy:** the response cache keys each reply to the credential that fetched it. The key was the provider, method, path and body only, so once the cache is switched on a request with someone else's API key, or with none, could have been answered with a reply fetched under another key. The key now also covers the query string and a hash of every credential the providers accept (`Authorization`, `x-api-key`, `x-goog-api-key`, `api-key`, and OpenAI's organization and project headers); the credentials themselves are never stored. The cache is not yet enabled in shipped builds
- **proxy:** a client that opens a request and then sends its body slowly, or not at all, is cut off after 60 seconds, and idle keep-alive connections close after two minutes. The proxy bounded only the time to send the request headers, so a stalled body held a connection and its handler open indefinitely. Streaming replies are unaffected: the limit covers receiving the request, there is still no limit on writing the reply, and a test streams past the limit with and without a request body
- **daemon:** the dashboard token's directory is created owner-only (`0700`) instead of readable by every user on the machine, and an existing token file is set back to `0600` at every start, so a token left readable by an older build or a restore from backup does not stay that way. A persisted token shorter than 32 characters is replaced with a fresh one rather than trusted; clients pick the new one up from the address file the daemon rewrites at start. A `dashboard.admin_token` (or `TOKENOPS_DASHBOARD_ADMIN_TOKEN`) shorter than 32 characters is now refused when the configuration loads, with an error naming the setting and the minimum; leave it unset and the daemon mints one
- **storage:** a new event store is owner-only from the moment it exists. The database, its WAL and its shared-memory file were created with the default permissions (readable by every user on a typical machine) and narrowed to `0600` only after the schema had been written, so other users could open the usage history in between. The file is now created empty at `0600` before SQLite opens it, and an existing store is narrowed before, not after, so the WAL and shared-memory files SQLite creates inherit the restricted mode
- **coach:** `tokenops coach prompts` no longer prints your prompts back unredacted. Its examples (vague and rejecting prompts, repeated prompts, a recommendation's evidence) were your typed text verbatim and uncut, in the text report and in `--json`, so a key or token pasted into a prompt was echoed to the terminal or to whatever read the JSON. Every example now passes through TokenOps' secret redactor (`<redacted:anthropic_api_key>`), is folded onto one line and cut to 120 characters, and that holds for the MCP tool's `quote: true` too
- **vendor usage:** an upstream's error answer no longer carries a credential into TokenOps' errors. The Copilot, Cursor, claude.ai, Anthropic Admin and Claude Code readers quoted up to 4 KB of a failed answer in the error that `GET /api/sources`, the MCP `data_sources` view and the daemon log show, so a vendor echoing the request back (an Authorization header, a cookie) would pass it on. A refusal (401, 403, 407) is now reported by its status alone, and any other answer by at most 200 bytes, redacted and on one line. The gateway readers no longer put a URL's query string into an error, including the transport error that repeats the URL
- **vendor usage:** `tokenops vendor-usage enable` reads a secret from stdin: `--session-key -`, `--cookie -`, `--admin-key -` and `--oauth-token -` prompt without echo on a terminal, or read one line from a pipe (`pbpaste | tokenops vendor-usage enable cursor --cookie - --user-id …`). The env vars work as before

### Changed

- **coach:** `tokenops coach prompts` quotes no prompt text unless you pass `--quote`, the same opt-in the MCP tool has; the counts and recommendations are unchanged, and the report says how to see the examples
- **vendor usage:** a secret typed on the command line (`--cookie <value>` and the other secret flags) still works but prints a deprecation warning: every user on the machine can see it in `ps` output and it stays in shell history. The help's examples use stdin and env vars instead
- **boundaries:** the docs and `tokenops approve --help` say what approval guarantees and what it does not. It guarantees that an agent cannot approve through TokenOps' MCP tools or the daemon's decision endpoint, which can only deny, that `tokenops approve` refuses a stdin that is not a terminal, and that every answer is recorded with how it was given. It does not guarantee the approval came from you: a process running as your user can get a pseudo-terminal (`script -q /dev/null tokenops approve <id>`), read the daemon's token and call its API (`POST /api/mode`, `POST /api/routing/rules`), or write the boundary ledger. The guide recommends harness permission rules that ask before `tokenops approve`, `tokenops mode`, `tokenops routing`, `script` and `curl` to the daemon. TokenOps does not try to detect a "real" terminal: nothing it can read (a controlling terminal, its session, the parent processes) tells a pseudo-terminal an agent opened from yours

### Fixed

- **MCP:** `tokenops_experiment` can start a trial. The public tool listed `provider`, `variant_model`, `objective_metric` and `reason` but did not pass them on, so every `start` was refused ("objective_metric, provider, reason, variant_model does not apply to tokenops_experiment") and a `stop` with a reason was refused the same way. All four now reach the trial, `reason` is recorded on a start as it already was on a stop (`tokenops experiment start` takes `--reason` too), and the confirmation shows the trial's provider, both models, its objective and guardrails, with the exact command that starts the same trial (`tokenops experiment start anthropic claude-opus-4 claude-sonnet-4 --pairs 6 --days 7 --objective plan_quota_tokens --min-improvement-pct 12.5 --guardrail quality --guardrail latency_ms:20`) instead of a placeholder. A stop's command names the reason it records
- **MCP:** `tokenops_coach` takes `holdout` (`off`, `on` or a percent up to 10), which its schema listed but the tool refused; the confirmation names `tokenops coach holdout <value>`
- **MCP:** `tokenops_configure setting=budget` takes `provider`, `budget_mode` (soft or hard), `require`, `add_window` and `remove_window`. The budget tool accepted them, but the public tool refused them, so a budget scoped to one provider's bill or with several windows could be set only from a terminal. The confirmation now shows the exact `tokenops budget set …` or `tokenops budget unset <name> --window …` command rather than "with flags for the other values". A test now compares every public route with the tool behind it and fails when an argument that tool takes is neither passed on nor listed as deliberately left out

## 0.106.1 - 2026-10-17

### Fixed

- **daemon:** a restart answers within a few seconds even on a busy machine. The corrections a start applies to recorded usage (moving gateway and custom-provider turns to the provider that bills them, re-marking plan coverage) ran before the daemon opened its port, and on a large store under load they took most of the restart's wait. They now run beside the start, under the daemon's supervisor, and the log says when they are done; live ingestion records new usage correctly on its own in the meantime, and a correction cut short by shutdown runs again at the next start

## 0.106.0 - 2026-10-17

### Added

- **team:** a team server that accepts them now receives, beside the work figures, the plan and waste figures a team lead asks for: per day and plan, how full the plan's windows got, how much of the usage it covered and how often it ran out; per day, repository and kind of work, the avoidable usage in each of the six waste classes of `tokenops spend waste`; per day, what the guardrails saved beside what stayed avoidable; and per provider, the plan advice's verdict and recommended tier with its monthly difference and confidence. They are the figures `tokenops scorecard`, `spend waste`, `coach stats` and `plan advise` already show, computed by the same code. Every name in them is from TokenOps' own catalogs (providers, plans, waste classes, verdicts); the advice's wording, model names, sessions and your allocation tags stay on the machine. The server says which upload format it reads (`max_schema` on its member page, asked once a day); one that does not say gets exactly the upload it got before, byte for byte. `tokenops team status` says which the server reads, and `tokenops team preview` shows the new sections either way, marked "Withheld" while the server does not accept them yet. ADR 0012 is amended with the new fields (#685)
- **sessions:** `tokenops story --runtime` says where each task's time went, as far as the transcripts record it, and no further. Each task gets a status (completed when the harness recorded its last turn ending, open while the session may still be running, last observed otherwise) and its interval split into model requests, tool execution, approval waiting, idle and unattributed time, each with where the figure comes from and how much of the task it covers. Every instant is counted once, so the parts add up to the interval and overlapping tools are not counted twice; tool time is given both as the critical path the task waited on and as the summed time the tools ran. What a client does not record is unknown, never zero: Codex, Cursor and opencode write no model-request boundaries, Cursor and opencode no tool results, no client records a permission prompt, and time to first token appears only where Codex records it. A task nobody answered, or one still running, is no runtime sample, and every summary states its denominators, with nearest-rank median and p90 per harness, model and role. The friction count is labelled a heuristic and nothing claims a task succeeded. `--runtime --json` is the derived-only export (no instruction text, paths or session ids), the same as `tokenops_sessions` `view: runtime` and `GET /api/story/runtime`. `tokenops dx` and `story` take `--model` and `--role` (`primary`, `auto_review`, `subagent`), and so do the MCP views and the API (`model`, `role`, and now `source`), so your own instructions can be measured apart from the automatic reviews Codex runs, which can be most of a week's instructions and then set its median. `dx` says when the window pooled them (#689)

### Fixed

- **sessions:** concurrent sessions no longer lend each other turns. Instructions were grouped in one time order across every session, so a turn or tool call of one session counted toward whichever session's instruction was typed last; they are now grouped per session, which changes `dx`, `story` and `verify` figures wherever two sessions overlapped (#689)
- **sessions:** Codex tool calls made through its own tools (`apply_patch` and others written as `custom_tool_call`) are counted; reading only `function_call` missed most of a session's calls (#689)

- **boundaries:** the pause point before every tool call takes about a fifth of the time when a rule matches (0.3 ms instead of 1.4 ms, and no longer several milliseconds when the disk is busy). It counted each match by rewriting the session's counter file; it now appends one line to a match log beside it and rewrites the file only when a decision stage is recorded. Parallel tool calls in one session no longer drop each other's counts, a long session's log is folded into its totals past 64 KiB, and counts recorded before are kept (#686)
- **daemon:** a restart answers again in seconds instead of close to a minute. Before opening its port the daemon lists the models Claude Code turns were recorded under, and that lookup read every prompt event's full row; on a store of a few hundred thousand events it took most of a minute, longer than `tokenops daemon restart` waits, so a restart reported the daemon unhealthy although it came up shortly after. The lookup now reads only the usage index (13 s to 0.6 s on such a store), and a test pins its query plan
- **MCP:** `tokenops_sessions` now keeps its word. It said "derived figures only; quoted instructions are withheld", but its `story` view titled each task with the instruction you typed, listed the absolute paths of the files it edited and described each friction in a sentence, and its `prompts` view quoted your instructions. By default both views now answer as the daemon API does: no instruction text, `files_edited` (a count) instead of paths, frictions by kind (`interrupted`, `rejected`, `rework`, `delegated`), and `titles_withheld: true` with `paths_withheld: true`. Pass `quote: true` to get the narrative back; the parameter says before the call that it returns your instruction text and local file paths, and `dx` refuses it. `GET /api/story` no longer names the edited files either. `tokenops story` and `tokenops coach prompts` on the command line are unchanged (#691)
- **status:** `tokenops status` no longer calls a healthy daemon "not running" because this client could not connect to it. Inside a coding agent's sandbox the connection is refused by the OS with "operation not permitted" while the daemon runs fine, and status said `not_running` and advised a restart. It now says why the connection failed (`reachability.class`: `permission_denied`, `refused`, `timeout` or `discovery`, with the failing call and error but no URL or config) and what to do first: for a permission denial, check from an unrestricted shell or allow the client loopback access, restarting only if it is unreachable there too; for a timeout, `tokenops daemon status` and the log; for a missing or wrong address, where the address comes from. Only a refused connection still reports `state: not_running` with the restart advice; every other failure reports `state: unknown` and `daemon_health: unknown`, beside whether a launchd/systemd unit file is installed (`supervisor`, read from the unit file, not the job). `status: daemon_unreachable` and `ready: false` are unchanged, and a reachable daemon's output gains `reachability`. The MCP server's `tokenops_status` says nothing is writing to the event store only after a refused connection; otherwise it says it could not reach the daemon and why, with `daemon_reachability` beside the warnings, and its warnings about quiet readers are unchanged. A daemon that answers `/healthz` with an error status is reported as running but not healthy, with the status (#690)

## 0.105.0 - 2026-10-15

### Added

- **MCP:** `tokenops_prepare_work` now says how much of the plan window a task like this usually takes: "typically 15–25% of your 5h window; 38% left, resets in 1h10". The range comes from earlier tasks of the same kind (lookup, research, edit, deep) in the same repository (pass `repository`), or of the same kind anywhere when that repository has too few, and it stays hidden until five have been measured. When only the low end fits in what is left it suggests a lighter model tier, and when not even that fits it suggests waiting for the reset; it never changes the model. `tokenops_review_work` then records the share the task actually took against the estimate, which feeds the next one. Only the task kind, the repository label and percentages are stored, never the instruction
- **budgets:** a budget can count one provider's bill: `tokenops budget set mine --provider fireworks --limit-usd 50`. It counts what that provider billed, whatever model answered, so a request Claude Code sends through a gateway counts for the gateway. It is for an account you share with others where you want a limit of your own, whether or not the provider sets a cap per member, and it is independent of any such cap. It works with several windows, soft and hard (a hard window is a spend boundary that starts in shadow), and with `--basis spend` (default), `equivalent` or `tokens`. Scopes narrow together: with `--tag client=acme` the budget counts that client's work the provider billed. An unknown provider is refused with the ids it was probably meant to be ("unknown provider "fireworx"; did you mean fireworks?"). `POST /api/budgets` and `tokenops_budget_set` take `provider` (and the API now takes `tag` too); `budget list`, the glance, the coach's budget tips and the menu bar's tab for that provider say whose bill it counts. Existing budgets are unchanged (#682)
- **spend:** `tokenops spend waste` puts one price on waste. It sorts the period's avoidable usage into six classes, each read from something TokenOps already keeps: redundant re-reads (the read guard's ledger), cache-miss rebuilds (a turn that wrote most of its cached context again), over-tiered model (turns left on a model after the coach advised a cheaper one), retry loops and runaway growth, oversized context (both from the waste detector), and abandoned sessions (no commit and no outcome, by the joins of `tokenops spend units`). Each token is counted in at most one class. Every class and the total are stated in API-equivalent dollars and, on a flat-rate plan, as a share of the plan's window ("avoidable 873k tokens $1.38 · 3.8% of the anthropic weekly window"). Beside the total is what the coach's interventions realized over the same period, and the guardrails ranked by their graduation evidence, with the next one to switch on. Nothing is switched on for you. The daemon computes the week once a day, and the glance, the menu bar and `GET /api/findings` show it as one line ("Last 7 days: ~$1.38 avoidable (3.8% of a weekly window), $0.00 realized"). The daemon serves the report at `GET /api/spend/waste`, and agents read it with `tokenops_spend` `view: waste`. Derived figures only (#655)
- **scorecard:** every KPI is set against your own trailing baseline, the 28 days before the period (the window unit costs already use), with whether it moved better or worse given which way the KPI is healthy: "CHR — Cache Hit Ratio (%): 97.5 [A] · baseline 98.5 (-1.0, worse)". The agent KPIs (CGR, RGR, TCS, DAR) are compared from the same transcripts; plan utilization and coverage are compared without a verdict (up or down); unit costs say better when cheaper. A move under a percentage point is unchanged, and a KPI you override or that was not measured in both windows has no comparison. `--json`, `GET /api/scorecard` and `tokenops_scorecard` carry `self_baseline` and, per KPI, `polarity` and `vs_baseline`. It is you against yourself only: there is no team median, since the team plane returns no such figure to the client, and nothing is ranked. The graded scorecard no longer prints "Baseline: (no baseline captured)"; a `--baseline-ref` label shows as "Baseline ref" (#663)
- **spend:** allocation rules file your work under a project, a client and a cost centre. Rules in a new `allocation` config section match a repository (`acme/*`), a directory and everything under it (`~/clients/acme`), a branch prefix or the harness; for each tag the first matching rule that sets it wins, and editing a rule re-files past work. `tokenops spend --by project` (or `client`, `cost_center`) shows the spend per value with the untagged work kept apart; the daemon serves it at `GET /api/spend/tags` and agents read it with `tokenops_spend` `view: tags`. `tokenops budget set acme --tag client=acme` scopes a budget to one tag (threshold alerts, no forecast). The FOCUS export splits each charge by tag and fills the `Tags` column (`{"client":"Acme Corp"}`), and the scorecard shows how much spend the rules tag under SAC. The rules run on this machine and the tags never leave it: the team upload has no field for them (#658)
- **plans:** `tokenops plan advise` says which tier would have fit the last 30 days (`--days 60`, up to 90). It replays your plan's windows against the plan's other tiers (Claude Pro, Max 5x, Max 20x), each tier with its overflow billed at API list price, and no subscription at all, and shows for each how often you would have run out and for how long, the fullest window, and the monthly cost: "Claude Max 5x would have cost $100/mo less than Claude Max 20x, with no lockouts; on Claude Max 20x you peaked at 20% of the weekly window." Readings from before a plan switch are scaled by the plan in force then. Claude's tiers are Anthropic's multiples of Pro's allowance and Pro's own allowance is unverified, so every answer carries a confidence label (at best medium) and says so. It is advice: TokenOps never switches a plan. When a switch would save at least $10 and a tenth of the bill with at most one lockout a month, the glance, the menu bar and `/api/findings` say so once. The daemon serves it at `GET /api/plans/advice`, agents at `tokenops_glance (view=plan_advice)` (#653)
- **spend:** unusual spend is spotted and its likely cause named. Every hour the daemon checks today and yesterday against a forecast from your four weeks before and flags a day whose spend, or usage at API prices, is above the forecast's 95% band by at least $5 and 25%, once there are 10 days of history. The finding ranks what drove the rise by model, biller, billing basis, repository, tool and session, and names a pricier model that took over, usage billed per token while a plan should cover it, or one session carrying the rise like a runaway loop (with what the waste detector found in it): "Spend on Wed 14 Oct was $24.00, $24.00 over the usual $0.00 · Likely cause: Claude usage was billed per token while its plan should cover it, through anthropic-api". It shows on glance, the menu bar and `GET /api/findings`, never in a session, and is answered like a tip: `tokenops coach tip expected --id anomaly-…` stops flagging the same pattern, `ack` and `snooze` work too. Derived figures only (#651)
- **budgets:** a budget can hold several windows at once, say $10 a day and $100 a month: `tokenops budget set team --add-window --window daily --limit-usd 10`. Each window is soft or hard. A soft window (the default) is told to you by the coach as it fills, at its warning and critical thresholds and when it is spent, once per window and through the same tips you can snooze or answer, within the daily interruption budget ("budget team (daily) is 82% used — $8.20 of $10.00, resets in 11h 40m"). A hard window (`--mode hard`, `--require ask|deny`) is enforced by a spend boundary that asks, or refuses, before further steps once the window is spent; like every boundary it starts in shadow and binds after `tokenops boundaries promote budget-team-daily`. `tokenops budget list` and the glance (`spend_budgets` on `/api/glance` and `tokenops_glance`) show each window's share used and mode; `tokenops budget unset team --window daily` removes one. The API and MCP tool take the same fields but change a budget that has a hard window only from a terminal, so an agent cannot loosen the limit set on it. Budgets with one window read and write as before (#661)
- **coach:** graduation criteria. `tokenops coach` shows, for the read guard, the compact tip, the session budget and model routing, which stage each is on (shadow, advise, act), the bar for the next one and where your evidence stands: at least 50 events, at least 90% right or acted on, and a saving above zero (measured by the holdout for tips, from the re-reads it watched for the read guard). When a step is ready, `tokenops glance` says so ("Read guard is ready to enforce") with the command to take it; nothing is promoted automatically. While the coach only observes, the budget tips it would have given are recorded as shadow calls, the evidence for letting it speak. The `tokenops_coach` MCP tool returns the same as `graduation` (#662)
- **coach:** a realized-savings ledger. Every tip shown, re-read refused and model move suggested writes a row with what it was expected to save, the figures it rested on and its decision ID (`~/.tokenops/coach/savings.jsonl`, figures only). To measure what a tip actually saves, the coach now holds the 50% and 75% session-budget tips and the compact tip back from about 10% of sessions, logged as shadow; tips about work about to stop (a plan window running out or used up, the session budget spent) are never held. `tokenops verify` and `tokenops coach stats` compare the two groups on the spend after the tip, compactions and commits that landed, and report the realized saving per tip once each side has 5 sessions ("compact tips: 41 shown, 5 held back · expected ~$0.31 per later turn · realized $3.80 per tip"). `tokenops coach holdout off` opts out (or `on`, or a percent up to 10); a preset keeps your choice (#656)
- **verify:** with several experiments in the window and no `--experiment-id`, `tokenops verify` no longer stops at "multiple experiments are present". It compares the only experiment that can be compared, or the most recent of several, and says which and what else was there; when none can be compared it says why for each
- **spend:** `tokenops spend units` says what finished work cost: per commit, per merged pull request, per recorded and per achieved outcome, and per commit of each change class (feature, bugfix, refactor, test, docs, chore, read from Conventional Commits subjects), each against your own four weeks before ("merged PR $13.50 · baseline $24.00 · -44%"). Merged pull requests come from git alone (squash `(#N)` and `Merge pull request #N` commits on the default branch); no forge is asked. On a flat-rate plan each pull request and outcome is also stated as a share of the plan's weekly window, estimated from your own windows. The work no unit took stays listed by why. `tokenops scorecard` shows the cost per commit, merged PR and achieved outcome under plan use; the daemon serves the report at `GET /api/spend/units` and agents read it with `tokenops_spend` `view: units`. Derived figures only; they are not uploaded to the team plane (#657)
- **plans:** two figures per provider answer "is this seat used?": **plan utilization**, the average peak of the plan's longest window (usually the weekly one) across the windows that reset in the period, and **plan coverage**, the share of that provider's tokens a plan covered rather than an API key, a gateway or overflow billed per token. `tokenops scorecard` lists them under the grades for its window ("anthropic utilization 64% (weekly, 1 window) · coverage 93% of tokens on a plan"). The glance cards, the menu bar and `/api/glance` (`plan_use`) show them for the last 7 days. They are reported, not graded, and a figure that cannot be measured yet is left out rather than shown as 0
- **spend:** `tokenops spend export --format focus` writes your spend and usage as FOCUS 1.2 CSV, the billing format FinOps tools such as Vantage, CloudZero and Cloudability ingest. Plan fees are purchases; usage a plan covered is billed 0 with its API price as the list cost, so the tool sees what each plan was worth; usage billed per token costs what it cost. The daemon serves the same file at `GET /api/spend/export`. Only derived figures go in it: providers, models, plans, counts and money, never session titles, paths or prompts (#659)
- **coach:** you can answer a tip. `tokenops coach tip ack` (seen it), `expected` (normal for me) or `snooze --for 2h` (not now) answers the newest one, and the `tokenops_coach` MCP tool takes the same answer. An acknowledged or expected tip closes its episode, so nothing more of that kind is said in the session. A snooze holds that kind of tip in every session until it ends; a warning that a plan window will run out, or is used up, still speaks. Once most of your answered budget tips are "expected", the session budget is read off your p95 session instead of your p90. `tokenops coach` shows the answers per kind of tip with the share snoozed, and glance flags a kind you snooze most of the time
- **coach:** a daily interruption budget, `coaching.quiet.max_per_day` (default 6, `-1` for none). Past it, tips do not interrupt the session; each waits on the status line as the session's open tip, and glance says how many waited. Tips about work about to stop still speak

### Changed

- **coach:** quota tips on a flat-rate plan now warn about running out, not about how much is used. The coach measures each plan window's pace over the last hour and over the last 15 minutes and warns only when both would use the window up before it resets: "at this pace your 5-hour Claude limit runs out in ~1h 20m, 40m before it resets (60% used)". The tips at 50%, 75% and 90% are gone: 90% used ten minutes before the reset lasts and is not worth a word, while 50% half an hour into a five-hour window is. A burst that has stopped, a short spike in an otherwise slow hour, and a meter reading more than 15 minutes old say nothing. Each window gets one warning, and the used-up note stays. The status line shows it short ("Claude 5-hour out in ~1h20m → smaller model"), and `tokenops coach` says what the forecast is for each plan. Once a window resets, the coach records whether it was forecast to run out and whether it did, and `tokenops coach stats` shows the share of forecasts that came true
- **coach:** past the session budget the coach speaks once. Each further step over it (200%, 300%, …) updates the status line instead of interrupting again
- **coach:** the session budget the coach's tips measure against is now read off your own sessions instead of a flat $50. Unless you set a budget, it is the p90 of what your sessions cost (API-equivalent) over the last 30 days, once at least 20 are known; until then the $50 default stands. It is re-derived weekly, moves at most 25% a week, and stays between $10 and $500, and a session keeps the budget it started with. The tip says where the figure came from ("62% of $38, your p90 session, from 113 sessions"), and `tokenops coach stats` shows the budget, its evidence and any clamp that held it back. On a machine where 44 of 113 sessions passed $50, the tips now mean "unusual for you" rather than firing in four sessions of ten

### Fixed

- **ingestion:** every local transcript reader whose sessions are on your machine is now read, not just the first ones. Before, `tokenops init` turned readers on only when none was on yet, so with one reader on, a second client's sessions (an opencode store, say) stayed unread for good and `vendor-usage status` showed it disabled with 0 events. Now `init` turns on each reader (Claude Code, Codex, opencode, Gemini CLI, Pi) whose data is present and says so once, and the daemon does the same within 15 minutes of a client's sessions appearing, restarting itself so the reader runs. A reader you switch off with `tokenops vendor-usage enable <source> --disable` is remembered as off (`switched_off: true`) and never turned back on; an `enabled: false` an older `init` wrote is not taken as your choice, so if you had switched a reader off before this release, switch it off again. opencode 2 stores, which hold only `session_v2` and `session_message`, are read like 1.x ones. `vendor-usage enable` no longer tells you to restart the daemon in its help: it restarts the supervised daemon itself (#680)
- **fireworks:** the spend Fireworks reports for a whole account (`/billing/summary`, every member of an organisation together, against the account's limit) is labelled as the account's, so it no longer reads as your own extra usage. The glance cards and menu bar call it "Account spend" with "account <id>, all members", `plan headroom` adds the same label, and the API carries `spend_scope` and `spend_scope_label`. The figures are unchanged, and a member's own cap on a company account carries no label (#680)
- **plans:** when you change plans and your client says so, TokenOps now follows it. Before, `init` saw Claude Code report Max 5x against a Max 20x binding and only pointed it out, so every Claude window limit stayed 4× too high until you noticed. Now, whenever Claude Code's account tier or Codex's `plan_type` names a different plan, TokenOps switches to it from when the client first reported it: `init` does, and the daemon checks every 15 minutes, so nobody has to re-run `init`. The switch is recorded in `tokenops plan history` and in `tokenops audit` (actor `claude_code` or `codex`, with the account type and tier it reported), and said once in `init`'s output and the daemon log and for a week on `tokenops glance`, each with the command that undoes it (`tokenops plan set <provider> <plan>`). A plan you set after the client started reporting its plan is kept until the client reports a different one, and a report that fits two plans or none changes nothing
- **audit:** a plan change made now (`tokenops plan set` without `--since`, the `tokenops_configure` tool, the API) is written to the audit log. Only a backdated one was, although the change promised both

## 0.104.0 - 2026-10-14

### Changed

- **docs, README, npm:** TokenOps is described as guardrails for coding agents: "Know what's left. Set what's allowed. Let your agents work." The landing page leads with a comparison against vendor meters, usage meters and gateways, and gives action boundaries and the team plane their own sections
- **brand:** a 1200×630 link preview (`assets/brand/social.png`, drawn by `make.py`) with Open Graph and Twitter card tags on the docs site, and the wordmark on the npm page
- **hooks:** every `tokenops` process starts about 5 ms sooner, which the hooks Claude Code runs on each tool call pay every time. The vendor-account parsers compile their patterns and the coach builds its price table on first use, not at start; package init went from about 13 ms to 6 ms, most of what is left being the SQLite library's
- **daemon:** the session analysis it runs every three hours reads only what changed: it keeps what each Claude Code and Codex transcript yielded between runs (never prompt text), reads a grown Claude Code transcript from where it stopped, and reads a Codex rollout again only when reading it would yield something different. Every scan of the week, CLI included, also skips transcripts last written before the window. On a synthetic week of 400 transcripts a repeat run went from 1.5s and 1.2 GB allocated to 55 ms and 165 MB; on a real machine the run took 55s–3m
- **statusline:** the coach's open tip now ends the status line itself, in a few words ("compact now (/compact)", "Claude weekly 75% used → /compact, smaller model"), until the tip is settled. Before, it was a second row under the line, or only the dim note Claude Code prints after a turn, which is easy to miss and does not show at all when the session is driven remotely. Tips about work about to stop (the session budget spent, a window at 90% or more) are coloured as a warning. Nothing shows when the coach's `inform` power is off, and at `quiet` only those warning tips show. A quota tip disappears once its window resets

### Fixed

- **docs:** on a phone the hero ring overlapped the headline; it now sizes to the screen
- **coach:** a tip you never saw no longer counts as ignored. The follow-through record (`tokenops coach`, the `tokenops_coach` tool) counted every tip the Stop hook printed and you didn't act on as "ignored", although that note may never have been read, and five of those in a row made the coach stop giving that tip. A tip now counts as seen only once the status line has shown it. One that was never shown and not acted on is listed as "unseen": it counts as neither followed nor ignored, and it never makes the coach go quiet. A tip you acted on still counts as followed, wherever it was shown. Older records have nothing showing they were seen, so their ignored tips now read as unseen
- **MCP:** `tokenops_records` with `view=verify` failed in strict clients such as Claude Code ("Structured content does not match the tool's output schema … success_rate must NOT have additional properties"). The success rates now match the declared schema, and a test checks the verify output against it
- **claude.ai usage meter:** once a session has expired and the browser holds no newer one, the daemon reads the browser again only after the browser has written its cookies, where it copied the cookie store on every poll (every five minutes, for days) and logged two warnings each time. The expiry is logged once until a reading succeeds or the cookies change; the stale-reading finding still says how to reconnect
- **storage:** the daemon copies the event store's write-ahead log into the database from a background loop every 10 seconds, instead of inside whichever write crossed SQLite's threshold. That write ran the checkpoint and its disk sync while holding the lock every tokenops process shares, and while long reads were open it retried on every write: the source of "sqlite: slow write lock" warnings and of retried event batches. On a copy-sized test store (451 MB) with three month-long reads running, appends of 64 events over 100 ms fell from 78 to 50 in 2,400 and the slowest from 2.1s to 0.4s. Other tokenops processes keep SQLite's default

## 0.103.0 - 2026-10-13

### Added

- **boundaries:** action boundaries, phase 1 (ADR 0014). A `boundaries:` section in `config.yaml` sets limits before work starts: an action (`continue`, the agent's next tool call; `subagent_model`), conditions on figures TokenOps already holds (`session_cost_usd`, `plan_left_pct` with `window: 5h|week`, `model_tier`, `workflow_id`, `agent_id`) and what is then required (`allow`, `ask`, `approver:<role>`, `deny`). The strictest enforced rule wins; a config with an unknown action or condition is refused with the rule named. Every rule starts in shadow, recording what it would have done; `tokenops boundaries promote <name>` writes `stage: enforce` beside it (`demote` undoes it)
- **boundaries:** the pause point. `tokenops hooks install --boundary` wires a PreToolUse hook on every tool in Claude Code, and the opencode plugin's `tool.execute.before`; route-guard's Agent hook checks `subagent_model` rules. An enforced `ask` asks at Claude Code's prompt when someone is there and otherwise refuses with the rule, what was crossed and `tokenops approve <id>`; `deny` refuses. It reads ids only, answers from two small files in about 0.4 ms (a 5 ms budget, gated in `make bench-gate`), and fails open, recording the failure. Codex and Cursor are reported as advice only
- **boundaries:** local answers. `tokenops approve <id> [--session]` (at a terminal only) and `tokenops deny <id>`; the MCP tool `tokenops_boundaries` (`action=decide`) and `POST /api/boundaries/decisions` can only deny, so the agent a boundary stopped cannot approve itself; a yes at Claude Code's prompt is read back and holds for the session. `tokenops boundaries status [--json]`, `tokenops_boundaries` (`action=status`) and `GET /api/boundaries` show each rule's stage, how often it matched or would have fired, per client whether it is enforced or advice only, and what waits on you. `approver:<role>` is answered locally, as `ask`, until the team plane routes it
- **boundaries:** organisation boundaries, phase 3 (ADR 0014). Owners and admins set rules for every member in the team plane's web view or with `tokenops team admin boundaries --set <file.yaml>`; the daemon fetches them every five minutes as a document the server signs (Ed25519; the key is pinned on the first fetch and every read verifies, so rules edited on disk are not rules). They sit beside local rules as `org:<name>` and the strictest wins, so a member cannot loosen them or change their stage. Leaving a team forgets them; `tokenops team status` says which version is held
- **boundaries:** approval by role. An organisation rule naming `approver:<role>` refuses the action (with or without someone at the keyboard) and the daemon sends an approval request to the team plane — the rule, action, client and the figures that crossed it, nothing else (`teamwire.ApprovalRequest`, held to enumerations and numbers by `TestApprovalHasNoFreeText`). Members with that role or above are e-mailed and answer in the web view or with `tokenops team admin approvals|approve|deny`; the answer reaches the machine within a minute and is recorded with who gave it. A member can deny but not approve an organisation rule locally, and nobody answers their own request through an admin token. The menu bar shows such decisions as waiting on the organisation
- **boundaries:** phase 2 (ADR 0014). Three more actions. `spend` is the agent's next tool call judged by money, with `budget_used_pct` (and `budget: <name>`; without one, the fullest budget). `model_route` is the router moving a request to another model, with `model_tier` (the target's) and `plan_left_pct`: a held route leaves the request on its model and never fails it. `share` is figures leaving the machine, with `destination: == team | otel`: a held team upload, OTel metric push or OTel event stream is not sent (events are dropped while held, not queued). Each action takes only the conditions it can be judged by, and a config naming another is refused. Routes and destinations are decisions of their own, answered with the same `tokenops approve` (`--session` covers 24 hours)
- **boundaries:** the daemon measures plan headroom and budget use every minute into `~/.tokenops/boundaries/figures.json` when a rule compares them, so the pause point can judge `spend` rules and opencode's `plan_left_pct` (the tightest plan TokenOps watches) without opening the event store
- **boundaries:** advice for Codex and Cursor. Enforced `continue` and `spend` rules that hold on plan headroom or a budget are listed on the glance (`tokenops_glance`, `GET /api/glance` under `boundaries`) with what the agent should do. `tokenops boundaries status` shows the router, the team upload and the OTel export as rows of their own, enforced, in shadow or idle
- **boundaries:** `tokenops approve <id> --confirm` shows what waits and answers only on `y`. The menu bar lists waiting decisions under *Waiting on you*: Deny answers through the daemon, Approve opens a terminal running `approve --confirm`, so an approval is still a person at a terminal
- **events:** `DecisionEvent` names its `actor` (harness, session, agent, local user) and its `approval` (approver, method, time, rule, scope); schema 1.6.0. `tokenops explain <bnd-…>` and `tokenops_explain` show the rule and who answered

### Security

- **dependencies:** golang.org/x/net v0.60.0; the release workflow's artifact actions pinned to v7.0.2 and v8.0.2 (#634)

## 0.102.0 - 2026-10-12

### Added

- **team plane:** `tokenops team admin invite --email <address>` has the server e-mail the invite (the join line and a page explaining the install); the printed join line still works. `teamwire.InviteRequest.Email` and `Invite.Emailed`
- **team plane:** self-serve. `tokenops team create --server <url>` opens the server's sign-up page (Sign in with GitHub, which reads the verified primary e-mail and name only, or an e-mail address confirmed by link and a password, with optional two-factor), creates an organisation with a 14-day free trial, and joins this machine through a device link: the CLI shows a short code that is typed into the signed-in page, never put in a URL, and polls until it is approved (RFC 8628 style). The same handshake gives owners and admins an expiring administrator credential (`tokenops team admin login|logout`, kept in `team-admin.json` beside the enrolment, mode 0600; `TOKENOPS_TEAM_ADMIN_TOKEN` with `--server` as an alternative)
- **team plane:** `tokenops team admin teams|create-team|invite|members|remove|role|grants|grant|revoke|billing|audit` on the same API as the web view, each with `--json`: invites with a role, role changes, removal (`--yes`, erases the member's figures), grants with a reason, billing status with `--checkout` (the server's billing page) and `--portal` (Paddle's customer portal; links to any other site are refused), and the audit log
- **team plane:** paused uploads are explained. When an organisation has no active trial or subscription the server refuses uploads with `402` and `code: uploads_paused`; `team sync`, `team status` and the daemon's log say so plainly, that the figures held stay viewable read-only until they are deleted, how an owner subscribes, and that the next upload resends the missed days. `team status` also shows the trial's end and when the first week of totals appears
- **teamwire:** the administration, device-link and billing messages (`DeviceLink*`, `AdminCredential`, `Team`, `Member`, `Invite*`, `RoleRequest`, `Grant*`, `AuditEntry`, `Plan`, `Billing`, `BillingLink`), `Me.Plan`, and `Error.Code`. The upload contract is unchanged; `TestAdminMessagesCarryNoFigures` fails if an administration message reaches an upload's types
- **brand:** a logo. The lowercase wordmark tokenops, whose o is the headroom ring the menu bar draws, on the docs site (with a favicon and its colours), the README, the menu bar app (its first app icon) and the VS Code extension; the files and the script that draws them are in `assets/brand/`
- **vendor-usage:** browser localStorage, at setup only (ADR 0013). For a site that keeps its session in localStorage, `tokenops vendor-usage setup <id>` reads exactly the named keys of one origin from a Chromium-family browser's profile (a private copy of its LevelDB, read with pure-Go goleveldb; no Keychain item, since Chromium does not encrypt localStorage) and stores the session like a pasted one; the daemon never reads a browser, and `--paste` remains. Windsurf's live web figures and Devin (its auth1 session and the organisation last used) now read their session this way, with the typed `ORG:TOKEN` or bundle as the fallback
- **providers:** a generic CLI source in the provider descriptor (`Command`: binary, argument lists, deadline, environment allowlist, signed-out phrases), run with no shell, an empty stdin, its own process group and bounded output that is never logged, and skipped silently when the CLI is not installed. Doubao reads the signed-in `arkcli usage plan --format json` (Coding Plan windows, else the Agent Plan's) and Alibaba Token Plan reads `bl usage token-plan --output json` before the browser session (5-hour, weekly and monthly windows; the international console, then the mainland one), with `bl` given only PATH, HOME, locale, time zone and proxy variables
- **Kiro:** overage credits. Once granted (`setup kiro --use-app-login`), kiro-cli's own sign-in and profile are read from its database (a private copy, two values by one `SELECT`) and CodeWhisperer's `GetUsageLimits` reports the plan's credits this month and the overage credits used against their cap (`kiro-overage`); kiro-cli renews the token, never TokenOps
- **Amazon Bedrock:** AWS SSO and assume-role profiles, behind the same `setup bedrock` opt-in. An SSO profile (`sso_session` or the legacy `sso_start_url`) reads the token `aws sso login` cached in `~/.aws/sso/cache`, read-only, and asks the SSO portal for the role's credentials; an expired sign-in is a stale reading whose hint is `aws sso login --profile <name>`, never refreshed. An assume-role profile asks STS `AssumeRole`, signed with its `source_profile`'s (or, with `credential_source = Environment`, the environment's) keys. The AWS CLI never runs and nothing prompts: profiles that need an MFA code, and `credential_process` (a program TokenOps cannot know will not prompt), are refused with a reason
- **vendor-usage:** other applications' sign-ins, read only by grant (ADR 0013). `tokenops vendor-usage setup <provider> --use-app-login` prints exactly which file, Keychain item or process it would read, which field, and the one host the token is sent to; asks y/N; reads it once against the vendor; and only then records the grant in `vendor_usage.grants.<provider>` (no secret is stored). The daemon re-reads a granted item read-only as it polls, so a token the owning app renews is picked up; it never writes, refreshes or logs it, reads a Keychain item only without a prompt (never with `keychain.disabled`), tries it only after every key, and stops at `--revoke-app-login`. A grant covers exactly what was shown: a release that would read another field or send the token elsewhere is not covered until granted again. `vendor-usage status` lists every grant. Kilo (the kilo CLI's `auth.json`), Codebuff (the codebuff CLI's session, which also reads the weekly rate limit), ClinePass (Cline's sign-in), Nous Portal (Hermes Agent's `auth.json`) Hugging Face (the `hf auth login` token file), Muse Code (its `auth.json` or, without a prompt, its Keychain item), Factory (Droid's `~/.factory/.env`) and Grok (the grok CLI's `~/.grok/auth.json`) gain it as a second way in, beside a typed key
- **vendor-usage:** an optional scope per provider, `vendor_usage.accounts.scopes.<id>`, set with `tokenops vendor-usage setup <id> --scope <value>` (verified with the key before it is stored; `--scope ""` clears it). Kilo reads that organisation instead of the personal account (`X-KILOCODE-ORGANIZATIONID`), v0 that project instead of the default scope (`?scope=`), as CodexBar does; a provider whose reader takes no scope refuses one
- **providers:** Warp: the add-on credits left, the user's and each workspace's grants together, as a credits balance (`balance_credits`, unit `credits`) beside the plan's credit window; read on an unlimited plan too. Poe: the points spent over the last 30 days, from `GET /usage/points_history` followed by its cursor, stored in points as spend in the vendor's own unit (`used_credits`, a new reading field) and never as dollars; a history that cannot be read whole is left out, and the balance is still read
- **providers:** ZenMux: `ZENMUX_MANAGEMENT_API_KEY` is read for the Management API, without setup, as the source's own variable (`Sources[].EnvVars`): a key found there goes only to the Management API reader, and the inference keys harnesses hold (`ZENMUX_API_KEY`) are still never sent there
- **providers:** xAI: the team's spend over the last 30 days, from the Management API's usage history (`POST /v1/billing/teams/{team_id}/usage`), beside the prepaid balance and with the same `TEAM_ID:MANAGEMENT_KEY`. It is stored as spend with its period (`extra_usage_period_min`), as ai&'s 30-day spend now is too, so headroom says it covers the last 30 days rather than calling it this month's; a history xAI cuts short is not stored
- **team plane:** a hosted rollup, run by klarlabs, of the figures TokenOps measures on each member's machine, by team, repository and kind of work, per day or week (#250, ADR 0012). The client is open source and lives here; the server is a klarlabs service and is not published (no source, binaries or image). `tokenops team join <url> <invite>` enrols a machine with the address and single-use code from an invite (there is no default server); the daemon then uploads every hour, per UTC day, repository and kind of work, counts, time waiting on the agent, tokens and cost. Never prompts, files, paths, transcripts, commit messages or model outputs: the upload format (`pkg/teamwire`) has no field that could hold them, a test fails the build if one is added, and the server refuses anything else. `tokenops team preview --json` prints an upload byte for byte; `team status` shows what the server holds, who may see your individual figures, the address single sign-on signs you in by, and every time someone looked; `team sync`, `team web` (a single-use sign-in link) and `team leave` (erases your figures unless `--keep-history`). A new `team` config section and `TOKENOPS_TEAM_*` variables; nothing is sent until you join
- **team plane:** what the service promises about what crosses is documented publicly in ADR 0012: totals withhold any group of fewer than three people and as many others as needed that no difference of what is shown singles anyone out, each week released once and never recomputed; individual figures only under an owner's grant the member sees, with every view recorded; retention of 400 days for figures and 730 for the audit log; hosting in Germany under a GDPR Art. 28 DPA; single sign-on to the web view with any OpenID Connect provider, which signs in only existing members
- **vendor-usage:** `tokenops vendor-usage setup <provider>` connects any vendor account TokenOps reads (OpenRouter, DeepSeek, Moonshot, z.ai, Kimi, MiniMax, Synthetic, Chutes, DeepInfra, Vercel) when no harness or environment variable holds its key: the key is typed without echo, checked with one reading, and only then stored in your config (redacted wherever config is shown) and sent only to that vendor
- **providers:** ClinePass: the subscription's 5-hour, weekly and monthly windows, read with a Cline API key (`CLINE_API_KEY`, `CLINEPASS_API_KEY`, opencode's `cline-pass` key or `vendor-usage setup clinepass`)
- **providers:** Kilo: Kilo Pass credits used this billing period and the prepaid credit left, read with a Kilo API key (`KILO_API_KEY`, opencode's `kilo` key or `vendor-usage setup kilo`)
- **providers:** Codebuff: credits used against the quota until it resets, read with a Codebuff API key (`CODEBUFF_API_KEY` or `vendor-usage setup codebuff`); a provider opencode does not know can now name its own key variables
- **providers:** ZenMux: the rolling 5-hour and 7-day quotas and the pay-as-you-go balance, read with a Management API key that only `vendor-usage setup zenmux` supplies (the inference keys harnesses hold are never sent to the Management API)
- **providers:** xKiro: the plan's 5-hour and 7-day spend windows, today's free-token allowance and the wallet balance, read with an xKiro API key (`XKIRO_API_KEY` or `vendor-usage setup xkiro`)
- **providers:** DevPass (LLM Gateway): the billing cycle's plan credits and the premium weekly window, or on pay-as-you-go the key's spend against its limit, read with a gateway API key (`DEVPASS_API_KEY`, `LLMGATEWAY_API_KEY`, opencode's `llmgateway` key or `vendor-usage setup devpass`)
- **providers:** IBM Bob: Bobcoins used this month against the team budgets, read with an IBM Bob API key or IAM token (`BOBSHELL_API_KEY` or `vendor-usage setup ibmbob`)
- **providers:** v0: the share of the billing cycle's balance and of the request quota used, read with a v0 Platform API key (`V0_API_KEY`, opencode's `v0` key or `vendor-usage setup v0`)
- **providers:** Nous Portal: the monthly credit grant used this period and the top-up credit left, read with a Nous Portal access token from Hermes Agent's sign-in (`NOUS_PORTAL_ACCESS_TOKEN` or `vendor-usage setup nous`); the token expires within the hour and is never refreshed, and an expired one is refused before any request
- **providers:** Warp: credits used since the last refresh against the plan's limit, read with a Warp API key (`WARP_API_KEY`, `WARP_TOKEN` or `vendor-usage setup warp`)
- **providers:** Atlas Cloud: the account's available USD balance (`GET /public/v1/balance`), with an API key from setup or `ATLASCLOUD_API_KEY`
- **providers:** Poe: the point balance left (`GET /usage/current_balance`), kept in points (`balance_credits`), never converted to dollars; API key from setup, `POE_API_KEY` or opencode
- **providers:** Deepgram: the prepaid USD balance left across the key's projects (`GET /v1/projects/{id}/balances`), with an API key from setup or `DEEPGRAM_API_KEY`
- **providers:** Neuralwatt: prepaid USD credit left and, for a subscriber, the period's kWh allowance used as a plan window (`GET /v1/quota`); API key from setup, `NEURALWATT_API_KEY` or opencode
- **providers:** ai&: the organisation's USD spend in the last 30 days, summed exactly from its request logs (`GET /logs`), and out-of-credit (402) as limit reached; API key from setup, `AIAND_API_KEY` or opencode
- **providers:** xAI: the team's posted prepaid USD credit from the Management API (`GET /v1/billing/teams/{team_id}/prepaid/balance`); `tokenops vendor-usage setup xai` asks for `TEAM_ID:MANAGEMENT_KEY`. xAI was in the catalog only
- **providers:** Doubao (Volcengine Ark): the Coding Plan's 5-hour, weekly and monthly windows (the Agent Plan's when there is no Coding Plan), from Volcengine's signed OpenAPI; `tokenops vendor-usage setup doubao` asks for an AccessKey pair as `ACCESS_KEY_ID:SECRET_ACCESS_KEY`
- **providers:** Venice: the USD balance left and, when staking, the share of the DIEM epoch allocation used (`GET /api/v1/billing/balance`); API key from setup, `VENICE_API_KEY` or opencode
- **providers:** ElevenLabs: the subscription's credits used this period as a plan window, with its reset (`GET /v1/user/subscription`); API key from setup, `ELEVENLABS_API_KEY` or `XI_API_KEY`
- **providers:** Hugging Face: Inference Providers charges this month (gross less the included amount), against the spending limit when set (`GET /api/settings/billing/usage-v2`); token from setup, `HF_TOKEN`, `HUGGING_FACE_HUB_TOKEN` or opencode
- **providers:** opencode Go's 5-hour, weekly and monthly windows are read from `GET /zen/go/v1/usage` with the opencode API key (`OPENCODE_API_KEY`, opencode's auth.json, or `tokenops vendor-usage setup opencode-go`); it was in the catalog only
- **providers:** OpenAI's API organisation spend this month is read from the Administration API (`GET /v1/organization/costs`) with an organisation admin key from `OPENAI_ADMIN_KEY` or `tokenops vendor-usage setup openai`; the API keys the harnesses use are never sent there
- **providers:** sub2api gateways are read from `GET /v1/usage` with a group API key: a key's quota and 5-hour, daily and 7-day limits, a subscription group's daily, weekly and monthly limits, or the wallet balance; recognised where a harness sends a key to one, or named with `SUB2API_BASE_URL` and `SUB2API_API_KEY`
- **providers:** LLM Proxy (LLM-API-Key-Proxy) gateways are read from `GET /v1/quota-stats`: the tightest quota group left on the credentials it pools and when it resets; recognised by its root route, or named with `LLM_PROXY_BASE_URL` and `LLM_PROXY_API_KEY`
- **providers:** Aixy gateways, hosted or self-hosted, are read from `GET /v1/usage` with a project API key: each budget that applies to the key, spent and reserved against its limit, the binding hard budget as the spend cap; `AIXY_API_KEY` (with `AIXY_BASE_URL` for a self-hosted one) or setup
- **providers:** Amazon Bedrock's spend this month is read from AWS Cost Explorer (`GetCostAndUsage`, signed with SigV4) once `tokenops vendor-usage setup bedrock` opts in with the AWS credentials on the machine (environment or shared credentials file; nothing is stored); Cost Explorer bills each request, so it is asked at most every 8 hours
- **providers:** Azure OpenAI is in the catalog: turns sent to `*.openai.azure.com` (and opencode's `azure` provider) are billed to it and priced at models.dev's Azure rates, rather than probed as an unknown gateway; its account is not read, since a resource key reads no spend or quota
- **vendor-usage:** `tokenops vendor-usage setup <gateway>` connects a self-hosted or hosted gateway (LiteLLM, Bifrost, ClawRouter, sub2api, ...) by its address and a key, checked once there before either is stored; plain HTTP only to a local or private-network host
- **providers:** GitKraken AI: weekly AI credits (and the organization's pool with `GITKRAKEN_ORG_ID`) from api.gitkraken.dev, with the account's bearer token from `GITKRAKEN_API_TOKEN` or `tokenops vendor-usage setup gitkraken`
- **providers:** JetBrains AI: the monthly AI credits the IDE's AI Assistant records in its own quota file and `idea.log`, read locally from the most recently used IDE with no credential
- **providers:** Windsurf: the daily and weekly quota Windsurf caches in its own `state.vscdb`, read locally with no credential, and live from windsurf.com with the web session bundle pasted into `tokenops vendor-usage setup windsurf`
- **providers:** Kiro: monthly plan credits and bonus credits from the operator's signed-in `kiro-cli` (`chat --no-interactive /usage`), which signs its own request; TokenOps reads no credential
- **providers:** Amp: subscription agent usage and orb hours, Amp Free's daily allowance and individual credits, from the signed-in `amp usage` CLI, or with an access token (`AMP_API_KEY` or `tokenops vendor-usage setup amp`)
- **providers:** Augment Code: credits used of the month's allowance, from the signed-in `auggie account status` CLI, or from app.augmentcode.com with the browser session `tokenops vendor-usage setup augment` reads (the daemon re-reads it only quietly)
- **providers:** CodeRabbit: reviews this billing period from the signed-in `coderabbit usage` CLI, stored as a count (`count_<n>_*` attributes): CodeRabbit reports no allowance, so there is no percentage
- **providers:** Zed: edit predictions used of the plan's allowance this billing cycle, from cloud.zed.dev with the Zed editor's own sign-in, which only `tokenops vendor-usage setup zed` reads from the Keychain (opt-in; the daemon never reads the Keychain for it)
- **providers:** Antigravity: 5-hour and weekly quota for Gemini models and for Claude and GPT models, asked of the running Antigravity app's own local language server on 127.0.0.1; nothing leaves the machine
- **providers:** Pi coding agent: per-turn tokens from Pi's and OMP's local session transcripts (`~/.pi/agent/sessions`, `~/.omp/agent/sessions`), under the provider each turn was served by (`vendor_usage.pi`, `tokenops vendor-usage enable pi-sessions`; `tokenops init` turns it on when Pi's sessions are on the machine)
- **providers:** Alibaba Cloud Coding Plan: the 5-hour, weekly and monthly quotas from the Model Studio or Bailian console, read with the Coding Plan API key (`ALIBABA_CODING_PLAN_API_KEY`, `DASHSCOPE_API_KEY`, opencode's `alibaba-coding-plan` key) or the console's browser session (`vendor-usage setup alibaba`, `ALIBABA_CODING_PLAN_COOKIE`)
- **providers:** Alibaba Cloud Token Plan: the Personal/Solo plan's 5-hour, weekly and monthly windows, or a Team plan's credit pool, from the Model Studio or Bailian console with its browser session (`vendor-usage setup alibabatokenplan`)
- **providers:** Qwen Cloud: the Individual Token Plan's 5-hour, weekly and monthly windows from the Qwen Cloud console, read with its browser session (`vendor-usage setup qwencloud` or `QWEN_CLOUD_COOKIE`)
- **providers:** Xiaomi MiMo: the balance (in its own currency when not US dollars) and the Token Plan's monthly credits used, from the MiMo platform console with its browser session (`vendor-usage setup mimo`)
- **providers:** Sakana AI: the 5-hour and weekly quota windows and the pay-as-you-go credit balance from the console's billing page, read with a pasted Cookie header (`vendor-usage setup sakana` or `SAKANA_COOKIE`)
- **providers:** Abacus AI: compute credits used this billing month, resetting at the next billing date, read from apps.abacus.ai with its browser session (`vendor-usage setup abacus`)
- **providers:** Mistral: the subscription's included-API and Vibe allowances used this month (and the credit balance, in its own currency), read from admin.mistral.ai with its browser session (`vendor-usage setup mistral`); the billing spend, priced in euros, is not stored
- **providers:** Command Code: the 5-hour and weekly limits, the monthly credit grant used and the purchased credits, read from api.commandcode.ai with the web session (`vendor-usage setup commandcode`; a pasted bare session token works too)
- **providers:** Qoder: big-model credits used against the plan's (and the team's shared) total until the next reset, from qoder.com or qoder.com.cn with the dashboard's browser session (`vendor-usage setup qoder`)
- **providers:** StepFun: a Coding Plan's 5-hour and weekly windows or a Token Plan's credit pool; `vendor-usage setup stepfun` signs in once with your username and password (typed without echo) and stores only the session token, never the password (`--paste` or `STEPFUN_TOKEN` take a token)
- **vendor-usage:** browser-session providers are read the way the browser sends their cookies (several hosts, prefixed names, the whole host when the names are unknown), with at most one Keychain prompt in setup; a provider can be read with an API key or a session, or signed in to with a password (only the token is stored); a stored session the daemon cannot renew quietly turns its reading stale and the status says to run setup again
- **providers:** Manus: the Pro plan's monthly credits and the daily refresh credits used, as plan windows, and the credit balance in credits (`POST /user.v1.UserService/GetAvailableCredits`), read with the manus.im browser session (`vendor-usage setup manus`, a pasted Cookie header, `MANUS_SESSION_TOKEN` or `MANUS_COOKIE`)
- **providers:** Perplexity: the share of the plan's monthly credit grant used, as a plan window resetting at renewal, and the credit balance in dollars (`GET /rest/billing/credits`), read with the perplexity.ai browser session (`vendor-usage setup perplexity`, a pasted Cookie header, `PERPLEXITY_SESSION_TOKEN` or `PERPLEXITY_COOKIE`); a Perplexity API key is never sent there
- **providers:** T3 Chat: the 4-hour Base window and the monthly Overage budget used, as plan windows (`GET /api/trpc/getCustomerData`), read with the t3.chat browser session's Cookie header pasted at `vendor-usage setup t3chat`. A browser-session provider whose cookies are not known by name now leaves `Cookie.Names` empty: setup asks for the pasted header and no browser is ever read for it
- **providers:** ZoomMate: AI credits used against the budget cap this billing cycle, as a plan window, and the credits left (`GET /ai-computer/api/v1/credits/status`, after exchanging the session for ZoomMate's short-lived token), read with the Cookie header of a request to ai.zoom.us pasted at `vendor-usage setup zoommate`
- **providers:** Notion AI: the AI usage allowance used, the rolling (6-hour) window and the billing period, as plan windows (`POST /api/v3/getCreditRateLimitStatus` on app.notion.com), read with the notion.com browser session's `token_v2` (`vendor-usage setup notion` or a pasted Cookie header); Business and Enterprise workspaces only
- **providers:** LongCat: the active token pack's share used (the legacy usage aggregate without one) and the tokens left, pending fuel packs included, in tokens (`POST /api/pay/quota/metering/token-packs/summary`), read with the longcat.chat session's Cookie header pasted at `vendor-usage setup longcat` or `LONGCAT_MANUAL_COOKIE`
- **providers:** Helmcode: each model's token quota used, as a plan window per model, and the prepaid balance in its own currency (`GET /api/usage/quota` on cloud-api.helmcode.com), read with the Helmcode Cloud dashboard session's Cookie header pasted at `vendor-usage setup helmcode`
- **providers:** TypeSafe: spend this billing cycle and the credit balance left, in dollars (the console billing page's getBillingOverview action, whose ID is found in the page's own scripts and kept for 12 hours), read with the console.typesafe.ai session's Cookie header pasted at `vendor-usage setup typesafe`
- **providers:** Raycast: the month's AI credit allowance used, as a plan window resetting when the next credits arrive, and the credits left (`GET /frontend_api/current_user/ai_credits`), read with the www.raycast.com browser session (`vendor-usage setup raycast` or a pasted Cookie header)
- **providers:** Replicate: spend this month from the current monthly-usage invoice, and the prepaid credit left (`GET /api/{users|organizations}/{name}/invoices` and `/unused-credit`, the account named by the billing page), read with the replicate.com browser session (`vendor-usage setup replicate` or a pasted Cookie header); Replicate's API token is not used
- **providers:** Devin: the organisation's daily and weekly quota used and the extra-usage balance (`GET app.devin.ai/api/<org>/billing/quota/usage`), read with the web app's bearer token given as `ORG:TOKEN` in `vendor-usage setup devin`
- **providers:** Muse Code: the 5-hour and weekly quota used (`POST api.meta.ai/muse-code/key`), read with the `dca:` device token `muse login` issues, given in `vendor-usage setup muse`; the inference key in the answer is never kept
- **providers:** X API: the prepaid credit left on console.x.com, purchased plus free and below zero when overdrawn (`GET /api/me`, `/api/accounts/{id}/credits`), read with the console's browser session (`vendor-usage setup xapi`)
- **providers:** LithosAI: the organisation's prepaid balance and its spend this UTC month (`GET /api/billing`, `/api/billing/spend`), read with the console's browser session (`vendor-usage setup lithosai`)
- **providers:** Langdock: the included 5-hour session and weekly limits used (`usageSettings.getPersonalUsage`), read with app.langdock.com's browser session (`vendor-usage setup langdock`)
- **providers:** Ollama Cloud: the monthly usage (or the older session and weekly windows) from ollama.com/settings, read with the browser session (`vendor-usage setup ollama`)
- **providers:** WorkBuddy (Tencent): the share of the credit packages' cycle used and when it ends, read with www.workbuddy.cn's browser session (`vendor-usage setup workbuddy`)
- **providers:** Muse (muse.ai): the weekly token allowance used, from the page's own server action, read with muse.ai's browser session (`vendor-usage setup museai`)
- **providers:** Charm Hyper: the Hypercredits left (`GET hyper.charm.land/v1/credits`), kept in Hypercredits, read with an API key (`HYPER_API_KEY`) or the browser session (`vendor-usage setup hyper`)
- **providers:** Factory (Droid): 5-hour, weekly and monthly windows (and the Core fallback's), or an older plan's Standard and Premium token allowances, and the extra-usage balance, read with a Factory API key (`FACTORY_API_KEY`) or app.factory.ai's browser session (`vendor-usage setup factory`)
- **providers:** Grok: the SuperGrok credit window used and the prepaid balance, read with the Grok CLI's sign-in token (`GROK_OAUTH_TOKEN` or `vendor-usage setup grok`), or the window from grok.com's billing with its browser session
- **providers:** GroqCloud: the organisation's spend this UTC month from the console's activity call, read with console.groq.com's browser session (`vendor-usage setup groq`)

### Fixed

- **vendor-usage:** z.ai, Kimi, MiniMax, Synthetic, Chutes, DeepInfra, Vercel and the LiteLLM, Bifrost and ClawRouter gateways have a hint in `vendor-usage status`, as do the Cursor hook ledger and the Claude Code status line feed; they showed none
- **menubar, cards:** every provider is named as its users know it in the menu bar and on plan cards (z.ai, Kimi, MiniMax, Vercel, Zhipu AI, Together AI, opencode Go, ...), where several showed a capitalised ID

### Changed

- **Antigravity:** the language server's CSRF token, which is Antigravity's own credential on its command line, is now read only once granted with `tokenops vendor-usage setup antigravity --use-app-login` (ADR 0013); until then nothing of the app's is read. The process is found through the system's process table, not `ps`

- **vendor-usage:** `vendor-usage status` lists sources by provider (alphabetically by provider ID), each provider's sources together

- **menubar:** each plan shows its vendor's own logo (Claude, Codex, Gemini, Copilot, Cursor and the API providers) where it showed two letters
- **menubar:** while the panel fetches your usage it says so, with a spinner and how long it has taken, and keeps what it showed; Refresh spins and reads "Refreshing…" until the new readings are in
- **menubar:** messages say what happened in plain words and what happens next ("Fetching your usage is taking longer than usual. Showing your usage as of 08:50."), where they said "the TokenOps daemon is slow to answer" or showed a raw status line
- **daemon API:** the answers the menu bar polls for every minute come back in a fraction of the time, with the same content. Measured on a copy of a 460 MB store: a month of one provider's spend (`/api/spend/summary?since=720h`) 0.85s → 0.14s, its daily series 1.0s → 0.16s and by model 0.95s → 0.20s; `/api/glance` 0.7s → 0.06s and `/api/findings` 0.75s → 0.08s once the daemon has read the window once; `/api/coach` 2.0s → under 1ms. One full menu-bar refresh went from 3.4–4.8s to 0.45–0.7s. On a busy machine the old figures were several times higher
- **storage:** the first start after upgrading builds an index of the usage the spend rollups read, so they never read the event payloads again (7s on a 460 MB store; other tokenops processes wait for it), and adds a log of changed events that lets the daemon keep the glance's events in memory, reading only new and changed ones between polls. It keeps at most a month of events and lets them go after 10 minutes without a request
- **daemon API:** the first glance after the daemon starts, and the first after events change (a plan restamp, re-attribution at start, a retention pass), no longer re-reads a month of events: the daemon reads them in the background at start and afterwards re-reads only the events that changed. Measured on a copy of a 460 MB store on a busy machine (ranges over runs): the first `/api/glance` after start 0.5–1.2s → 0.14–0.5s (a glance that arrives while the background read is still running waits for it), after an update of 5 events 0.55–0.88s → 0.04–0.07s, after a restamp of 537 events 0.55–0.68s → 0.04–0.10s, after a retention delete of 148,000 events 0.5–0.77s → 0.04–0.09s. A retention delete logs nothing and costs what it did (3.2s for those 148,000 events either way)
- **daemon API:** a spend summary or series reads its window once instead of three times, with byte-identical answers: `/api/spend/summary?since=720h` 0.15–0.21s → 0.08–0.14s and `/api/spend/series?since=720h&bucket=day` 0.19–0.37s → 0.08–0.15s on the same store

## 0.101.2 - 2026-10-08

### Added

- **menubar:** Refresh, in the panel (⌘R) and the right-click menu, asks the daemon's usage readers to poll now instead of re-reading readings up to 15 minutes old, then reads again as the new ones arrive; the panel says what it asked. Behind it, `POST /api/sources/refresh`, accepted once every 30 seconds

### Security

- **keychain:** TokenOps asks for Keychain access only when you start it. The MCP usage-meter setup no longer reads a browser, which opened its "Safe Storage" Keychain item so an agent could raise the macOS prompt unasked; the daemon re-reads the browser only for a claude.ai meter you connected from it, not for a pasted session, which stops when it expires and says how to reconnect. The setup commands name the item before macOS asks, and the CLI guide lists every case
- **keychain:** the daemon never shows a Keychain prompt. Its reads of the browser's "Safe Storage" key and of Claude Code's sign-in are quiet (Security.framework, with interaction forbidden): when macOS would ask, after an upgrade or when Claude Code renews its sign-in, the read is skipped and the stale-reading finding says to run the setup again. Only a setup command you run prompts, and one refusal stops it asking for other browsers. `keychain.disabled` (or `TOKENOPS_KEYCHAIN_DISABLED=1`) turns every Keychain read off
- **proxy:** the daemon refuses requests a web page could send it. A request whose Host is not this machine (DNS rebinding), whose Origin is not local, or that a browser marks cross-site gets 403, so a page can no longer relay through your provider routes or write spend into your history. A reverse-proxy name goes in the new `allowed_hosts`; the daemon warns at start when `listen` is reachable from the network without TLS
- **dependencies:** Go 1.26 and golang.org/x/crypto v0.57.0, which fixes GO-2026-6355 and GO-2026-6354
- **release:** the npm packages are built only after every archive matches the release's `checksums.txt`, and only when all four platforms are present; npm publishes by trusted publishing, with no token
- **security scanning:** nox is the one security gate, now running its reachability, taint-analysis and dependency-confusion plugins (installed plugins did not run before); the separate govulncheck step is gone, and CI scans with nox 1.48.1
- **docs site:** vite, vue and source-map-js upgraded past four high-severity advisories (build-time only)

### Changed

- **claude code sign-in:** `tokenops vendor-usage setup claude-code` reads Claude Code's Keychain item only with `--keychain`; without it, only `~/.claude/.credentials.json`. `--no-keychain` is deprecated: it is now the default
- **spend:** `tokenops spend --forecast` projects the daily totals `tokenops_forecast` projects. It fitted one point per model per day, so its numbers differ, and are right, from this release; with `--until` it projects from that date, and with too little history it says so instead of printing nothing (`forecast_note` in `--json`)
- **queries:** a capped query returns the newest rows, not the oldest: `tokenops optimizations --limit`, the MCP optimizations tool and verify showed the start of the window instead of its end
- **building from source:** needs Go 1.26 (the toolchain directive downloads it)
- **routing:** `tokenops routing proposals` gives the answer `tokenops_routing` gives: the text names what each upgrade adds per million tokens, or why its price could not be checked, and `--json` emits `{pending, note}` with the question to put to you, where it printed the approval log's raw records
- **dx:** `tokenops dx --json` emits the report `tokenops_agent_dx` returns, `{window, metrics, grades, recommendation}`; it carried the metrics alone, which now sit under `metrics`

### Fixed

- **verify:** `tokenops_verify` and `tokenops_records` (view=verify) take `all` to compare every transcript and event, as `tokenops verify --days 0` does; their documented `days: 0` meant the 30-day default, so older work could not be compared
- **story:** `tokenops_story` and `/api/story` give each task `context_carried_tokens`, as `tokenops story --json` does; `limit: -1` returns every task, where the documented `0` meant the default ten
- **plan:** `tokenops plan headroom` answers from what the vendors report when no plan is bound, as the MCP tool does, instead of refusing with "no plans configured"; glance, plan headroom, verify, otel and the plan history read the configured `storage.path` instead of always `~/.tokenops/events.db`
- **anthropic:** `tokenops vendor-usage backfill` stores the whole window it reports; it read one page of the Admin usage report, the first 24 of 168 hourly buckets. The live Admin poller reads every page too, instead of catching up a page per poll
- **task:** `tokenops task list --metrics` reads the store every other command reads; it always opened `~/.tokenops/events.db`, whatever `TOKENOPS_STORAGE_PATH` said
- **scorecard:** the MCP tool and `/api/scorecard` grade the agent KPIs (confirmation-gate, regenerate, tool-success and destructive-action rates) as `tokenops scorecard` always did; they graded the same week on four fewer metrics. `tokenops scorecard` reads the configured `storage.path` instead of always `~/.tokenops/events.db`
- **scorecard, coach:** transcripts last written before the window are no longer read; a seven-day scorecard over 2.1 GB of history went from 14.5s to 7.2s
- **coach:** `coach prompts`' average turn counts only the turns inside the window; it counted every turn in each file written during the window, and none from a session still running after it
- **coach, eval:** `coach replies` and `tokenops eval` print their rows in one order; tied sessions and the per-optimizer and drift rows came out in a different order each run
- **routing:** the route guard tiers models by the card the cost engine prices with, the negotiated rates in `pricing.path` included; it read the latest pricing snapshot alone, so a model the operator pays little for still tiered as a flagship
- **pricing:** `pricing show/diff/lint --snapshot/--from/--to` accept the timestamp `pricing show` prints (`2026-09-15T00:00:00Z`); only a bare date matched before. `pricing refresh --source` names every known source in its error
- **attribution:** the startup correction for Codex moved every turn of a session on a gateway such as Fireworks to that gateway, including the OpenAI models Fireworks runs on your own key, and undid live ingestion's correct attribution at every start. Turns are now decided per model; turns it moved go back to OpenAI, and turns from before endpoints were known gain their endpoint and are billed per token rather than covered by the ChatGPT plan
- **budgets:** an exceeded budget is recorded once per window. The watcher raised `budget.exceeded` on every tick (every 15 minutes) and after every restart, at the 75% warning and on a forecast breach too, so the audit log filled with budgets "exceeded" that were not; a token budget never raised one. It now fires once, at or past the limit, in tokens for a token budget, and not again when the audit log already has it
- **workflows:** reading a workflow trace no longer stores a `workflow.observed` domain event, so the event counters stop counting views
- **read guard:** each prevented re-read is published once, not every two minutes; with OTel event export on, a collector received the whole read-guard history again every tick
- **plans:** the unconfigured-plan hint no longer offers `TOKENOPS_PLAN_<PROVIDER>` as applying without a restart; set in a shell it never reached the daemon
- **config:** a leading `~` in `storage.path`, `pricing.path` and the other configured paths is expanded, as the configuration guide writes them; the daemon opened a directory literally named `~`, and a `~` pricing override failed to load
- **fmt:** the MCP tools `tokenops_fmt_analyze` and `tokenops_fmt_learn` use the formatters your config defines, as the CLI does; a command you had written a formatter for showed as unhandled and came back as the next formatter to write. `tokenops fmt --emit` records into the configured `storage.path`, not always `~/.tokenops/events.db`
- **usage meter:** connecting claude.ai's usage meter through the MCP tool keeps the browser session it reads, with its bot-check clearance, as `vendor-usage setup claude-subscription` does; it verified without the clearance and stored the session as if pasted
- **spend:** prompt-cache writes are priced at their own rate, 1.25× input for a five-minute write and 2× for a one-hour one on Anthropic, where they were priced as plain input; the Admin API poller also counted cache reads at the full input price and left cache writes out of input. Reported Anthropic spend and API-equivalent value go up, and historical Claude Code turns re-price with their writes
- **proxy:** request bodies over 4 MiB are forwarded intact; the proxy forwarded only the first 4 MiB, so the request failed or hung. Anthropic cache reads and writes now count as input, where proxied cache-heavy turns were priced as a few dozen tokens
- **analytics:** plan-covered value and recomputed costs price each event at the rate card in force when it ran; they used the oldest card, so models a pricing refresh added showed as unpriced and repriced models kept their old price
- **daemon:** a shutdown that outlasts its timeout (a long stream) still drains queued events and closes the store, instead of losing them
- **storage:** one malformed event no longer loses the up to 63 good ones in its batch; it is skipped and counted
- **headroom:** a store read that fails is reported, instead of "no plans configured"
- **checkup:** a usage source that exists but cannot be read is named in the warnings instead of looking like no usage, and a read cut short says its totals are low
- **claude code:** the poller's memory of turns it has seen is bounded to seven days and 200,000 entries; it grew for as long as the daemon ran
- **commits:** cost per commit no longer credits other people's commits to you (`bob@x.com` matched `jimbob@x.com`), and commits on `feat/…` and `fix/…` branches show their branch
- **opencode:** session directories honour the time window instead of listing every directory opencode ever used
- **spend:** consumers that tie are ranked by name, not in a different order each run
- **routing:** the gated-routing hint names `tokenops routing proposals` and the `tokenops_routing` tool; it named a command that does not exist
- **windows:** the Windows build compiles again
- **menubar:** on macOS 27 a click on the icon opened the panel in the middle of the screen, like a window; it opens under the icon again
- **menubar:** each coach finding's mark says what it means on hover; the faint dot in front of results such as "The read guard refused 255 re-reads" (level: for your information) is now a ring

## 0.101.1 - 2026-10-06

### Fixed

- **npm:** the launcher is `@klarlabs-studio/tokenops`: npm refused the unscoped name `tokenops` as too similar to an existing `token-ops`, so v0.101.0 published its four platform packages and no launcher. `npx @klarlabs-studio/tokenops checkup` runs the checkup with nothing installed first

## 0.101.0 - 2026-10-06

### Added

- **npm:** `npx tokenops checkup` with nothing installed first. The `tokenops` package launches the binary from one of four platform packages (`@klarlabs-studio/tokenops-{darwin,linux}-{arm64,x64}`), unpacked from the release's own archives, so npm ships what GitHub and Homebrew ship; published with provenance from the release workflow
- **checkup:** `tokenops checkup`, a week of agent work in one read, before any setup: tokens and their value at API prices per harness and model (Claude Code, Codex, Gemini CLI, opencode), the sessions' DX grade, and each leak with the command that fixes it — re-reads of unchanged files, instruction files re-read on every turn, lookups on a flagship model. It needs no config, daemon or store, sends nothing, and says so when a fix is already installed

## 0.100.0 - 2026-10-06

### Added

- **plans:** several sources per provider, tried in order (ADR 0011). Every plan window carries its `source`, `observed_at` and `stale`. Where the claude.ai meter and Claude Code's status line both report a window, the newer reading wins. A window from a polling source silent for more than 30 minutes is stale: the cards and the menu bar show its age in place of its pace, it raises no pace warning or alert, and a plan whose every window is stale raises the finding "Claude's plan reading is 20h old" with how to get it back
- **claude usage meter:** a pasted session falls back to the browser's session when claude.ai refuses it, as a browser-read one already did; `browser: none` turns that off
- **claude code sign-in:** an opt-in source of Claude's plan windows, `tokenops vendor-usage setup claude-code`, the way CodexBar reads them. It reads Claude Code's own OAuth token from `~/.claude/.credentials.json` or, on macOS with your leave, the Keychain; holds it in memory only; sends it only to `api.anthropic.com/api/oauth/usage`; and never refreshes it, since that would sign Claude Code out. It polls every 10 minutes, honours `Retry-After`, does not ask the Keychain again for six hours after a declined prompt, and its readings merge with the status line's and the meter's, newest first
- **codex app server:** a second source of Codex's plan windows, on by default: every 15 minutes TokenOps asks `codex -s read-only -a never app-server` for `account/rateLimits/read`, so the windows stay current between turns. Codex signs its own request; TokenOps reads no credential. The binary is found on PATH or where installers put it (`~/.local/bin`, Homebrew), since launchd's PATH hides them; `vendor_usage.codex_app_server.enabled: false` turns it off
- **menubar:** a plan whose every window has gone stale alerts once that its reading stopped, with the fix, and once when it is back
- **plans:** Claude's `iguana_necktie` window is its cloud credits, shown as "Cloud credits"

- **menubar:** alerts. A window notifies once as it drops to 20% left, to 5% and to used up, with its reset and when it runs out at this pace; one that alerted says so again when it resets. A spend limit alerts the same way. On by default; untick Alerts in the right-click menu to stop them

### Fixed

- **coach:** on a flat-rate plan the coach no longer falls back to dollars when it cannot read the plan's window. It said "$400.99 API-equivalent — 800% of the default $50 session ceiling, and not a charge… /compact" at 19% context; it now says once every six hours, across sessions, how old the plan reading is and how to get it back ("Claude's plan reading is 20h old… sign in to claude.ai in your browser, or run `tokenops vendor-usage setup claude-subscription`")
- **claude usage meter:** claude.ai answers an expired session with a 403 `account_session_invalid`, not a 401. It is now treated as an expired session, so the meter refreshes the session from the browser as it does for a 401, and says so; before, it logged a generic failure every five minutes and never tried the browser
- **sources:** a poller refused on every attempt for 15 minutes is `failing`, however many events the window still holds from before. The claude.ai meter was refused for 20 hours and reported `healthy` on the previous day's readings
- **glance:** a used-up window says "used up" (pace status `used_up`) instead of "out in" an empty duration or "runs out in 0m"; a window claude.ai reports under an internal codename is shown as "other limit", with the vendor's key in `vendor_label`

## 0.99.0 - 2026-10-06

### Added

- **menubar:** the panel reads like CodexBar's, in the Klarlabs palette: the account each plan's client is signed in with in the header, every window as a bar filled to the share left with a tick where an even pace would leave it, "N% in reserve" or "over pace" with "lasts until reset" or "runs out in", four figures (today, the last 30 days' cost and tokens, today's tokens), the last 30 days as a chart, the top model, and the coach. The icon is two rings for the busiest plan, its week outside and its session inside, each filled to the share left. `GET /api/glance` carries `accounts` (Claude Code's signed-in email; Codex keeps its account only inside its sign-in token, which is not read)
- **otel:** the daemon pushes derived metrics to an OTLP/HTTP collector every `otel.interval`: plan window utilization and pace, usage and its value per provider, session grades, the coach's findings and cost per commit. Figures only, checked against a stock OpenTelemetry Collector; `tokenops otel` prints every figure that would be pushed. Forwarding every event is now opt-in (`otel.events: true`); before, `otel.enabled` forwarded events and pushed no metrics
- **commits:** what each of your commits cost. `tokenops spend --by commit`, `GET /api/spend/commits` (subjects withheld) and `tokenops_spend` (view commits) join agent work to commits by place and time: a turn belongs to the repository its session ran in and to the next commit you made there within a day, across local branches, so a squash-merged change carries the work of its branch. Work after your last commit, with no commit within a day, outside a repository, or from a session whose directory is unknown is reported apart rather than dropped. Reads only the clients' own records and `git log`; nothing new is stored

### Changed

- **plans:** windows are shown as the share **left** everywhere a person reads them — the menu bar, `tokenops glance` cards and `--brief`, the statusline, the coach's findings and the MCP text — with bars that shrink as a window fills. The JSON keeps `used_pct`; context stays a used gauge

### Fixed

- **opencode:** opencode 2 showed "Plugin must export a default definition with an id and an effect or setup function" on every start, for the plugin tokenops writes for opencode 1.x. One file now serves both: its default export carries `server` for 1.x and `setup` for opencode 2, checked on opencode 1.18.32 and 2.0.24 with the hooks firing on each. The daemon brings an older generated plugin up to date when it starts, keeping its hooks, binary and budget and folding in the separate `tokenops-v2.js`, so an upgrade repairs it with no reinstall; a plugin tokenops did not write is never touched
- **analytics:** plan-window readings (the claude.ai usage meter, account readers) are stored as prompt events with no model and no tokens, and were counted as requests and listed as an unpriced Claude model — 2,189 of a month's requests here. Usage queries now count only events that carry usage; usage with tokens but no model still counts and still shows as unpriced
- **dx:** `GET /api/dx` and `tokenops_sessions` (view dx) answer the default week from the daemon's background analysis when it is under six hours old, as `tokenops dx` does, instead of reading every transcript per call
- **opencode:** opencode 1.18 creates `session_message` before it moves sessions to `session_v2`, and the reader joined `session_v2` whenever `session_message` existed, so the whole read failed and every opencode session was missing from spend, dx, story and coaching. It now joins whichever session table holds the directory; on this machine that brings back 54,149 messages

## 0.98.1 - 2026-10-05

v0.98.0 was tagged but its release build failed before publishing anything; 0.98.1 is that release.

### Fixed

- **release:** the macOS job built `TokenOps.app` in the wrong directory, so v0.98.0 published no binaries and no cask update (#544)

## 0.98.0 - 2026-10-05 (not published)

### Added

- **menubar:** the menu bar shows the icon alone, its ring filled to the busiest window; a click opens the panel with every plan's details, hovering lists each window's share and reset, and a right click has Refresh, Launch at Login and Quit
- **menubar:** the menu bar app ships in the macOS release and the Homebrew cask; `tokenops menubar` installs it to `~/Applications` and opens it, and upgrades refresh it. It is ad hoc signed, not notarized; the cask clears its quarantine flag as it does the CLI's

### Changed

- **cli:** every visible command has examples in its help, checked by a test that parses each one against the command tree. Identifier flags all end in `-id` (`--workflow-id`, `--agent-id`, `--session-id`, `--decision-id`); `scorecard --since-days` is `--days`; `verify --idle-gap` takes a duration like `story --idle-gap`
- **mcp:** the server sends instructions and a title: which tool to reach for first, how to bracket a task, and which tools change settings and need the operator's say
- **mcp:** sixteen tools instead of fifty, each answering one question and picking its slice with a `view`, `action` or `setting`: `tokenops_glance`, `tokenops_spend`, `tokenops_sessions`, `tokenops_status`, `tokenops_explain`, `tokenops_records`, `tokenops_rules`, `tokenops_fmt`, `tokenops_pricing`, `tokenops_prepare_work`, `tokenops_review_work`, `tokenops_outcome`, `tokenops_routing`, `tokenops_configure`, `tokenops_coach` and `tokenops_experiment`. Every tool now has a title, annotations (`readOnlyHint`, `destructiveHint`, `idempotentHint`, `openWorldHint`), an output schema and a description for every parameter; a parameter that does not apply to the chosen view is refused with the ones that do. What an agent reads of the definitions — names, descriptions, input schemas — drops by about 40%. `tokenops_glance` gains the coach's findings as a view. The developer tools (`eval`, `replay`, `coverage_debt`, `rules_bench`) and `tokenops_help` left MCP; they remain CLI commands
- **cli:** `tokenops --help` groups commands by what you are doing (every day, set up, coach and routing, look closer), most used first, with a short start-here guide; every command's one-line description is rewritten in plain words. The hooks other programs call, the MCP server, the daemon's foreground process and TokenOps' own development tools are left out of the list but run as before, and the daemon overrides (`--listen`, `--tls`, …) are named once instead of under every command
- **cli:** `tokenops coach stats` replaces `coach-hook stats` and `read-guard stats`: both ledgers in one view (`--json` gives `budget` and `read_guard`). `tokenops explain` answers a decision's ID as well as a term, and `decision explain` is gone. The hook entry points (`coach-hook hook`, `read-guard hook`, `route-guard hook`) are unchanged, so installed hooks keep working
- **cli:** `tokenops --version`, and `--json` on every command that reads: `mode` (the API's `GET /api/mode`), `plan list` and `plan catalog`, `budget list`, `provider list`, `preferred-model list`, `routing proposals` and `routing rule list`, `daemon status`, `hooks status`, `pricing diff` and `pricing lint`, `optimizations`, `version`. A test holds every new read command to it
- **dx:** `tokenops dx` answers the default week from the daemon's background analysis when it is under six hours old — in under a second instead of minutes; `--fresh` reads the transcripts now

### Fixed

- **cli:** the global `-c/--config` now reaches every command that writes config. Commands that changed config read only their own `--config-path`, so `tokenops -c other.yaml plan set …` wrote to the default config while looking like it worked; `--config-path` and `fmt learn --config` are gone in favour of the one flag
- **mcp:** responses are bounded and structured. `tokenops_fmt` (learn) returned 190 KB and the audit view 139 KB, past what a client accepts from one call; learn now lists the top 20 per list with totals (`limit` to change it) and the audit view defaults to the 50 newest entries. `tokenops_spend` burn and `tokenops_glance` session_budget came back as text; they return their figures
- **menubar:** the icon appears at once instead of after the first daemon read, which on a busy machine could take minutes

## 0.97.0 - 2026-10-04

### Changed

- **cli:** `tokenops glance` cards are laid out like CodexBar's: vendor, source and plan; each window's share, a full-width bar, its reset and its pace; then spend, credit and cost today and over 30 days, with unpriced usage marked. `--brief` gains a pace column and both list the busiest plan first. The glance-wide insight no longer heads every card (#531)

### Added

- **findings:** the coach's findings under the glance cards, in the menu bar panel and at `GET /api/findings`: a window that runs out before its reset and a plan with room for the work, files re-read unchanged, sessions past their budget, the session analysis's one recommended change, unreadable session sources, advice the coach went quiet on, and what an observing coach would have said. The daemon runs the session analysis in the background every three hours. `tokenops glance --findings` lists them all (#532)
- **plans:** every vendor window carries its pace (`pace` in the glance and headroom payloads): on pace, behind and lasting to the reset, or ahead and when it runs out. The CLI and the menu bar show the same answer (#531)

## 0.96.0 - 2026-10-04

### Added

- **menubar:** a modern panel in the Klarlabs palette: a tab per plan, each window with its reset and pace (when it runs out at this rate), extra usage, credit left, and cost today and over 30 days; usage on models without a list price is left out of the money and the panel says how much (#528)

### Fixed

- **pricing:** the models Codex runs on are priced — `gpt-6.1-sol`, `gpt-5.6-sol` (promotional, through at least 2026-11-21), `gpt-5.6-terra`, `gpt-5.6-luna`, `gpt-5.5`, `gpt-5.5-pro` — from OpenAI's Standard table, verified 2026-10-04. Most Codex requests were unpriced and its cost read near zero; it applies to past usage too

## 0.95.0 - 2026-10-04

### Added

- **cli:** `tokenops glance` draws every plan as terminal cards: a gradient bar for each window the vendor reports with its reset, spend against a limit, credit left, busiest first, laid out to fit the terminal. Bare `tokenops` shows it once set up. `--brief`, `--json`, `--color` (#526)
- **vendorusage:** Gemini CLI's chat recordings are read for each model turn's tokens; init turns the reader on where Gemini sessions exist (#523)
- **menubar:** a menu bar app on Vitra (`apps/menubar`, built from source for now): the busiest window next to the icon and a panel with every plan, from the daemon API (#525)

### Fixed

- **headroom:** one store read per answer instead of nineteen; `GET /api/glance` took up to two minutes in a daemon busy ingesting, and now answers in a fraction of a second (#524)

## 0.94.0 - 2026-10-03

### Added

- **init:** Plans are bound from what the clients report (Claude Code's account tier, Codex's `plan_type`), shown with their evidence and never over a plan you bound. In a terminal, init then asks only what nothing on the machine could answer: an ambiguous plan, what you pay, a spend limit nothing reports, the coach preset, and whether to supervise the daemon. `--yes` asks nothing; running out of input is never consent (#520)
- **routers:** Where an external router chooses the model (FireRouter, OpenRouter Auto), TokenOps stands down: the route and subagent guards leave those turns alone, routing advice answers `stay` with `decided_by`, and the coach names the router (#521)

## 0.93.0 - 2026-10-03

### Added

- **accounts:** Coding plans show the windows the vendor reports, read with the key the harness already sends it: z.ai GLM Coding Plan, Kimi Code, MiniMax Token Plan, Synthetic and Chutes. A provider that reports a plan but has none bound shows as `subscription`. DeepInfra and Vercel AI Gateway report balance and spend (#517)
- **accounts:** Gateways a harness points at are recognised by their health route, without the key, and then read for the key's own budget at that same address: LiteLLM, Bifrost and ClawRouter (#518)

## 0.92.0 - 2026-10-03

### Added

- **headroom:** Claude's 5-hour and weekly windows, and a Claude apps gateway's spend limit, come from Claude Code's own status line, with no claude.ai login; merged per window with the usage meter (#507)
- **api:** The daemon API serves every surface that is not an agent (ADR 0010): glance, plan headroom and session budget (#508); status, mode, coach, config, data sources, vendor usage (#509); agent DX, story and prompt scoring with the operator's words withheld (#510); top consumers, burn rate, scorecard, pricing (#511); routing proposals and decision explanations (#512)
- **api:** Changes through the API: mode, budgets, routing rules, plans (#513); preferred model, routing decisions, outcomes, coach (#514). Token-only, JSON-only, unknown fields refused, audited as `config_change` by `api`
- **api:** An OpenAPI 3.1 contract generated from the handlers (`docs/api/openapi.json`) and a Daemon API guide page, both held to the served routes by tests (#515)

## 0.91.0 - 2026-10-03

### Added

- **headroom:** Every window the vendor reports, as shares used with their reset: Claude's 5-hour, weekly and model-scoped weekly, Codex's windows; the busiest sets the risk (#503)

### Fixed

- **headroom:** Windows reported as a percentage with no message cap (Codex) are shown, with readable reset times (#502)
- **budget:** The session budget advises from the busiest vendor window, and no message count is derived from a percentage (#504)

## 0.90.0 - 2026-10-03

### Added

- **headroom:** Every provider billed per token this month shows as pay-as-you-go without setup, its rows named by provider (#499)
- **spend:** OpenRouter's key spend and cap, and DeepSeek's and Moonshot's prepaid balance, read with the keys the harnesses already use (#500)

### Fixed

- **headroom:** Pay-as-you-go counts every turn an API key was billed for, through any endpoint (#499)

## 0.89.0 - 2026-10-03

### Added

- **explain:** `tokenops explain [term]` and the `tokenops_explain` MCP tool say what each figure means, how it is worked out and how to read it (#495)
- **spend:** The Fireworks account's spend and limit are read without setup, and headroom shows Fireworks as pay-as-you-go (#496)

### Fixed

- **statusline:** Install and uninstall say what happened in plain words, not the wrapped command's paths (#494)
- **dx:** Cursor is no longer reported as unreadable when none of its sessions fall inside the window (#494)
- **storage:** Headroom, the scorecard and the window probe read the whole range, not the oldest 100,000 events (#497)

## 0.88.1 - 2026-10-02

### Fixed

- **dx:** Read Cursor messages whose createdAt is a string, as current Cursor builds write it; every bubble was read as an unknown schema (#493)

## 0.88.0 - 2026-10-02

### Added

- **opencode:** Read opencode 2.x's store alongside 1.x's, each message once (#488)
- **opencode:** A plugin for opencode 2 (read-guard, route-guard), next to the 1.x one (#489)
- **statusline:** TokenOps' line under Claude Code's prompt, in Klarlabs colours, with subagent rows; `init` installs it, wrapping an existing status line (#490)

### Fixed

- **statusline:** An uninstall is remembered, so `init` does not put it back (#491)

## 0.87.0 - 2026-10-01

### Added

- **attribution:** A dated route history decides each Claude Code turn's endpoint and plan; a plan covers only its vendor's own endpoint (#479)
- **attribution:** Codex sessions on a custom model_provider are that provider's (#480)
- **providers:** z.ai, opencode Go and Zen, Kimi, MiniMax, Alibaba, DeepSeek, Cerebras, Synthetic and Chutes: endpoints, coding plans and prices (#481)
- **init:** Turn on the local transcript readers whose sessions are present (#482)
- **plans:** Spend limits are dated, and any provider can have one (`pay-as-you-go`) (#483)
- **mcp:** The spend summary shows the operator's currency and its rate (#484)
- **docs:** ADR 0009 accepted with part 1 as built; gateways in the guides (#486)

### Fixed

- **attribution:** Claude Code turns a gateway served are billed by the gateway (#477)
- **pricing:** Gateway turns are priced at the gateway's own rate, from models.dev and pinned Fireworks rows (#478)
- **init,spend:** `--no-wire` turns readers on; no value-per-plan ratio over cents (#485)

## 0.86.2 - 2026-10-01

### Fixed

- **plans:** The daemon corrects usage recorded as covered at $0 under a plan billed at API rates on its own, at start, and audits each correction as `cost_correction`; no command needed (#476)

## 0.86.1 - 2026-10-01

### Added

- **plans:** ChatGPT Pro is $100, $200 or $500 (`gpt-pro-500` added), and headroom flags a binding the plan type Codex reports contradicts (#470)
- **docs:** ADR 0009, endpoints, routers, and billers (#471)

### Fixed

- **plans:** Usage-based Enterprise is billed at API rates, not covered by its plan: real cost, the spend limit and signal quality were reading $0, 0% and low (#472)
- **dx:** Read every client a store failure does not affect; the MCP dx and story tools return partial results with warnings instead of "internal error" (#473)
- **docs:** README, CLI reference and changelog caught up to v0.86.0 (#469)

## 0.86.0 - 2026-10-01

### Added

- **money:** Show every total in your currency, with the rate it used (#468)

## 0.85.0 - 2026-10-01

### Added

- **plans:** Record what you pay, in your currency (ADR 0008) (#467)
- **plans:** Plan history, backdated switches, and plan prices (ADR 0008) (#466)
- **dx:** Split instructions by model and reasoning effort (#465)

## 0.84.0 - 2026-09-30

### Added

- **routing:** Move requests off models the policy rules out (ADR 0007) (#464)
- **routing:** Model policy rules models out of every route (#463)

## 0.83.0 - 2026-09-30

### Added

- **coach:** Presets set the whole coach and wire every agent (#462)
- **coach:** Context power sets where every agent compacts (ADR 0006) (#461)

## 0.82.0 - 2026-09-29

### Added

- **coach:** Show the live quota window and the next tip in coach status (#459)

## 0.81.0 - 2026-09-29

### Added

- **coach:** Live compact tip after a long stretch near the ceiling (#458)

## 0.80.0 - 2026-09-29

### Added

- **coach:** Models ask proposes subagent moves for approval (ADR 0006) (#455)
- **waste:** Compact_earlier finding names the cost of compacting late (ADR 0005) (#453)

### Fixed

- **route-guard:** Rank the session's own model with the configured list (#456)

## 0.79.0 - 2026-09-28

### Added

- **coach:** Record tip follow-through and quiet ignored early tips (#452)
- **coach:** Record follow-through and quiet ignored advice (ADR 0006 step 5) (#451)

## 0.78.0 - 2026-09-28

### Added

- **coach:** Models autonomous moves subagents to a cheaper model (ADR 0006 step 4) (#449)
- **coach:** Verbosity levels change what the coach says (#448)

## 0.77.0 - 2026-09-28

### Added

- **coach:** One coach with autonomy and verbosity dials (ADR 0006, step 2) (#447)

### Fixed

- **authority:** Report the read guard from coaching.delivery (#444)

## 0.76.0 - 2026-09-27

### Added

- **coach:** Speak quota, not dollars, on flat-rate plans (#443)

### Fixed

- **test:** Sandbox XDG directories in CLI tests and the config matrix (#442)

## 0.75.1 - 2026-09-27

### Fixed

- **mcp,eval:** Readable tool errors, embedded eval suites, MCP tools in the config matrix (#440)
- **coaching:** Stop waste findings that measure session length (#438)

## 0.75.0 - 2026-09-27

### Added

- **storage:** Log slow write-lock waits and holds per process (#436)

## 0.74.3 - 2026-09-27

### Fixed

- **config:** Reject unknown smart-routing interventions (#434)
- **daemon:** Require the API token when storage is disabled (#433)

## 0.74.2 - 2026-09-27

### Fixed

- **daemon:** Skip stored events when pollers re-read history (#432)

## 0.74.1 - 2026-09-27

### Fixed

- **events:** Stop losing rows to store lock contention (#431)

## 0.74.0 - 2026-09-27

### Added

- **workflows:** Propagate prepared IDs through Claude bridge (#427)

### Fixed

- **proxy:** Ignore auxiliary provider requests (#428)

## 0.73.1 - 2026-09-27

### Fixed

- **daemon:** Confirm health after supervised restart (#423)

## 0.73.0 - 2026-09-27

### Added

- **mcp:** Connect work preparation and review (#422)

## 0.72.5 - 2026-09-27

### Fixed

- **plans:** Harden Claude subscription polling (#421)

## 0.72.4 - 2026-09-27

### Fixed

- **telemetry:** Harden Claude request import (#420)
- **release:** Bypass unsafe Relicta publish (#419)

## 0.72.3 - 2026-09-27

### Fixed

- **release:** Disable Relicta native tagging (#418)

## 0.72.2 - 2026-09-27

### Fixed

- **release:** Guard signed Relicta publishing (#417)
- **plans:** Standardize Claude subscription naming (#416)
- **plans:** Add portable Claude meter setup (#415)
- **plans:** Decode Claude unified limits (#414)
- **plans:** Preserve Claude quota window labels (#413)
- **plans:** Honor vendor-reported quota windows (#411)

## 0.72.1 - 2026-09-26

### Fixed

- **proxy:** Preserve incompatible Anthropic routes (#408)
- **proxy:** Observe compressed provider responses (#407)
- **proxy:** Classify sanitized upstream errors (#405)

## 0.72.0 - 2026-09-26

### Added

- **proxy:** Measure streamed agent traffic (#402)

### Fixed

- **experiments:** Preserve multi-call evidence (#403)

## 0.71.0 - 2026-09-26

This release completes the source and live-validation work for ADR 0004. It
adds evidence-bounded guidance across the CLI and MCP surfaces, proves a
bounded randomized routing cohort against metered OpenAI traffic, and tightens
the attribution and verification rules that keep optimization claims honest.

### Added

- **Work-aware CLI and MCP guidance.** Status, review, preparation, resource
  glance, and work-insight surfaces now compose the same evidence-aware control
  loop instead of presenting disconnected counters. (#380–#386)
- **Outcome-gated adaptive routing.** Experiments bind randomized arms to full
  executions, compare only complete pairs, account for reported human
  attention, and require trusted outcomes before autonomous route learning.
  (#352–#357)
- **Canonical work and event correlation.** Native domain envelopes preserve
  actor, work, execution, intervention, and outcome relationships through the
  durable event store. Legacy history can be imported without retaining a
  second event-writing path. (#358–#369)
- **Content-safe JSON outcome verification.** `tokenops outcome check-json`
  records whether a response matches an expected JSON value without retaining
  the response body. (#399)

### Changed

- **The daemon runtime is split into supervised lifecycle components.** Event,
  retention, vendor-usage, pricing, read-guard, spend, and window-probe workers
  now report their own health instead of disappearing behind one process-level
  status. (#370–#378)
- **Subscription names match vendor product names.** OpenAI plans use
  `gpt-plus`, `gpt-pro`, `gpt-pro-5x`, `gpt-pro-20x`, and `gpt-business`;
  Anthropic plans use `claude-pro`, `claude-max-5x`, `claude-max-20x`, Team,
  and Enterprise variants. Existing unambiguous spellings remain deprecated
  aliases. (#399)
- **Background learning is more conservative.** Formatter projections remain
  distinct from observed recovery evidence, and the Phase 5 decision loop
  learns utility only from explicit outcomes. (#390–#391)

### Fixed

- **Claude Opus 5.5 is priced independently from Opus 5.** Its verified
  $4/$20/$0.20 input/output/cache-read rates and 5% cache-read ratio no longer
  inherit the older Opus 5 price.
- **GPT-6 Sol and Luna use verified pricing.** Exact input, cached-input, and
  output rates are available to metered routing comparisons. (#399)
- **Provider-reported response usage wins over envelope estimates.**
  Non-streaming responses now attribute the authoritative model and token
  counts returned by the provider. (#399)
- **Randomized trials reject incomplete or failed evidence.** Verification
  excludes HTTP failures, partially applied route arms, and executions that
  cannot be durably tied to their randomized assignment. (#394–#396)
- **Synthetic proxy execution windows include their initiating prompt.** This
  closes the boundary gap that previously started an execution just after its
  prompt observation. (#399)
- **Plan-cost warnings distinguish unknown cost from zero spend.** Aggregates
  no longer repeat provenance caveats or present unpriced plan usage as a
  complete API-equivalent total. (#388–#389)

## 0.70.0 - 2026-09-20

The first five phases of ADR 0004 — TokenOps as an AI-work intelligence
and control system. Four of them close cases where TokenOps reported a
number, or a clean bill of health, that it had no basis for.

### Security

- **The `tokenops fmt` recovery store is no longer world-readable.** It
  holds the full raw stdout and stderr of every command it wraps, which
  is the broadest capture surface in the product, at `0644` in a `0755`
  directory, unpruned, for as long as the machine lives. A wrapped
  `printenv`, a verbose `curl` or a failing deploy script left its
  credentials there permanently. Now `0600` in a `0700` directory, with
  credential shapes redacted, pruned at 14 days. The learning index
  beside it and `domain-events.jsonl` were `0644` for the same reason
  and are now `0600`. (#339)
- **`config.yaml` gets its permissions repaired on every write.**
  `os.WriteFile` applies its mode only when it creates a file, so a
  config that predates the `0600` default kept its old mode while
  `vendor-usage setup` wrote new vendor credentials into it. All four
  paths now tighten what they find, not only what they create — the
  files already exist on every installed machine. (#339)
- **Credentials can be kept out of `config.yaml`.** `SECURITY.md` has
  said since v0.10.2 to use "environment substitution" for the Anthropic
  admin key. No code implemented it. All five credentials now read from
  the environment at load time, win over the file, and are never written
  back; `SECURITY.md` records the correction. (#339)

### Added

- **Reported numbers carry their provenance.** A new measurement type
  says whether a figure was observed, derived or estimated, and how much
  of the population it accounts for. Unknown no longer reads as zero.
  (#340)
- **Per-source ingestion health, as data.** `GET /api/sources` and the
  `tokenops_data_sources` MCP tool now report, per source, when it was
  last seen, when its reader last polled successfully, and what it last
  failed with. (#341)
- **Work, Actor, Execution and Outcome.** The domain-neutral primitives
  TokenOps had no representation of — Outcome had no non-test match
  anywhere in the tree. Without them TokenOps can only optimize what work
  consumes, with no way to notice it made the work worse. (#342)

### Fixed

- **`plan headroom` and `plan list` no longer reshuffle between runs.**
  The MCP tool sorted the configured providers; the CLI ranged the map,
  and Go randomises map iteration, so "the first plan" was a different
  plan from run to run. Both now call one implementation. (#343)
- **An unknown plan name is reported rather than skipped.** Both surfaces
  dropped it silently, which is how a typo becomes a plan that reports
  nothing and says nothing, forever. (#343)
- **A cost total no longer hides the models it could not price.** An
  unpriced model contributed `0` to the rollups feeding burn rate,
  forecast, top consumers and the dashboard, and the total presented
  itself as complete. `Summarize` reported that gap; `AggregateBy`, which
  those surfaces call, did not. (#340)
- **A proxy with no tokenizer no longer reports zero usage as though it
  counted.** Events now carry a token source, so zeros nobody produced
  are distinguishable from a request that consumed nothing. (#340)
- **An optimizer that cannot measure its own effect says so.** Token
  savings collapsed three outcomes into one integer: a counted saving, a
  counted no-saving, and a failure to count. The third returned `0` —
  indistinguishable from "no effect", with the confidence of a
  measurement. (#340)
- **A refused poller is distinguishable from an unused vendor.** Both
  produce no events. All four pollers tracked their last error behind a
  method with no call sites, and none recorded a success, so nothing
  could tell an operator which situation they were in. (#341)

### Changed

- **Adapters are ratcheted toward a capability layer.** `internal/cli`
  and `internal/mcp` each reached straight into the domain and each
  implemented their own orchestration, which produced divergence rather
  than duplication. An architecture test now records every direct
  adapter → domain import and fails on any new one, so the list can only
  shrink. (#343)

### Notes

- `GET /api/sources` is credentialed like every other `/api` route.
- No schema migration. The new event field is omitted when it carries no
  information, and events written before it existed read back as counted
  — which is what they were.

## 0.69.0 - 2026-09-20

### Security

- **Every `/api` route is behind the dashboard token now.** `/api/audit`,
  `/api/rules/analyze`, `/api/rules/conflicts`, `/api/rules/compress`,
  `/api/rules/inject` and `/api/domain-events` answered without a
  credential even when dashboard auth was configured. They were mounted
  beside the authenticated routes rather than inside them, and Go's
  router prefers an exact path over the `/api/` pattern the middleware
  wrapped, so the middleware never saw them. The daemon binds to
  loopback by default, which is what kept this local; a daemon bound to
  a LAN address served its own audit log to the network. `/healthz`,
  `/readyz` and `/version` stay open, as probes must. (#336)

### Changed

- **`tokenops events` and the `tokenops_domain_events` MCP tool now send
  the dashboard token.** They read it from the daemon's own URL hint, so
  nothing is asked of you. If you call `/api/domain-events` from a script
  of your own, it now needs `Authorization: Bearer <token>` or
  `?token=…`; `tokenops dashboard rotate-token` prints a fresh one. (#336)

### Fixed

- **The usage meter says when Anthropic's bot check refused it.** A
  refusal was reported as "no usage limits for this account", which sent
  you to look at your plan instead of at the request. It now names the
  fix: open claude.ai once in the browser the session came from, which
  renews the `cf_clearance` cookie. That cookie is tied to the browser's
  user-agent, so the two are sent together, and the daemon re-reads both
  from the browser when a request is refused rather than going quiet
  until you notice. (#336)
- **The keychain prompt waits as long as a person needs.** The daemon
  gives up after 15 seconds, because nobody is watching a prompt it
  raises; an interactive setup now waits three minutes. A single timeout
  had been cutting off the prompt the operator was reading. (#336)

### Notes

- The dashboard is unaffected: it authenticates with the session cookie
  it already exchanges the token for on first open.

## 0.68.1 - 2026-09-20

### Fixed

- **Setup no longer asks which organization to meter.** After reading the
  session from the browser, an account with more than one organization —
  a personal one beside a Console or Enterprise one — was asked to pick,
  which is a question the data already answers: only some organizations
  report usage at all. It now connects the one that does, says so when
  there were several, and takes `--org` to force another. A run with no
  terminal (an agent, a script) used to stop at that prompt. (#335)

## 0.68.0 - 2026-09-20

### Added

- **The Claude usage meter connects without a paste.** `tokenops
  vendor-usage setup claude-usage-meter` now reads the claude.ai session
  from the browser you are signed in with — Chrome, Arc, Brave, Edge,
  Chromium or Firefox. On macOS the system asks you to allow reading that
  browser's keychain entry, and allowing it is the whole interaction:
  nothing to find in developer tools, nothing to copy, nothing typed.
  `--browser <name>` picks one; `--paste` keeps the old prompt for a
  machine with no browser to read. (#333)
- **`tokenops_vendor_usage_setup` reads the same session**, so an agent
  can connect the meter without a login passing through the conversation.
  It reports which browser the session came from and never the key
  itself. (#333)

### Notes

- What the reader does: exactly the one cookie it is asked for, for
  claude.ai only. It never lists other cookies, works on a copy of the
  store so your browser can stay open, never writes to the browser
  profile, and copies the write-ahead file so a session from a sign-in
  moments ago is not missed. Declining the macOS prompt is reported as a
  refusal, not as "no session found".
- Safari keeps cookies in its own format behind macOS privacy controls
  and is not supported; use `--paste` there.

## 0.67.1 - 2026-09-20

Three answers that were confidently wrong, found by testing 0.67.0 against
real data rather than fixtures.

### Fixed

- **"Resets in 5h0m0s" was the window length, counted from whenever you
  asked.** A rolling window opens with its first message, so a reset
  nobody reported is now estimated from the first activity inside the
  window and marked as an estimate. An idle window reports no reset at
  all, and a reset Anthropic does report stays exact. (#331)
- **A Codex plan was graded on Claude Code's transcripts.** Headroom for
  `codex-plus` carried "Reads ~/.claude/projects" as its evidence, and its
  confidence came from data that says nothing about Codex. Each provider
  is graded by the sources that report on it; the proxy and MCP activity
  count for all of them. (#331)
- **Domain-event counts had no date.** The daemon replays its stored log
  at startup, so its counts are lifetime totals: 274 budget alerts from a
  budget deleted in June read as 274 happening now.
  `tokenops_domain_events` now reports when each kind first and last
  happened, and says to read that before treating a count as current.
  (#331)

## 0.67.0 - 2026-09-19

A full review of the MCP surface — the 41 tools an agent reaches TokenOps
through — found places where an agent was told something wrong, told to do
something harmful, or could quietly undo what the operator had set. This
release fixes all of them.

### Added

- **An out-of-date MCP server says so.** An MCP client starts its own
  `tokenops serve` and keeps it until the client restarts, so after an
  upgrade an agent can go on talking to the old version — on the machine
  that found this, a server from August, with every release since
  invisible to the agent. `tokenops_status` and `tokenops_version` now
  report when the running server is no longer the installed binary, and
  say to restart the MCP client. They also show the daemon's version
  beside the server's. (#324)
- **`tokenops_plan_set` and `tokenops_vendor_usage_setup`**: bind a plan
  and connect the Claude usage meter from an agent. The meter tool never
  takes the claude.ai session key as an argument — it is a login, and a
  tool argument lands in the agent's transcript. (#323)

### Fixed

- **An agent editing a budget could erase its ceiling.**
  `tokenops_budget_set` had no token limit and rebuilt the whole budget on
  every edit, so changing a token budget's warning threshold removed its
  limit and left a budget that could never fire. Edits now change only the
  fields given, token limits are supported, and a budget without a ceiling
  is refused — the same rule, and the same code, as `tokenops budget set`.
  (#326)
- **A healthy daemon was reported as missing.** The MCP server found the
  daemon only through a file the daemon writes at startup, and TokenOps'
  own test suite deleted that file on every run. The MCP server now also
  checks the configured address; a daemon only removes that file if it
  wrote it; and the tests no longer touch the real home directory. (#325,
  #326)
- **`tokenops_mode` could start a second daemon.** Switching to active
  mode started a new daemon whenever it did not see the running one, and
  when it did see it, told the operator to run `tokenops start` — which
  also starts a second one. It now restarts the supervised daemon, and
  only ever starts one where nothing is supervised and nothing answers.
  Several hints that recommended `tokenops start` now name the command
  that fits the machine. (#326)
- **Agent tools read the config as it was when they started.** After an
  agent changed a plan or connected the meter, `tokenops_config`,
  `tokenops_vendor_usage_status` and parts of `tokenops_status` went on
  reporting the old state. They now read it at the time of the call.
  (#324)
- **`tokenops_domain_events` always answered zero.** The counts live in
  the daemon, not the MCP server. It now asks the daemon, and says so
  plainly when no daemon answers. (#324)
- **Spend tools ignored subscriptions.** On a flat-rate plan,
  `tokenops_burn_rate` reported $0.00 for billions of tokens and
  `tokenops_top_consumers` ranked models by a cost that was zero for all of
  them. Both now lead with tokens and the API-equivalent value, as
  `tokenops spend` already did. (#327)
- **`tokenops_routing_advise` priced with the rate card built into the
  binary** rather than the daily-refreshed one it claimed to use. (#327)
- **`tokenops_help` listed 23 of 41 tools.** It lists all of them, and a
  test fails when a tool is added without an entry. (#327)
- **`tokenops_session_budget`** explains a plan without a rate-limit window
  (Claude Enterprise) instead of returning nothing, and shows the same plan
  every time rather than whichever a map iteration picked. (#327)
- **`days: 0` promised all history and gave seven days** in
  `tokenops_story` and `tokenops_agent_dx`. `all: true` reads all history.
  (#327)
- **Routing-rule errors name the argument**, and blank values are refused.
  (#327)
- **Daily and per-model cost breakdowns were wrong when events were stored
  without a cost.** A day only re-priced its first hour, and in a
  per-model breakdown each unpriced model was charged for every model in
  the bucket — $13.25 against $0.75 of real use in the test. Rows now add
  up to the total for the same window. (#328)
- **Settings an agent changes now apply without restarting its client**:
  which provider activity is attributed to after a plan is bound, waste
  thresholds, the replay pipeline and the coach tool's transcript folder.
  (#328)
- **No advice starts a second daemon.** Warnings that suggested
  `tokenops start` now name `tokenops daemon restart` or `tokenops daemon
  install`; `tokenops status` names the one that fits the machine. (#328)
- **The dashboard link keeps its auth token** when the daemon's address
  file is missing. (#328)
- **Agents can see why a call was refused.** Every refusal the tools
  explain — a budget without a ceiling, the Enterprise spend-limit rule, a
  bad `since` — reached the agent as "internal error", because the MCP
  library masks errors it is not told are the caller's to fix. They now
  arrive as tool errors the agent can read and correct; failures inside
  TokenOps stay masked. A rules tool pointed at a folder that does not
  exist is refused rather than reporting an empty result. (#329)

## 0.66.0 - 2026-09-19

The Claude usage meter reads what claude.ai actually sends. It was written
against a response shape nobody had observed, and its tests were built from
the same guess, so they could only agree with it. Checked against real
responses from a Claude Enterprise, a Claude Max and a personal chat-only
account, it had never read one correctly.

### Added

- **Claude Enterprise spend, from Anthropic.** On Enterprise, claude.ai
  reports what you have spent this month and your spend limit. Headroom now
  uses those figures for a spend-billed plan instead of estimating spend
  from token counts against a limit you typed in — no admin key needed.
  `plan headroom` says which you are looking at: spend *reported by the
  vendor*, or *estimated from token counts*. (#320)
- **`plan set anthropic claude-enterprise` needs no `--spend-limit`** when
  the meter is set up, because Anthropic supplies the limit. Without the
  meter, the typed limit still works as before. (#320)

### Fixed

- **Spend was never read.** The meter looked for field names the response
  does not have; the one reading ever stored on a real install was all
  zeros. (#320)
- **A window the plan does not have is no longer "0% used".** Enterprise
  has no 5-hour or weekly window; the meter turned those into 0% and
  headroom would have trusted it as Anthropic's own figure. Only what
  Anthropic reports is recorded now, and a reply the meter cannot read is
  logged and skipped instead of stored as zeros. (#320)
- **Readings no longer freeze.** Only the first reading after each 5-hour
  reset was ever kept — and on Enterprise, only the first reading ever — so
  headroom showed usage as it stood minutes after the reset. Every change
  is now kept. (#320)
- **The terminal and your agent give the same headroom.** `plan headroom`
  never used the vendor's window percentages, and the
  `tokenops_plan_headroom` tool never read the Enterprise spend limit, so
  an agent was told no limit was configured when one was. Both now build
  their report the same way. (#320)
- **The right organization is metered.** An account can hold several — an
  Enterprise org beside a personal or API one — and the meter took whichever
  came first. It now takes the one that reports usage. Setup shows only what
  Anthropic reported, and refuses an organization with nothing to meter.
  (#320)

### Notes

- The field names are confirmed against real responses on all three account
  types, and those responses are the test fixtures. (#321)
- Enterprise spend is used only in USD and only for the current month; a
  reading from before the month rolled over described a limit that has
  since reset.

## 0.65.4 - 2026-09-19

Reported from a real upgrade. `brew upgrade` told the operator to run
`tokenops daemon install`, which stopped the running daemon, failed to start
the new one with `Bootstrap failed: 5: Input/output error`, printed launchctl
commands to type — and exited 0, with nothing ingesting.

### Fixed

- **Upgrades restart the daemon by themselves.** Where the daemon is
  installed, the Homebrew cask now re-applies it after every upgrade, so it
  comes up on the new version with no command to run. The install notice
  says `tokenops daemon install` is for the first install only. (#318)
- **`tokenops daemon install` works over a running daemon.** launchd keeps
  hold of the old job for a moment after it is told to unload it, and
  starting the new one in that moment is what failed. An unchanged unit is
  now restarted in place, which never unloads at all; a changed one waits
  for launchd to let go, and retries while launchd still refuses. (#318)
- **On Linux, an upgrade runs the new binary.** `systemctl enable --now`
  does not restart a daemon that is already running; install now restarts
  it. (#318)
- **A daemon that cannot be started is reported as a failure.** The command
  exits non-zero and says to run `tokenops daemon install` again, instead of
  printing supervisor commands and exiting 0. (#318)

### Notes

- This release is the last one where upgrading needs a command: the fix
  runs after the upgrade that installs it, so a daemon still stopped from
  an earlier failed install starts during this upgrade.

## 0.65.3 - 2026-09-19

0.65.2 moved the first retention pass off the startup replay. The first
delayed pass showed that was not enough: ordinary writes landing during it
failed three attempts in a row and cleared only once it finished.

### Fixed

- **Retention reclaims space in small chunks instead of rewriting the
  database.** With `reclaim: true`, every pass that deleted anything ran a
  full VACUUM — the whole database rewritten under the write lock, 27–31
  seconds on a 440 MB store, to hand back ~400 KB. Stores now use SQLite's
  incremental auto-vacuum, and reclaim frees pages 256 at a time, each step
  its own short write. On a copy of that store, freeing 443 pages took
  0.295s and 0.004s. (#316)

### Notes

- A store created before this release pays for one more full VACUUM, on the
  first reclaim after upgrading, which converts it. The log shows
  `mode=convert` for that pass and `mode=incremental` after. The 5-minute
  startup delay from 0.65.2 keeps that one conversion off the startup
  replay.
- New stores are created incremental and never need the conversion.

## 0.65.2 - 2026-09-19

Found while verifying 0.65.1 on the machine that reported the CPU problem.

### Fixed

- **The first retention pass no longer runs on top of the startup
  replay.** When the daemon starts, every reader replays its history into
  the store, and retention pruned at the same moment. With `reclaim: true`
  the prune runs a VACUUM that holds the write lock throughout — 31
  seconds on a 440 MB store — and the replay's writes failed four times in
  a row, clearing on their fifth and last attempt. One more and 64 events
  would have been counted as lost. The first pass now waits five minutes;
  later passes keep their interval. (#314)

### Notes

- The same retries appear around every restart in older logs. The CPU load
  fixed in 0.65.1 was hiding them.

## 0.65.1 - 2026-09-19

The daemon held most of a CPU core indefinitely. On one real install: 17
hours of CPU in 14.5 hours of uptime, and event-store writes timing out
behind it.

A profile of the live daemon put all of it in one place. Every 30 seconds,
the Claude Code, Codex and opencode readers re-read everything they ingest
from the beginning — there, 1.4 GB of Claude Code transcripts (16 of 1,769
files had changed in the past hour) and a 1.3 GB opencode database last
written in July. The more you used your agents, the more the tool watching
them cost.

### Fixed

- **Transcripts are read incrementally.** Each file's read position is
  remembered, so a scan parses only what was appended since the last one,
  and a file that has not changed is not opened. On the same machine and
  data, steady-state CPU went from ~32% to ~1.3%. The first scan after the
  daemon starts still reads everything once. (#312)
- **opencode is read only when its database changes.** No change means no
  new rows, so there is nothing to read. (#312)
- **An oversized transcript line no longer hides the rest of the file.** A
  line over 4 MB — a large tool result — ended the read of that transcript,
  so every turn after it was never ingested. It is now skipped on its own.
  (#312)

### Notes

- A line still being written when a scan lands is left for the next scan
  rather than read as a fragment. A file that shrank was replaced, and is
  read again from the start.

## 0.65.0 - 2026-09-19

A breaking rename, released on its own so the notice cannot be missed.

### ⚠️ Breaking

- **`anthropic-cookie` is now `claude-usage-meter`.** The old name described
  how the data was fetched — a browser cookie — rather than what it gives
  you: Anthropic's own 5-hour and 7-day utilisation percentages, the one
  Claude source that is not estimated from transcripts.

  | | before | after |
  |---|---|---|
  | config | `vendor_usage.anthropic_cookie` | `vendor_usage.claude_usage_meter` |
  | source tag | `anthropic-cookie` | `claude-usage-meter` |
  | command | `vendor-usage setup anthropic-cookie` | `vendor-usage setup claude-usage-meter` |
  | env | `TOKENOPS_ANTHROPIC_COOKIE_SESSION_KEY` | `TOKENOPS_CLAUDE_USAGE_METER_SESSION_KEY` |

  **What you need to do:** if your config contains `anthropic_cookie`,
  rename that key to `claude_usage_meter` — its contents are unchanged. A
  config still using the old key is refused at load with a message saying
  exactly this. It is refused rather than tolerated because a renamed YAML
  key is otherwise silently ignored, and the source would simply stop
  running with nothing to say why.

  Events already stored under the old tag keep it and are no longer counted
  in `vendor-usage status` or matched by retention rules. Headroom is
  unaffected: it reads the utilisation on each event, not the source tag.
  (#308)

### Documentation

- **ADR 0003 — vendor-reported cost outranks recomputed cost.** Both
  Anthropic and OpenAI publish what they bill, behind an admin key, and
  TokenOps recomputes it from a public rate card instead. The ADR applies
  the rule already used for rate limits to money. (#309)

  It is **scoped to the team plane**: an admin key belongs to whoever
  administers the organization, and an individual developer — the operator
  TokenOps is built for today — will not be issued one. When a team plane
  exists, the administrator who deploys it supplies the key. (#310)

## 0.64.0 - 2026-09-19

TokenOps has two surfaces, and asking each of them the same question gave
different answers. A parity check added in 0.62.0 wrote down which: eight
capabilities existed on one side only, some deliberately and some because
nobody had noticed. This closes all eight.

The sharp ones ran the wrong way. `mode`, `preferred_model`, `budget_set`
and `routing_rule_set` were writable through the MCP server and
unreachable from a terminal, where `tokenops config` could only print. An
operator wanting any of them hand-edited YAML — the tool was easier to
drive by asking an agent than by using it.

### Added

- **`tokenops_pricing`** answers what a model costs and when that card was
  fetched. The router in the same process derives its capability tiers
  from exactly this data, while an agent choosing between models had no
  way to ask for it. (#305)
- **`tokenops_vendor_usage_status`** answers whether the numbers are being
  fed. `tokenops_data_sources` reports event counts, which says a source
  is silent but not whether it was ever switched on — "no data" and "no
  data because nothing is configured" are different answers, and only the
  second has a fix. (#305)
- **Six commands for settings the terminal could not reach**: `tokenops
  mode`, `preferred-model {list|set|unset}`, `budget {list|set|unset}`,
  `routing proposals`, `routing rule {list|set|unset}` and
  `optimizations`. Each writes the same config the MCP tools write and
  restarts the daemon afterwards. (#306)

### Notes

- `budget set` refuses a budget with no ceiling and names both ways to
  give it one. On a flat-rate plan real spend is $0 at the margin, so a
  USD limit can never trip, and a budget that cannot fire is worse than no
  budget — `--basis tokens` or `--basis equivalent` are the ones that work
  there.
- `mode active` now says, at the point of setting it, that active mode
  does its work inside the daemon. That was always true and never stated
  where it mattered.
- The per-source config hints moved from the CLI into config so both
  surfaces share one implementation rather than the MCP tool growing a
  second copy that quietly diverges.
- The parity check had a hole and it showed immediately: it built its own
  server from a fixed list, so a tool group it did not know to register
  was invisible to the diff. Two tools were added and it passed unchanged.
  It now reads its own source and fails when a registration is missing.

**GAP entries remaining in the parity allowlist: zero.**

## 0.63.0 - 2026-09-18

The drop counter surfaced in 0.59.0 made its first catch, and it was a
bug in TokenOps itself — found within a minute of upgrading to the
release that surfaced it.

### Fixed

- **The read-guard replay waits for queue room instead of dropping.**
  Every vendor-usage poller publishes through PublishWait; this ingest
  path did not, and it is the burst most likely to overflow — it replays
  the whole ledger at boot and again every two minutes through a Publish
  that discards the overflow silently. The bus's own doc says "Ingestion
  therefore uses PublishWait"; this was the one path that did not.

  On one machine `tokenops status` reported 222 events dropped in the 13
  seconds after boot, exactly the size of that machine's read-guard
  history. Same ledger, same minute, with the fix: 0.

  Nothing was permanently lost — re-scanning recovers a dropped record on
  the next tick, unlike the pollers this path was overlooked by. What was
  lost is the counter's usefulness: a figure that reads non-zero on every
  boot is one an operator learns to skip, which is the failure it was
  surfaced to prevent. (#302)

### Documentation

- **Every command added this cycle is now documented.** `tokenops
  detect`, `daemon restart`, `vendor-usage setup`, the spend-limit flags,
  the Team and Enterprise plans, `plan_limits`, `mdns` and `--no-restart`
  had all shipped without reaching the docs site. (#303)
- **The front page no longer advertises a stale version.** It said
  "Shipping now: v0.56.0" while six further versions shipped: the Pages
  deploy was current every time, the claim was hardcoded, and nothing
  checked it. A test now compares both version claims on the site against
  the newest CHANGELOG heading, which is written while cutting a release
  and is therefore the one place that cannot be forgotten. (#303)

## 0.62.0 - 2026-09-18

The claude.ai cookie carries the only authoritative reading TokenOps can
get for a Claude subscription: Anthropic's own 5-hour and 7-day
utilisation percentages, which replace an estimate built from message
counts against a published cap. It was also the hardest source to turn on
and the easiest to turn on wrongly.

### Added

- **`tokenops vendor-usage setup anthropic-cookie`** — a guided setup that
  verifies the key before writing it.

  `vendor-usage enable anthropic-cookie --session-key ...` writes the key
  and reports success without ever contacting Anthropic, so a mistyped or
  expired cookie produced nothing at all: the poller logged "Usage()
  failed" every tick into a file nobody reads, and one machine accumulated
  3,019 of those. Setup instead says where the cookie lives, reads it
  without echoing it into the scrollback, resolves the organization,
  fetches a real usage snapshot, prints the percentages back, and only
  then writes config. Every refusal ends "nothing was written".

  An account in several organizations is asked which to meter rather than
  having the first one picked, and a rejected key names the likely cause:
  these cookies rotate, so a stale copy is the common failure. (#299)

### Changed

- **CLI and MCP surfaces now fail CI when they drift apart.** The previous
  parity test asserted four named tools existed, which could not notice a
  command shipping on one surface and not the other — three did, in a
  single day. The new one diffs both directions against allowlists that
  carry a reason per entry, so what fails is an asymmetry nobody decided
  on rather than every asymmetry. (#300)

### Notes

- The parity test records the gaps that already exist instead of hiding
  them. `pricing` and `vendor-usage` have no MCP tool, so an agent can
  neither ask what a model costs nor whether ingestion is live; `mode`,
  `preferred_model`, `budget_set`, `optimizations`, `routing_proposals`
  and `routing_rule_set` have no CLI, so an operator must edit YAML for
  settings an agent changes with one call. Each is marked GAP.

## 0.61.0 - 2026-09-18

Usage-based Enterprise is billed at API rates from the first token. There
is no cap to be under, so no window, no percentage, and nothing for the
headroom model to divide by — which is why 0.60.0 gave it no catalog
entry at all, and an operator on Enterprise could bind no plan.

A denominator does exist, though. Anthropic's admins set org, seat-tier
and per-user spend limits in the console. The number is known; it was
simply never known to this tool.

### Added

- **`claude-enterprise`**, a spend-denominated plan. Its limit is supplied
  rather than published, and `plan set` refuses the binding without one:

      plan "claude-enterprise" is billed at API rates and has no usage
      window, so headroom is measured against your org spend limit — set
      it with --spend-limit

      Claude Enterprise (usage-based) (claude-enterprise) — risk low
        spend:   1203.44 / 5000.00 USD (24.1%)

  The numerator already worked: that traffic is genuinely metered, so the
  cost carried on each event is what the vendor charges — unlike a
  plan-covered event, which is correctly zero. (#297)
- **`plan_limits.<provider>`** carries the figures only an operator can
  supply: `spend_limit_usd`, the `window` it covers (monthly, weekly or
  daily, matching the console), and `rate_factor`. (#297)
- **`--spend-limit`, `--limit-window` and `--rate-factor`** on
  `tokenops plan set`. (#297)

### Notes

- **`rate_factor` exists because contracts are discounted.** Enterprise
  rates are frequently negotiated off list while this tool costs from the
  public rate card, so a console limit would otherwise be compared against
  an overstatement — and that error is invisible, which is the kind worth
  refusing to ship.
- **A spend-denominated report fills no window fields.** A plan billed
  from the first token has no window, and rendering an empty one would
  invite the reader to believe there is a cap somewhere they are under.
- **No limit configured** reports the spend and says why there is no
  percentage, rather than dividing by zero or showing a comfortable 0%.
- **Seat-based Enterprise remains unmodelled**, deliberately: it is an
  included per-seat allowance plus metered overflow, two denominators at
  once. Naming it says so rather than silently resolving to the
  usage-based plan.

## 0.60.0 - 2026-09-18

Anthropic documents its plan tiers only as multiples of Pro — "five times
the Pro plan's per-session usage allowance" — and no longer publishes an
absolute for any tier, Pro included. The catalog held three independent
absolutes instead, and they had drifted out of that relationship:
`claude-max-5x` was 1.1x Pro where the vendor says 5x, `claude-max-20x`
was 4.4x where it says 20x, and the support URL both cited now 404s.

That is the drift a pinned source URL exists to surface, and it surfaced.

### Added

- **Claude Team seats**, both verified against the vendor's help centre:
  `claude-team-standard` (1.25x Pro) and `claude-team-premium` (6.25x
  Pro). An operator on Team could previously bind no plan at all. (#290)

### Changed

- **Anthropic tiers derive from one Pro baseline.** Plans carry
  `RelativeTo` + `Multiplier`, resolved on lookup, so a single number can
  go stale instead of five, and correcting it corrects every tier at once.
  A relative entry holds no absolute of its own; a test enforces that,
  because two sources of truth in one record is how these drifted.

  **This changes headroom denominators.** Max 5x moves 50 -> 225 and Max
  20x moves 200 -> 900. Usage is unchanged; the figure it is measured
  against is now the one the vendor documents. Two third-party trackers
  checked in early September independently record 45 / 225 / 900, which is
  what the derivation produces; the replaced absolutes match no source at
  all.

  The Pro baseline itself remains unverifiable at the vendor today, so it
  is pinned in one labelled place. Settings -> Usage in the Claude app is
  the only number that is definitely current. (#290)

### Notes

- **Anthropic Enterprise deliberately has no catalog entry.** Usage-based
  Enterprise is billed at API rates from the first token, and seat-based
  Enterprise is an included allowance plus metered overflow — neither is a
  rate-limit window, and inventing one would produce headroom maths that
  looks authoritative and is fiction. `plan set` now explains that instead
  of leaving an operator to read their tier's absence off a list. (#290)

## 0.59.0 - 2026-09-18

Two kinds of defect, found by auditing what was actually wired and by an
operator installing for the first time.

The first is a command that reports success and does nothing. `hooks
status` listed two hooks on a machine running three, and no flag could
remove the third. `plan set` wrote the key and told the operator to
restart the daemon, which meant the setting had not taken effect yet. A
`keep_by_source` rule pinned a source tag that did not exist. In each
case the tool said it had done the thing.

The second is a number that is zero because nobody asked what zero means.
A subscription's traffic costs nothing at the margin, so every money
column on a flat-rate plan read 0.0000 while the headline reported
thousands — including the column "top consumers" ranked by. Telemetry the
daemon failed to write was counted and then spoken aloud only in a log
line at shutdown; 30,254 rows went missing across five weeks with nothing
an operator could see. An ingestion check that could only count its own
events flagged two sources as critical failures while both readers were
level with their source to the second.

### Added

- **`tokenops detect`** reports which AI clients are installed and changes
  nothing. `init --detect` reads like a dry run and never was: `init`
  wires the MCP server and installs hooks whether or not it is passed.
  (#287)
- **`tokenops daemon restart`** restarts the supervised unit. Six commands
  ended by telling operators to restart the daemon and none could name a
  command, because there was not one. (#283)
- **`--restart` is now the default** on the commands that write config,
  with `--no-restart` for writing several keys at once. The daemon reads
  config at boot, so a write without a restart has not changed anything
  yet. (#291)
- **The overall DX grade names the metric that set it** — `Overall: C
  (turns-per-prompt)`. Worst-grade-wins is deliberate, but a headline that
  will not move and will not say why reads as arbitrary. (#289)
- **`API EQUIV` column and per-group list-price value.** `analytics.Row`
  now carries the shadow value `Summary` has reported since it was added,
  so the table and the headline stop disagreeing. (#284)

### Fixed

- **`hooks status` and `hooks uninstall` see every hook, on every client.**
  route-guard shipped wired to `install` and invisible to both — it ran on
  every turn while status reported it absent, and no flag removed it. Both
  now take `--client`, and marker matching handles Codex's command strings
  and Cursor's flat schema, not just Claude Code's. (#282)
- **Dropped telemetry is visible.** `/healthz` carries `dropped_events`,
  and `tokenops status` and `tokenops_status` warn with the count and
  degrade a ready state. (#283)
- **`init` finds the project.** The rules scan root was the shell's
  working directory, so running `init` from `$HOME` bound the recursive
  scanner to the entire home directory with `repo_id: <username>`. It now
  walks up for a repo root and refuses home and filesystem roots. Running
  from a subdirectory no longer scans a fragment of the project under its
  basename. (#286)
- **Rework means returning to a file**, not editing it twice. Two edits to
  different sections of one file — the ordinary way to make a change —
  counted as waste, and that metric feeds the overall grade. On one real
  14-day corpus the rate falls from 23.9% to 5.2%. (#285)
- **mDNS no longer broadcasts the machine name to publish an address
  nobody can reach.** The daemon advertised unconditionally on every
  interface while binding loopback. It now advertises when the LAN can
  reach it, with `mdns.enabled` and `mdns.instance_name` to override. The
  TXT record also stops claiming `version=v0.10.0`, unchanged for
  forty-eight releases. (#288)
- **Stale ingestion means behind the source, not quiet.** Local readers
  compare against their origin, so an unused vendor is silent and a dead
  reader is not. Remote pollers keep the time-based check, because their
  endpoint always has an answer. (#292)
- **A bare API key no longer suggests a subscription plan.** The wizard
  printed "run: tokenops plan set anthropic claude-max-20x" one line below
  "raw API key — likely metered usage, no plan". `Detect` also
  deduplicates, which its own doc had promised since the package was
  written. (#287)
- **The cursor turn source is registered.** It runs unconditionally and
  appeared in no registry, so its tag could only be learned from source —
  and a `keep_by_source: cursor-turns` rule, named after the ledger
  directory rather than the `cursor-hook` tag, silently pinned nothing.
  Unmatched retention keys are now reported. (#294)
- **`init` stops asking for a daemon unit that is already installed.** The
  prompt printed on every run and sat outside the "steps still need you"
  tally, so it neither counted nor went away. (#283)
- **A plan-covered burn rate reports tokens**, and an all-zero USD
  forecast is replaced by the reason it is empty rather than seven rows of
  $0.0000 with confidence bands. (#284)

## 0.58.0 - 2026-09-18

Routing has been configurable since it shipped and had never rewritten a
single request. It enforced through a proxy most operators bypass, and
what it could express was a rule naming two models of one vendor, gated
on plan-window pressure — so a model that did not fit the work was only
ever corrected when the window was nearly full.

The problem is simpler than scarcity. A model is chosen once at the start
of a session and stays chosen. Every turn afterwards runs on it,
including the retrieval and the reading-around that a cheaper and faster
model would do just as well, because nothing asks the question again.

### Added

- **Capability tiers, for every provider.** A task resolves to a tier and
  each provider resolves the tier to whatever it offers, so routing works
  for openai, gemini, xai, mistral, openrouter and opencode's own
  provider routing rather than one vendor's model names. Tiers come from
  price rank inside a provider because the rate card refreshes daily,
  while a list of model names written into the source rots every release.
  Against the 36 models one operator had actually run: 31 placed, where
  the card alone could price 13. (#280)
- **Task-kind classification.** What an instruction asks for — retrieval,
  research, a routine edit, or the deep work a flagship is for — rather
  than how long it is. The kind belongs to the task, so a continuation
  inherits it: on a real 1316-instruction corpus, 56% of instructions
  were five words or fewer and 27% were a bare "go", and reading each
  prompt alone classified 11% of them against 90.5% with inheritance.
  (#280)
- **`route-guard`**, a prompt-time hook on every client that has one. It
  states the case for a cheaper model when the one in use is over-spec,
  once per kind of work per session. It only ever routes down: suggesting
  something pricier is a spending decision nobody delegated, and Fable is
  capped at half the weekly allowance on Max. Assertiveness is
  configured — advise, delegate, auto, or off — with `auto_kinds` naming
  what may be handed to a subagent without asking. (#280)

### Fixed

- **Free models were invisible to routing.** Candidates were filtered on
  a cost greater than zero, so every `:free` tier and local runtime was
  skipped precisely because it was free — 12 of 36 on one machine, and
  exactly the models worth routing cheap work to. (#280)
- **Refreshed prices were missed entirely.** The card files a snapshot
  rate under a prefix pattern so version-suffixed models resolve to their
  family rate; reading the rate map directly matched only the few exact
  rows and reported the current flagship as an unpriced guess. (#280)
- **Retired models decided the tiers.** The card keeps a long-gone Haiku
  below the current cheap model and a superseded Opus above the current
  flagship, so ranking across the whole catalogue pushed the live
  generation into the middle and the cheapest model an operator could
  actually pick came back "balanced". (#280)
- **Proxy providers got no routing at all.** opencode and Copilot serve
  other vendors' models under their own name and the card has no rows for
  either, so a target search scoped to the requesting provider found
  nothing and gave up — on the clients that most need it. (#280)

## 0.57.0 - 2026-09-17

Three paths were discarding ingested usage events while reporting
success, found the same way as last release's four: by enabling every
reader on a real machine and counting the source stores independently.
opencode held 48,540 assistant messages with token usage and the store
had 33,316; Codex had 3,597 turns and the store had 845.

### Fixed

- **The event bus dropped envelopes whenever its queue filled.** A
  non-blocking send is right for the proxy hot path, which must not
  block on storage, and wrong for ingestion: a poller advances its
  watermark *before* publishing, so a dropped envelope is never
  revisited. The loss was permanent, invisible until one line at
  shutdown (`published=49918 dropped=36072`), and reproduced identically
  on every restart because the queue saturated at the same point each
  pass. It was not even a clean truncation — February lost 63% of its
  rows, March none, April 26% — so every period was understated by a
  different, undetectable amount. Ingestion now waits for room. (#278)
- **A batch the store rejected was discarded whole**, up to 64 rows at a
  time, with no retry. Rejections were routine rather than exceptional:
  the write-ahead log had grown to 372MB beside a 396MB database and an
  ordinary insert no longer fit in its five-second deadline. Batches are
  now retried with backoff, and rows count as lost only once the bus has
  actually given up on them. (#278)
- **The WAL never checkpointed.** SQLite can only checkpoint up to the
  oldest snapshot a reader still holds, and this store is read
  continuously; `VACUUM` does not truncate a WAL, so the existing
  reclaim never touched it. Retention now checkpoints on every pass
  rather than only after one that deleted rows — the log grows with
  writes, so gating it on a deletion left the busiest stores never
  checkpointed. (#278)
- **Retention deleted imported history minutes after it landed.** Every
  vendor-usage reader writes type `prompt`, so one window governed
  Claude Code, Codex, opencode, Cursor and Copilot together with the
  live stream. A backfill is by nature historical: the 120-day window
  removed all 33,316 opencode rows four minutes after ingestion. (#278)

### Added

- **`retention.keep_by_source`** sets a retention window per reader,
  overriding the per-type window in both directions — `forever` for
  imported history, shorter than the type window for something like
  `read-guard`. A type policy now excludes every source holding its own
  policy, so a source rule cannot be silently overruled by the broader
  one. `forever` and `never` are accepted alongside `0`, which in a
  delete path reads like "keep for zero time". (#278)

## 0.56.0 - 2026-09-16

Every client TokenOps reads can now also be coached, and four silent
zeros were found by checking each reader against the real store on disk
rather than against its own fixtures.

### Fixed

- **`dx --source codex` counted nothing.** It keyed on an `event_msg`
  /`user_message` event current Codex no longer emits, and deliberately
  skipped the `response_item` that replaced it to avoid double-counting —
  so it dropped 100%. On 37 real sessions holding 343 instructions it
  reported "0 instructions across 37 sessions". The channel is now
  decided per file. (#264)
- **Codex spend had no model.** `Turn.Model` was declared and never
  assigned, so every Codex turn entered the event store unpriceable and
  the client reported `$0` in spend, burn rate, forecast and top
  consumers. 3597 turns, none costed. Codex states the model on its own
  `turn_context` record; it is now carried forward. (#267)
- **The coach priced from the embedded baseline, not the dated card** the
  daemon builds from persisted snapshots — so a machine whose snapshot
  knew a model still had its budget measured against one that did not. On
  a real rollout, `$0.00` versus `$0.68`, and a nudge that could never
  fire. (#269)
- **`dx` graded a benchmark harness.** Sessions run in throwaway
  directories were 94% of a 7-day window and set every grade: median 2
  turns per instruction against the operator's real 17, and straight As.
  Now excluded, with `--include-scratch` to opt back in. (#260)
- **Prompt text reached only the Claude Code reader**, so `story` titled
  1258 of 1258 opencode tasks "(no instruction text)" and every
  instruction opened its own task. Now carried by every reader. (#264)
- **A failing test names itself.** The gate surfaces the tail of
  `go test`, where the `--- FAIL` line has already scrolled past; two
  pushes were refused with no usable evidence. It also fixed the flake it
  then named: a p99 latency gate that was asserting about the machine.
  (#272)

### Added

- **Coaching on every client.** Codex (`Stop`, same payload shape as
  Claude Code), Cursor (`stop`, tokens carried inline), and opencode
  (`session.idle`, delivered as a TUI toast from a generated plugin).
  Three distinct cache conventions had to be told apart to price them.
  (#266, #271, #274)
- **read-guard on opencode** — the only other client whose hook can
  decline a read. Codex has no file-read tool and Cursor's
  `beforeReadFile` is observe-only; `hooks install` refuses both with the
  reason rather than writing a hook that never fires. (#273)
- **Smart routing** decides per turn from task class, plan-window
  pressure and the live rate card, with no rules table.
  `tokenops_routing_advise` reaches every MCP client, proxy or not.
  (#259)
- **The rate card refreshes itself** daily and applies to the running
  daemon rather than writing a snapshot nobody reads until a restart.
  One outbound call, documented and switchable. (#270)
- **`story --for report` and `--for handoff`**, plus `tokenops_story` so
  the agent reads its own history back. (#257)
- **`coaching.quiet`** rate-limits the proactive channel, and the coach
  argues for `intervene` from the operator's own ledger. (#255, #256)
- **GPT-6 Astra priced** and pinned `verified`, with the two published
  rules the schema cannot express stated in the catalog. (#268)

### Documentation

- **An honest client capability matrix**, marking what a client can never
  support with the reason rather than as pending. (#258)

### Security

- grpc 1.82.1 → 1.83.2 for GO-2026-6348, a called vulnerability surfaced
  by this repo's own pre-push gate. (#261)

## 0.55.0 - 2026-09-15

Coaching gains a single control point, and sessions gain an account of
what happened in them. Both were reachable only by reading code before.

### Added

- **`coaching.delivery` — one axis for every coaching channel.** The two
  hooks that speak first, `coach-hook` and `read-guard`, read no config
  at all: they took flags, and `tokenops init` baked those flags into
  `settings.json`. Configuring the coach meant hand-editing a command
  line in `~/.claude/settings.json`, and changing it meant re-registering
  the hook.

  The rungs are graded by *interference* rather than by who initiated,
  because a non-blocking nudge and a refused tool call are not the same
  imposition:

  - `observe` — records everything, answers when asked. Hooks stay
    installed but say nothing, while still keeping their ledgers.
  - `advise` — plus the coach speaks unprompted but never blocks.
  - `intervene` — plus the coach acts: `read-guard` refuses a redundant
    re-read before it costs a token.

  `advise` is the default because it is exactly what the hooks did
  before this key existed. **Upgrading changes nothing until you say so.**

  `tokenops coach delivery [observe|advise|intervene]` shows or sets it,
  and takes effect immediately — the hooks resolve it on every
  invocation, so there is nothing to re-install.

- **`tokenops story` — what you asked for, what the agent did, and where
  it went sideways.** `dx` answers "what are my sessions like" in
  aggregate; nothing answered "what happened in this one".

  The unit is a task, and it is inferred rather than demanded. A new
  session opens one; a pause longer than `--idle-gap` splits one; an
  instruction that only means something in reference to the work in
  flight ("Go", "proceed", "no, like that") never opens one, however long
  the pause. Every task reports which of those split it.

  `--json` renders the same account for an agent reading its own history
  back. Prompt text is read at scan time and never persisted.

- **`agentdx.Units()`** makes the instruction unit a first-class value
  instead of private state inside `Compute`, which now folds over it — so
  the metrics and the narrative cannot drift into two definitions of
  "rework".

### Changed

- **`hooks install` no longer pins `--mode` on read-guard.** Pinning is
  what made `coaching.delivery` unreachable: the flag always won, so the
  config key changed nothing until the hook was re-registered. An
  explicit `--mode` still wins, which is how one hook gets pinned against
  config deliberately.

- **`init` no longer silently promotes read-guard to blocking** when its
  ledger justifies it. Promoting a hook from observing to refusing the
  agent's reads is precisely what `intervene` exists to gate. The
  evidence is still computed and now reported, with the command that acts
  on it.

- **`make install-hooks` arms the whole local gate.** warden and the
  repository's own protected-branch hook both wanted
  `.git/hooks/pre-push`, and git allows one file there — so installing
  either silently disarmed the other, and whichever ran last decided
  which protection you had. The branch guard is now warden's first
  pre-push step. Without warden on PATH the target still installs the
  standalone guard, so branch protection never becomes conditional.

- **Suppression governance checks liveness, not recency.** The 120-day
  timer failed `go test ./...`, so a governance deadline was
  indistinguishable from a broken build and a one-line date bump was the
  cheapest way out. It was also measuring the wrong thing: of 27
  `scan.exclude` entries, 14 suppressed nothing and 12 pointed at paths
  that had not existed since the DDD refactor. Blocking checks now
  require every entry to resolve to something git tracks unless it
  declares `# Transient:`; review age moved to
  `scripts/suppression-review-due.py` (`make sec-review`), which warns
  without blocking.

- **The privacy claim is scoped to content rather than address.** "There
  is no upload path to secure" was true and would stop being true the day
  a team tier ships. What is guaranteed is that prompts, file contents
  and transcripts never leave the machine, and that everything TokenOps
  derives is a number computed here from material that stays here.

### Fixed

- **Harness-injected entries were counted as operator instructions.**
  `<task-notification>`, `<command-name>`, `<system-reminder>` and the
  slash-command caveat arrive in the transcript with the user role
  because that is the only role available to them. They inflated every
  per-instruction figure, `dx` included. The sample output on the docs
  landing page is regenerated accordingly.

- **Concurrent sessions interleave, and `story` split on it.** Sorting
  every unit into one global time order made the session appear to change
  at nearly every unit, turning each instruction into its own task. Units
  are partitioned by session before any boundary is inferred.

- **Summed per-turn tokens are not a cost.** Every turn re-sends the
  accumulated context, so the sum double-counts — the figure that reads
  about nine times what cache-aware pricing says. `story` reports peak
  context, and the JSON field is named `context_carried_tokens`.

- **Nine GitHub Actions findings were hidden behind a suppression written
  for a different rule.** `.github/workflows/*.yml` was excluded for
  SEC-659/697, which no longer fires there; what it was absorbing was
  IAC-153/306/308/309/314. All ten are now triaged into
  `security/vex.json` with fingerprints minted from the scanner that
  gates CI, not from a local one.

## 0.54.3 - 2026-08-26

Third attempt at delivering v0.54.1's security fix to Homebrew. The
first two failed for two different reasons, neither of them in the
product.

### Fixed

- **The release workflow's tap credential.** v0.54.1's cask step failed
  with `401 Bad credentials`. v0.54.2 was cut to fix it and failed the
  same way, because the "fix" repointed the lookup at a secret that does
  not exist — replacing a rejected credential with an empty one.

  Settled by measuring rather than guessing. A probe printing only
  character counts, never values, reported
  `secrets.HOMEBREW_TAP_TOKEN` at 93 characters — the length of a
  `github_pat_` fine-grained token — and the prefixed variants at 0. The
  name had been right all along; the token behind it had expired.

  A tag-triggered re-run replays the workflow as of that tag, so neither
  v0.54.1 nor v0.54.2 could pick the correction up. Hence a third tag.

  No code change over v0.54.1. `brew` users move from 0.54.0, and off
  the reachable `golang.org/x/text` infinite loop (GO-2026-5970).

## 0.54.2 - 2026-08-26

Delivers v0.54.1's security fix to Homebrew, which never received it.

### Fixed

- **The release workflow read a secret that does not exist.** The org
  secret is named `kl_HOMEBREW_TAP_TOKEN`; `release.yml` asked for
  `secrets.HOMEBREW_TAP_TOKEN`. An undefined secret expands to an empty
  string, so goreleaser presented an empty credential and the cask step
  failed with `401 Bad credentials` — 401 rather than 403 being the
  tell that no credential was presented at all, rather than one lacking
  permission.

  v0.54.1 therefore published its GitHub release and binaries but never
  updated the Homebrew cask, leaving `brew` users on 0.54.0 — the
  version carrying the reachable `golang.org/x/text` infinite loop
  (GO-2026-5970) that v0.54.1 exists to fix.

  This release carries no code change over v0.54.1. It exists to put
  that fix in front of Homebrew users through a release path that
  works.

## 0.54.1 - 2026-08-25

Closes a reachable infinite loop in the coaching backend's HTTP path.

### Fixed

- **`golang.org/x/text` bumped past GO-2026-5970.** govulncheck reported
  it as reachable, not merely present: v0.38.0 loops forever on invalid
  input, and the trace ran from `llm.OpenAICompatBackend.Generate`
  through `http.Client.Do` into `norm.Form`. That is the coaching
  backend's outbound path, so the triggering input is a provider
  response — a hang caused by something tokenops does not control.

  v0.41.0 clears it. `govulncheck` now reports no vulnerabilities.

### Added

- **Dependabot config** (`gomod`, `github-actions`, `npm`), grouped by
  family. The auto-merge workflow had been idling since it was added —
  it acts on Dependabot PRs and nothing was configured to open any — so
  Go modules were never watched, and this one drifted far enough to
  carry a reachable CVE unnoticed.

## 0.54.0 - 2026-08-25

Request counts stop including tokenops talking to itself.

### Changed

- **The MCP server's own activity pings no longer count as traffic you
  made.** `mcp-session` events are the MCP server recording that it was
  called; they carry no tokens and no cost, but they were landing in the
  request total that `tokenops spend`, `burn_rate`, `top_consumers` and
  `forecast` report. An operator reading "42 requests" was reading some
  number of their own calls plus some number of tokenops talking to
  itself, with no way to tell the two apart. They are now excluded by
  default, alongside `demo` — the scorecard already drew the line here.

  Request counts on installs that use the MCP server will drop. Nothing
  about spend or tokens changes: the pings never carried either.

- **`--include-demo` splits into per-source opt-in.** It used to clear
  the entire exclude list, so asking to see synthetic seeds folded in
  every other excluded source too. `--include-source` (CLI, repeatable
  and comma-separated) and `include_sources` (MCP) re-admit sources by
  name:

  ```bash
  tokenops spend --include-source=demo                # seeds only
  tokenops spend --include-source=demo,mcp-session    # both
  ```

  `--include-demo` and `include_demo: true` still work, as aliases for
  `demo` alone. A named source that is not excluded by default prints a
  note rather than failing, so the flag never silently does nothing.

## 0.53.0 - 2026-08-25

Answers "does quality degrade as context grows" from the operator's own
transcripts rather than from assumption.

### Added

- **`tokenops dx` reports quality against context size.** Instructions are
  banded by how full the window was when they ran, and each band carries
  the rejection rate, the repeated-call rate, and median turns.

- **Repeated tool calls** — the agent re-issuing a call it already made
  with identical arguments. This is the signal that shows the effect: on
  the maintainer's Claude Code corpus it runs 1.7% below 600k of context
  and 2.6% above, a 53% increase over roughly 80,000 calls.

  It is drift rather than error, which is why rejection misses it — an
  operator rarely tells the agent off for redoing something, they watch it
  happen and form an impression.

  Two controls make the number mean anything: the lookback is bounded to
  fifty calls, so session length cannot inflate it, and it is scoped per
  session, because an agent cannot repeat itself across a boundary it has
  no memory of.

- **Rejection rate per band**, the operator's own quality verdict. Worth
  reporting even where it shows nothing: on this corpus it is flat, and
  rework and tool errors actively fall with context — both confounded by
  session position, since a low-context instruction is usually an early
  one while the agent is still orienting.

## 0.52.0 - 2026-08-24

### Added

- **The Stop nudge reports context against the model's window.** Dollars
  are a counterfactual on a flat-rate plan; context is not — it fills up,
  forces a compaction, and until then every turn re-reads the whole of
  it.

      Context: 873k of 1.0M (87%) — worth compacting: every turn now
      re-reads this whole context.

  Window sizes come from Anthropic's pricing page (Claude 4.6 and later
  carry the full 1M window) and are confirmed by a real 999,947-token
  turn. An `[1m]` suffix outranks the family default. An unrecognised
  model reports its context size with no percentage — a share against a
  guessed denominator looks authoritative and is not.

  The advice escalates: silent below 75%, a note at 75%, and at 90% the
  fact that an automatic compaction is imminent and will choose what to
  drop.

## 0.51.1 - 2026-08-24

### Fixed

- **The Stop nudge read as a bill.** It told an operator paying $200 a
  month for Claude Max that they were "over your $50 session budget".
  Three things were wrong at once: they never chose $50 (it is the
  shipping default, and the possessive implied an agreement never made),
  only the quietest tier said "API-equivalent" so the louder the warning
  got the more it looked like real money, and nothing said the figure is
  not a charge at all.

  On a subscription it is a counterfactual — what the session would have
  cost at list price — which is the only way to watch context drift
  compound when the actual bill is flat either way. The wording now says
  so at every tier, calls the default a default, and reserves "your
  budget" for one the operator actually set.

## 0.51.0 - 2026-08-24

The reply coach reads opencode, completing coaching coverage across every
client that keeps a local record.

### Added

- **`tokenops coach replies` reads opencode.** Same store as the prompt
  reader, opposite role filter. 14,139 replies on the maintainer's
  machine were outside the report.

  Reasoning parts are excluded: they are the model thinking, not the
  prose the operator read, and this coach measures output density as
  experienced.

- **`--source` on `coach replies`**, mirroring `coach prompts`.

## 0.50.0 - 2026-08-24

The prompt coach reads opencode.

### Added

- **`tokenops coach prompts` reads opencode.** It keeps history in SQLite
  rather than JSONL, so it is a store to open rather than a root to walk:
  prompt text lives on a part row joined to its message. 3,960 operator
  prompts on the maintainer's machine were previously invisible to the
  coach.

  Continuation prompts opencode injects for itself are marked `synthetic`
  and dropped — coaching someone on words they never wrote would be worse
  than not coaching them at all.

- **`--source` on `coach prompts`**: `auto` (default) | `claude-code` |
  `codex` | `opencode`, so a single client can be inspected on its own.

## 0.49.0 - 2026-08-24

Agent DX now reads opencode, and reports per upstream provider.

### Added

- **`tokenops dx --source opencode`.** The richest client store and the
  only multi-provider one: token counts and a completion time on every
  assistant row, tool calls joined by message_id, and compactions as an
  explicit part type rather than something to be recognised.

- **Per-provider breakdown.** Only a multi-provider client records which
  upstream served a turn, so this is the only way to ask whether one
  provider is a worse experience than another. Providers under twenty
  prompts are not reported separately — their percentages swing on single
  events.

### Fixed

- **Tool names were matched case-sensitively.** Claude Code writes "Task"
  and "Edit"; opencode writes "task" and "edit". The lookup silently
  reported zero delegation and zero rework for every client but one.

- **An unmeasured rate rendered as 0.0%**, which reads as "the agent never
  redid its work" when the truth is that no edits were seen. It reports
  n/a now — the same distinction between a missing measurement and a
  measured zero that this work keeps turning up.

## 0.48.0 - 2026-08-24

Agent DX now reads every client that keeps a local record, and the
optimizer has an explicit three-way mode instead of two states buried in
a daemon-wide flag.

### Added

- **`optimizer.mode`: `automatic` | `in_request` | `off`.** Automatic
  rewrites matching requests in flight; in_request refers the decision to
  you through the MCP surface and forwards the request untouched; off
  records what the rules would have done and changes nothing. Unset means
  off — opting into an intervention has to be an act, not a default, and
  a misspelling fails validation rather than silently reading as off.

  Routing no longer requires the daemon-wide `active` flag, which only
  gated it because there was nowhere else to express intent.

- **`tokenops dx --source codex`.** Codex marks what these metrics need
  explicitly, where Claude Code leaves it inferred: `user_message` is
  unambiguously the operator's instruction and `turn_aborted` is
  unambiguously an interrupt.

- **`tokenops dx --source cursor`.** Reads Cursor's `cursorDiskKV` store
  read-only. A store that exists but cannot be understood returns a
  schema error rather than an empty report — an unreadable store must not
  render as an idle operator.

- **`--source auto`** (the default) reads every client present. A pinned
  `--root` narrows it to one tree rather than being ignored while the
  readers scan the real home directory.

### Fixed

- **Window-pressure routing ignored the vendor's own reading.** Codex
  publishes `rate_limits` per turn and Copilot and Cursor publish quota
  snapshots; the probe counted messages instead, and that heuristic only
  works for Claude Code — so pressure rules were inert for every other
  provider. The resolver moved from the MCP adapter into the domain and
  the probe now prefers ground truth.

## 0.47.0 - 2026-08-23

Completes the agent-experience metrics and puts them to work: everything
is graded, one change is named, and the agent can read them itself.

### Added

- **Four more DX metrics.** Wall-clock per instruction (median + p90),
  tokens per instruction, tool calls per instruction, and a first-try
  rate — the share of instructions completed with no rework, no
  interrupt, and no delegation. Wall-clock matters separately from turns:
  turns measure effort, this measures waiting, and they diverge.

- **Grades on every DX metric.** Thresholds are set where a difference
  changes what an operator would do, not at a statistical quantile. The
  overall grade is the WORST of the measured dimensions rather than the
  average — an experience is only as good as its sharpest friction.
  Unmeasured metrics stay ungraded: never a zero, never an F.

- **One named recommendation**, ordered by leverage rather than severity.
  Rework and interrupts are what a clearer instruction fixes today; turn
  count is usually their symptom.

- **`tokenops_agent_dx`.** Hands the graded metrics and the
  recommendation to the agent, so it can act on the session it is in
  rather than the operator reading a report afterwards.

## 0.46.0 - 2026-08-23

TEU stopped reporting "not measured" while real uplift was happening, and
the product gained a second dimension: what sessions are like to work
with, not just what they cost.

### Added

- **`tokenops dx`.** Six agent-experience metrics derived from
  transcripts the client already writes — turns per instruction (median
  and p90), context growth per turn, rework rate, interrupt rate,
  escalation rate, compactions per session. Work is grouped by operator
  instruction, which is turns-per-task without asking anyone to mark
  tasks by hand.

  Time-to-first-token is deliberately absent: a transcript records when a
  turn finished, never when it started streaming, so no passive reader
  can populate it honestly. It stays proxy-only.

- **TEU counts client-side interventions.** The read guard prevents
  redundant re-reads inside the client, where the proxy cannot see them,
  and had reclaimed ~387,000 tokens with nothing recording it. A daemon
  poller now publishes each blocked read as an `OptimizationEvent` under a
  new `read_dedup` kind, so a client that never proxies can score on TEU
  at all. Only actual blocks count — an observe-mode `would_block` saved
  nothing.

### Fixed

- **The scorecard reported a failure as an absence.** `Build` discarded
  `Compute`'s error, so an unreadable store rendered every KPI as
  "N/A (not measured)" — indistinguishable from a metric nobody measured.
  Widening `--since-days` past what the reader loads inside its deadline
  therefore produced *fewer* numbers with no explanation, intermittently.
  The reason now travels on the scorecard and is rendered.

## 0.45.0 - 2026-08-23

The optimisation half of the product accounted in dollars. On a flat-rate
subscription dollars are always `$0.00`, so every number was either zero
or a counterfactual and no test failed. This release makes tokens and the
rate-limit window first-class, stops two KPIs grading data that was never
measured, and turns `init` into the single command that wires the machine.

Minor rather than patch: `init` now registers MCP servers and installs
hooks by default (`--no-wire` restores the old behaviour), the read guard
promotes itself to active once its ledger justifies it, and scorecard
JSON drops unmeasured KPI blocks instead of emitting them.

### Added

- **Rate-limit window routing.** `optimizer.routing_rules[].when_window_pct_above`
  scopes a rule to periods when the plan window is at least that full. On
  a subscription the window is what runs out, not money, so a rule can now
  keep you on your best model while there is headroom and conserve it only
  when there is not. A rule stays idle when the window cannot be measured
  or its reading is over ten minutes old — acting on an unmeasured
  shortage is worse than not acting.

- **Task-aware routing.** `when_class: mechanical | reasoning` scopes a
  rule to the kind of work a turn is, classified from instruction length,
  tool-call density, and whether the operator just rejected the previous
  answer. The classifier abstains rather than guesses: anything unclear
  keeps the model the client asked for.

- **Preferred model as a ceiling.** `preferred_models` per provider. Routes
  to cheaper models still apply automatically; a route to something
  pricier is refused, recorded, and surfaced through
  `tokenops_routing_proposals` / `tokenops_routing_decide` for an answer.
  Decisions apply from the next matching request without a restart.

- **Token budgets.** `basis: tokens` with `limit_tokens`. Both previous
  bases were dollar quantities and validation required a positive
  `limit_usd`, so a flat-rate operator could only budget against imaginary
  money.

- **Token forecasts.** The dashboard API, `tokenops_forecast`, and
  `tokenops spend --forecast` now project token volume alongside cost.
  `forecast.TotalTokens` had existed since the forecaster was written with
  no callers.

- **`init` wires the machine.** Registers the MCP server with every host
  found (Claude Code, Claude Desktop), installs the hooks, and reports what
  still needs a human. Re-running repairs drift. Everything is idempotent,
  backed up, and atomic; an unparseable host config is refused rather than
  clobbered.

- **Verified rate cards for Claude Opus 5 and Mythos 5**, checked against
  the vendor pricing page and cross-checked against a LiteLLM snapshot.
  Marked `verified: true` so a stale upstream cannot regress them.

- **Reply coach recommendations.** `tokenops coach replies` proposes an
  output-density target drawn from the operator's own leanest substantial
  session, with the evidence attached. It declines when a corpus is
  already within 25% of its own best.

### Fixed

- **The 5-hour window meter read `0 / 200` under any load.**
  `countsAsMessage` excluded `assistant_turn` events on sound reasoning —
  one prompt fans out into many turns — but that reader is ~99.8% of
  ingested events, so nothing was left to count. The reader now marks the
  first assistant turn after each operator prompt, identified by content
  shape (most `type:"user"` rows are tool-result echoes). On real
  transcripts a window holding 2,990 turns resolves to 69 prompts.

- **Token savings were gated on a dollar comparison.** The router returned
  `(0, 0)` whenever a route's price delta was not positive, discarding the
  token measurement with it — and TEU sums that field, so a dollar test
  starved the headline token metric.

- **Plan-covered traffic was priced at list rates** in the router and
  replay, which build synthetic events whose zero-value `CostSource`
  deserialises as metered.

- **Pricing gaps in plan-covered traffic were invisible.** The error from
  `spend.Compute` was discarded, so an unpriced model contributed nothing
  to the API-equivalent figure and left no trace. On a real store this hid
  16,429 requests — 97% of a week — behind a figure computed from the rest.

- **Two KPIs graded data that was never measured.** TEU fell back to a 15%
  constant and printed `[B]`; FVT medianed a `Latency` field no passive
  reader populated, and zero seconds grades `[A]`. Both now report N/A when
  unmeasured — and FVT is now genuinely measured, reconstructed from
  transcript timestamps with guards for idle gaps and clock skew.

- **The 24h burn line was flat under any load.** The sparkline keyed on
  `CostUSD`, zero for every plan-covered row.

- **`replay` reported 0% saved for plan-covered sessions.** Adds
  `SavingsRatioTokens` from fields the result already carried.

- **A `rules.root` pointing at a deleted directory failed silently.** Now a
  `rules_root_missing` blocker with a remediation line.

- **Retention pruned rows but never shrank the file.** Opt-in
  `retention.reclaim` runs a VACUUM after a pass that deleted rows.

- **`daemon status` did not name the daemon's log.** The obvious-looking
  `~/.tokenops/daemon.log` is written only by the MCP spawn path; a
  supervised daemon logs wherever its unit redirects stdout.

- **The CLI test suite wrote to the developer's real Claude config.**
  `TestMain` now sandboxes `$HOME` for the whole package.

### Changed

- **The read guard activates when its own ledger justifies it.** It shipped
  in observe mode and stayed there, logging redundant re-reads without
  preventing any. `init` now promotes it to active past a 50k-token bar and
  states the measured reason.

## 0.44.0 - 2026-08-18

Closing the 27-day outage class that v0.43.0 made *visible*: supervise
ingestion so it survives reboot, stop leaking the dashboard token, and
stop telling agents to run a command that does not exist.

Minor rather than patch: `tokenops_dashboard` hint and
`DaemonPresenceNextAction` strings changed (asserted verbatim in tests
and may be parsed downstream), and Gemini cache-read rates changed.

### Added

- **`tokenops daemon install / uninstall / status`.** Writes a launchd
  LaunchAgent (macOS) or systemd user unit (Linux) with the real binary
  path and `$HOME`, then loads it. The `deploy/launchd` plist used to
  contain `__TOKENOPS_BIN__` placeholders; copying it as-is exec'd a
  binary that did not exist. `--no-load` writes only; `--dry-run` prints
  the unit. `tokenops init` points here next.

- **Opt-in event-store retention.** `retention.keep` maps event types to
  windows (`30d`, `720h`, …). Empty (the default) deletes nothing. When
  set, `tokenops start` runs the pruner that previously existed only as
  a tested-but-unwired package. Audit log is never pruned.

### Fixed

- **`~/.tokenops/daemon.url` is `0600`.** It carries `dashboard_token`.
  The dedicated token file was already `0600`; the hint file was `0644`,
  so any local account could read dashboard auth.

- **Agents are told to run `tokenops start`, not `tokenops up`.**
  `tokenops_dashboard`, the dashboard HTML, and poller comments still
  named a command that does not exist. Status already said `start`.

- **archlint lists every `internal/contexts/*` package.** The AGENTS.md
  contract was already broken on main (~28 of ~51 packages). Stale
  `storageExempt` entries that did not import sqlite are gone;
  `TestDomainPackagesComplete` and `TestStorageExemptImportsSQLite` keep
  it from drifting.

### Changed

- **Gemini 2.5 catalog rows vendor-verified and pinned.** Google's
  pricing page (and Vertex) list cache-read at 10% of input: Pro
  `$1.25/$10/$0.125`, Flash `$0.30/$2.50/$0.03`, Flash-Lite
  `$0.10/$0.40/$0.01`. The catalog had the older `$0.31` / `$0.075`
  explicit-cache figures. Gemini 1.5 is no longer on the vendor page
  and stays unpinned for back-pricing. Sources:
  https://ai.google.dev/gemini-api/docs/pricing

- Docs/install path: published quickstart, SECURITY supported versions,
  CONTRIBUTING disclosure address, README release platforms, and Pages
  Node 24 now match `main` (cask on `klarlabs-studio/tap`, module
  `go.klarlabs.de/tokenops`, current minor).

## 0.43.0 - 2026-08-03

Making a dead ingestion pipeline visible. Every change here comes from a
post-mortem of a 27-day outage in which TokenOps ingested nothing while every
surface answered successfully.

### Fixed

- **The staleness warning states how long a source has actually been silent.**
  It could only ask "were there events in the last 48h?", so the text read
  identically on the second day of an outage and the twenty-seventh.
  `StaleSource.SilentFor` now comes from a new `Store.LastEventBySource`, and
  `Severity()` escalates — warning, degraded at 7 days, critical at 14.

  ```
  before  ingestion stale: claude-code-jsonl has 0 events in the last 48h
  after   ingestion stale [critical]: anthropic-cookie has produced no events
          for 52 days (checked a 48h window)
  ```

- **The remedy named the wrong program.** It said to "reconnect the MCP server
  or restart the daemon", conflating two things: `tokenops serve` is the MCP
  server and ingests nothing, `tokenops start` runs the pollers. During the
  outage eleven `serve` processes were running and `start` was not, so the
  advice pointed at the healthy half. Both the warning and
  `StaleIngestionNextAction` now say `tokenops start` explicitly.

### Added

- **Spend answers say when they cannot be trusted.** `tokenops_spend_summary`
  and `tokenops_burn_rate` carry a `measurement` block when an enabled source
  has stopped ingesting: `trusted: false`, the severity of the worst gap, and a
  note that the figure is a lower bound rather than a measurement of zero. A
  total of zero has two causes — nothing spent, or nothing measured — and they
  were formatted identically. Healthy ingestion adds no field.

- **`tokenops_status` reports when no ingestion daemon is reachable.** `serve`
  and `start` share nothing but `events.db`, so with the daemon absent serve
  answered every query against a store that had stopped being written. This
  fires immediately rather than after the stale window, and is unambiguous in a
  way a quiet source is not. A warning, not a blocker: serve genuinely answers
  queries, so it degrades `ready` the same way stale ingestion does.

- **`deploy/launchd/de.klarlabs.tokenops.plist`** supervises the ingestion
  daemon with `KeepAlive` and `RunAtLoad`. Nothing supervised `start`, so a
  reboot silently ended observability while the client kept respawning `serve`.

### Note

`measurement` is additive, but the staleness warning and next-action strings
changed. They are asserted verbatim in the MCP and CLI status tests and may be
parsed downstream — hence a minor rather than a patch.

## 0.42.x - 2026-07-08 → 2026-07-26

Not previously recorded here. Release plumbing and MCP schema work: publish a
Homebrew cask instead of a formula (#158, #159, #160), advertise output schemas
for the data tools (#157), bump `go.klarlabs.de/mcp` to v1.22.0 (#156), and CI
budget/reliability fixes (#154, #155).


## 0.41.0 - 2026-07-08

### Added

- **Verified catalog-row pinning (`verified: true`).** The runtime prices events
  with the effective-dated engine, where a fetched snapshot overrides the baseline
  for current events — so an upstream source that goes stale on a model silently
  regresses a rate you verified (LiteLLM still priced the deprecated `deepseek-chat`
  alias at `$0.28` after the catalog was corrected to `$0.14`). A row marked
  `verified: true` is now authoritative: its snapshot value is stripped before
  layering (`spend.DefaultPinnedKeys` / `pricing.SnapshotsToDatedTables`), so the
  cost engine keeps the baseline. Unpinned rows still auto-adopt and new models
  still surface. The non-Anthropic vendor-verified rows are pinned — the exact rows
  the Anthropic-family consistency guard cannot cover.
- **`pricing diff` / `pricing show` flag pinned rows.** Both render the raw snapshot
  for provenance, so a pinned row shows the source value and `diff` lists it as
  drift; they now mark those rows `[pinned]` with a legend clarifying the cost
  engine prices at the baseline — so a stale source is never "corrected" into the
  catalog.

### Changed

- **Pricing research (ADR 0002) broadened from Anthropic-only to all providers.**
  Phase 1 hard-scoped snapshots to Anthropic; the hand-maintained non-Anthropic
  baseline had since drifted (Mistral rows stale, DeepSeek off) while nothing
  sourced it. Snapshots now cover **every provider the catalog prices** (OpenAI,
  Anthropic, Mistral, Gemini, Cohere, Groq, DeepSeek, xAI, Perplexity, Cerebras).
  - **Snapshot re-keying.** `Snapshot.Rates` is now keyed `"<provider>/<model>"`
    (e.g. `anthropic/claude-opus-4-8`, `openai/gpt-4o`) instead of bare model,
    matching the multi-provider engine table (`spend.Key{Provider, Model}`). The
    embedded baseline and `Snapshot.Table()` span all providers; a fetched rate
    overrides the correct vendor's baseline row via `MergeOverrides`.
  - **All-provider LiteLLM adapter.** The source maps every `litellm_provider`
    to a tokenops provider (e.g. `vertex_ai`/`gemini`→`gemini`,
    `text-completion-openai`→`openai`), skipping providers the catalog can't
    price (fireworks/together/openrouter multiplexers) so the key-space stays
    aligned with the baseline and the diff stays meaningful.
  - **Guard scoped to Anthropic family.** The ratio heuristics (cache-read ≈10%
    of input, output ≈5× input) run **only on `anthropic/*` rows** — other
    providers price on different curves and would false-flag. All rows still get
    a conservative generic sanity check (cache-read must not exceed input).
  - `refresh`'s diff now surfaces real non-Anthropic drift; `show`/`diff` group
    by provider (keys sort `"<provider>/<model>"`).
- **Corrected Mistral, DeepSeek, o1, and grok-3 catalog rates.** With the source
  now surfacing non-Anthropic drift, each drifted row was cross-checked against the
  vendor's pricing page (never single-sourced). Mistral tracks the current
  `-latest` generation — Large 3 `$0.50/$1.50`, Medium 3.5 `$1.50/$7.50`, Small 4
  `$0.15/$0.60`; `deepseek-chat`/`deepseek-reasoner` → `deepseek-v4-flash`
  `$0.14/$0.28` (cache `$0.0028`), the models those deprecated aliases now resolve
  to (retired 2026-07-24); `o1` gains cache-read `$7.50` and `grok-3` cache-read
  `$0.75`. `codestral`, `gpt-3.5-turbo`, and `gemini-1.5-flash` were confirmed as
  false drift and left unchanged.

### Fixed

- **Current-SKU collision in the LiteLLM adapter.** When several dated SKUs
  collapsed onto one catalog key (e.g. `mistral-large*`), the adapter kept the
  lexically-first id — the *oldest* archived snapshot (`mistral-large-2402`
  `$4/$12`) — manufacturing false drift. It now picks the newest dated SKU, with
  `-latest` as a fallback (LiteLLM's `-latest` aliases are sometimes stale, e.g.
  `codestral-latest`).
- **OpenAI `MMDD` misorder and distinct-SKU bleed.** `gpt-3.5-turbo-1106` (Nov)
  out-ranked `-0125` (Jan) because 4-digit suffixes were compared numerically; a
  4-digit suffix is now treated as a date only when it is a plausible `YYMM`. And a
  broad catalog key no longer absorbs a distinct SKU tier — `grok-3` stopped
  swallowing `grok-3-fast` (`$5/$25`) and `grok-3-mini`.

## 0.40.0 - 2026-07-07

### Added

- **`claude-sonnet-5` in the baseline catalog (`$2/$10/$0.20`).** It was missing —
  the baseline had `claude-sonnet-4-6` ($3/$15/$0.30) but not Sonnet 5, so on the
  offline baseline a Sonnet-5 event wouldn't price. Rate confirmed against **both
  LiteLLM and OpenRouter** ($2 input / $10 output / $0.20 cache-read — Anthropic cut
  Sonnet pricing at 5, like Opus at 4.5). (Events already priced correctly via an
  adopted LiteLLM snapshot; this completes the offline/historical baseline.)

## 0.39.0 - 2026-07-07

### Fixed

- **Reverted the incorrect Opus "correction" from v0.38.0.** v0.38.0 changed Opus
  4.x rates to `$15/$75/$1.50` on the mistaken assumption they follow old-Opus
  pricing. They don't: Anthropic **cut Opus pricing at 4.5** — Opus 4 / 4.1 are
  `$15/$75/$1.50`, but **Opus 4.5–4.8 are `$5/$25/$0.50`** (the value the catalog
  originally had). Confirmed against the LiteLLM feed via `tokenops pricing
  refresh`. Reverted claude-opus-4-{6,7,8} to `$5/$25/$0.50` and restored the
  original tests. The consistency guard couldn't catch this (both `$5` and `$15`
  are internally consistent — cache = 10% of input, output = 5×); only the sourced
  feed could — which is exactly the case ADR 0002's researched pricing is built
  for. It caught a confidently-wrong human edit.

## 0.38.0 - 2026-07-07

### Fixed

- **Corrected Opus 4.x rates in the pricing catalog (were ⅓ too low).**
  `pricing.yaml` priced claude-opus-4-{8,7,6} at `$5/$25/$0.50` per M — exactly ⅓
  of standard Opus 4.x pricing (`$15/$75/$1.50`). Cache-read `$0.50` was
  internally consistent with the wrong `$5` input, so nothing flagged it, and
  every Opus API-equivalent cost (spend summaries, the coach-hook budget) was
  understated **3×**. Fixed to `$15/$75/$1.50`; verified the rest of the Anthropic
  block is internally consistent (cache = 10% of input, output = 5×) — Opus was
  the only miscalibration. This is exactly the silent drift ADR 0002 (below) is
  built to prevent.

### Added

- **Effective-dated cost computation (Phase 2 of
  [ADR 0002](docs/adr/0002-pricing-research-snapshots.md)).** The cost engine is
  now time-aware: each event is priced at the rate card that was **in effect at
  the event's own timestamp**, instead of one flat table. The engine holds a
  series of effective-dated tables (one per pricing snapshot, keyed by
  `fetched_at`) and selects the table with the greatest `EffectiveFrom ≤` the
  event time; events predating every snapshot — or before the first refresh —
  price on the embedded **baseline**, so costing never fails for lack of a dated
  table. Each dated table layers a snapshot's Anthropic rates onto the full
  catalog, so it stays a complete, authoritative rate card (non-Anthropic
  providers keep pricing; a missing model is a miss, not a fall-through).
  Negotiated-rate overrides (`pricing.path`) apply across every period. The
  effective-dated engine is constructed at the composition root (`internal/
  bootstrap`) and in the CLI `spend` / `replay` paths, and takes effect on the
  live proxy ingest path (priced from `Envelope.Timestamp`) and the analytics
  historical recompute of zero-cost events. Construction is fail-soft — any load
  error degrades to the flat baseline engine, so costing never breaks. With no
  refreshes yet, behavior is byte-for-byte identical to before. New API:
  `spend.NewDatedEngine` / `Engine.ComputeAt`, `pricing.EffectiveEngine` /
  `SnapshotsToDatedTables`. See
  [docs/pricing-research.md](docs/pricing-research.md).
- **`tokenops pricing` — researched, sourced, timestamped pricing snapshots
  (Phase 1 of [ADR 0002](docs/adr/0002-pricing-research-snapshots.md)).** Model
  rates stop being a single hand-maintained table and become a series of
  provenance-carrying snapshots fetched from a **pluggable source** (default:
  **LiteLLM** `model_prices_and_context_window.json` — vendor list prices, no
  key). New subcommands:
  - `pricing refresh [--source litellm] [--url] [--dir] [--dry-run]` — fetch →
    run the **consistency guard** (warn) → **diff** against the latest snapshot
    (or baseline) → write a timestamped snapshot. Drift is now **loud**: the
    historical Opus ⅓ error would have shouted
    `claude-opus-4-8 cache_read 0.5 → 1.5 (+200%)` instead of hiding. On a fetch
    error, refresh prints a clear message and exits non-zero **without writing**.
  - `pricing show [--snapshot latest|baseline|<ts>] [--json]` — list a
    snapshot's rates.
  - `pricing diff [--from] [--to]` — diff two snapshots (default
    `baseline → latest`).
  - `pricing lint [--snapshot]` — run the consistency guard (cache-read ≈10% of
    input, output ≈5× input, per family — the exact check that caught Opus) and
    exit non-zero on anomalies, for CI.

  Snapshots are append-only atomic JSON under
  `~/.tokenops/pricing/snapshots/<RFC3339>.json`; the embedded `pricing.yaml`
  remains the always-present offline **baseline**. Fetching uses an injectable
  HTTP client (tests run against `httptest`, never the live network). **No
  hot-path change:** the cost engine still uses the built-in table — snapshots
  are written and inspectable but not yet consulted. Effective-dating is Phase 2.
  See [docs/pricing-research.md](docs/pricing-research.md).

## 0.37.0 - 2026-07-07

### Added

- **Stale-ingestion health warning in `tokenops status` (CLI + `tokenops_status`
  MCP tool).** `status` now flags **runtime** ingestion staleness, not just
  config blockers: when an **enabled** vendor-usage source has emitted **0**
  events in the last **48h**, status emits a soft `warnings` entry
  (`"ingestion stale: <source> has 0 events in the last 48h — if you've been
  using it, reconnect/restart the poller …"`), appends a remediation
  `next_action`, and downgrades a `ready` state to `degraded` (still
  `ready:true`). Stale sources are **never** added to `blockers` — those stay
  config-level hard gates. This closes a real incident where tokenops silently
  served `$0`/stale spend because a `claude_code_jsonl` poller had ingested
  nothing for ~a week while `status` reported healthy. The check is
  store-interface-based and nil-safe (a missing store yields no warnings, never
  a panic), and a `0` count can also legitimately mean the vendor simply hasn't
  been used recently. The enabled-source↔SourceTag mapping is now shared
  (`config.VendorUsageSources`) so `tokenops vendor-usage status` and the health
  check can't drift.

## 0.36.0 - 2026-07-07

### Changed

- **Coach-hook Phase 1.1 (ADR 0001): cumulative session-budget alerts replace
  the flat per-turn threshold.** The `coach-hook` Stop hook now sums each turn's
  **full** API-equivalent cost (input + output + cache-write + cache-read) into a
  running **per-session total** and fires graduated, **latched** alerts as that
  total crosses fractions of a per-session budget — once at **50% / 75% / 100%**,
  then every additional budget over (**200% / 300% / …**). This catches the
  expensive real-world shape the per-turn threshold missed: long, *flat* sessions
  (observed at 7,000–9,300 turns and ~$2,400 API-equivalent) where no single turn
  is extreme but the accumulation compounds. Because the metric is dollars, it is
  **model-agnostic**. The `--threshold`/`--cooldown` flags are replaced by
  `--budget` (default `$50`) on both `coach-hook` and `hooks install`. Still
  **non-blocking** and **fail-open**. `tokenops coach-hook stats` now reports
  spend and alerts-by-tier.

### Added

- **Usage-coaching hooks (Phase 1 of ADR 0001): Stop-hook nudge +
  `tokenops hooks install`.** A new `coach-hook` Claude Code **Stop** hook reads
  the tail of the session transcript after each turn and surfaces a
  **non-blocking** `systemMessage` nudge to compact or start a fresh session when
  a session carries too much reclaimable cache-read context (alerting model
  refined in Phase 1.1, above). It works for clients that never hit the tokenops
  proxy (e.g. Claude Code on a subscription) and **fails open** on every error
  path, so it can never disrupt a session. Cost is priced via the existing
  `spend` catalog.
- **`tokenops hooks install / uninstall / status`** — a scaffolder that
  idempotently merges the tokenops hooks (`--coach`, `--read-guard`) into
  `~/.claude/settings.json` without clobbering unrelated hooks, backs the prior
  file up to `settings.json.bak`, writes atomically, and reports the binary path
  + version being wired in. `--dry-run` previews without writing.

## 0.35.0 - 2026-07-04

### Added

- **Over-time charts in `tokenops fmt analyze --svg`.** Alongside the existing
  bar charts, the analyzer now buckets your Claude Code logs by ISO week and
  renders three time-series SVGs: input vs output tokens per week (a shared
  linear axis, so output correctly reads as a persistent hairline), total
  tokens per week, and context composition (Read/Bash/prose) per week. Built on
  two new dependency-free chart primitives (`Lines`, `StackedArea`); emitted
  only when at least two weeks of timestamped data exist.
- **`--charts` flag** to select which SVGs `--svg` writes: `all` (default), a
  group (`bars` | `timeline`), or a comma-separated list of specific chart ids.
  An unknown name errors with the valid list.

### Fixed

- Over-time chart x-axis labels showed the raw week key (`2026-06-01`) instead
  of a compact `Jun 01`, from a stale date layout left after the weekly-bucket
  refactor.

## 0.34.0 - 2026-07-04

### Added

- **Predictions now read the vendor's own rate-limit meter.** `session_budget`
  and `plan_headroom` previously computed window % from a message count that
  excluded the high-signal sources — so they could report `continue` at
  high confidence while the vendor's own meter read 87%. They now read the
  authoritative snapshot the pollers already store (Anthropic cookie
  five_hour/seven_day %, Codex rate_limits primary/secondary %, Copilot/Cursor
  monthly quota) with its exact reset time, falling back to the heuristic only
  when no snapshot exists. Also scores plans that publish a window but no
  message cap (Claude Code Max/Pro), and gives Copilot/Cursor a real monthly
  overage risk where they previously got "no cap published".
- **Exact tiktoken tokenizer for OpenAI** (o200k_base — GPT-4o / o-series /
  GPT-4.1 / GPT-5). Offline, embedded vocabulary (no runtime download). Replaces
  the char-per-token heuristic — whose ~10-15% error is worst on code and JSON —
  so every downstream $ / savings / headroom figure is exact for the
  highest-volume provider. Other providers stay heuristic.
- **4 more proxy providers (13 → 17):** local runtimes and self-hosted gateways
  — Ollama, LM Studio, LiteLLM, Vercel AI Gateway — each a one-line
  OpenAI-compatible add with its documented default endpoint as the preset.

### Changed

- **`read-guard` ledger is scoped per agent-context, not per session.** A
  subagent reading a file no longer blocks the main agent's later read of it
  (each agent has its own context window). Uses Claude Code's `agent_id`;
  strictly more permissive.
- **Optimizer savings estimates now tokenize the real before/after content**
  instead of a placeholder "canary" string (which returned ~bytes/4 and
  undercounted dense payloads). `retrieval_prune` is scored below the quality
  gate (it's a positional guess with no relevance signal); the dedupe docs no
  longer claim a semantic-embedding seam it doesn't have.

## 0.33.0 - 2026-07-03

### Added

- **9 new proxy-metered providers (4 → 13).** The OpenAI-compatible fleet —
  Groq, DeepSeek, xAI, Perplexity, Fireworks, Cerebras, Together, OpenRouter —
  plus **Cohere** (its own v2 `/v2/chat` + v1 `/v1/chat` normalizer). Each meters
  with its own provider id, has a registered tokenizer, and ships list-price
  rate cards where a static card is accurate. Add any OpenAI-wire-format provider
  in one line via `NewOpenAICompatible`.
- **`tokenops provider set <name>`** now validates the name against known
  providers (an unknown name used to hard-crash the daemon at boot) and accepts
  an omitted URL to bind the built-in preset (`tokenops provider set groq`).
  `provider list` shows all presets for discovery.
- **Passive token attribution for opencode.** The first SQLite-backed vendor
  reader — opens `~/.local/share/opencode/opencode.db` read-only, attributes
  every assistant turn per project/session, multi-provider. Enable with
  `tokenops vendor-usage enable opencode`.
- **Integration coverage docs** — the three-plane model (passive/MCP/proxy), the
  full provider list, and the honest boundaries (Gemini CLI has no local token
  log; Bedrock needs SigV4; hosted agents are out of reach).

## 0.32.0 - 2026-07-03

### Changed

- **Module path moved to `go.klarlabs.de/tokenops`** (vanity import) and the repository to `github.com/klarlabs-studio/tokenops`. GitHub redirects keep old URLs and `go get` working. Homebrew tap unchanged (`brew install felixgeelhaar/tap/tokenops`).

## 0.31.1 - 2026-07-03

### Added

- **`tokenops spend --svg`** emits an input-vs-output ratio chart, and **`fmt analyze --svg`** now also emits `fmt-roi.svg` (formatter savings on your real command output). Four reproducible charts for docs/blogs.

## 0.31.0 - 2026-07-03

### Added

- **`tokenops fmt analyze --svg <dir>`** renders the analysis as
  self-contained SVG charts (composition + reads). Text uses `currentColor`
  so an inlined chart themes with its page; output is deterministic and
  reproducible from the CLI.

## 0.30.1 - 2026-07-03

### Changed

- **`read-guard stats` now explains the re-read breakdown.** Instead of a
  bare "0 reclaimable", it splits repeat reads into reclaimable (unchanged
  full re-read — real waste), post-edit (file changed since last read — not
  waste), and ranged (intentional partial re-read). Observe mode is now
  informative about *why* a re-read was or wasn't blockable, so the decision
  to switch to active mode is grounded.

## 0.30.0 - 2026-07-03

### Added

- **`tokenops read-guard` — reclaim the Read re-read waste, no proxy needed.**
  A Claude Code PreToolUse hook that prevents redundant file re-reads at the
  source, so it works for clients whose traffic never reaches the tokenops
  proxy (e.g. Claude Code on a subscription). A re-read is redundant when the
  same file is read in full more than once in a session and is unchanged
  since (cheap mtime+size fingerprint — the file is never opened); ranged
  reads (offset/limit) are always allowed.
  - **observe** mode (default): logs what it would block + reclaimable
    tokens from live sessions, zero interference.
  - **active** mode: denies the redundant re-read and tells the model to use
    the copy already in its context.
  - `tokenops read-guard hook` prints the settings.json block;
    `tokenops read-guard stats` shows reclaimable/reclaimed tokens.

- **Self-wiring fmt learning** — the fmt loop now derives its signal from the
  Claude Code logs (`~/.claude/projects`) that already exist, with no daemon,
  no wrapped commands, and no setup:
  - **`tokenops fmt analyze`**: reads your logs, reports context composition
    (Read vs Bash vs prose) and dry-runs every Bash command's output through
    the formatter engine to estimate what fmt would save on your real
    traffic. Nothing is persisted — only sizes.
  - **`tokenops fmt learn`** now folds in that log-derived signal by default
    (`--no-jsonl` to opt out), so it reflects real usage out of the box.
  - **MCP `tokenops_fmt_analyze`** (+ `tokenops_fmt_learn` folds in log
    signal) expose the same to agents.
  - **Read-side diagnostic**: `fmt analyze` now also measures the biggest
    context slice — Read (file content) — surfacing re-read waste (same file
    re-read in a session), byte-identical duplicate content, ranged-read
    hygiene, and the most-re-read files. Re-reads/dupes are a
    context-management issue (addressable by the proxy dedupe/context-trim
    optimizers), not a formatter one; the diagnostic makes the size visible.

### Fixed

- **Log discovery walked only one directory level** — the vendor-usage
  file-finder globbed `<root>/*/*.jsonl`, silently missing sessions nested
  deeper (worktrees, sub-checkouts). The fmt analyzer now walks recursively,
  seeing all sessions instead of a small fraction.
- **Compound-command attribution** — `cd /path && go test` attributed the
  command output to `cd` (no-output prefix) instead of `go`, hiding
  compressible output from the right formatter. The analyzer now splits the
  chain and skips `cd`/`export`/`source` prefixes.

### Added

- **`fmt` catalog fast-follow → 51 formatters / 57 command tokens.** New
  formatters: `nomad`, `packer`, `gem`, `swift`, `nix`, plus `oc`
  (OpenShift) routed to the `kubectl` formatter as an alias. Each ships
  golden critical-line survival + monotonic tests and is enrolled across
  every plane. `vault` intentionally deferred (its output carries secret
  values; compressing secrets is poor optics for little gain).
- **Proxy-plane regression test**: `command_fmt` is now covered by an
  end-to-end test that runs a realistic Anthropic `tool_result` through the
  default pipeline and asserts a `command_fmt` event with real savings.

## 0.28.1 - 2026-07-03

### Documentation

- Document the `tokenops fmt` command-output compression subsystem across
  the docs site and README: CLI reference (`fmt` / `bench` / `hook` /
  `recover` / `learn`), the `optimizer.command_fmt` configuration section
  (loss levels, user-defined formatters, learn loop), the new formatter and
  fmtlearn packages in the architecture doc, and the MCP tool count (26).

## 0.28.0 - 2026-07-03

### Added

- **User-extensible `fmt` catalog + local self-tuning** — the learning loop
  now closes on the user's own machine, no maintainer or recompile needed:
  - **Config-defined formatters** (`optimizer.command_fmt.formatters`): add
    or override a formatter for any command by declaring `critical` regexes
    (always preserved) and per-level `drop` regexes — no rebuild. User rules
    run through the same `enforceCritical` guard as built-ins, so a mistaken
    drop rule can never remove a critical line.
  - **`tokenops fmt learn --apply`**: writes the safe part of the learning
    report (per-command loss-level `overrides`) into the user's config
    locally. Level tuning never touches critical rules, so it is safe to
    auto-apply. New-formatter candidates are printed as a paste-ready config
    stub, never auto-written.
  - **MCP `tokenops_fmt_learn`**: exposes the advisory learning report to
    agents so they can drive catalog improvements programmatically.
  - Shared `fmtindex` adapter backs the CLI and MCP so both read one index.

## 0.27.0 - 2026-07-03

### Added

- **`tokenops fmt` catalog expanded to 46 commands / 51 tokens.** 29 new
  deterministic formatters across every category an agent shells out to:
  - RTK parity: `gh`, `jest`, `vitest`, `golangci-lint`, `ruff`, `rubocop`,
    `prettier`, `biome`, `rspec`, `playwright`, `uv`, `bundle`, `pulumi`.
  - Differentiators RTK does not support: `bazel`, `ansible`
    (+`ansible-playbook`), `helm`, `dotnet`, `aws`, `gcloud`, `az`
    (multi-cloud — RTK is AWS-only), `sbt`, `mix`, `composer`,
    `dnf` (+`yum`), `brew`, `flyway`, `alembic`, `cmake`, `ninja` — the
    noisiest build / config-mgmt / cloud / migration tooling RTK ignores.
  Cloud CLIs (`aws`/`gcloud`/`az`) pass JSON through untouched (the generic
  dedup is unsafe on structured output) and only compress table/text.
  Every formatter ships golden critical-line survival + monotonic-reduction
  tests and is enrolled across every plane (CLI, hook, proxy, bench).
  Benchmark over the checked-in corpus (47 KB, 46 commands): balanced 57%,
  aggressive 68% aggregate; standouts helm 84/92%, go test 86/92%, npm 84%,
  pip 82%, uv 78%, mvn 76%, bazel 72%.

## 0.26.0 - 2026-07-02

### Added

- **Deterministic command-output compression** (`tokenops fmt`): wraps a
  command, compresses its stdout with a per-command formatter before the
  output enters the agent context, and preserves the full output in
  `~/.tokenops/recovery/`. Two invariants hold at every loss level:
  determinism (pure `(raw, level)` function) and critical-line survival
  (errors / failures / changed state are never dropped — a formatter that
  would drop one falls back to raw passthrough). Loss is configured per
  command (`optimizer.command_fmt.default` + `overrides`:
  conservative | balanced | aggressive).
  - Formatter catalog (17): `git status`, `go test`, `npm`, `cargo`,
    `pytest`, `docker build`, `kubectl`, `terraform`, `pip` (+`pip3`),
    `tsc`, `eslint`, `yarn` (+`pnpm`), `make`, `mvn`, `gradle`,
    `apt` (+`apt-get`), `curl -v`, plus an always-safe generic noise
    scrub. Formatters can register command aliases.
  - `tokenops fmt bench --corpus <dir>` measures savings over captured
    command outputs; `tokenops fmt hook` emits env-gated shell wrappers
    (RTK-style auto-rewrite, opt-in via `TOKENOPS_FMT=1`).
  - `--emit` (or `command_fmt.emit_events`) records an OptimizationEvent
    (kind `command_fmt`) so the dashboard and scorecard count the savings.
  - Proxy plane: a `command_fmt` optimizer compresses tool-output blocks
    (Anthropic `tool_result`, OpenAI `role:tool`) in the request body via
    content-sniffing, so agents without the shell hook still benefit.
  - **Offline learning loop** (`tokenops fmt learn`): mines the recovery
    index (compression + re-access records) to propose where the catalog
    should improve — next formatters to write (commands falling back to
    the generic scrub, ranked by raw bytes) and possible over-compression
    (commands whose compact output is re-fetched often via
    `tokenops fmt recover <id>`, with loss-level tuning hints). Advisory
    only: the formatters stay deterministic; proposals become
    corpus-gated code changes, never runtime self-modification.

## 0.25.1 - 2026-06-12

### Security

- `tokenops config show` (and the MCP/dashboard config surfaces) no
  longer print secrets: the CLI bypassed the redaction snapshot
  entirely, and redaction only covered OTel headers. All secret fields
  (dashboard admin token, Anthropic admin key, claude.ai session key,
  Cursor cookie, Copilot OAuth token) are now masked through a single
  Config.Redacted() path.

## 0.25.0 - 2026-06-11

### Added

- **Mistral proxy support**: `/mistral/` route to api.mistral.ai with
  request normalization for chat-completions and FIM (codestral), plus
  a heuristic tokenizer — Mistral traffic is now observable and
  costable through the proxy like OpenAI/Anthropic/Gemini.
- **Gemini plan**: `gemini-ai-premium` (Google One AI Premium) catalog
  entry; windowless (Google publishes no caps).

### Fixed

- Copilot, Cursor, and Anthropic admin-API poller events are marked as
  quota/aggregate snapshots and no longer count as user messages in
  plan window math.

## 0.24.0 - 2026-06-11

### Added

- **API-equivalent spend metric**: `tokenops spend` shows
  `api equivalent` and `tokenops_spend_summary` returns
  `api_equivalent_usd` — what the window would have billed at API list
  prices, including plan-covered traffic. On flat plans this is the
  shadow value the subscription absorbed.
- **Budget basis** (`budgets[].basis: spend | equivalent`): flat-plan
  deployments can watch list-price value instead of real spend (which
  is ~$0 forever on a subscription). `tokenops_budget_set` accepts
  `basis`. Equivalent budgets get threshold alerts (no forecast).
- **Central plan stamping**: events are stamped `plan_included` at the
  storage sink for any provider with a plan bound — covers every
  poller (cursor, copilot, anthropic-cookie, admin API), the proxy
  observer, and future emitters without per-emitter wiring.

### Fixed

- CI/release workflows forced to Node 24 ahead of GitHub removing
  Node 20 from runners (2026-09-16).

## 0.23.1 - 2026-06-11

### Fixed

- Vendor-usage pollers (claude-code JSONL, codex JSONL, legacy stats
  cache) stamp events `plan_included` when a flat-rate plan is bound to
  their provider — subscription-covered usage is no longer repriced at
  API list rates by spend summaries, and budget alerts stop firing on
  spend that never billed. Only newly ingested events are stamped.
- Plan window math no longer counts assistant-turn events against the
  vendor's messages meter (one prompt fans out into many tool-use
  turns; the meter was reading ~10-50x over). Their tokens still count.
- Spend forecasts clamp at zero instead of predicting negative spend
  on declining trends.

## 0.23.0 - 2026-06-11

### Added

- **`tokenops_mode` ensures a daemon**: setting `active` via MCP probes
  the daemon's advertised URL and, when nothing answers, starts
  `tokenops start` detached with the freshly written config (logs to
  `daemon.log` next to `events.db`). A running daemon is left alone
  with a restart reminder. Active mode can no longer be a silent no-op.

### Fixed

- Plan-included and trial events are excluded from cost recompute and
  unpriced-model detection: recompute could invent list-price spend
  for flat-rate traffic (aggregation drops the cost source), and the
  `mcp-session` pseudo-model tripped the unpriced-model warning on the
  watcher's first tick.

## 0.22.0 - 2026-06-10

### Added

- **Claude Fable 5 pricing** (`claude-fable-5*`, $10/$50 per MTok) plus
  `claude-opus-4-8` / `claude-opus-4-6` rows in the price catalog.
- **Data-driven pricing catalog**: rates moved from Go constants to an
  embedded `pricing.yaml`; `pricing.path` (or `TOKENOPS_PRICING_PATH`)
  layers operator overrides — price newly released models or negotiated
  rates without upgrading.
- **Unpriced-model warnings**: `tokenops spend` and the
  `tokenops_spend_summary` MCP tool flag models the catalog cannot
  cost instead of silently under-reporting totals.
- **Model routing rules** (`optimizer.routing_rules`): replay reports
  per-rule "would save $X" rollups so a route can be validated on real
  history offline.
- **Operating modes** (`mode: passive | active`): active mode applies
  routing rules to live proxied traffic (recorded as applied
  optimization events; original requested model preserved in the
  observation) and runs a background spend watcher that evaluates
  `budgets` (calendar windows + Holt forecast) every `watch.interval`
  and flags unpriced models.
- **MCP config tools**: `tokenops_mode`, `tokenops_budget_set`,
  `tokenops_routing_rule_set` mutate the same config.yaml the CLI
  manages, validated before every write.
- **Configurable waste thresholds** (`coaching.context_limits`):
  per-workflow-prefix overrides for the waste detector; operator
  config now wins over the built-in claude-code/codex profiles.
- Prompt-coach savings priced at each turn's observed model instead of
  a flat claude-opus-4-7 assumption.

### Fixed

- `claude-opus-4-7` list price corrected from $15/$75 to $5/$25 per
  MTok (Opus 4.1-era rate had been carried over). Recomputed
  historical opus-4-7 costs drop ~3x; coaching savings projections
  shrink accordingly.
- Demo fixture rates now derive from the catalog (the seeded
  gemini-2.5-pro output rate had drifted).

## 0.21.1 - 2026-05-17

### Fixed

- Three F-grade scorecard artifacts that didn't reflect operator
  behaviour:
  - **TEU**: zero optimisation events now means "N/A" (default
    15% applied), not 0% F. The optimiser only runs on
    proxy-routed traffic; JSONL-only mode shouldn't trip an F.
  - **SAC**: `rowToEnvelope` now syncs `PromptEvent.SessionID`/
    `WorkflowID`/`AgentID` from the indexed columns when the
    payload JSON field is empty, so column-side backfills
    (e.g. `claude-code-jsonl` v0.14.3) propagate to the
    scorecard reader. `defaultExcludedSources` also excludes
    `vendor-usage-anthropic` and `claude-code-stats-cache`
    from the denominator — those sources don't carry per-session
    attribution by design.
  - **CGR**: `filterAutonomousLoopSentinels` drops `continue` /
    `proceed` / `keep going` prompts when they repeat >5x in the
    same session (`/loop` dynamic-mode pacing, not human acks).
- Overall grade improves from F → B on real 30-day data.

## 0.21.0 - 2026-05-17

### Added

- **`tokenops task list --metrics`** enriches every task with
  the events-store rollup over its `[StartedAt, CompletedAt]`
  window:
  - Turns (count of prompt events)
  - InputTokens / OutputTokens
  - CostUSD (cache-aware)
  - TTFUOSeconds (time from task start to first assistant turn)
  - Duration (wall-clock span)
  - CostPerTurn
  JSON output ships `{"tasks": [...], "metrics": {id → Metrics}}`
  for MCP-host UIs. The task boundary primitive from v0.20.0
  now produces task-attributed metrics agents and operators
  can act on (cost-per-task, iteration depth, TTFUO).

## 0.20.0 - 2026-05-17

### Added

- **Wired CHR/CGR/RGR data sources** so `tokenops scorecard`
  actually surfaces the v0.19.0 KPIs against the live store.
  CHR is computed in `scorecard.Compute` from PromptEvents
  (with legacy-attribute fallback for pre-v0.14.2 envelopes
  so dashboard + scorecard agree on the same %). CGR + RGR
  are computed in the CLI from JSONLs via `prompts.Extract` +
  `prompts.Analyze` (new regenerate detector matches "try
  again / redo / wrong / not what I wanted").
- **Two more scorecard KPIs** alongside the v0.19.0 trio:
  - **TCS — Tool Success Rate**: % of tool calls returning
    without `is_error`. Higher is better. Thresholds
    ≥95 / ≥85 / ≥70.
  - **DAR — Destructive Action Rate**: % of bash invocations
    matching the destructive allow-list (rm -rf, force-push,
    drop table, …). Lower is better. Thresholds
    ≤0.5 / ≤2 / ≤5%.
  - New `internal/contexts/coaching/tools/` package walks
    Claude Code JSONL `tool_use` + `tool_result` blocks and
    pairs them by `ToolUseID`.
- **`tokenops task start|done|list`** — operator-marked task
  boundaries written to `$HOME/.tokenops/tasks.jsonl`.
  Unblocks task-level metrics (cost-per-task, iteration
  depth, TTFUO) by giving the operator a way to declare a
  unit of work. The `task` command tree is the foundation;
  scorecard wiring for task-attributed metrics follows.

## 0.19.0 - 2026-05-17

### Added

- **Tangible turn-savings on the coach** (`tokenops coach prompts`):
  new `prompts.TurnStats` and `prompts.ComputeTurnStats` walk the
  same JSONL tree the extractor uses, sum assistant-turn input/
  output/cache tokens, and price them at cache-aware rates. The
  CLI renderer projects each `Recommendation`'s monthly turn
  savings into tokens / dollars / hours of attention. Header line
  shows the operator's per-turn rollup so they can verify the
  assumption.
- **Three new scorecard KPIs** alongside FVT/TEU/SAC:
  - **CHR — Cache Hit Ratio**: % of input tokens that are cache
    reads. Higher is better. Thresholds ≥90 / ≥70 / ≥50.
  - **CGR — Confirmation Gate Rate**: % of user prompts that are
    pure acks. Lower is better. Thresholds ≤10 / ≤20 / ≤30.
  - **RGR — Regenerate Rate**: % of user prompts rejecting prior
    agent output. Lower is better. Thresholds ≤5 / ≤10 / ≤20.
  - New `AgentKPIInputs` struct + `NewWithAgentKPIs` constructor;
    legacy `New(...)` stays backward-compat. `MarshalJSON` omits
    agent KPI blocks whose Grade is empty so consumers don't see
    a phantom F for a metric that was never computed.

### Changed

- `Findings.Recommendations` (v0.18) gains tangible savings via
  the renderer; the structured Recommendation shape is unchanged.
- Scorecard JSON output gains optional `cache_hit_ratio`,
  `confirmation_gate_rate`, `regenerate_rate` fields. Agent KPI
  blocks render in `String()` only when their Grade is set.

## 0.18.0 - 2026-05-17

### Added

- `tokenops coach prompts` now emits ranked structured
  `Recommendation`s grounded in the operator's own data.
  Each rec includes: `id`, `title`, `why` (data-grounded
  explanation), `evidence` (2-3 sample prompts pulled from
  the operator's JSONLs), `frequency`, `impact_score`,
  `estimated_monthly_turns_saved`, and `before`/`after`
  rewrite templates. Five rules ship: `scope_vague_directives`
  ("fix all" / "do it" / "merge it"),
  `reduce_confirmation_loops` (acks > 15%),
  `stop_repeating` (prompt issued 3+ times),
  `cite_file_paths` (≥30% short prompts without a file
  reference, min 20 prompts), `front_load_context`
  (fallback when nothing else fires).
- CLI now leads with a `BIGGEST WIN` panel — the
  highest-impact recommendation with evidence quotes and a
  before/after example — followed by an `ALSO WORTH FIXING`
  numbered list. JSON output (`--json`, MCP tool result)
  ships the structured slice for agent hosts to render
  their own UI.

### Changed

- `Findings.Recommendations` schema changed from `[]string`
  to `[]Recommendation`. The MCP tool result reflects the new
  shape — agent hosts parsing the JSON should expect the new
  fields.

## 0.17.1 - 2026-05-16

### Fixed

- Dashboard KPI tiles overflowed on real-data viewports because
  raw token counts (`6,039,345,464`) didn't fit the 140px tile
  font budget — values ellipsized mid-digit. Tokens / requests
  now render compact (`6.04B`, `14.1k`, `6.95M`); total cost
  drops cents on the tile. Full grouped values surface via the
  `title=` hover attribute. Chart Y-axes use the same compact
  formatter so cost reads `$1.0k / $800 / …` and tokens
  `600.00M / 400.00M` instead of clipped `0.0000 / 00,000`.
- Hero video on the docs site didn't autoplay on Chrome. The
  `<source>` fallback was a webm with `duration=N/A` (matroska
  doesn't write per-stream duration by default), which raced
  with the mp4 fetch and stalled playback. Dropped the webm
  source from the hero markup; mp4 is the only player spec
  advertised. New mp4 uses `yuv420p` + `color_range=tv` + Main
  level 4.0 + faststart for Safari/iOS autoplay too.

## 0.17.0 - 2026-05-16

### Added

- **`tokenops coach replies`** — output-side sibling of `coach prompts`.
  Walks the same Claude Code / Codex JSONLs but extracts assistant
  replies and scores per session:
  - article density (`a/an/the` per word)
  - filler density (`just / really / basically / sure / ...`)
  - average word length
  - code-block ratio
  - **caveman-likely verdict** + rough estimated token savings
  Use to detect when an output-compression skill (e.g. caveman) is
  engaged and how many tokens it suppressed.

### Changed

- **Anthropic admin-API poller** now stamps `agent_id = "anthropic-admin"`
  and a synthetic `workflow_id = "anthropic-admin[:k=<api_key>][:w=<workspace>]"`
  on emitted prompt events. Previously these vendor-rolled rows had
  no attribution at all, which dragged scorecard SAC down to ~1%.
  Distinct API keys / workspaces still get distinct workflow buckets
  so the analyzer can group them.

## 0.16.0 - 2026-05-16

### Added

- **Per-project breakdown** for Claude Code JSONL: poller stamps
  `agent_id = "claude-code:<project>"` and
  `workflow_id = "claude-code:<project>:<session>"` on each event,
  derived from the JSONL parent directory name. Enables
  `group=agent` rollups to answer "which project burns the most".
- **Cache hit-rate API + dashboard tile**: `GET /api/spend/cache_stats`
  returns `total_input_tokens`, `cached_input_tokens`,
  `uncached_input_tokens`, `output_tokens`, `cache_ratio`. New
  "Cache hit: XX.X%" tile alongside the existing KPI tiles.
  COALESCEs payload + legacy attributes so old events surface the
  split without a re-ingest.
- **Waste-detector profiles**: `ProfileFor("claude-code:...")` →
  900k peak / 2M growth; `ProfileFor("codex:...")` → 250k peak /
  500k growth. Stops every Code/Codex session tripping the
  short-workflow defaults (32k/16k). Operator-supplied Config
  values still win.
- **Codex parity** for the v0.14.x JSONL improvements:
  `codexjsonl` poller now sets `SessionID`, `AgentID="codex"`,
  `WorkflowID="codex:<session>"`, and `CachedInputTokens` on
  every PromptEvent. The cached split was being dropped, so
  Codex Plus/Pro users had the same ~10x cost over-estimate
  Claude Code users had before v0.14.2.
- **Prompt-coach cross-provider**: `tokenops coach prompts` auto-
  discovers both `~/.claude/projects` and `~/.codex/sessions`.
  Parses each dialect (flat `role=user` for Codex vs nested
  `type=user`+`message.content` for Claude Code). Filename
  timestamp fallback when Codex records omit their own.

## 0.15.0 - 2026-05-16

### Added

- `tokenops coach prompts` subcommand + `tokenops_coach_prompts`
  MCP tool. Heuristic prompt-quality feedback for Claude Code
  users: walks `~/.claude/projects/**/*.jsonl`, extracts
  human-typed turns, and reports length distribution
  (under-5-word, 5-15, 15-50, 50-200, >200), vague-short
  count (<15 chars / ≤3 words), pure acknowledgements
  (yes/no/ok/continue), short questions, single-sentence
  no-context, and repeated prompts (verbatim 3+ times) — with
  concrete recommendations tuned to the operator's pattern.
  Privacy: prompt text is read at scan time and is never
  persisted to the event store.

## 0.14.3 - 2026-05-16

### Added

- Claude Code JSONL events now carry `session_id` and a
  synthesized `workflow_id = "claude-code:<session>"` on the
  indexed columns (not just in attributes). `tokenops replay`,
  the workflow reconstructor, and the waste detector can now
  resolve a Claude Code session by ID — coach surface was dark
  for JSONL data because session_id only landed in the
  attributes map. Existing events can be backfilled with one
  UPDATE statement (see migration note below).

### Migration

Operators with pre-existing JSONL events should backfill via:

```sql
UPDATE events
SET session_id  = json_extract(attributes, '$.session_id'),
    workflow_id = 'claude-code:' || json_extract(attributes, '$.session_id')
WHERE source = 'claude-code-jsonl' AND session_id IS NULL;
```

After the backfill, `tokenops replay --workflow 'claude-code:<session>'`
surfaces coach findings (oversized context, runaway growth).

## 0.14.2 - 2026-05-16

### Fixed

- Dashboard cost over-estimated by ~9x against real Claude Code
  data because cache reads were billed at the new-input rate
  ($15/M for claude-opus-4-7) instead of the cache rate
  ($1.50/M). For agent workflows that reuse context heavily,
  >99% of input tokens are cache reads — order-of-magnitude
  difference. claudecodejsonl poller now writes the cache_read
  split into `PromptEvent.CachedInputTokens`; aggregator
  recompute reads it back from the payload JSON, with a fallback
  to `attributes.cache_read_input` so existing events re-cost
  correctly without a re-ingest. Verified end-to-end on a
  cache-heavy 7-day window: the figure dropped about ninefold.

## 0.14.1 - 2026-05-16

### Fixed

- Dashboard `TOTAL COST` tile rendered as `$0.00` whenever data
  came from vendor-usage-jsonl sources (Claude Code JSONL, Codex
  JSONL). Those readers ship token counts but no prices, so
  `cost_usd` lands as NULL in the events table. `AggregateBy`
  already recomputed via `spend.Engine` (the per-bucket chart was
  correct); `Summarize` bypassed that path. Fix: after the SUM,
  group unpriced events by `(provider, model)`, sum tokens, call
  `spend.Engine.Compute` once per group. Linear pricing → one
  call per group matches the per-event sum exactly. SQL filter
  uses `cost_usd IS NULL OR cost_usd = 0` because the serializer
  stores 0 floats as NULL under STRICT mode.

## 0.14.0 - 2026-05-16

### Added

- `tokenops vendor-usage enable <source>` subcommand. Writes a
  vendor-usage source's config block to the active config file so
  operators don't hand-edit YAML to flip the v0.13.0 pollers on.
  Sources: `anthropic-cookie`, `cursor`, `github-copilot`,
  `codex-jsonl`, `claude-code-jsonl`, `anthropic-admin`. Secrets
  accept env-var fallback (`TOKENOPS_ANTHROPIC_COOKIE_SESSION_KEY`,
  `TOKENOPS_CURSOR_COOKIE`, `TOKENOPS_COPILOT_OAUTH_TOKEN`,
  `TOKENOPS_ANTHROPIC_ADMIN_KEY`) so they don't leak through shell
  history. `--disable` flips `Enabled=false` without clearing
  persisted secrets — toggling on/off is one flag, not a re-paste.

## 0.13.0 - 2026-05-16

### Added

- Codex CLI JSONL reader (`vendor_usage.codex_jsonl.enabled: true`).
  Parses `~/.codex/sessions/<yyyy>/<mm>/<dd>/rollout-*.jsonl`,
  emits one PromptEvent per `event_msg` carrying OpenAI's
  authoritative `rate_limits` block (5h primary + weekly secondary
  used_percent + resets_at). 30s scan, dedup by (sessionID,
  sequence). `signal_quality` promotes to HIGH on any observation.
  Source tag `codex-jsonl`; envelope IDs `cdx-<sha8>`.
- GitHub Copilot quota poller (`vendor_usage.github_copilot.enabled:
  true`). Calls `api.github.com/copilot_internal/user` with the
  OAuth token discovered from `~/.config/github-copilot/apps.json`
  (or `hosts.json`) — same file the IDE plugins use. Returns live
  `quota_snapshots` (`chat`, `premium_interactions`) with
  `percent_remaining`, `entitlement`, `overage_count`, `unlimited`.
  Two-minute scan, dedup by `timestamp_utc`. Source tag
  `github-copilot`; envelope IDs `ghc-<sha8>`. `ProviderGitHub`
  added to eventschema.
- Cursor `/api/usage` poller (`vendor_usage.cursor.{enabled, cookie,
  user_id}`). Calls `cursor.com/api/usage?user=<id>` with the
  `WorkosCursorSessionToken` cookie the IDE uses; flat-map response
  yields one envelope per model row. Two-minute scan. Source tag
  `cursor-web`; envelope IDs `cur-<sha8>`. `ProviderCursor` added
  to eventschema.
- Anthropic cookie scraper (`vendor_usage.anthropic_cookie.{enabled,
  session_key}`). Polls `claude.ai/api/organizations` then
  `/api/organizations/{org_id}/usage` with the operator's browser
  `sessionKey` — same data Anthropic's own UI shows (5-hour, 7-day,
  7-day-opus utilization + extra_usage). Org ID auto-resolves on
  first scan; Chrome UA to bypass Cloudflare. Five-minute scan,
  dedup by `five_hour.reset_at`. **First and only source of the
  official Claude Max weekly utilization %.** Source tag
  `anthropic-cookie`; envelope IDs `ack-<sha8>`.
- `SignalSourceCodexJSONL`, `SignalSourceCopilot`,
  `SignalSourceCursor`, `SignalSourceAnthropicCookie` added to the
  `signal_quality` enum. `ClassifySignal` precedence:
  `VendorAPIWired > AnthropicCookie > ClaudeCodeJSONL >
  CodexJSONL > Copilot > Cursor > Proxy(high/medium) >
  ClaudeCodeCache(medium, deprecated) > MCPPings(low)`.
- `tokenops vendor-usage status` surfaces all four new source rows
  with config-hint copy that names the exact YAML key to set.

## 0.12.0 - 2026-05-16

### Added

- Claude Code JSONL reader (`vendor_usage.claude_code_jsonl.enabled:
  true`). Parses `~/.claude/projects/<project>/<session>.jsonl` —
  Claude Code's live per-turn conversation record — and emits one
  PromptEvent per assistant turn with the full `message.usage`
  block (`input_tokens`, `output_tokens`, `cache_read_input_tokens`,
  `cache_creation_input_tokens`, `service_tier`). Tolerates 15MB+
  files (4MB scanner buffer), skips user/tool turns and zero-token
  rows. 30s scan, dedup by Anthropic message_id. `signal_quality`
  promotes to HIGH on any observation. Source tag
  `claude-code-jsonl`; envelope IDs `ccj-<sha8>`.
- `SignalSourceClaudeCodeJSONL` added to the signal enum;
  `claude-code-stats-cache` reader deprecated (still functional;
  emits at `medium` confidence with an upgrade-path hint).

### Changed

- The v0.10.2 `claude-code-stats-cache` reader is deprecated. On
  active Claude Code users `~/.claude/stats-cache.json` lags by
  days; the JSONL reader is the supported source going forward.

## 0.11.0 - 2026-05-14

### Added

- Per-model stacked area chart on the dashboard cost panel. Top-5
  legend with a "+N more" chip; colour scale is `d3.schemeTableau10`
  ordered by sorted model name so hues stay stable across refresh.
  Single-model filter falls back to the line view.
- `tokenops vendor-usage backfill --hours N` one-shot pull of
  historical Anthropic Admin API usage into the local store.
  Deterministic envelope IDs so re-running or running alongside the
  live poller never double-counts. `--dry-run` prints would-insert
  count without writing.
- `tokenops dashboard rotate-token` CLI command that mints a fresh
  32-byte URL-safe secret, atomic-writes to
  `~/.tokenops/dashboard.token`, and reminds the operator to restart
  the daemon. Fails when `config.dashboard.admin_token` is set
  explicitly (config value wins).
- Mistral Le Chat Pro + Codex Plus plan catalog entries.
  `eventschema.ProviderMistral` plus `mistral-large/medium/small +
  codestral` rows in the default spend pricing table.
- Dashboard filter selections persist in localStorage so window /
  provider / model picks survive page refresh. Quiet failure on
  storage exceptions (Safari private mode etc).
- Inline SVG favicon for the dashboard browser tab.

## 0.10.5 - 2026-05-13

### Added

- Dashboard gains provider + model filter dropdowns. Options
  auto-populate from `group=provider` / `group=model` series queries
  so the list always reflects what the store actually contains in
  the current window.

## 0.10.4 - 2026-05-13

### Added

- `tokenops vendor-usage status` CLI command. Reads config + counts
  source-tagged envelopes per source over a configurable window;
  prints a hint per source pointing at the missing config knob when
  a source is dark. Offline (no daemon HTTP call).

## 0.10.3 - 2026-05-13

### Added

- Dashboard auth: `/dashboard` + `/api/*` require a shared-secret
  token (`/healthz`, `/readyz`, `/version` stay public). Three
  credential channels accepted in constant time: `Authorization:
  Bearer`, `?token=…` query param, session cookie. Browser-style
  query-param auth mints a session cookie and 303s to a clean URL.
- Token auto-managed: 32-byte random value persisted at
  `~/.tokenops/dashboard.token` on first start. Override via
  `cfg.Dashboard.AdminToken`.
- `tokenops_dashboard` MCP tool returns a URL with the token
  pre-attached so the operator gets a one-click authenticated visit.

## 0.10.2 - 2026-05-13

### Added

- Vendor /usage ingestion lands. Two new signal sources:
  - **Claude Code stats cache reader.** Reads
    `~/.claude/stats-cache.json` on a tick, emits one `PromptEvent`
    per (date, model) delta with `Source="claude-code-stats-cache"`.
    Promotes `signal_quality` to medium with an explicit caveat
    that the schema is undocumented and granularity is daily-only.
  - **Anthropic Admin API poller.** Calls
    `/v1/organizations/usage_report/messages` every 5min, emits one
    `PromptEvent` per (bucket, model) cell with
    `Source="vendor-usage-anthropic"`. Promotes `signal_quality` to
    high. Requires `sk-ant-admin-*` key.
- `config.vendor_usage.{claude_code,anthropic}` blocks wire the
  pollers. Both are off by default.

### Notes

- Per Anthropic's documented API surface, the Admin API covers
  metered API usage only. Claude Max plan window state has no
  documented endpoint and remains heuristic.

## 0.10.1 - 2026-05-13

### Added

- Daemon advertises itself as `tokenops.local` over zeroconf on
  Start. Dashboard URL becomes `http://tokenops.local:7878/dashboard`
  instead of a bare loopback address. The MCP `tokenops_dashboard`
  tool prefers the mDNS URL; falls back to `127.0.0.1` when `.local`
  resolution isn't available.
- URL hint file (`~/.tokenops/daemon.url`) gains a `local_url`
  field. Advertised IPs match the bind address: loopback-only
  listener publishes `127.0.0.1` so the `.local` hostname resolves
  on-host; wildcard / LAN listener publishes every non-loopback
  interface.

## 0.10.0 - 2026-05-13

### Added

- **Interactive Vue + D3 dashboard** served by the daemon at
  `/dashboard`. Cost-over-time line, tokens-per-bucket stacked bar,
  KPI tiles, 15s auto-refresh.
- **Inline SVG charts in MCP responses.** `tokenops_session_budget`
  leads with a coloured headroom gauge (green / amber / red);
  `tokenops_burn_rate` ships a sparkline. Rendered inline in
  markdown so every MCP client shows them today.
- **Auto-detect on init.** `tokenops init --detect` sniffs Claude
  Code, Claude Desktop, Cursor, ChatGPT Desktop, and standard
  API-key env vars, then prints the exact `tokenops plan set …`
  commands for what it found.
- **Dynamic-cheapest coaching router.** Coaching pipeline picks the
  lowest blended-rate model per provider from the pricing table at
  runtime. No hardcoded model names.
- **`tokenops_dashboard` MCP tool** returns a clickable URL to the
  local dashboard, or a structured `{error, hint}` payload when the
  daemon is not running.

## 0.9.4 - 2026-05-13

### Added

- `tokenops spend --include-demo` mirrors the MCP tool flag so CLI
  users can opt back into seeded data without editing the filter
  struct. Default (no flag) keeps demo events excluded.

### Fixed

- `tokenops status` falls back to the same self-report the MCP
  tokenops_status tool emits when the daemon is unreachable.
  Operators see `blockers[]`, `next_actions[]`, version, and a
  `run tokenops start` hint instead of a raw connection-refused
  error. MCP-only deployments no longer hit a confusing CLI dead
  end.

## 0.9.3 - 2026-05-13

### Fixed

- Warming-up scorecard JSON drops the empty KPI blocks. Response now
  contains only `generated_at`, `overall_grade: warming_up`, optional
  `baseline_ref`, and `checklist`. Dashboards/agents see exactly what
  they need to render the empty state.

## 0.9.2 - 2026-05-13

### Fixed

- Scorecard now excludes `source=mcp-session` events from FVT/TEU/SAC
  compute, matching the demo-data isolation done in 0.8.1. Installs
  whose only real data is MCP-ping activity now see the warming_up
  checklist instead of a misleading `F` grade.

## 0.9.1 - 2026-05-13

### Added

- `tokenops demo --reset-only`: purges `source=demo` events without
  reseeding. Closes the gap that forced operators into raw SQL when
  they wanted to clean leftover seeded data. Idempotent.

## 0.9.0 - 2026-05-13

### Added

- **`signal_quality` on every session_budget and plan_headroom**:
  closed-set `level` (low|medium|high), `source`
  (mcp_tool_pings|proxy_traffic|vendor_usage_api), one-sentence
  `caveat`, and `upgrade_paths` so callers see exactly how trustworthy
  the underlying number is. Default response leads with
  `level: low, source: mcp_tool_pings` and a disclaimer.
- **Empty-state scorecard**: when no KPI has real-data backing, the
  scorecard returns `OverallGrade: warming_up` plus a 3-step
  activation checklist instead of a misleading `F`. CLI text
  renderer special-cases the warming-up state.
- **Data-warning banner on cost/headroom responses**: when synthetic
  events make up more than 10% of the queried window,
  `tokenops_spend_summary` / `tokenops_plan_headroom` /
  `tokenops_session_budget` attach a `data_warning` object with the
  ratio, real/demo counts, and the exact reset command.
- **Hot-reload on `tokenops plan set`**: `tokenops serve` polls the
  resolved config path every 2 seconds and swaps the snapshot
  atomically on mtime change. `PlanDeps.ConfigGetter` plumbs the
  live snapshot to every plan tool — operators no longer need to
  reconnect their MCP host after `tokenops plan set`.
- **Catalog-alias migration shim**: `plans.ResolveAlias` maps
  retired catalog names to modern entries. `tokenops plan set
  claude-max` prints `renamed claude-max -> claude-max-20x` and
  writes the modern name. Stale docs / blog posts keep working.
- **Launch plan + tracker docs**:
  `docs/launch-plan.md` (Loom script, Show HN post, Discord posts,
  founder-DM template, success criteria) and
  `docs/launch-tracker.md` (10-row tracker, per-call notes,
  synthesis rubric, negative-signal log) so the maintainer can run
  the GTM cycle from a single doc.

## 0.8.1 - 2026-05-13

### Fixed

- Scorecard compute path now filters Source=demo envelopes before
  computing FVT/TEU/SAC. v0.8.0 added the isolation everywhere
  except this query path so `tokenops demo` data continued to
  inflate the wedge KPIs.

## 0.8.0 - 2026-05-13

### Added

- **Demo data isolation**: synthetic events seeded by `tokenops demo`
  are now excluded from every default analytics surface (`spend
  summary`, `top consumers`, `burn rate`, `forecast`, plan headroom +
  session budget). Opt back in with `include_demo: true` on the MCP
  tool input. `analytics.DefaultExcludedSources` is the single source
  of truth; pass `ExcludeSources: []string{}` to bypass.
- **`tokenops_data_sources` MCP tool**: groups events by source
  column (`proxy`, `mcp-session`, `demo`, `otlp`, …) so operators see
  at a glance whether headroom + spend math run on real or seeded
  data.
- **MCP session middleware**: every `tools/call` request increments
  `session.Tracker` regardless of which handler runs. Replaces the
  per-tool Record sites in `plan_headroom` / `session_budget` so the
  window-count signal is uniform across the surface.
- **`tokenops_help` MCP tool**: 6-category curated index (setup,
  session, cost, workflows, rules, debug) so agents and operators
  can navigate the 20+ tool surface without enumerating
  `tools/list`.

### Fixed

- **Rules walker**: `filepath.WalkDir` callback now tolerates
  `fs.ErrPermission` (skips the offending subtree / file) and
  `fs.ErrNotExist` (race between dir-listing and stat).
  `tokenops rules analyze --root ~/.claude` no longer aborts with
  `permission denied` from `~/Library/Saved Application State` and
  friends. Skip list extended to Library/Containers/.Trash.

## 0.7.1 - 2026-05-13

### Fixed

- `tokenops plan list` (and other read-side subcommands routed via
  `loadConfig`) returned "no plans configured" right after `tokenops
  plan set` because the loader honoured only `--config` and env vars
  while the mutation verbs defaulted to the XDG path. `loadConfig`
  now auto-discovers `$XDG_CONFIG_HOME/tokenops/config.yaml` (or
  `~/.config/tokenops/config.yaml`) when `--config` is unset.
- Empty-state hint on `plan list` now points at `tokenops plan set …`
  instead of the legacy env-var instructions.

## 0.7.0 - 2026-05-12

### Added

- **MCP-first wedge**: TokenOps now observes operator activity inside
  the MCP session rather than relying on proxy traffic, which the
  three-skill review confirmed is the wrong consumption surface for
  flat-rate Claude Code / Cursor users.
  - `internal/contexts/spend/session` package: `Tracker.Record` emits
    a plan_included synthetic `PromptEvent` for every observed MCP
    tool invocation, so `ConsumptionInWindow` / `headroom` see real
    activity without a proxy.
  - `tokenops_session_budget` MCP tool: predicts whether the current
    session will hit the rate-limit cap; returns
    `recommended_action ∈ {continue, slow_down, switch_model,
    wait_for_reset}` with a confidence band.
  - `plans.ComputeSessionBudget` pure function with 7 unit tests
    covering the recommendation matrix.
- **Config-as-code primitive**:
  - `tokenops plan set <provider> <plan>` / `tokenops plan unset`
    replace the previous JSON-edit-the-MCP-host-config flow.
  - `tokenops provider set|unset|list` mirrors the same verb shape.
  - Shared `config_mutate.go` helpers (`readMutableConfig`,
    `writeMutableConfig`) reusable for future `tokenops <subsystem>
    set` commands.
- **Hint sweep**: every structured `{error, hint}` payload now
  contains the exact corrective command (`tokenops plan set …`,
  `tokenops provider set …`) instead of an environment-variable name.
- **Customer discovery scaffolding**: `docs/customer-discovery.md`
  with a 9-question Torres-style interview script, recruitment
  targets, synthesis rubric, and reject criteria for the 5-user
  wedge validation sprint.

### Changed

- README quickstart replaces the env-var / JSON-edit instructions
  with `tokenops plan set anthropic claude-max-20x` (etc.).
- `docs/plan-cost-model.md` notes the proxy is no longer the primary
  observation surface; MCP-side activity is the new default.

## 0.6.0 - 2026-05-12

### Added

- **Rate-limit window headroom** for subscription plans that publish
  rolling windows instead of monthly token caps.
  - `Plan` gains `MessagesPerWindow` + `WindowUnit` fields; catalog
    splits generic `claude-max` into `claude-max-5x` (50 msgs / 5h)
    and `claude-max-20x` (200 msgs / 5h). Adds documented caps for
    `claude-pro`, `gpt-plus`, `gpt-team`.
  - `HeadroomReport` gains `window_cap`, `window_consumed`,
    `window_pct`, `window_resets_in`, `window_unit` fields.
    `overage_risk` headline takes the worst of monthly and window
    signals.
  - `tokenops plan headroom` text output prints both monthly and
    window lines; `tokenops_plan_headroom` MCP tool exposes the same
    fields.
  - `internal/contexts/spend/plans.ConsumptionInWindow` reader counts
    plan-included PromptEvents over a trailing window.

### Changed

- Generic `claude-max` removed from the plan catalog. Users on the
  Anthropic Max plan should pick `claude-max-5x` or `claude-max-20x`
  depending on their tier.

## 0.5.0 - 2026-05-12

### Added

- **Plan-Based Cost Model**: subscription-aware spend tracking for
  Claude Max / Pro, Claude Code Max / Pro, ChatGPT Plus / Pro / Team,
  GitHub Copilot Individual / Business, Cursor Pro / Business.
  - `PromptEvent.CostSource` enum (`metered` default,
    `plan_included`, `trial`); schema bumped to 1.2.0.
  - `internal/contexts/spend/plans` package: catalog with dated
    `SourceURL` per plan, `ComputeHeadroom` returning
    `consumed_pct` / `headroom_days` / `overage_risk` (low / medium
    / high / unknown), and `ConsumptionFor` reader.
  - `tokenops plan list|headroom|catalog` CLI subcommands and
    `tokenops_plan_headroom` MCP tool.
  - `Config.Plans` map (`plans:` YAML block or
    `TOKENOPS_PLAN_<PROVIDER>` env) validated against the catalog.
  - `tokenops demo --plan <name>` stamps PromptEvents with
    `cost_source=plan_included` so the headroom surface populates on
    a fresh install.
  - `docs/plan-cost-model.md` documents the catalog and add-a-plan
    workflow.
- Spend engine short-circuits `Compute` to zero for `plan_included`
  and `trial` events so flat-rate traffic doesn't inflate metered
  `cost_usd`.

## 0.4.0 - 2026-05-12

### Added

- `tokenops demo` now seeds `OptimizationEvent`s alongside prompts
  (~40% rate, 20–40% savings) so the first-run scorecard reflects a
  realistic optimizer mix and TEU lifts off zero. Demo output reports
  prompts vs. optimizations separately.
- Scorecard `KPIResult` gained `name` + `description` fields so
  operators can decode the FVT / TEU / SAC abbreviations inline.
  `tokenops scorecard` text output adds a Definitions block.
- Roady backlog: new `Plan-Based Cost Model` feature spec covering
  Claude Max / ChatGPT Plus / Copilot / Cursor flat-rate plans
  (cost_source on PromptEvent, plan quota tracking, headroom metrics).
  Implementation deferred to its own cycle.

## 0.3.1 - 2026-05-12

### Fixed

- `tokenops_status` returned `state: "not_ready"` when MCP serve mode
  was actually ready but the on-disk config still listed disabled
  subsystems. New `degraded` state distinguishes "ready with reduced
  surface area" from "broken".

## 0.3.0 - 2026-05-12

First-run activation and security-suppression governance.

### Added

- **`tokenops init`** scaffolds an opinionated config (sqlite storage
  + rules subsystem enabled at `$PWD`) at `$XDG_CONFIG_HOME/tokenops/
  config.yaml`. Idempotent; `--force` overwrites, `--print-only`
  emits YAML to stdout without touching disk.
- **`tokenops demo`** seeds deterministic synthetic events
  (5 providers/models, 4 workflows, 3 agents, jittered tokens + cost)
  so `tokenops spend`, `tokenops scorecard`, `tokenops forecast`, and
  the MCP analytics tools return populated data on a fresh install.
  Flags: `--days`, `--per-day`, `--reset`, `--dry-run`, `--seed`.
- **Status blockers / next-actions**: `tokenops_status` MCP tool and
  the daemon's `/readyz` endpoint now expose `blockers[]`
  (`storage_disabled`, `rules_disabled`, `providers_unconfigured`) and
  `next_actions[]` so first-run callers see exactly what to fix
  without grepping config. `config.Blockers()` + `NextActionsFor()`
  are the canonical helpers.
- **Disabled-subsystem error contract**: daemon analytics + rules
  routes (`/api/spend/*`, `/api/optimizations`, `/api/audit`,
  `/api/rules/*`) now return `503 {error, hint}` when their
  subsystem is off, instead of an opaque `404`.
- **Suppression governance gate** (`internal/secgov`): `go test`
  now enforces that every entry in `security/vex.json` carries
  `_governance.{classification, last_reviewed, reviewed_by}` and
  every `.nox.yaml` `scan.exclude` entry is preceded by the same
  metadata in comments. Review age capped at 120 days.

### Changed

- `security/vex.json` waivers gain `_governance` metadata on all
  eight existing statements; bumped doc version to 2.
- README `Getting started` is now a 3-command quickstart
  (`init` → `demo` → `start`) plus a first-run troubleshooting
  table indexed by blocker identifier.

## 0.2.0 - 2026-05-12

The Rule Intelligence wedge lands plus a full DDD refactor: rule
artifacts (`CLAUDE.md`, `AGENTS.md`, Cursor rules, MCP policies) become
first-class operational telemetry, repository layout reorganises around
bounded contexts, and the MCP / HTTP / CLI surfaces all share the same
domain services. Adopts felixgeelhaar/{bolt, fortify v1.5.0, mcp-go}.

### Added

- **Rule Intelligence** (issue #12): full subsystem treating
  `CLAUDE.md`, `AGENTS.md`, Cursor rules, MCP policies, and repo
  conventions as first-class operational telemetry.
  - `RuleSourceEvent` + `RuleAnalysisEvent` payloads (schema 1.1.0).
  - Analyzer (per-section token cost + density), Compressor (Jaccard
    near-duplicate pruning + quality gate), Router (dynamic injection
    with token + latency budgets), ROIEngine, Benchmark, Conflicts
    detector (redundant / drift / anti-pattern).
  - CLI: `tokenops rules analyze|conflicts|compress|inject|bench`.
  - MCP: `tokenops_rules_*` tools.
  - HTTP: `/api/rules/*` endpoints with cache invalidated by
    `RuleCorpusReloaded` domain event.
  - Vue dashboard `/rules` view.
- **Domain event bus** (`internal/domainevents`): typed cross-context
  pub/sub with async mode, bounded queue, panic recovery,
  cancellable subscriptions, slow-handler detection, drop / panic /
  dispatch counters. JSONL persistence with size-based rotation,
  fsync on close, lenient replay.
- **Telemetry contracts** + golden tests pinning the on-wire JSON for
  every envelope payload (`pkg/eventschema/golden_test.go`).
- **DDD architecture** (`docs/architecture-ddd.md`): bounded contexts,
  ubiquitous language glossary, layering rules. Enforced via
  `internal/archlint` — `go list -deps` based test fails CI when a
  domain package imports an adapter or undocumented infrastructure.
- **Composition root** `internal/bootstrap`: single construction site
  for sqlite store, spend engine, analytics aggregator, tokenizer
  registry, redactor, domain bus, event counter.
- **Eval gate** (`internal/contexts/optimization/eval`): regression
  thresholds on success rate, per-optimizer quality drift, optimizer
  presence. CLI: `tokenops eval [--baseline --enforce --output]`.
- **Wedge KPI scorecard** wired to live event store (FVT/TEU/SAC).
- **Coverage debt** (`internal/contexts/governance/coverdebt`):
  risk-weighted coverage report from Go cover profile.
- **Audit subscriber** wires `BudgetExceeded` + `OptimizationApplied`
  events to the audit log with bounded concurrency, drop counter.
- **`tokenops audit`** and **`tokenops events`** CLIs (with JSONL
  fallback when daemon unreachable, `--since` filter, URL-scheme
  aware).
- **`tokenops_domain_events`** MCP tool surfaces in-process event
  counts + audit drop counter.
- **fortify v1.5.0 adoption**: provider proxy routes can opt into
  `CircuitBreakerStream` via a new `resilience.*` config block. Each
  upstream gets its own circuit breaker plus FirstByte / Idle / Total
  watchdogs; stalled SSE streams surface as `504 Gateway Timeout`
  instead of hanging the client, and a flaky vendor trips without
  taking siblings offline. Off by default (no behaviour change for
  existing deployments). OTLP exporter wraps the upstream call in a
  fortify circuit breaker for finite-response fault tolerance.
- **bolt logger adoption**: `observ.NewLogger` now produces zero-alloc
  JSON via `github.com/felixgeelhaar/bolt` when `log.format=json`;
  text format retains stdlib slog.
- **mcp-go adoption**: `internal/mcp` is now a thin adapter over
  `github.com/felixgeelhaar/mcp-go`. JSON-RPC framing, schema
  generation, and stdio transport move upstream; every tool gets a
  typed input struct with auto-generated JSON schema. CLI `tokenops
  serve` calls `mcp.ServeStdio` instead of the prior handwritten loop.

### Changed

- Schema version 1.0.0 → 1.1.0 (additive: rule_source + rule_analysis
  event kinds, tokenops.rule.* OTLP attributes).
- Repository layout: domain packages moved under
  `internal/contexts/<ctx>/<pkg>`; `internal/infra/rulesfs/` carries
  filesystem-touching rule corpus loader.
- Config snapshot (`config.Config.Snapshot`) redacts OTel headers.
- Bus.Subscribe returns `*Subscription` with `Cancel()`.

### Fixed

- Bus close/publish race (queueClosed guard).
- Audit subscriber goroutine leak past shutdown.
- JSONLog rotation size tracked via `Stat`, no longer estimated.
- Daemon shutdown bounded by `cfg.Shutdown.Timeout` for both telemetry
  and domain bus drains.
- `LoadCorpus` deduplicates `RuleCorpusReloaded` events when the
  corpus digest hasn't changed.
