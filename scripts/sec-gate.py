#!/usr/bin/env python3
"""nox gate: fails on any finding, of any severity, that the baseline does
not cover.

`.nox/baseline.json` records each accepted finding with its reason (see
SUPPRESSION-GOVERNANCE.md). nox gives several findings one fingerprint when
their matched text is the same, so an entry covers ONE finding: a new line
that looks like an accepted one still fails.

The gate also says which checks did not run. A plugin that is not installed
is reported; any other check that did not run fails the gate, because what
it would have found is unknown.

The output goes to public CI logs, so it names rules, not places. Run
`nox scan .` to see where.
"""

from __future__ import annotations

import json
import sys
from collections import Counter
from pathlib import Path
from typing import Any


def load_json(path: Path) -> Any:
    if not path.exists():
        print(f"sec-gate: {path} missing", file=sys.stderr)
        sys.exit(2)
    with path.open() as fh:
        return json.load(fh)


# Where `nox scan` writes findings.json: the working directory up to nox
# 1.65, .nox/reports from 1.66 on (its new default output directory).
FINDINGS_PATHS = (Path("findings.json"), Path(".nox/reports/findings.json"))


def findings_file(candidates: tuple[Path, ...] = FINDINGS_PATHS) -> Path:
    """The findings.json the last scan wrote: the newest of candidates that
    exist, so a stale file from an older nox does not stand in for the scan
    that just ran. The first candidate when none exists, which load_json
    then reports missing."""
    present = [p for p in candidates if p.exists()]
    if not present:
        return candidates[0]
    return max(present, key=lambda p: p.stat().st_mtime)


def uncovered(findings: list, entries: list) -> list:
    """The findings no baseline entry covers."""
    left = Counter(e.get("fingerprint") for e in entries)
    open_findings = []
    for f in findings:
        fp = f.get("Fingerprint")
        if left[fp] > 0:
            left[fp] -= 1
            continue
        open_findings.append(f)
    return open_findings


def not_checked(findings_doc: dict) -> tuple[list[str], list[str]]:
    """What nox says it did not check: missing plugins, and everything else."""
    plugins, other = [], []
    for d in findings_doc.get("meta", {}).get("degradations", []):
        if d.get("advisory"):
            continue
        (plugins if d.get("kind") == "plugin" else other).append(d.get("detail", ""))
    return plugins, other


def main() -> int:
    findings_doc = load_json(findings_file())
    baseline = load_json(Path(".nox/baseline.json"))

    plugins, other = not_checked(findings_doc)
    for detail in plugins:
        print(f"::warning title=Not checked::{detail}")
    for detail in other:
        print(f"::error title=Not checked::{detail}")

    findings = findings_doc.get("findings", [])
    blocking = uncovered(findings, baseline.get("entries", []))
    for f in blocking:
        print(
            f"  - {f.get('Severity')} {f.get('RuleID')} {str(f.get('Fingerprint'))[:12]}",
            file=sys.stderr,
        )
    if blocking:
        print(
            f"sec-gate: {len(blocking)} finding(s) the baseline does not cover. "
            "Fix each, or record why not in .nox/baseline.json.",
            file=sys.stderr,
        )
    if other:
        print("sec-gate: a check did not run, so the result is unknown.", file=sys.stderr)
    if blocking or other:
        return 1
    short = f"; {len(plugins)} plugin check(s) did NOT run" if plugins else ""
    print(f"sec-gate: every finding is covered ({len(findings)} total){short}")
    return 0


if __name__ == "__main__":
    sys.exit(main())
