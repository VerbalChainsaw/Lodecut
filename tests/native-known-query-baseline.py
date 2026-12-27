"""Offline known-selector baseline for the existing native ripgrep A/B.
Usage: python tests/native-known-query-baseline.py CANDIDATE RIPGREP_CHECKOUT
No AI requests. The ordinary producer scans exactly the same bounded history,
including an actual out-of-window missing-ID control. Candidate orchestration
also returns all needed evidence in one response, without model retrieval turns.
"""
import hashlib
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import time

PIN = "af60c2de9d85e7f3d81c78601669468cf02dabab"
POSITIONS = (75, 82, 89, 96, 103, 110, 117, 124)

def run(args, **kw):
    p = subprocess.run(args, capture_output=True, timeout=30, **kw)
    if p.returncode:
        raise RuntimeError(f"{args[0]} exited {p.returncode}: {p.stderr[:180]!r}")
    return p.stdout

def history(repo, count):
    data = run(["git", "-C", repo, "log", "-n", str(count),
                "--format=%H%x09%ad%x09%s", "--date=short", PIN])
    rows = []
    for line in data.decode("utf-8").splitlines():
        h, d, s = line.split("\t", 2)
        rows.append(dict(commit=h[:12], date=d, subject=s))
    if len(rows) != count or len({r["commit"] for r in rows}) != count:
        raise ValueError("unexpected bounded history or ambiguous commit prefix")
    return rows

def ndjson(rows):
    return b"".join((json.dumps(r, ensure_ascii=False, separators=(",", ":")) + "\n").encode() for r in rows)

def select(rows, wanted, missing):
    by_id = {r["commit"]: r for r in rows}
    def fields(r):
        return {k: r[k] for k in ("date", "subject")}
    return dict(first=rows[0], records={i: fields(by_id[i]) if i in by_id else None for i in wanted},
                absent_subject=by_id[missing]["subject"] if missing in by_id else None)

def encode(obj):
    return (json.dumps(obj, ensure_ascii=False, separators=(",", ":")) + "\n").encode()

if sys.argv[1] == "--produce":
    rows = history(sys.argv[2], 130)
    result = encode(select(rows, sys.argv[3:-1], sys.argv[-1])) if len(sys.argv) > 3 else ndjson(rows)
    sys.stdout.buffer.write(result)
    sys.exit(0)

exe, repo = map(lambda s: str(Path(s).resolve()), sys.argv[1:3])
assert run(["git", "-C", repo, "rev-parse", "HEAD"]).decode().strip() == PIN
rows = history(repo, 260)
wanted = [rows[i]["commit"] for i in POSITIONS]
missing = rows[200]["commit"]
raw = ndjson(rows[:130])
gold = encode(select(rows[:130], wanted, missing))
assert select(rows[:130], wanted, missing)["absent_subject"] is None
assert select(rows, wanted, missing)["absent_subject"] is not None
assert hashlib.sha256(raw).hexdigest() == "893de8cf8d456d7ac499e6aaf1e46ea3d0ab2440b62e19ec9ce05b8eefed43b1"
producer = [sys.executable, str(Path(__file__).resolve()), "--produce", repo]
query = producer + wanted + [missing]
def timed(fn):
    start = time.perf_counter()
    b = fn()
    return b, round((time.perf_counter() - start) * 1000, 2)

out = {"pin": PIN, "binary_sha256": hashlib.sha256(Path(exe).read_bytes()).hexdigest(),
       "raw_bytes": len(raw), "raw_sha256": hashlib.sha256(raw).hexdigest(),
       "answer_bytes": len(gold), "answer_sha256": hashlib.sha256(gold).hexdigest(), "runs": []}
try:
    import tiktoken
    tok = tiktoken.get_encoding("o200k_base")
except ImportError:
    tok = None
with tempfile.TemporaryDirectory(prefix="lodecut-known-") as temp:
    env = {**os.environ, "LODECUT_STATE_DIR": str(Path(temp) / "state")}
    for k in ("LODECUT_DISABLE", "LODECUT_RECALL_DISABLE", "RTK_RECALL", "RTK_TEE"):
        env.pop(k, None)
    # Alternate order to reduce process/cache bias. Each recoverable arm gets a fresh store.
    for index in range(3):
        env["LODECUT_STATE_DIR"] = str(Path(temp) / f"state-{index}")
        calls = {}
        def stock():
            return run(query)
        def direct():
            return run([exe, "run", "--", *query], env=env)
        def capture_recover():
            preview = run([exe, "run", "--pages-preview", "--", *producer], env=env)
            assert b"Selective preview" in preview
            # Recall is performed inside the same tool invocation, not exposed as
            # additional model turns. Match the full snapshot hash before selecting.
            recovered = run([exe, "recall", hashlib.sha256(raw).hexdigest()[:32]], env=env)
            assert recovered == raw
            calls["private_preview_bytes"] = len(preview)
            calls["private_recall_bytes"] = len(recovered)
            return encode(select([json.loads(l) for l in recovered.splitlines()], wanted, missing))
        routes = [("stock", stock), ("lodecut_direct", direct), ("lodecut_capture_recover", capture_recover)]
        routes = routes[index:] + routes[:index]
        for label, fn in routes:
            answer, ms = timed(fn)
            assert answer == gold, (label, answer[:100])
            out["runs"].append({"repeat": index + 1, "route": label, "ms": ms,
                                "bytes": len(answer), "exact": True, **(calls if label.endswith("recover") else {})})
out["o200k_raw"] = len(tok.encode(raw.decode())) if tok else None
out["o200k_answer"] = len(tok.encode(gold.decode())) if tok else None
print(json.dumps(out, indent=2))
