"""Bounded offline compression qualification through an actual native CLI.

Run: python -B tests/overnight-compression.py --report <path> [--quick]
No provider calls, profile edits, private inputs or persistent services.
"""
import argparse
import hashlib
import json
import os
from pathlib import Path
import random
import re
import shlex
import shutil
import subprocess
import sys
import tempfile
import time
import traceback

def producer(args):
    path = Path(args[0])
    data = path.read_bytes()
    selectors = [s.encode() for s in args[1:] if s != "--fail"]
    if selectors:
        data = b"".join(line for line in data.splitlines(keepends=True)
                        if any(s in line for s in selectors))
    sys.stdout.buffer.write(data)
    if "--fail" in args:
        sys.stderr.buffer.write(b"synthetic producer refused\n")
        return 7
    return 0

if len(sys.argv) > 1 and sys.argv[1] == "--produce":
    sys.exit(producer(sys.argv[2:]))

parser = argparse.ArgumentParser()
parser.add_argument("--report", required=True, type=Path)
parser.add_argument("--exe", default=shutil.which("lodecut"))
parser.add_argument("--quick", action="store_true")
parser.add_argument("--expect-oversize-preview", action="store_true")
parser.add_argument("--revision", help="exact source revision for externally built native executable")
parser.add_argument("--kind", action="append", help="limit to named corpus types")
args = parser.parse_args()
exe = str(Path(args.exe).resolve())
script = str(Path(__file__).resolve())
try:
    import tiktoken
    enc = tiktoken.get_encoding("o200k_base")
except (ImportError, OSError):
    enc = None

def unit(b):
    return len(enc.encode(b.decode("utf-8"), disallowed_special=())) if enc else len(b)

def invocation(cmd):
    return unit((subprocess.list2cmdline(cmd) if os.name == "nt"
                 else shlex.join(cmd)).encode())

def cost(cmd, out):
    return invocation(cmd) + unit(out)

def run(cmd, env, cwd):
    start = time.monotonic()
    r = subprocess.run(cmd, env=env, cwd=cwd, capture_output=True, timeout=40)
    return r, round((time.monotonic() - start)*1000, 2)

def ok(cmd, env, cwd):
    r, ms = run(cmd, env, cwd)
    assert r.returncode == 0, (cmd[:3], r.returncode, r.stderr[:400])
    assert not r.stderr, (cmd[:3], r.stderr[:400])
    return r.stdout, ms

def digest(b):
    return hashlib.sha256(b).hexdigest()

