# Security

This project uses [nox](https://github.com/nox-hq/nox) for
vulnerability scanning, secret detection, supply-chain checks, and
infrastructure-as-code review. Dependabot is intentionally **disabled**
at the repository level — nox is the single source of security signal.

## Files

| Path                                  | Purpose                                                  |
|---------------------------------------|----------------------------------------------------------|
| `.nox/baseline.json`                  | Accepted findings, each with its reason (the gate)       |
| `security/vex.json`                   | OpenVEX statements, applied to the code-scanning report  |
| `.github/workflows/security.yml`      | Push / PR / nightly nox scan job (the build gate)        |
| `.github/workflows/nox-remediate.yml` | Nightly + manual `nox fix` → opens a remediation PR      |
| `findings.json` (artifact)            | Latest scan output, uploaded by every CI run            |
| `scripts/sec-gate.py`                 | Fails on any finding the baseline does not cover         |
| `scripts/sarif-apply-vex.py`          | Drops waived results from the SARIF before upload        |

## Gates

### Findings gate

CI and the push check fail on **any finding, of any severity**, that
`.nox/baseline.json` does not cover:

```bash
nox scan . --format json,sarif --output .
python3 scripts/sec-gate.py
```

The gate says which checks did not run. In CI, nox's trust policy refuses
to install the three plugins `.nox.yaml` requires (`nox/triage-agent`,
`nox/reachability`, `nox/depconfusion`), so **their checks do not run
there**; the gate warns about each and passes. Any other check that did not
run fails it.

Code scanning (category `nox`) receives nox's SARIF report, which leaves
out what the baseline covers, after `security/vex.json` is applied to it.
The upload never fails the build. `findings.json` is also kept as a
7-day artifact.

**Do not use `nox scan --vex security/vex.json` to decide what is
waived.** nox matches an OpenVEX statement by its
`vulnerability` (the rule ID) and ignores `_nox_fingerprint`, so one
AI-006 waiver there hides every AI-006 finding, including new ones.
`sarif-apply-vex.py` matches on the fingerprint.

### Governance gate

`internal/secgov` runs in `go test ./...` and rejects any VEX waiver or
`scan.exclude` entry that lacks the required governance metadata
(classification, `last_reviewed`, reviewer), or any `scan.exclude` entry
that points at a path git does not track and does not declare
`# Transient:`. A suppression addressed to a file that moved suppresses
nothing, and that is checkable the day it happens.

Review *age* is not enforced here — it is reported by
`scripts/suppression-review-due.py` (`make sec-review`, and a
non-blocking step in the security workflow), alongside waivers whose
fingerprint matches no finding. `security/SUPPRESSION-GOVERNANCE.md`
explains why the timer that used to block was removed.

## Run locally

Install nox once:

```bash
brew install nox-hq/nox/nox
# or download a release from
# https://github.com/nox-hq/nox/releases
```

Scan:

```bash
nox scan .
```

Re-run the same gate the CI does:

```bash
nox scan . --format json,sarif --output .
python3 scripts/sec-gate.py
python3 scripts/sarif-apply-vex.py results.sarif security/vex.json nox.sarif  # what CI uploads
python3 -m unittest discover -s scripts -p 'test_*.py'
```

Pre-commit hook (optional, nox's own hook):

```bash
nox install-hook
```

## Remediation

`nox-remediate.yml` runs nightly at 04:00 UTC (and on
`workflow_dispatch`). It wraps the official
[`nox-hq/nox-remediate-action`](https://github.com/Nox-HQ/nox-remediate-action):
scan → `nox fix` upgrade plan → apply → run `go test ./...` to verify
→ open / refresh `chore(deps): nox remediate` on `nox/remediate`.

Trigger it manually:

```bash
gh workflow run nox-remediate.yml \
  -f include_major=false   # set true to allow major-version bumps
```

Apply the same upgrades locally:

```bash
nox scan .
nox fix -dry-run         # preview
nox fix                  # apply
go mod tidy
(cd web/dashboard && npm install --package-lock-only)
```

## Plugins

`.nox.yaml` declares the nox plugins this project requires. CI installs
them automatically via `plugins.required` when nox first scans; locally
run `nox install` to pull them.

Currently enabled:

- **`nox/triage-agent`** — LLM-powered finding prioritisation. Downranks
  likely false positives so the high-noise rules (high-entropy hex,
  AI-semconv key collisions) don't drown the actionable signal.

The remediation plugin (`nox/remediate`, code-level fixes for security
headers and log redaction) ships from
[`Nox-HQ/nox-plugin-remediate`](https://github.com/Nox-HQ/nox-plugin-remediate);
once it cuts a stable release we'll add it under `plugins.required`.
Dependency-side remediation already runs through the **action** above,
which uses the built-in `nox fix` command.

`.nox.yaml` also carries the `scan.exclude` list. Exclusions are
classified per `security/SUPPRESSION-GOVERNANCE.md`:

| Path(s) | Classification | Rationale |
|---|---|---|
| `.roady/` event logs, state, usage, snapshot | False Positive | UUID hashes trip AWS-secret regex |
| `.nox/`, `findings.json`, `ai.inventory.json` | Acceptable Pattern | nox own state |
| `**/package-lock.json` | False Positive | Lockfile hashes trigger secret detector; real CVEs surface via VULN-001 |
| `web/dashboard/dist/` | Acceptable Pattern | Bundled build output re-trips secret detector |
| `integrations/vscode/out/` | Acceptable Pattern | Transpilation output |
| `internal/redaction/redactor_test.go` | Acceptable Pattern | Intentionally embeds sample AWS keys |
| `*_test.go` (8 test files, SEC-569 pattern) | Acceptable Pattern | Provider-like placeholder strings, no real credentials |
| `pkg/eventschema/otel.go`, `events.proto`, `internal/optimizer/contexttrim/trim.go` | False Positive | OTel semconv keys (`gen_ai.*`) and optimizer enums match Gemini key pattern |
| `.github/workflows/*.yml` | False Positive | Pinned SHA digests look like API keys (SEC-659/697) |
| `internal/redaction/rules.go` | Acceptable Pattern | Redaction regex sources contain secret-family names |

## Triaging a new finding

1. Run `nox scan . -severity critical` (or any severity) to surface it.
2. **Classify** the finding per `security/SUPPRESSION-GOVERNANCE.md`:
   - **Real Issue** → fix the underlying code / dependency.
   - **Acceptable Pattern** → suppress with documented rationale.
   - **False Positive** → suppress with documented rationale.
   - **Deferred** → file a GitHub issue, then suppress with reference.
3. If it is **real**, fix the underlying code / dependency. For npm
   trees, `npm install <pkg>@<fixed-version>` and rebuild lockfiles
   (overrides in `package.json` work for transitive pins).
4. If it is a false positive or acceptable pattern, add a governance-
   compliant suppression (see `security/SUPPRESSION-GOVERNANCE.md`):

### OpenVEX suppression (per-finding)

```json
{
  "vulnerability": "<rule-or-CVE-id>",
  "status": "not_affected",
  "justification": "vulnerable_code_not_present",
  "impact_statement": "Why this finding is a false positive — be specific.",
  "products": ["github.com/klarlabs-studio/tokenops"],
  "_nox_fingerprint": "<full fingerprint from the finding>",
  "_governance": {
    "classification": "False Positive",
    "last_reviewed": "<YYYY-MM-DD>",
    "reviewed_by": "<owner>"
  }
}
```

Use `vulnerable_code_not_present`, `vulnerable_code_not_in_execute_path`,
`vulnerable_code_cannot_be_controlled_by_adversary`, `inline_mitigations_already_exist`,
or `component_not_present` per the OpenVEX spec.

### File-level exclusion (`scan.exclude`)

For files where **every** finding is the same class:

```yaml
    # <what the detector flags>
    # <why the trigger is benign>
    # Classification: <Acceptable Pattern | False Positive>
    # Last reviewed: <YYYY-MM-DD>
    - path/to/file
```

See `security/SUPPRESSION-GOVERNANCE.md` for full classification
rubric, review cadence, and reviewer expectations.

## Why nox over Dependabot

- One tool covers CVEs, secrets, supply-chain typosquatting, IaC
  hardening, and AI-specific risks — Dependabot only handles the
  first.
- Findings stay out of GitHub's "open a PR with a version bump"
  noise loop. Real issues fail the build; false positives waive
  through OpenVEX rather than rotting in alert lists.
- Local + CI use the exact same binary — no "works on Dependabot
  but not on my machine" gap.
