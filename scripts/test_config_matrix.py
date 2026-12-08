"""Tests for scripts/config-matrix.py's profiles and fixtures.

The matrix itself runs only before a release (make config-matrix
ARGS=--long). These checks run in CI and catch a profile whose setup the
daemon has moved past before the release does: a token below the daemon's
minimum, an OTel profile that expects event logs without opting into them,
or a retention profile with nothing old enough to prune.

Run: python3 -m unittest discover -s scripts -p 'test_*.py'
"""

from __future__ import annotations

import argparse
import calendar
import importlib.util
import json
import re
import tempfile
import time
import unittest
from pathlib import Path

_HERE = Path(__file__).resolve().parent
_SPEC = importlib.util.spec_from_file_location("config_matrix", _HERE / "config-matrix.py")
assert _SPEC and _SPEC.loader
mod = importlib.util.module_from_spec(_SPEC)
_SPEC.loader.exec_module(mod)


def min_admin_token_length() -> int:
    src = (_HERE.parent / "internal" / "config" / "server.go").read_text()
    m = re.search(r"const MinAdminTokenLength = (\d+)", src)
    assert m, "MinAdminTokenLength not found in internal/config/server.go"
    return int(m.group(1))


def parse_duration(s: str) -> float:
    units = {"s": 1, "m": 60, "h": 3600, "d": 86400}
    return float(s[:-1]) * units[s[-1]]


class ProfilesTest(unittest.TestCase):
    def setUp(self) -> None:
        mod.ARGS = argparse.Namespace(long=True)
        mod.UP = "http://127.0.0.1:1"
        mod.FIX = tempfile.mkdtemp()
        self.run_dir = tempfile.mkdtemp()
        self.profiles = mod.profiles()

    def build(self, name: str) -> tuple[dict, dict]:
        over, exp = self.profiles[name]
        return over(self.run_dir), exp

    def test_admin_token_meets_daemon_minimum(self) -> None:
        cfg, exp = self.build("json-debug-admin-token")
        token = cfg["dashboard"]["admin_token"]
        self.assertGreaterEqual(len(token), min_admin_token_length())
        self.assertEqual(exp["token"], token)

    def test_short_admin_token_profile_is_invalid(self) -> None:
        cfg, exp = self.build("invalid-short-admin-token")
        self.assertTrue(exp.get("invalid"))
        self.assertLess(len(cfg["dashboard"]["admin_token"]), min_admin_token_length())

    def test_otel_profiles_opt_into_what_they_expect(self) -> None:
        otel = {n: self.build(n) for n in self.profiles if self.profiles[n][1].get("otlp")}
        self.assertGreaterEqual(len(otel), 3)
        for name, (cfg, exp) in otel.items():
            with self.subTest(profile=name):
                for path in exp["otlp"] + exp.get("otlp_absent", []):
                    self.assertIn(path, mod.OTLP_HITS, "the fake collector must record " + path)
                # Event logs are forwarded only with otel.events.
                self.assertEqual("/v1/logs" in exp["otlp"], cfg["otel"].get("events", False))
                # A push with no figures sends nothing; the profile's run
                # must leave room for a push after its proxied traffic.
                self.assertLess(parse_duration(cfg["otel"]["interval"]), 8)

    def test_retention_profile_has_rows_to_prune(self) -> None:
        cfg, exp = self.build("retention")
        self.assertIn("retention prune", exp["log_has"])
        window = parse_duration(cfg["retention"]["keep"]["prompt"])
        root = Path(cfg["vendor_usage"]["claude_code_jsonl"]["root"])
        mod.write_fixtures(mod.FIX)
        stamps = []
        for f in root.rglob("*.jsonl"):
            for line in f.read_text().splitlines():
                ts = json.loads(line)["timestamp"]
                stamps.append(calendar.timegm(time.strptime(ts, "%Y-%m-%dT%H:%M:%S.000Z")))
        now = time.time()
        self.assertTrue(any(now - t > window for t in stamps), "no row older than the window")
        self.assertTrue(any(now - t < window for t in stamps), "no row inside the window")
        # The first pass waits out the daemon's start delay (five minutes).
        self.assertGreater(exp["long"], 300)


if __name__ == "__main__":
    unittest.main()
