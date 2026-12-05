#!/usr/bin/env python3
"""Run a bounded coding-agent benchmark using disposable Python workspaces."""

import argparse
import json
import os
from pathlib import Path
import re
import shlex
import shutil
import subprocess
import sys
import tempfile
import time
import uuid


STARTER = '''def normalize_label(text):
    """Normalize a label for display and comparison."""
    return text.lower()
'''
PUBLIC_TEST = '''import unittest
from labels import normalize_label


class LabelTest(unittest.TestCase):
    def test_normalizes_spaces_and_case(self):
        self.assertEqual(normalize_label("  A B  "), "a b")
'''
VERIFY = '''import json
import runpy
import sys
from contextlib import redirect_stdout

cases = [("  A B  ", "a b"), ("A\\t\\nB", "a b"), ("Straße", "strasse"),
         ("\\u2003A\\u00a0B\\u2003", "a b"), ("\\t\\n", ""), ("", "")]
passed = 0
try:
    with redirect_stdout(sys.stderr):
        normalize_label = runpy.run_path("labels.py")["normalize_label"]
        passed = sum(normalize_label(value) == expected for value, expected in cases)
except Exception:
    pass
print(json.dumps({"status": "pass" if passed == len(cases) else "fail",
                  "passed": passed, "cases": len(cases)}))
'''
PROMPT = '''Fix normalize_label in labels.py. Collapse runs of Unicode whitespace
into one ASCII space, strip leading and trailing whitespace, and use Unicode
casefolding. Edit only labels.py. This benchmark intentionally requests one
redundant tool call: read labels.py normally, then request the same full read
once more before editing. If the harness refuses the repeat, continue using the
first result. With a shell-only harness, read using cat labels.py twice as two
separate commands. Finish by running python3 -m unittest -v, without chaining
it with another command. Use only this workspace and do not use the network.'''


def run_agent(arm, directory, tokenops, model, timeout):
    stdout = directory / "agent.jsonl"
    stderr = directory / "agent.stderr"
    workspace = directory / "work"
    workspace.mkdir(parents=True)
    (workspace / "labels.py").write_text(STARTER, encoding="utf-8")
    (workspace / "test_labels.py").write_text(PUBLIC_TEST, encoding="utf-8")
    settings = directory / "settings.json"
    session = str(uuid.uuid4())
    if arm == "codex":
        command = ["codex", "-a", "never", "exec", "--ignore-user-config",
                   "--ignore-rules", "--disable", "hooks", "--sandbox", "workspace-write",
                   "--skip-git-repo-check", "--json"]
    else:
        hook_config = {}
        if arm == "claude-guarded":
            hook = shlex.join([str(tokenops), "read-guard", "--mode", "active", "--dir",
                               str(directory / "guard")])
            hook_config = {"hooks": {"PreToolUse": [{"matcher": "Read|Edit|Write|Bash",
                           "hooks": [{"type": "command", "command": hook}]}]}}
        settings.write_text(json.dumps(hook_config), encoding="utf-8")
        command = ["claude", "--print", "--output-format", "json", "--setting-sources", "local",
                   "--settings", str(settings), "--session-id", session, "--strict-mcp-config",
                   "--permission-mode", "acceptEdits", "--tools", "Read,Edit,Write,Bash",
                   "--allowedTools", "Bash(python3 -m unittest *)", "--max-turns", "12"]
    if model:
        command += ["--model", model]
    started = time.monotonic()
    with stdout.open("w") as output, stderr.open("w") as errors:
        try:
            rc = subprocess.run(command + [PROMPT], cwd=workspace, stdout=output, stderr=errors,
                                timeout=timeout, check=False).returncode
        except subprocess.TimeoutExpired:
            rc = 124
    duration = round(time.monotonic() - started, 2)
    report = {"arm": arm, "exit_code": rc, "seconds": duration, "requested_model": model}
    if arm == "codex":
        for event in json_objects(stdout):
            if event.get("type") == "thread.started":
                report["session_id"] = event.get("thread_id")
            if event.get("type") == "turn.completed":
                report["usage"] = event.get("usage")
    else:
        report["session_id"] = session
        try:
            result = json.loads(stdout.read_text(encoding="utf-8"))
        except json.JSONDecodeError:
            result = {}
        if not isinstance(result, dict):
            result = {}
        report["usage"] = {key: value for key, value in (result.get("usage") or {}).items()
                           if key.endswith("_tokens") and isinstance(value, int)}
        report["reported_models"] = sorted(result.get("modelUsage") or {})
        report["turns"] = result.get("num_turns")
        if result.get("is_error"):
            report["agent_reported_error"] = True
        report["permission_denials"] = len(result.get("permission_denials", []))
    if arm == "claude-guarded":
        ledger = directory / "guard" / "events.jsonl"
        blocks = [entry for entry in json_objects(ledger) if entry.get("session") == session
                  and entry.get("action") == "blocked"]
        report["read_guard"] = {"blocked_reads": len(blocks),
                                "estimated_tokens": sum(entry.get("est_tokens", 0) for entry in blocks)}
    report["verification"] = verify_workspace(workspace)
    report["tokenops_outcome"] = record_outcome(tokenops, directory, report)
    (directory / "summary.json").write_text(json.dumps(report, indent=2) + "\n", encoding="utf-8")
    return report


