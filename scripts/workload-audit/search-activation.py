"""Bounded public search/activation benchmark using the actual registered hook contract."""
from __future__ import annotations

import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import statistics
import subprocess
import time
import uuid

import tiktoken

ENC = tiktoken.get_encoding("o200k_base")
HINT = re.compile(rb"recall ([a-f0-9]{32}) --full")
CAP = 4096


def tokens(value):
    if isinstance(value, bytes):
        value = value.decode("utf-8", "replace")
    return len(ENC.encode_ordinary(value))


def digest(data):
    return hashlib.sha256(data).hexdigest()


def ps_quote(value):
    return "'" + str(value).replace("'", "''") + "'"


def run(argv, cwd, env, payload=None):
    return subprocess.run([str(x) for x in argv], cwd=cwd, env=env,
                          input=payload, capture_output=True, timeout=60)


def hook(exe, command, cwd, env):
    event = dict(hook_event_name="PreToolUse", tool_name="Bash",
                 session_id="6794133a-e031-41a5-893f-487d80c5eaa3",
                 tool_use_id="call_" + uuid.uuid4().hex, cwd=str(cwd),
                 tool_input={"command": command})
    start = time.perf_counter_ns()
    result = run([exe], cwd, env, json.dumps(event).encode())
    ms = (time.perf_counter_ns() - start) / 1e6
    assert result.returncode == 0 and not result.stderr
    updated = json.loads(result.stdout)["hookSpecificOutput"]["updatedInput"]["command"] if result.stdout else command
    return updated, ms


def decode_view(view):
    lines = view.splitlines(keepends=True)
    assert lines[0].startswith(b"@RTK-RG-1 ") and HINT.search(lines[1])
    path = None
    rows = []
    for line in lines[2:]:
        if line.startswith(b"@RTK-FILE "):
            path = json.loads(line[len(b"@RTK-FILE "):]).encode("utf-8")
        else:
            assert path is not None and re.match(rb"^[0-9]+:", line)
            rows.append(path + b":" + line)
    return b"".join(rows)


def clipped(value):
    ids = ENC.encode_ordinary(value.decode("utf-8", "replace"))
    if len(ids) <= CAP:
        return value
    return (ENC.decode(ids[:2038]) + "\n[modeled middle omitted]\n" +
            ENC.decode(ids[-2038:])).encode()


def fixture(path, files, rows):
    path.mkdir(parents=True)
    for f in range(files):
        folder = path / f"component_{f:03d}" / "long_component_name_for_repeated_terminal_paths"
        folder.mkdir(parents=True)
        body = "\n".join(f"needle READY_{f:03d}_{r:04d} evidence={digest(f'{f}:{r}'.encode())[:12]} status=ready"
                         for r in range(rows)) + "\n"
        (folder / "fixture.txt").write_bytes(body.encode())
    return f"READY_{files//2:03d}_{rows//2:04d}"


