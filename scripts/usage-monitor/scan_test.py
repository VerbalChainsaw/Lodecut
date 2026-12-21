"""Focused scanner tests. Run via python scripts/usage-monitor/scan_test.py."""
import gzip
from contextlib import closing
import hashlib
import json
import sqlite3
import tempfile
import unittest
from pathlib import Path

from scan import SessionScanner, original_tokens, tokens


def ev(kind, p, ts="2026-12-21T12:00:00Z"):
    return {"type": kind, "timestamp": ts, "payload": p}


def call(cid, cmd, *, custom=False, tool=None):
    if custom:
        return ev("response_item", {"type": "custom_tool_call", "call_id": cid, "name": tool or "exec", "input": cmd})
    return ev("response_item", {"type": "function_call", "call_id": cid, "name": tool or "exec_command", "arguments": json.dumps({"cmd": cmd})})


def result(cid, content, *, custom=False):
    return ev("response_item", {"type": "custom_tool_call_output" if custom else "function_call_output", "call_id": cid, "output": content})


class ScannerTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.home = Path(self.tmp.name)
        self.store = self.home / "rtk-output-state" / "entries"
        self.store.mkdir(parents=True)
        self.scan = SessionScanner(self.home, "fallback")
        self.scan.feed(ev("session_meta", {"id": "session-main", "cwd": r"C:\Users\name\Development\App", "source": "vscode"}), 1)

    def native(self, text):
        b = text.encode()
        h = hashlib.sha256(b).hexdigest()[:32]
        (self.store / (h + ".gz")).write_bytes(gzip.compress(b))
        return h, "[full output: & 'C:/Users/name/.codex/skills/rtk-output/rtk-codex.exe' recall " + h + " --full]"

    def pair(self, cid, cmd, output):
        self.scan.feed(call(cid, cmd), 2)
        return self.scan.feed(result(cid, output), 3)[0]

    def test_verified_native_and_dedup(self):
        raw = "repeat line\n" * 500 + "ERROR important\n"
        h, hint = self.native(raw)
        view = "repeat line\n[x500]\nERROR important\n" + hint
        row = self.pair("id1", "npm test", "Output:\n" + view)
        self.assertEqual(row["raw_tokens"], tokens(raw))
        self.assertEqual(row["savings_tokens"], tokens(raw) - row["output_tokens"])
        self.assertEqual(row["recall_hash"], h)
        self.assertIn("confirmed_native_view", row["flags"])
        self.assertEqual(row["project"], "App")
        self.assertEqual(row["origin"], "vscode")
        self.assertNotIn("repeat line", json.dumps(row))
        self.assertFalse(self.scan.feed(result("id1", view), 4))
        restored = SessionScanner(self.home, "fallback", self.scan.state())
        self.assertFalse(restored.feed(result("id1", view), 5))

    def test_copied_and_missing_and_truncation(self):
        h, hint = self.native("repeat\n" * 200)
        row = self.pair("a", "Get-Content notes.md", hint)
        self.assertIsNone(row["savings_tokens"])
        self.assertIn("ambiguous_hint", row["flags"])
        row = self.pair("b", "npm test", "Warning: truncated output\n" + hint)
        self.assertIsNone(row["savings_tokens"])
        self.assertIn("truncated", row["flags"])
        missing = hint.replace(h, "a" * 32)
        row = self.pair("c", "npm test", missing)
        self.assertIsNone(row["savings_tokens"])
        self.assertIn("missing_raw", row["flags"])

    def test_recovery_metadata_count_and_failure(self):
        h, hint = self.native("repeat\n" * 200)
        query = "& 'C:/Users/name/.codex/skills/rtk-output/rtk-codex.exe' recall " + h + " --grep ERROR"
        row = self.pair("a", query, "ERROR important")
        self.assertEqual(row["recovery_hash"], h)
        self.assertEqual(row["recovery_tokens"], row["input_tokens"] + row["output_tokens"])
        self.assertIsNone(row["savings_tokens"])
        broken = self.pair("b", "rtk recall " + "a" * 16, "RTK recall: missing entry")
        self.assertIn("failed_recovery", broken["flags"])
        mention = self.pair("c", "Write-Output 'rtk recall " + h + "'", hint)
        self.assertIsNone(mention["recovery_hash"])
        self.assertIsNone(mention["savings_tokens"])

    def test_code_mode_known_json_envelope(self):
        raw = "same\n" * 300
        h, hint = self.native(raw)
        src = 'text(await tools.exec_command({cmd:"npm test",yield_time_ms:1000}))'
        self.scan.feed(call("c", src, custom=True), 2)
        content = "Script completed\nWall time 1 second\nOutput:\n" + json.dumps(
            {"output": "same\n[x300]\n" + hint, "exit_code": 0, "wall_time_seconds": 1}
        )
        row = self.scan.feed(result("c", [{"type":"text", "text":content}], custom=True), 3)[0]
        self.assertEqual(row["raw_tokens"], tokens(raw))
        self.assertIn("lower_bound", row["flags"])
        self.assertEqual(row["group"], "shell/build-test")
        src = 'for (let i=0;i<2;i++){text(await tools.exec_command({cmd:"npm test"}))}'
        self.scan.feed(call("d", src, custom=True), 4)
        row = self.scan.feed(result("d", content, custom=True), 5)[0]
        self.assertIsNone(row["savings_tokens"])

    def test_legacy_complete_store(self):
        h = "123456abcdef1234"
        raw = "legacy line\n" * 300
        p = self.store / (h + ".db")
        with closing(sqlite3.connect(p)) as c:
            c.execute("create table recall(hash text,byte_size int,truncated int,codec text,blob blob)")
            c.execute("insert into recall values(?,?,?,?,?)", (h, len(raw.encode()), 0, "gzip", gzip.compress(raw.encode())))
            c.commit()
        before = p.stat().st_mtime_ns
        row = self.pair("a", "go test", "legacy line\n[x300]\n[full output: rtk recall " + h + "]")
        self.assertEqual(row["raw_tokens"], tokens(raw))
        self.assertIn("legacy_store_verified", row["flags"])
        self.assertEqual(before, p.stat().st_mtime_ns)

    def test_fork_prefix_is_not_own_usage(self):
        own = "01a2980b-f21a-7d10-b62a-57efb01ebdc4"
        parent = "01a295e3-888b-7391-bb3a-66aef61bdd8a"
        scanner = SessionScanner(self.home, "rollout-2026-12-21T04-00-49-" + own)
        scanner.feed(ev("session_meta", {"id": own, "session_id": parent, "cwd": r"C:\work\Child",
                      "source": {"subagent": {"thread_spawn": {"parent_thread_id": parent}}}}), 1)
        scanner.feed(ev("session_meta", {"id": parent, "cwd": r"C:\work\Parent", "source":"vscode"}), 2)
        self.assertFalse(scanner.feed(call("parent-call", "npm test"), 3))
        self.assertFalse(scanner.feed(result("parent-call", "copied output"), 4))
        self.assertFalse(scanner.feed(ev("turn_context", {"cwd":r"C:\work\Parent"}), 5))
        self.assertFalse(scanner.feed(ev("event_msg", {"type":"token_count","info":{"total_token_usage":{"input_tokens":12345}}}), 6))
        # State checkpoint may occur inside a copied prefix.
        scanner = SessionScanner(self.home, own, scanner.state())
        scanner.feed(ev("event_msg", {"type":"thread_settings_applied","thread_id":own}), 7)
        scanner.feed(call("own-call", "npm test"), 8)
        row = scanner.feed(result("own-call", "actual own output"), 9)[0]
        self.assertEqual(row["session_id"], own)
        self.assertEqual(row["parent_session_id"], parent)
        self.assertEqual(row["project"], "Child")
        self.assertEqual(row["origin"], "subagent")
        self.assertEqual(row["inherited_events_skipped"], 4)

    def test_usage_and_scope(self):
        source = {"subagent":{"thread_spawn":{"parent_thread_id":"01a29793-12f0-7673-bfed-dc8b13f517b3"}}}
        self.scan = SessionScanner(self.home, "child")
        self.scan.feed(ev("session_meta", {"id":"child", "cwd":r"C:\Users\name\Development\App","source":source}), 1)
        self.scan.feed(ev("turn_context", {"model":"gpt-6.2-sol","effort":"high","cwd":r"C:\Users\name\Development\App"}), 2)
        row = self.scan.feed(ev("event_msg", {"type":"token_count","info":{"total_token_usage":{"input_tokens":123,"output_tokens":5,"cached_input_tokens":100},"last_token_usage":{"input_tokens":8}}}), 3)[0]
        self.assertEqual(row["scope"], "rtk_audit")
        self.assertEqual(row["origin"], "subagent")
        self.assertEqual(row["usage"]["input_tokens"], 123)
        self.assertEqual(row["model"], "gpt-6.2-sol")


if __name__ == "__main__":
    unittest.main()