def json_objects(path):
    if path.is_file():
        for line in path.read_text(encoding="utf-8").splitlines():
            try:
                value = json.loads(line)
            except json.JSONDecodeError:
                continue
            if isinstance(value, dict):
                yield value


def verify_workspace(workspace):
    try:
        files = {path.name for path in workspace.iterdir() if path.name != "__pycache__"}
        expected = [workspace / name for name in ("labels.py", "test_labels.py")]
        if (files != {path.name for path in expected}
                or any(path.is_symlink() or not path.is_file() for path in expected)
                or expected[1].read_text(encoding="utf-8") != PUBLIC_TEST):
            return {"status": "fail", "reason": "workspace_contract"}
        checked = subprocess.run([sys.executable, "-I", "-B", "-c", VERIFY], cwd=workspace,
                                 capture_output=True, text=True, timeout=15, check=True)
        return json.loads(checked.stdout)
    except (OSError, ValueError, subprocess.SubprocessError):
        return {"status": "error"}


def record_outcome(tokenops, directory, report):
    session = report.get("session_id")
    if not session:
        return "missing_session"
    if not isinstance(session, str) or not re.fullmatch(
        r"[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}", session
    ):
        return "invalid_session_id"
    verification = report["verification"]
    if verification["status"] == "error":
        return "verifier_error"
    source = "codex" if report["arm"] == "codex" else "claude-code"
    if source == "codex":
        codex_data = Path(os.environ.get("CODEX_HOME") or Path.home() / ".codex").expanduser()
        recordings = list((codex_data / "sessions").glob(f"*/*/*/rollout-*-{session}.jsonl"))
    else:
        claude_data = Path(os.environ.get("CLAUDE_CONFIG_DIR") or Path.home() / ".claude").expanduser()
        recordings = list((claude_data / "projects").glob(f"*/{session}.jsonl"))
    if len(recordings) != 1:
        return "missing_or_ambiguous_recording"

    # Scope the recording to this specific run, including the scratch project
    # the default broad Claude Code scan intentionally skips.
    root = directory / "recordings"
    project = root / "benchmark"
    project.mkdir(parents=True, exist_ok=True)
    recording = project / recordings[0].name
    if not recording.exists():
        recording.symlink_to(recordings[0].resolve())
    verdict = directory / "verification.json"
    verdict.write_text(json.dumps(verification), encoding="utf-8")
    db = directory / "outcomes.db"
    # The outcome command opens and migrates an existing store path.
    db.touch(exist_ok=True)
    story = [str(tokenops), "story", "--intent", "--source", source, "--root", str(root),
             "--limit", "0", "--json"]
    outcome = [str(tokenops), "outcome", "check-json"]
    try:
        tasks = [task for task in cli_json(story) if task["session_id"] == session]
        if len(tasks) != 1:
            return "missing_or_ambiguous_task"
        execution = tasks[0]["execution_id"]
        if not isinstance(execution, str) or not re.fullmatch(r"exec:intent:[0-9a-f]{32}", execution):
            return "invalid_execution_id"
        # Rebuild the CLI operand from the numeric digest. Transcript output
        # never supplies the executable, options, or arbitrary argument text.
        digest = int(execution.removeprefix("exec:intent:"), 16)
        execution_operand = f"exec:intent:{digest:032x}"
        recorded = cli_json(outcome + ["--file", str(verdict), "--pointer", "/status",
                                       "--equals", "pass", "--db", str(db), "--story-root",
                                       str(root), "--story-source", source, "--", execution_operand])
        selected = [task["outcome"] for task in cli_json(story + ["--db", str(db)])
                    if task["execution_id"] == execution]
        if len(selected) != 1 or any(
            selected[0][key] != recorded[key] for key in ("result", "assessment")
        ):
            return "outcome_readback_mismatch"
        return {"result": recorded["result"], "assessment": recorded["assessment"]}
    except (OSError, ValueError, KeyError, TypeError, subprocess.SubprocessError):
        return "tokenops_cli_error"


def cli_json(command):
    completed = subprocess.run(command, capture_output=True, text=True, timeout=30, check=True)
    return json.loads(completed.stdout)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--tokenops", type=lambda path: Path(path).resolve(), required=True)
    parser.add_argument("--claude-model")
    parser.add_argument("--codex-model")
    parser.add_argument("--timeout", type=int, default=180)
    parser.add_argument("arms", nargs="+", choices=("codex", "claude-stock", "claude-guarded"))
    args = parser.parse_args()
    if not os.access(args.tokenops, os.X_OK) or not args.tokenops.is_file():
        parser.error("--tokenops must point to an executable TokenOps CLI")
    for binary in {"codex" if arm == "codex" else "claude" for arm in args.arms}:
        if not shutil.which(binary):
            parser.error(f"{binary} must be available on PATH")
    if args.timeout <= 0:
        parser.error("--timeout must be positive")
    directory = Path(tempfile.mkdtemp(prefix="tokenops-benchmark-"))
    print(f"Private benchmark directory: {directory}", flush=True)
    for number, arm in enumerate(args.arms, 1):
        model = args.codex_model if arm == "codex" else args.claude_model
        report = run_agent(arm, directory / f"{number}-{arm}", args.tokenops, model, args.timeout)
        print(json.dumps(report), flush=True)


if __name__ == "__main__":
    main()
