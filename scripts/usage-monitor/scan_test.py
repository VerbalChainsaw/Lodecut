"""Focused scanner tests. Run via python scripts/usage-monitor/scan_test.py."""
import gzip
from contextlib import closing
import hashlib
import json
import sqlite3
import tempfile
import unittest
from pathlib import Path

from scan import SessionScanner, STDERR_HEADER_TEXT, SEARCH_HEADER_TEXT, SEARCH_ROOT_HEADER_TEXT, original_tokens, tokens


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
        self.store = self.home / "lodecut-output-state" / "entries"
        self.store.mkdir(parents=True)
        self.scan = SessionScanner(self.home, "fallback")
        self.scan.feed(ev("session_meta", {"id": "session-main", "cwd": r"C:\Users\name\Development\App", "source": "vscode"}), 1)

    def native(self, text):
        b = text.encode()
        h = hashlib.sha256(b).hexdigest()[:32]
        (self.store / (h + ".gz")).write_bytes(gzip.compress(b))
        return h, "[full output: & 'C:/Users/name/.codex/skills/lodecut-output/lodecut.exe' recall " + h + " --full]"

    def pair(self, cid, cmd, output):
        self.scan.feed(call(cid, cmd), 2)
        return self.scan.feed(result(cid, output), 3)[0]

    def code_pair(self, cid, cmd, view, **envelope):
        src = 'text(await tools.exec_command({workdir:"C:/scratch",cmd:' + json.dumps(cmd) + '}))'
        self.scan.feed(call(cid, src, custom=True), 2)
        # Actual generated Codex validation uses an empty script envelope
        # block followed by the JSON-wrapped shell result in another block.
        metadata = {"type": "text", "text": "Script completed\nWall time 1 second\nOutput:\n"}
        reply = {"type":"text", "text":json.dumps({"output":view, "exit_code":0, "wall_time_seconds":1, **envelope})}
        return self.scan.feed(result(cid, [metadata, reply], custom=True), 3)[0]

    @staticmethod
    def stderr_view(hint):
        return STDERR_HEADER_TEXT + hint + "\n@LDC-OK test.Fixture 2 LF\ntest_a\ntest_b\n@LDC-END stderr " + hint + "\n"

    @staticmethod
    def snapshot_view(stream, hint, unchanged=False, raw=""):
        state = "UNCHANGED against prior verified snapshot (stdout, stderr and exit match)" if unchanged else "retained"
        header = f"[Lodecut snapshot {state}; {stream}; exit 0]\n{hint}\nUse --find TEXT or --grep REGEX --context 2 on this recall command for narrow recovery.\n"
        return header + raw + ("\n[Lodecut snapshot stderr recovery] " + hint + "\n" if stream == "stderr" and not unchanged else "")

    def test_rc2_stderr_duplicate_and_distinct_stdout(self):
        raw = "test method (module.Class.method) ... ok\r\n" * 300
        h, hint = self.native(raw)
        row = self.code_pair("st1", "python -B -m unittest -v test.test_textwrap", self.stderr_view(hint))
        self.assertEqual(row["rtk_mode"], "stderr")
        self.assertEqual(row["raw_tokens"], tokens(raw))
        self.assertEqual(row["recall_hashes"], [h])
        self.assertEqual(row["savings_tokens"], tokens(raw) - row["output_tokens"])
        self.assertEqual(row["accounting_schema"], 2)
        self.assertIn("partial_baseline", row["flags"])
        out = "progress stdout\n" * 200
        hout, hout_hint = self.native(out)
        mixed = "stdout progress [x200]\n" + hout_hint + "\n" + self.stderr_view(hint)
        row = self.pair("st2", "python emit.py # lodecut-stderr", mixed)
        self.assertEqual(row["raw_tokens"], tokens(raw) + tokens(out))
        self.assertEqual(row["recall_hashes"], [hout, h])
        self.assertIn("multiple_streams", row["flags"])
        self.assertNotIn("partial_baseline", row["flags"])
        same_hint = self.pair("st3", "npm test # lodecut-stderr", "stdout progress [x200]\n" + hint + "\n" + self.stderr_view(hint))
        self.assertEqual(same_hint["raw_tokens"], tokens(raw))
        self.assertIn("partial_baseline", same_hint["flags"])
        bad_footer = self.pair("st4", "npm test # lodecut-stderr", self.stderr_view(hint).replace("@LDC-END stderr " + hint, "@LDC-END stderr " + hout_hint))
        self.assertIsNone(bad_footer["savings_tokens"])
        self.assertIn("ambiguous_hint", bad_footer["flags"])
        foreign = self.pair("st5", "npm test", mixed)
        self.assertIsNone(foreign["savings_tokens"])
        self.assertIn("ambiguous_hint", foreign["flags"])
        clipped = self.code_pair("st6", "python emit.py # lodecut-stderr", "Warning: truncated output\n" + mixed)
        self.assertIsNone(clipped["savings_tokens"])
        self.assertIn("truncated", clipped["flags"])
        (self.store / (h + ".gz")).write_bytes(b"corrupt")
        self.scan.raw_cache.clear()
        corrupt = self.pair("st7", "npm test # lodecut-stderr", mixed)
        self.assertIsNone(corrupt["raw_tokens"])
        self.assertIsNone(corrupt["savings_tokens"])
        self.assertIn("unverified_hint", corrupt["flags"])

    def test_rc2_paged_initial_and_continuation_cost(self):
        raw = json.dumps([{"repeated_column": str(n)} for n in range(140)])
        h, hint = self.native(raw)
        command_prefix = "& 'C:/Users/name/.codex/skills/lodecut-output/lodecut.exe' recall " + h
        view = "Paged records 1-47 of 140; keys [\"repeated_column\"]; '-' unquoted = missing\n" + "[\"value\"]\n" + hint + "\n[next rows: " + command_prefix + " --table-dict-page 48]\n"
        row = self.code_pair("p1", "python producer.py # lodecut-pages", view)
        self.assertEqual(row["rtk_mode"], "pages")
        self.assertEqual(row["raw_tokens"], tokens(raw))
        self.assertEqual(row["recall_hashes"], [h])
        self.assertIn("partial_baseline", row["flags"])
        next_page = view.replace("1-47", "48-95").replace(" 48]", " 96]")
        recovery = self.code_pair("p2", command_prefix + " --table-dict-page 48", next_page)
        self.assertIsNone(recovery["raw_tokens"])
        self.assertEqual(recovery["recovery_mode"], "pages")
        self.assertEqual(recovery["recovery_tokens"], recovery["input_tokens"] + recovery["output_tokens"])
        self.assertIsNone(recovery["savings_tokens"])
        failed = self.code_pair("p3", command_prefix + " --table-page -1", "table page row out of range", exit_code=1)
        self.assertIn("failed_recovery", failed["flags"])
        self.assertEqual(failed["recovery_mode"], "pages")
        self.assertGreater(failed["recovery_tokens"], 0)
        bad_origin = self.pair("p4", "python producer.py # lodecut-pages", next_page)
        self.assertIsNone(bad_origin["savings_tokens"])
        bad_next = self.pair("p5", "python producer.py # lodecut-pages", view.replace(" 48]", " 49]"))
        self.assertIsNone(bad_next["savings_tokens"])
        whole = self.pair("p6", "python producer.py # lodecut-pages", "JSON array: 140 rows; keys [\"repeated_column\"]; '-' unquoted = missing\n[\"x\"]\n" + hint)
        self.assertEqual(whole["raw_tokens"], tokens(raw))

    def test_rc2_snapshot_same_hash_explicit_stream_labels(self):
        raw = "same stream\r\n" * 300
        h, hint = self.native(raw)
        retained = self.snapshot_view("stdout", hint, raw=raw)
        changed = self.code_pair("sn1", "python poll.py # lodecut-repeat", retained)
        self.assertEqual(changed["rtk_mode"], "snapshot")
        self.assertLess(changed["savings_tokens"], 0)
        both = self.snapshot_view("stdout", hint, True) + self.snapshot_view("stderr", hint, True)
        repeat = self.code_pair("sn2", "git status --short # lodecut-repeat", both)
        self.assertEqual(repeat["raw_tokens"], tokens(raw) * 2)
        self.assertEqual(repeat["recall_hashes"], [h])
        self.assertIn("multiple_streams", repeat["flags"])
        self.assertNotIn("partial_baseline", repeat["flags"])
        retained_err = self.snapshot_view("stderr", hint, raw=raw)
        retained_both = self.pair("sn3", "python poll.py # lodecut-repeat", retained + retained_err)
        self.assertEqual(retained_both["raw_tokens"], tokens(raw) * 2)
        self.assertEqual(retained_both["recall_hashes"], [h])
        duplicate = self.pair("sn4", "python poll.py # lodecut-repeat", retained + retained)
        self.assertIsNone(duplicate["savings_tokens"])
        conflicting = self.pair("sn5", "python poll.py # lodecut-repeat", both.replace("; stderr; exit 0", "; stderr; exit 1"))
        self.assertIsNone(conflicting["savings_tokens"])
        wrong_tail = self.pair("sn6", "python poll.py # lodecut-repeat", retained_err.replace("[Lodecut snapshot stderr recovery]", "[unexpected]"))
        self.assertIsNone(wrong_tail["savings_tokens"])

    def test_rc2_grouped_computed_foreign_refused(self):
        _, hint = self.native("test line\n" * 200)
        view = self.stderr_view(hint)
        for no, command in enumerate((
            "python emit.py # raw", "python emit.py > file.txt # lodecut-stderr", "python emit.py; python emit.py # lodecut-stderr",
            "Get-Content notes.md", "python emit.py # lodecut-pages",
        )):
            row = self.pair("amb" + str(no), command, view)
            self.assertIsNone(row["savings_tokens"])
            self.assertIn("ambiguous_hint", row["flags"])
        src = 'text(await tools.exec_command({cmd:"python emit.py # lodecut-stderr"})); text(await tools.write_stdin({session_id:3}))'
        self.scan.feed(call("amb-batch", src, custom=True), 2)
        row = self.scan.feed(result("amb-batch", view, custom=True), 3)[0]
        self.assertIsNone(row["savings_tokens"])
        row = self.pair("amb-result-batch", "python emit.py # lodecut-stderr", [{"type":"text","text":"other output"}, {"type":"text","text":view}])
        self.assertIsNone(row["savings_tokens"])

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
        query = "& 'C:/Users/name/.codex/skills/lodecut-output/lodecut.exe' recall " + h + " --grep ERROR"
        row = self.pair("a", query, "ERROR important")
        self.assertEqual(row["recovery_hash"], h)
        self.assertEqual(row["recovery_tokens"], row["input_tokens"] + row["output_tokens"])
        self.assertIsNone(row["savings_tokens"])
        broken = self.pair("b", "rtk recall " + "a" * 16, "Lodecut recall: missing entry")
        self.assertIn("failed_recovery", broken["flags"])
        mention = self.pair("c", "Write-Output 'rtk recall " + h + "'", hint)
        self.assertIsNone(mention["recovery_hash"])
        self.assertIsNone(mention["savings_tokens"])

    def test_partial_and_nontext_recovery_charge_known_cost(self):
        h, _ = self.native("repeat\n" * 200)
        command = "& 'C:/Users/name/.codex/skills/lodecut-output/lodecut.exe' recall " + h + " --full"
        for cid, output in (
            ("partial", "Script running with cell ID 7\nSome returned text"),
            ("media", [{"type":"text","text":"Observed reply"}, {"type":"image","image_url":"opaque"}]),
        ):
            row = self.pair(cid, command, output)
            self.assertEqual(row["recovery_tokens"], row["input_tokens"] + row["output_tokens"])
            self.assertIn("incomplete_recovery_cost", row["flags"])
        row = self.pair("cap", command, "Warning: truncated output\nObserved completed text")
        self.assertEqual(row["recovery_tokens"], row["input_tokens"] + row["output_tokens"])
        self.assertNotIn("incomplete_recovery_cost", row["flags"])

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

    def test_search_grouping_attribution_and_recovery(self):
        raw = "".join(f"some/very-long-path/source.py:{i}:matched literal text\n" for i in range(200))
        h, hint = self.native(raw)
        view = SEARCH_HEADER_TEXT+"\n"+hint+"\n@LDC-FILE \"some/very-long-path/source.py\"\n"+ "12:matched literal text\n"
        row = self.code_pair("rg1", "rg -n -F 'matched literal' .", view)
        self.assertEqual(row["rtk_mode"], "search")
        self.assertEqual(row["raw_tokens"], tokens(raw))
        self.assertEqual(row["recall_hashes"], [h])
        self.assertIn("partial_baseline", row["flags"])
        self.assertEqual(row["savings_tokens"], row["raw_tokens"] - row["view_tokens"])
        v2 = (SEARCH_ROOT_HEADER_TEXT + "\n" + hint + '\n@LDC-ROOT "some/very-long-path/"\n'
              '@LDC-TAIL "source.py"\n@F ""\n12:matched literal text\n')
        affixed = self.code_pair("rg-v2", "rg -n -F 'matched literal' .", v2)
        self.assertEqual(affixed["recall_hashes"], [h])
        self.assertEqual(affixed["savings_tokens"], affixed["raw_tokens"] - affixed["view_tokens"])
        broken = self.code_pair("rg-v2-missing-root", "rg -n -F 'matched literal' .",
                                v2.replace('@LDC-ROOT "some/very-long-path/"\n', ""))
        self.assertFalse(broken.get("recall_hashes"))
        recovery = self.code_pair("rg2", "& 'C:/Users/name/.codex/skills/lodecut-output/lodecut.exe' recall "+h+" --grep 'literal'", raw)
        self.assertEqual(recovery["recovery_hash"], h)
        self.assertEqual(recovery["recovery_tokens"], recovery["input_tokens"] + recovery["output_tokens"])
        bypass = self.pair("rg3", "rg --line-number --color=never 'pattern' src", raw)
        self.assertEqual(bypass["rtk_mode"], "search")
        self.assertIn("raw_bypass", bypass["flags"])
        sorted = self.pair("rgsorted", "rg -n -H --color never --sort path 'matched literal' .", view)
        self.assertEqual(sorted["rtk_mode"], "search")
        self.assertEqual(sorted["raw_tokens"], tokens(raw))
        self.assertEqual(sorted["savings_tokens"], sorted["raw_tokens"]-sorted["view_tokens"])
        variant = self.pair("rgexe", "rg.exe -nH --sort path --max-depth 2 -- -pattern .", view)
        self.assertEqual(variant["rtk_mode"], "search")
        self.assertEqual(variant["raw_tokens"], tokens(raw))
        for i, bad in enumerate(("rg -n 'literal' . | Select-Object -First 20", "rg --json -n 'literal' .",
                                 "rg -n 'literal' .; Get-Content file", 'rg -n "$pattern" .',
                                 "rg -n 'literal' . # raw", "Get-Content file", "rg -n --sort modified literal .",
                                 "rg -n --color always literal .", "rg -H --sort path literal .")):
            refused = self.pair(f"rgbad{i}", bad, view)
            self.assertIsNone(refused["savings_tokens"])
            self.assertIn("ambiguous_hint", refused["flags"])
        duplicate = self.pair("rgdup", "rg -n 'literal' .", view + hint + "\n")
        self.assertIsNone(duplicate["savings_tokens"])
        self.assertIn("ambiguous_hint", duplicate["flags"])
        clipped = self.pair("rgclip", "rg -n 'literal' .", "Warning: truncated output\n"+view)
        self.assertIsNone(clipped["savings_tokens"])
        self.assertIn("truncated", clipped["flags"])

    def test_usage_and_scope(self):
        source = {"subagent":{"thread_spawn":{"parent_thread_id":"00000000-0000-4000-8000-000000000001"}}}
        self.scan = SessionScanner(self.home, "child")
        self.scan.feed(ev("session_meta", {"id":"child", "cwd":r"C:\Users\name\Development\rtk-performance\fixture","source":source}), 1)
        self.scan.feed(ev("turn_context", {"model":"gpt-6.2-sol","effort":"high","cwd":r"C:\Users\name\Development\App"}), 2)
        row = self.scan.feed(ev("event_msg", {"type":"token_count","info":{"total_token_usage":{"input_tokens":123,"output_tokens":5,"cached_input_tokens":100},"last_token_usage":{"input_tokens":8}}}), 3)[0]
        self.assertEqual(row["scope"], "rtk_audit")
        self.assertEqual(row["origin"], "subagent")
        self.assertEqual(row["usage"]["input_tokens"], 123)
        self.assertEqual(row["model"], "gpt-6.2-sol")


if __name__ == "__main__":
    unittest.main()
