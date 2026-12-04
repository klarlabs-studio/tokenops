#!/usr/bin/env bash
# integ-codex-cli: end-to-end smoke test for the Codex path through the
# TokenOps proxy. Sends a Responses API request and verifies that its
# workflow ID lands in the local events.db.
set -euo pipefail

: "${OPENAI_API_KEY:?OPENAI_API_KEY must be set (sk-...)}"
TOKENOPS_LISTEN="${TOKENOPS_LISTEN:-127.0.0.1:7878}"
OPENAI_BASE_URL="${OPENAI_BASE_URL:-http://${TOKENOPS_LISTEN}/openai/v1}"
EVENTS_DB="${EVENTS_DB:-${HOME}/.tokenops/events.db}"

if ! command -v sqlite3 >/dev/null 2>&1; then
  echo "sqlite3 CLI required for event verification" >&2
  exit 2
fi
if [[ ! -f "$EVENTS_DB" ]]; then
  echo "events store not found at $EVENTS_DB; start tokenops with TOKENOPS_STORAGE_ENABLED=true" >&2
  exit 2
fi

workflow_id="workflow:codex-smoke:$(python3 -c 'import uuid; print(uuid.uuid4())')"
response=$(curl -fsS -X POST \
  -H "Authorization: Bearer ${OPENAI_API_KEY}" \
  -H "Content-Type: application/json" \
  -H "X-Tokenops-Agent-Id: codex-smoketest" \
  -H "X-Tokenops-Workflow-Id: ${workflow_id}" \
  -d '{"model":"gpt-4o-mini","input":"Reply with the single word: ok.","store":false}' \
  "${OPENAI_BASE_URL}/responses")

echo "$response" | python3 -c 'import json,sys; r=json.load(sys.stdin); assert r.get("object") == "response", r; print("upstream ok")'

for ((attempt = 0; attempt < 10; attempt++)); do
  count=$(sqlite3 "$EVENTS_DB" "SELECT COUNT(*) FROM events WHERE type='prompt' AND workflow_id='${workflow_id}'")
  if (( count > 0 )); then
    echo "PASS: Codex Responses API workflow attribution"
    exit 0
  fi
  sleep 1
done

echo "FAIL: no prompt event recorded for ${workflow_id}" >&2
exit 1
