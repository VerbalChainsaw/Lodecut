from datetime import datetime, timedelta, timezone
import json
from pathlib import Path
import tempfile
import unittest

from hook_observations import DAILY_CAP, hook_report


class HookObservationTests(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory()
        self.addCleanup(self.temp.cleanup)
        self.home = Path(self.temp.name)
        self.directory = self.home / "lodecut-output-state" / "hook-observations"
        self.directory.mkdir(parents=True)
        self.now = datetime(2026, 12, 21, 21, tzinfo=timezone.utc)
        self.since = self.now - timedelta(days=6)
        self.day = self.directory / "2026-12-21.jsonl"

    def decision(self, n, *, scope="day_to_day", mode="Search", why="rewritten", at="2026-12-21T20:00:00Z"):
        return {
            "kind": "decision", "id": f"{n:032x}", "at": at,
            "session": "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa" if scope != "unknown" else "",
            "scope": scope, "family": "search", "mode": mode,
            "decision": "rewrite" if why == "rewritten" else "bypass", "reason": why,
        }

    def completion(self, n, *, complete=True, mode="Search", raw=1000, view=250,
                   at="2026-12-21T20:00:01Z", status=0):
        err = 0 if mode in ("Store", "View", "Pages", "Search") else 20
        return {
            "kind": "completion", "id": f"{n:032x}", "at": at, "mode": mode,
            "status": status, "raw_out_bytes": raw, "raw_err_bytes": err,
            "view_out_bytes": view, "view_err_bytes": err, "complete": complete,
        }

    def write(self, *records):
        with self.day.open("ab") as f:
            for rec in records:
                f.write(json.dumps(rec).encode() + b"\n")

    def test_scope_mode_and_exact_byte_cost(self):
        self.write(self.decision(1), self.completion(1), self.decision(2),
                   self.completion(2, raw=100, view=150, status=1),
                   self.decision(3), self.completion(3, complete=False),
                   self.decision(4), self.decision(5, mode="raw", why="compound"),
                   self.decision(6, scope="rtk_audit"), self.completion(6),
                   self.decision(7, scope="unknown", mode="raw", why="missing_scope"))
        self.write(self.decision(1, at="2026-12-21T20:00:02Z"), self.completion(1))
        result = hook_report(self.home, self.now, self.since,
                             {"deployed_at": "2026-12-21T19:59:00Z"})
        coverage = result["coverage"]
        data = result["since_deployment"]
        normal = data["by_scope"]["day_to_day"]
        self.assertEqual(coverage["duplicate_records"], 2)
        self.assertEqual(data["decisions"], 7)
        self.assertEqual(data["unknown_scope_decisions"], 1)
        self.assertEqual(normal["decisions"], 5)
        self.assertEqual(normal["rewrites"], 4)
        self.assertEqual(normal["bypass_reasons"], {"compound": 1})
        self.assertEqual(normal["matched_complete_byte_pairs"], 2)
        self.assertEqual(normal["matched_complete_stdout_only_pairs"], 2)
        self.assertEqual(normal["matched_complete_both_stream_pairs"], 0)
        self.assertEqual(normal["missing_completions"], 1)
        self.assertEqual(normal["incomplete_completions"], 1)
        self.assertEqual(normal["raw_bytes"], 1100)
        self.assertEqual(normal["view_bytes"], 400)
        self.assertEqual(normal["net_byte_reduction"], 700)
        self.assertEqual(normal["positive_byte_reduction"], 750)
        self.assertEqual(normal["by_mode"]["Search"]["nonzero_status_completions"], 1)
        self.assertEqual(data["days_without_receipt_file"], 0)
        self.assertEqual(data["by_scope"]["rtk_audit"]["net_byte_reduction"], 750)
        self.assertNotIn("aaaaaaaa-aaaa", json.dumps(result))
        self.assertNotIn("net_tokens", json.dumps(result))

    def test_stdout_only_and_captured_stream_coverage(self):
        self.write(self.decision(1), {**self.completion(1), "raw_err_bytes": 0, "view_err_bytes": 0},
                   self.decision(2, mode="Stderr"), self.completion(2, mode="Stderr"),
                   self.decision(3, mode="Stderr"), self.completion(3, mode="Stderr", complete=False),
                   self.decision(4, mode="Repeat"), self.completion(4, mode="Repeat"))
        data = hook_report(self.home, self.now, self.since)["rolling"]
        self.assertEqual(data["matched_complete_stdout_only_pairs"], 1)
        self.assertEqual(data["matched_complete_both_stream_pairs"], 2)
        self.assertEqual(data["incomplete_completions"], 1)
        self.assertEqual(data["raw_bytes"], 3040)
        self.assertEqual(data["view_bytes"], 790)

    def test_incompatible_conflicting_missing_and_malformed(self):
        invalid = {**self.decision(8), "raw_command": "DO NOT RETAIN"}
        self.write(self.decision(1), self.completion(1), self.completion(1, view=900),
                   self.decision(2), self.completion(2, mode="Stderr"),
                   self.completion(3), self.decision(4, mode="raw", why="raw_optout"),
                   self.completion(4), invalid, self.decision(9, at="2026-12-21T22:00:00Z"))
        with self.day.open("ab") as f:
            f.write(b"{bad-json}\n{\"unfinished\":")
        result = hook_report(self.home, self.now, self.since)
        data = result["rolling"]
        self.assertEqual(result["coverage"]["conflicting_ids_excluded"], 1)
        self.assertEqual(result["coverage"]["invalid_records"], 2)
        self.assertEqual(result["coverage"]["incomplete_lines"], 1)
        self.assertEqual(result["coverage"]["future_records"], 1)
        self.assertEqual(data["mismatched_completion_records"], 2)
        self.assertEqual(data["orphan_completion_records"], 1)
        self.assertEqual(data["matched_complete_byte_pairs"], 0)
        self.assertIsNone(data["raw_bytes"])
        self.assertNotIn("DO NOT RETAIN", json.dumps(result))

    def test_date_bound_and_owned_retention(self):
        expired = self.directory / "2026-11-01.jsonl"
        expired.write_text("{}\n")
        not_owned = self.directory / "notes.jsonl"
        not_owned.write_text("keep me")
        self.write(self.decision(1))
        # Native cap can stop at a record boundary before reaching all 2MiB;
        # near-cap coverage is a risk indicator, not proof of saturation.
        with self.day.open("ab") as f:
            f.write(b"x" * (DAILY_CAP - self.day.stat().st_size) + b"\n")
        result = hook_report(self.home, self.now, self.now-timedelta(days=40))
        self.assertEqual(result["coverage"]["old_files_pruned"], 1)
        self.assertEqual(result["coverage"]["files_near_daily_cap"], 1)
        self.assertEqual(result["coverage"]["oversized_files"], 1)
        self.assertEqual(result["coverage"]["bytes_read"], DAILY_CAP)
        self.assertFalse(expired.exists())
        self.assertTrue(not_owned.exists())
        self.assertTrue(result["rolling"]["retention_limited"])

    def test_absence_is_unobserved(self):
        self.directory.rmdir()
        result = hook_report(self.home, self.now, self.since)
        self.assertFalse(result["coverage"]["available"])
        self.assertEqual(result["rolling"]["days_without_receipt_file"], 7)
        self.assertIsNone(result["rolling"]["net_byte_reduction"])
        self.assertFalse(self.directory.exists())


if __name__ == "__main__":
    unittest.main()
