# Claude Code CLI

Claude Code is Anthropic's coding CLI. Routing it through TokenOps gives
you per-prompt token + spend visibility, response caching, and the
ability to replay sessions through the optimizer pipeline — all without
patching the CLI itself.

## Setup

1. Start the daemon (storage on so events persist):

   ```bash
   TOKENOPS_STORAGE_ENABLED=true tokenops start
   ```

   The daemon binds to `127.0.0.1:7878` by default.

2. Point Claude Code at the proxy:

   ```bash
   export ANTHROPIC_BASE_URL="http://127.0.0.1:7878/anthropic"
   export ANTHROPIC_API_KEY="sk-ant-..."
   ```

3. Launch Claude Code as usual:

   ```bash
   claude
   ```

   Every request now flows through TokenOps. Verify with `tokenops status`
   (the daemon should report `ready`).

## Prepare and review one task

Call `tokenops_prepare_work` with the instruction, current model,
`client: claude-code`, and `provider: anthropic`. Start a new session
through the local bridge using the returned workflow ID. To follow the
recommendation, add `--model <model-id>` after `claude`. To return to
your original model, pass its ID when launching a new session.

```bash
tokenops anthropic-bridge --workflow-id workflow:prepared -- claude
```

The bridge gives the child process a local base URL and tags each
request with the workflow ID and a generated execution ID. It prints
that execution ID to stderr. After the task, call `tokenops_review_work`
with the workflow ID you got from prepare. To include your assessment,
record it first under the workflow ID or the execution ID.

```bash
tokenops outcome record <execution-id> --result achieved
```

To connect a randomized coaching move from the Claude transcript to the
task's recorded outcome, use a fresh session UUID and pass it to both the
bridge and Claude. Run one task in that session.

```bash
task_session="$(uuidgen | tr '[:upper:]' '[:lower:]')"
tokenops anthropic-bridge --workflow-id workflow:prepared --session-id "$task_session" -- \
  claude --session-id "$task_session"
```

Record your assessment after the task. For a session with one settled
randomized move or holdout, `tokenops explain moves` can show the assessment
and observed proxy usage after the assignment.

The bridge applies to the child process. Start Claude Code as usual to
return to a session without the bridge. To compare task attempts in a
controlled trial, use `tokenops experiment start` with comparable,
non-critical work. See [trial evidence requirements](../phase5-live-validation.md).

## Smoke test

The bundled script verifies the full path end-to-end (daemon → proxy →
Anthropic) and confirms a PromptEvent landed in the local store:

```bash
./scripts/smoketest-claude-code.sh
```

The script:

1. Sends a one-shot `messages` request via the proxy.
2. Asserts the response has `id` + `content` (200 OK).
3. Counts events in `~/.tokenops/events.db` before and after; expects +1.

Set `TOKENOPS_LISTEN`, `ANTHROPIC_BASE_URL`, and `ANTHROPIC_API_KEY`
beforehand. Without an API key the script exits early with a clear
message.

## Troubleshooting

- **403 on Claude Code launch** — the proxy stripped a header. Check
  `tokenops` logs for "upstream error"; usually a stale `anthropic-version`.
- **TLS errors** — Claude Code does not ship a custom CA store. If you
  want HTTPS to the proxy, run `tokenops cert install` to add the local
  CA to your OS trust store, then set `ANTHROPIC_BASE_URL=https://...`.
- **No events in store** — confirm `TOKENOPS_STORAGE_ENABLED=true` was
  set before `tokenops start`. Storage is opt-in.
