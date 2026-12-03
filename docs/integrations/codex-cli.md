# Codex CLI

Use a custom Responses API provider to route an API-key-backed Codex
session through the TokenOps proxy. TokenOps records usage under the
workflow ID so it can review that task afterward.

## Setup

Start the local daemon with event storage enabled.

```bash
TOKENOPS_STORAGE_ENABLED=true tokenops start
```

With `OPENAI_API_KEY` available in your shell, add this provider to your
Codex configuration.

```toml
[model_providers.tokenops]
name = "TokenOps"
base_url = "http://127.0.0.1:7878/openai/v1"
env_key = "OPENAI_API_KEY"
wire_api = "responses"
env_http_headers = { "X-Tokenops-Workflow-Id" = "TOKENOPS_TASK_WORKFLOW_ID" }
http_headers = { "X-Tokenops-Agent-Id" = "codex" }
```

[Codex configuration reference](https://developers.openai.com/codex/config-reference)

## Prepare and review one task

1. Call `tokenops_prepare_work` with the task instruction, current model,
   `client: codex`, and `provider: openai`. Use the returned workflow ID
   when starting the task.
2. Launch a Codex session with that ID. Replace `workflow:prepared` with
   the value from prepare. To follow the recommendation, pass its model
   with `--model <model-id>`. To return to your original model, pass the
   original ID when launching a new session.

   ```bash
   TOKENOPS_TASK_WORKFLOW_ID='workflow:prepared' codex -c 'model_provider="tokenops"'
   ```

3. After the task, call `tokenops_review_work` with the same workflow ID.
   To include your assessment, first record it under that ID with
   `tokenops outcome record <workflow-id> --result achieved`.

Use a fresh workflow ID for each task you want to review separately.
Launch Codex without the provider override to return to your configured
default provider.

## Smoke test

With the daemon running and an API key available, the proxy smoke test
sends a Responses API request tagged with a unique workflow ID and
checks the local event store for that ID.

```bash
./scripts/smoketest-codex.sh
```

## Troubleshooting

- **401 unauthorized**. Check that `OPENAI_API_KEY` is available in the
  shell that launches Codex.
- **No evidence in review**. Check that event storage is enabled and
  that you launched the session with the provider override and the
  same workflow ID you passed to review.
