# Local coding-agent benchmark

Run a live coding task with stock Claude Code, with the TokenOps read guard active in Claude Code, and with stock Codex. The verifier checks the same six requirements for every run. TokenOps records its result against that task's transcript window in a disposable event store.

## Run the pilot

Use a current TokenOps build, Python 3, and signed-in coding CLIs. Run from the repository root. The sample below uses the same Claude model for both arms. Use `--codex-model` if you want to pin that model as well.

```sh
make build
python3 benchmarks/coding-agents/run.py --tokenops bin/tokenops \
  --claude-model claude-opus-5-5 claude-stock claude-guarded codex
```

Each invocation creates fresh private workspaces. Claude Code uses per-run settings and Codex ignores the user configuration and hooks. Both use the existing harness sign-ins. Requests consume provider allowance and can incur charges depending on the active account. The guarded run writes normal read-guard evidence and uses its own guard state directory. Harnesses save their normal session recordings. Local agent output and verification databases stay in the printed directory, in one numbered folder per arm in the order given.

The task intentionally requests a duplicate read, then asks the agent to fix a label normalizer. The guarded run exercises the refusal and whether the agent can continue from its first result. Verification runs outside the agent and covers ASCII and Unicode whitespace, Unicode casefolding, and empty values. The reported `tokenops_outcome` is read back from `story --intent` after recording the verifier's result. The guarded arm is confirmed only when its ledger reports a blocked read.

Use the same model and account within each harness. To check for order effects, repeat with `claude-guarded claude-stock`. Save provider-reported input, cached input, output, wall time, outcome, and interventions together. Codex includes cached input in its input total. Claude Code reports uncached input, cache creation, and cache reads separately. Report cache buckets separately and leave billed cost and quota change unknown when they are unavailable. A cached token count and a blocked-read estimate use different measurement methods.

Two runs per arm can expose integration failures and confirm that a guard acted. Measuring material impact needs more paired runs across different tasks, with success and rework checked in each arm. Include naturally occurring repeats when moving from the fixture to repository work.

## First live run

The pilot used TokenOps `dc4ad61d`, Claude Code 2.1.337 with `claude-opus-5-5`, and Codex CLI 0.174.0 with `gpt-6.2-sol`. The two Claude pairs used opposite arm orders. All six tasks passed all six checks and showed a verified outcome in TokenOps.

| Arm | Runs | Checked outcomes | Reported tokens per run | Wall time | Blocked reads |
| --- | ---: | ---: | ---: | ---: | ---: |
| Claude Code, stock | 2 | 2/2 | 29,328 / 29,304 | 12.40 / 12.71 s | Guard off |
| Claude Code, guarded | 2 | 2/2 | 29,359 / 29,577 | 14.00 / 14.26 s | 1 each |
| Codex, stock | 2 | 2/2 | 94,620 / 94,697 | 15.83 / 13.98 s | Guard off |

For Claude Code, the total adds uncached input, cache creation, cache reads, and output. For Codex, it adds input and output because the input total already includes cache reads. The guarded runs used 31 and 273 more reported tokens and took 1.60 and 1.55 seconds longer than their paired stock runs. The guard estimated each blocked result at 26 tokens. The pilot establishes that an applied refusal preserved the fixture outcome. Cost, quota change, and impact on repository work are still unmeasured.

## Comparison protocol

| Tool | Run against the same evidence | Capture |
| --- | --- | --- |
| TokenOps, CodexBar, Limitcast | Follow the fresh-install instructions for each, then use the same signed-in plan and take quota readings side by side before and after the stock task. | Time to a trustworthy reading, supported windows, timestamp and reset, whether the reading is stale, and the next action the tool offers. Keep plan snapshots separate from task usage. |
| TokenOps, RTK, Headroom | Repeat the same task and model with each intervention in its own arm. Add a task with substantial shell output for RTK and a context-heavy task for Headroom. | Verified cases, repeated work, total provider-reported tokens by cache bucket, elapsed time, and observed charge or quota delta. Record per-tool estimates separately. |

Use the [CodexBar provider documentation](https://github.com/steipete/CodexBar/blob/main/docs/providers.md), [Limitcast setup guide](https://limitcast.dev/guide/), [RTK measurement methodology](https://github.com/rtk-ai/rtk/blob/develop/docs/guide/resources/savings-explained.md), and [Headroom benchmark methodology](https://github.com/headroomlabs-ai/headroom/blob/main/wiki/benchmarks.md) to identify comparable measurements. The pilot command runs the stock and TokenOps arms. The other tool comparisons are manual.