def measure_case(exe, base, name, files, rows, env):
    cwd = base / name
    anchor = fixture(cwd, files, rows)
    args = ["rg", "-n", "-H", "--color", "never", "--sort", "path", "needle", "."]
    command = " ".join(args)
    raw = run(args, cwd, env)
    assert raw.returncode == 0 and not raw.stderr
    heading_args = args[:3] + ["--heading"] + args[3:]
    heading = run(heading_args, cwd, env)
    assert heading.returncode == 0 and not heading.stderr
    wrapped, _ = hook(exe, command, cwd, env)
    assert "-Structured Search" in wrapped
    shown = run(["pwsh", "-NoProfile", "-NonInteractive", "-Command", wrapped], cwd, env)
    assert shown.returncode == raw.returncode and shown.stderr == raw.stderr
    view = shown.stdout
    compressed = view.startswith(b"@RTK-RG-1 ")
    recovery = 0
    if compressed:
        assert decode_view(view) == raw.stdout
        ident = HINT.search(view)[1].decode()
        full = run([exe, "recall", ident, "--full"], cwd, env)
        assert full.returncode == 0 and full.stdout == raw.stdout
        assert digest(raw.stdout)[:32] == ident
        if anchor.encode() not in clipped(view):
            lookup = f"& {ps_quote(exe)} recall {ident} --find {ps_quote(anchor)}"
            result = run(["pwsh", "-NoProfile", "-NonInteractive", "-Command", lookup], cwd, env)
            assert result.returncode == 0 and anchor.encode() in result.stdout
            recovery = tokens(lookup) + tokens(result.stdout)
    else:
        assert view == raw.stdout
    # Decode native heading controls into the exact same ordered row grammar.
    rebuilt, path = [], None
    for line in heading.stdout.splitlines(keepends=True):
        if not line.strip():
            path = None
        elif path is None:
            path = line.rstrip(b"\r\n")
        else:
            rebuilt.append(path + b":" + line)
    assert b"".join(rebuilt) == raw.stdout
    capture = cwd / "captured.txt"
    capture.write_bytes(raw.stdout)
    query = run(["rg", "-F", "--color", "never", anchor, "captured.txt"], cwd, env)
    assert query.returncode == 0 and anchor.encode() in query.stdout
    return dict(case=name, rows=files*rows, status=shown.returncode, exact=True,
                transformed=compressed, raw_tokens=tokens(command)+tokens(raw.stdout),
                heading_tokens=tokens(" ".join(heading_args))+tokens(heading.stdout),
                view_tokens=tokens(command)+tokens(view),
                modeled_capped_view_tokens=tokens(command)+tokens(clipped(view)),
                recovery_tokens=recovery, middle_fact_available=anchor.encode() in clipped(view) or recovery > 0,
                planned_capture_query_tokens=tokens(command+" > captured.txt")+tokens("rg -F --color never "+anchor+" captured.txt")+tokens(query.stdout),
                raw_sha256=digest(raw.stdout), view_sha256=digest(view))


def measure_latency(exe, baseline, root, env):
    commands = ("Get-Content fixture.txt", "git status", "rg -n -H needle .",
                "python -B -m unittest -v test.test_textwrap")
    result = {}
    for command in commands:
        values = {"on": [], "off": [], "baseline": []}
        arms = [("on", exe, env), ("off", exe, dict(env, CODEX_RTK_OBSERVE_DISABLE="1"))]
        if baseline:
            arms.append(("baseline", baseline, env))
        for arm, binary, settings in arms:
            hook(binary, command, root, settings)
        for i in range(30):
            for arm, binary, settings in (arms if i % 2 == 0 else reversed(arms)):
                _, ms = hook(binary, command, root, settings)
                values[arm].append(ms)
        result[command] = {name: dict(samples_ms=samples, median_ms=statistics.median(samples),
                                       p95_ms=sorted(samples)[28])
                           for name, samples in values.items() if samples}
    return result


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--candidate", type=Path, required=True)
    parser.add_argument("--baseline", type=Path)
    parser.add_argument("--output", type=Path, required=True)
    args = parser.parse_args()
    exe, root = args.candidate.resolve(), args.output.resolve()
    baseline = args.baseline.resolve() if args.baseline else None
    root.mkdir(parents=True, exist_ok=False)
    env = {k: v for k, v in os.environ.items() if k not in
           ("CODEX_RTK_DISABLE", "CODEX_RTK_OBSERVE_DISABLE", "CODEX_RTK_RECALL_DISABLE",
            "RIPGREP_CONFIG_PATH", "RTK_RECALL", "RTK_TEE")}
    env["CODEX_RTK_STATE_DIR"] = str(root / "state")
    cases = [measure_case(exe, root, *spec, env) for spec in
             (("short", 2, 3), ("ordinary", 6, 7), ("diverse", 80, 1), ("long", 12, 120))]
    assert not cases[0]["transformed"] and not cases[2]["transformed"]
    receipt = dict(candidate_sha256=digest(exe.read_bytes()), cases=cases,
                   baseline_sha256=digest(baseline.read_bytes()) if baseline else None,
                   hook_latency=measure_latency(exe, baseline, root, env))
    (root / "results.json").write_text(json.dumps(receipt, indent=2), encoding="utf-8")
    print(json.dumps({"cases": cases, "latency_medians_ms": {
        command: {key: val["median_ms"] for key, val in arms.items()}
        for command, arms in receipt["hook_latency"].items()}}, indent=2))


if __name__ == "__main__":
    main()
