"""Tests for scripts/sec-gate.py.

Run: python3 -m unittest discover -s scripts -p 'test_*.py'
"""

from __future__ import annotations

import importlib.util
import os
import tempfile
import unittest
from pathlib import Path

_SPEC = importlib.util.spec_from_file_location("sec_gate", Path(__file__).with_name("sec-gate.py"))
assert _SPEC and _SPEC.loader
mod = importlib.util.module_from_spec(_SPEC)
_SPEC.loader.exec_module(mod)


class FindingsFileTest(unittest.TestCase):
    def setUp(self) -> None:
        self.dir = Path(tempfile.mkdtemp())
        self.root = self.dir / "findings.json"
        self.reports = self.dir / ".nox" / "reports" / "findings.json"
        self.candidates = (self.root, self.reports)

    def write(self, path: Path, mtime: int) -> None:
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text("{}")
        os.utime(path, (mtime, mtime))

    def test_none_written_names_the_first(self) -> None:
        self.assertEqual(mod.findings_file(self.candidates), self.root)

    def test_older_nox_writes_the_working_directory(self) -> None:
        self.write(self.root, 100)
        self.assertEqual(mod.findings_file(self.candidates), self.root)

    def test_newer_nox_writes_its_reports_directory(self) -> None:
        self.write(self.reports, 100)
        self.assertEqual(mod.findings_file(self.candidates), self.reports)

    def test_the_newest_scan_wins_over_a_stale_file(self) -> None:
        self.write(self.root, 100)
        self.write(self.reports, 200)
        self.assertEqual(mod.findings_file(self.candidates), self.reports)
        self.write(self.root, 300)
        self.assertEqual(mod.findings_file(self.candidates), self.root)


def finding(fp: str, severity: str = "low") -> dict:
    return {"RuleID": "X-1", "Severity": severity, "Fingerprint": fp}


class UncoveredTest(unittest.TestCase):
    def test_a_new_finding_of_any_severity_is_uncovered(self) -> None:
        for severity in ("info", "low", "medium", "high", "critical"):
            found = finding("new", severity)
            self.assertEqual(mod.uncovered([found], []), [found])

    def test_a_baseline_entry_covers_one_finding(self) -> None:
        self.assertEqual(mod.uncovered([finding("a")], [{"fingerprint": "a"}]), [])

    def test_a_second_finding_with_the_same_fingerprint_needs_its_own_entry(self) -> None:
        entries = [{"fingerprint": "a"}]
        self.assertEqual(len(mod.uncovered([finding("a"), finding("a")], entries)), 1)
        self.assertEqual(mod.uncovered([finding("a"), finding("a")], entries * 2), [])


class NotCheckedTest(unittest.TestCase):
    def doc(self, *degradations: dict) -> dict:
        return {"findings": [], "meta": {"degradations": list(degradations)}}

    def test_a_missing_plugin_is_said_but_does_not_fail(self) -> None:
        missing = {"kind": "plugin", "detail": "nox/x is not installed"}
        self.assertEqual(mod.not_checked(self.doc(missing)), (["nox/x is not installed"], []))

    def test_any_other_check_that_did_not_run_fails(self) -> None:
        lookup = {"kind": "osv", "detail": "advisory lookup failed"}
        self.assertEqual(mod.not_checked(self.doc(lookup)), ([], ["advisory lookup failed"]))

    def test_an_advisory_note_is_neither(self) -> None:
        note = {"kind": "lockfile_parse", "advisory": True, "detail": "no lockfile"}
        self.assertEqual(mod.not_checked(self.doc(note)), ([], []))
        self.assertEqual(mod.not_checked({"findings": []}), ([], []))


if __name__ == "__main__":
    unittest.main()