def mkcase(kind, n, seed):
    rng = random.Random(seed)
    rows = []
    for i in range(n):
        identifier = f"row-{i:06d}"
        family = i % 8
        msg = ("valid result: café 日本語 Ω | literal @0 and -" if kind != "entropy"
               else rng.randbytes(80).hex())
        if kind in ("logs", "no_final_lf", "entropy", "crlf"):
            row = (f"2026-01-01T09:{i//60%60:02d}:{i%60:02d}Z "
                   f"component=worker-{family} {identifier} elapsed_ms={rng.randrange(900)} "
                   f"status={'warning' if i%13==0 else 'ok'} detail={msg} "
                   f"sequence={i} payload={rng.randrange(10**8, 10**9)}").encode()
        else:
            obj = {"record_id": identifier, "source_file_path": f"src/component_{family}/worker.py",
                   "severity": "warning" if i%13 == 0 else "ok",
                   "result_message": msg, "precise_integer": 9007199254740993+i,
                   "nested": {"slot": family, "literal": "@0", "dash": "-"},
                   "elapsed_ms": rng.randrange(900)}
            if i%3 == 1:
                obj["optional"] = None
            if i%3 == 2:
                obj["optional"] = "-"
            if (kind == "oversize" and i == n//2) or (kind == "first_oversize" and i == 0):
                obj["result_message"] = rng.randbytes(2400).hex()
            row = json.dumps(obj, ensure_ascii=False, separators=(",", ":")).encode()
        rows.append(row)
    sep = b"\r\n" if kind == "crlf" else b"\n"
    return sep.join(rows) + (b"" if kind == "no_final_lf" else sep)

def decode_page(page):
    """Independent decoder of visible page grammar, not Lodecut internals."""
    lines = page.decode().splitlines()
    m = re.fullmatch(r"Paged records (\d+)-(\d+) of (\d+); keys (\[.*\]); '-' unquoted = missing", lines[0])
    if not m:
        return None
    start, end, total = map(int, m.groups()[:3])
    keys = json.loads(m[4])
    decoder = json.JSONDecoder()
    dictionary = {}
    rows = []
    for line in lines[1:]:
        d = re.fullmatch(r"D(\d+):(\[.*\])", line)
        if d:
            dictionary[int(d[1])] = json.loads(d[2])
        elif line.startswith("[") and not line.startswith(("[full output:", "[next rows:")) and len(line) > 1 and line[1] in '"-@0123456789{[tfn':
            pos = 1
            row = {}
            for j, key in enumerate(keys):
                if line[pos] == "-" and line[pos+1] in ",]":
                    pos += 1
                elif line[pos] == "@":
                    token = re.match(r"@(\d+)", line[pos:])
                    assert token
                    row[key] = dictionary[j][int(token[1])]
                    pos += len(token[0])
                else:
                    val, pos = decoder.raw_decode(line, pos)
                    row[key] = val
                assert line[pos] == ("]" if j == len(keys)-1 else ","), line[:150]
                pos += 1
            assert pos == len(line)
            rows.append(row)
    assert len(rows) == end-start+1, (start, end, len(rows))
    return start, end, total, rows

def verify_case(kind, n, seed, state, root):
    raw = mkcase(kind, n, seed)
    source = root / "corpus.txt"
    source.write_bytes(raw)
    env = {**os.environ, "LODECUT_STATE_DIR": str(state)}
    for k in ("LODECUT_DISABLE", "LODECUT_RECALL_DISABLE", "RTK_RECALL", "RTK_TEE"):
        env.pop(k, None)
    base = [sys.executable, "-B", script, "--produce", str(source)]
    actual, raw_ms = ok(base, env, root)
    assert actual == raw
    lines = raw.splitlines()
    wanted = [f"row-{n-1:06d}", f"row-{n//2:06d}", "row-999999"]
    known = [f"row-{0:06d}", "row-999999"]
    early = [line for line in lines if known[0].encode() in line]
    late = [line for line in lines if any(k.encode() in line for k in wanted)]
    direct_early, _ = ok(base+known, env, root)
    direct_late, _ = ok(base+wanted, env, root)
    assert direct_early.splitlines() == early and direct_late.splitlines() == late
    rawcost = cost(base, raw)
    directcost = cost(base+known, direct_early) + cost(base+wanted, direct_late)
    structured = kind in ("ndjson", "oversize", "first_oversize")
    modes = (["--pages-preview", "--pages"] if structured else ["--focus"])
    result = {"kind": kind, "rows": n, "seed": seed, "sha256": digest(raw),
              "raw_bytes": len(raw), "raw_cost": rawcost, "raw_ms": raw_ms,
              "stock_two_known_queries_cost": directcost, "modes": []}
    for mode in modes:
        opt = [mode] if structured else [mode, "--find", known[0], "--find", known[1],
                                          "--grep", known[0]+"|"+known[1]]
        cmd = [exe, "run", *opt, "--", *base]
        view, elapsed = ok(cmd, env, root)
        initial = cost(cmd, view)
        item = {"mode": mode, "initial_cost": initial, "initial_bytes": len(view),
                "elapsed_ms": elapsed, "reduced": view != raw}
        if args.expect_oversize_preview and kind == "oversize" and mode == "--pages-preview":
            assert view != raw, "later oversized row made otherwise useful selection raw"
            assert b"continuation not offered" in view and b"[next rows:" not in view
        if kind == "first_oversize":
            assert view == raw, "first oversized row cannot fit a preview"
        if mode == "--pages" and kind in ("oversize", "first_oversize"):
            assert view == raw, "exhaustive mode must not promise an impossible walk"
        if view == raw:
            item.update(later_cost=initial, full_cost=initial, recovered=True)
        else:
            hid = digest(raw)[:32]
            assert hid.encode() in view, view[:300]
            fullcmd = [exe, "recall", hid, "--full"]
            exact, _ = ok(fullcmd, env, root)
            assert exact == raw, "original byte identity"
            item["full_cost"] = initial + cost(fullcmd, exact)
            item["recovered"] = True
            if structured:
                decoded = decode_page(view)
                if decoded is not None:
                    start, end, total, rows = decoded
                    assert start == 1 and total == n
                    assert rows == [json.loads(x) for x in lines[:end]]
                    item["visible_rows_verified"] = len(rows)
                else:
                    end = 0
                    item["visible_rows_verified"] = None
            else:
                assert b"1=1 2=0 3=1" in view, view[:500]
                assert b"1: "+early[0] in view
                assert known[1].encode() not in raw
                item["visible_rows_verified"] = 1
            # Retrieval for still-needed rows, plus the explicit absent control.
            missing = [k for k in wanted if k.encode() not in view]
            regex = "|".join(re.escape(k) for k in missing)
            q = [exe, "recall", hid, "--grep", regex]
            recovered, _ = ok(q, env, root)
            expected = [line for line in lines if any(k.encode() in line for k in missing)]
            # A no-match response may be a diagnostic rather than empty stdout.
            if expected:
                assert recovered.splitlines() == expected, (kind, mode, recovered[:300], expected[:1])
            else:
                assert not recovered or b"no match" in recovered.lower(), recovered[:300]
            item["later_selected_rows"] = len(expected)
            item["later_cost"] = initial + cost(q, recovered)
            # A complete page walk verifies every visible structured record and charges each continuation.
            if structured and decoded is not None and n <= 384 and kind == "ndjson":
                page = view
                running = initial
                count = end
                while count < n:
                    next_page = re.search(rb"recall ([a-f0-9]{32}) (--table-(?:dict-)?page) (\d+)", page)
                    assert next_page, page[-300:]
                    assert int(next_page[3]) == count+1
                    p = [exe, "recall", hid, next_page[2].decode(), next_page[3].decode()]
                    page, _ = ok(p, env, root)
                    head, tail, total, rows = decode_page(page)
                    assert head == count+1 and total == n
                    assert rows == [json.loads(x) for x in lines[head-1:tail]]
                    assert tail >= head
                    running += cost(p,page)
                    count = tail
                item["complete_page_walk_cost"] = running
                item["complete_page_walk_rows"] = n
        # Independent producer failure, raw opt-out, and machine-facing default.
        failure = base+["--fail"]
        x, _ = run(failure, env, root)
        y, _ = run([exe,"run",*opt,"--",*failure], env, root)
        assert x.returncode == 7 and (x.returncode,x.stdout,x.stderr)==(y.returncode,y.stdout,y.stderr)
        original, _ = ok([exe,"run","--raw","--",*base],env,root)
        assert original == raw
        if structured:
            unmarked, _ = ok([exe,"run","--",*base],env,root)
            assert unmarked == raw
        item["failure_and_raw_exact"] = True
        item["machine_default_exact"] = structured
        result["modes"].append(item)
    return result

def save():
    args.report.parent.mkdir(parents=True, exist_ok=True)
    draft = args.report.with_suffix(".tmp")
    draft.write_text(json.dumps(report, indent=2, ensure_ascii=False), encoding="utf-8")
    draft.replace(args.report)

report = {"platform": sys.platform, "exe_sha256": digest(Path(exe).read_bytes()),
          "revision": args.revision or subprocess.check_output(["git","-C",str(Path(script).parent.parent),"rev-parse","HEAD"]).decode().strip(),
          "unit": "o200k_base proxy tokens including argv" if enc else "UTF-8 bytes including argv",
          "status":"running", "cases":[], "failures":[]}
with tempfile.TemporaryDirectory(prefix="lc-night-") as tmp:
    root = Path(tmp)
    plan = [(kind,n,seed) for kind in (args.kind or ("logs","no_final_lf","crlf","entropy","ndjson","oversize","first_oversize"))
            for n in ((24,96) if args.quick else (24,96,384,1024))
            for seed in ((11,) if args.quick else (11,71,181))]
    report["planned"]=len(plan)
    save()
    for index, (kind,n,seed) in enumerate(plan):
        try:
            state=root/f"state-{index:03d}"
            record=verify_case(kind,n,seed,state,root)
            report["cases"].append(record)
            print("PASS",kind,n,seed,flush=True)
        except Exception as e:
            report["failures"].append({"kind":kind,"rows":n,"seed":seed,"error":str(e),"trace":traceback.format_exc(limit=4)})
            print("FAIL",kind,n,seed,repr(e),flush=True)
        save()
report["status"]="complete" if not report["failures"] else "failed"
save()
sys.exit(1 if report["failures"] else 0)
