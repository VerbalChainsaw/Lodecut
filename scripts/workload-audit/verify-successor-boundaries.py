"""Verify real parent/descendant behavior and exact snapshot data on either OS."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess
import sys
import tempfile
import time

FIND = re.compile(rb"recall ([a-f0-9]{12,32}) --full")
NOTICE = b"still running. Anything that process prints from now on is not shown."
PRODUCER = '''import os, pathlib, subprocess, sys
marker = pathlib.Path("producer-runs")
with marker.open("ab") as out:
    out.write(b"ran\\n")
for i in range(160):
    print(f"deep/investigation/common/project/src/component.py:{i+1}:READY_{i:03d} confirmed")
sys.stdout.flush()
sys.stderr.write("separate diagnostic\\n" if not os.environ.get("SEARCH_ONLY") else "")
sys.stderr.flush()
if os.environ.get("DESCENDANT"):
    subprocess.Popen([sys.executable, "-c", "import pathlib,time; time.sleep(4); print('LATE-DESCENDANT', flush=True); p=pathlib.Path('descendants-done'); f=p.open('ab'); f.write(b'done'); f.close()"])
sys.exit(int(os.environ.get("PRODUCER_EXIT", "0")))
'''


def verify(exe, strict):
    with tempfile.TemporaryDirectory(prefix="lodecut-successor-boundary-") as temp:
        d = Path(temp)
        (d / "producer.py").write_text(PRODUCER, encoding="utf-8")
        env = {k: v for k, v in os.environ.items()
               if not k.startswith(("LODECUT_", "CODEX_RTK_")) and k not in {"RTK_RECALL", "RTK_TEE"}}
        env["LODECUT_STATE_DIR"] = str(d / "recall")
        def run(argv, **extra):
            start = time.monotonic()
            p = subprocess.run([str(exe), *argv], cwd=d, env=dict(env, **extra),
                               capture_output=True, timeout=20)
            return p, round(time.monotonic() - start, 3)
        def native(args, receipt, **extra):
            p, elapsed = run([*args, "--receipt", f"{receipt:032x}", "--",
                               sys.executable, "producer.py"], **extra)
            return p, elapsed
        def completion(receipt):
            matches = []
            for f in (d / "recall").rglob("*.jsonl"):
                matches += [r for line in f.read_text().splitlines() if
                            (r := json.loads(line)).get("kind") == "completion" and r.get("id") == f"{receipt:032x}"]
            assert len(matches) == 1, matches
            return matches[0]
        snapshot = ["snapshot", "successor-proof"]
        first, first_seconds = native(snapshot, 1, PRODUCER_EXIT="7")
        again, again_seconds = native(snapshot, 2, PRODUCER_EXIT="7")
        assert first.returncode == again.returncode == 7
        assert first.stderr == again.stderr == b"separate diagnostic" + os.linesep.encode(), (first.stderr, again.stderr)
        same = b"UNCHANGED" in again.stdout
        full = None
        if same:
            handle = FIND.search(again.stdout)
            assert handle
            retrieved, _ = run(["recall", handle[1].decode(), "--full"])
            expected = b"".join(
                f"deep/investigation/common/project/src/component.py:{i+1}:READY_{i:03d} confirmed".encode()
                + os.linesep.encode() for i in range(160))
            assert retrieved.returncode == 0 and retrieved.stdout == expected
            full = hashlib.sha256(retrieved.stdout).hexdigest()
        cut, cut_seconds = native(["terminal", "Search"], 3, DESCENDANT="1", SEARCH_ONLY="1")
        partial, partial_seconds = native(snapshot, 4, DESCENDANT="1")
        after, _ = native(snapshot, 5)
        assert cut.returncode == partial.returncode == after.returncode == 0
        result = dict(platform=os.name, binary_sha256=hashlib.sha256(exe.read_bytes()).hexdigest(),
                      snapshot_first_seconds=first_seconds, snapshot_repeat_seconds=again_seconds,
                      repeat_exact=same and full is not None, exact_full_sha256=full,
                      failure_exit=again.returncode, search_partial_seconds=cut_seconds,
                      search_partial_notice=NOTICE in cut.stdout, search_partial_view=b"@LDC-RG-" in cut.stdout,
                      search_receipt_complete=completion(3)["complete"],
                      snapshot_partial_seconds=partial_seconds, snapshot_partial_notice=NOTICE in partial.stdout,
                      snapshot_late=b"LATE-DESCENDANT" in partial.stdout,
                      snapshot_partial_recall=bool(FIND.search(partial.stdout)),
                      snapshot_receipt_complete=completion(4)["complete"],
                      rerun_after_partial_unchanged=b"UNCHANGED" in after.stdout,
                      executions=(d/"producer-runs").read_bytes().count(b"ran\n"))
        # A deliberately surviving subprocess still owns the temp cwd on
        # Windows. Let that exact helper finish before temporary cleanup.
        done = d / "descendants-done"
        deadline = time.monotonic() + 6
        while (not done.exists() or done.stat().st_size < 8) and time.monotonic() < deadline:
            time.sleep(.05)
        assert done.is_file() and done.read_bytes() == b"donedone", "fixture descendants did not finish"
        time.sleep(.10)
        print(json.dumps(result, indent=2))
        if strict:
            assert (result["repeat_exact"] and result["search_partial_notice"] and not result["search_partial_view"]
                    and not result["search_receipt_complete"] and result["snapshot_partial_notice"]
                    and not result["snapshot_late"] and not result["snapshot_partial_recall"]
                    and not result["snapshot_receipt_complete"] and not result["rerun_after_partial_unchanged"]
                    and result["executions"] == 5), result


if __name__ == "__main__":
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("binary", type=Path)
    p.add_argument("--strict", action="store_true")
    a = p.parse_args()
    verify(a.binary.resolve(strict=True), a.strict)
