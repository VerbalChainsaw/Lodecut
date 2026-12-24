"""Paired local ripgrep replay through the native Search wrapper, no model or user profile.

Capture on each operating system, then score with tiktoken where installed. The
fixture is public/synthetic; the terminal commands, exit status, store and recall
are real. No producer is re-run to satisfy a stored-result lookup.
"""
import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import tempfile

HANDLE = re.compile(rb"recall ([a-f0-9]{32}) --full")
PREFIX = "components/platform/long-investigation/code-adapter/contracts/terminal-results"


def sha(b):
    return hashlib.sha256(b).hexdigest()


def run(args, cwd, env):
    return subprocess.run(args, cwd=cwd, env=env, capture_output=True, timeout=20)


def unpack(data):
    lines = data.splitlines(keepends=True)
    assert lines[0].startswith((b"@LDC-RG-1 ", b"@LDC-RG-2 "))
    assert HANDLE.search(lines[1])
    root, suffix, path = b"", b"", None
    marker = b"@LDC-FILE "
    if lines[0].startswith(b"@LDC-RG-2 "):
        assert lines[2].startswith(b"@LDC-ROOT ")
        root = json.loads(lines[2][len(b"@LDC-ROOT "):]).encode()
        lines = lines[3:]
        if lines[0].startswith(b"@LDC-TAIL "):
            suffix = json.loads(lines[0][len(b"@LDC-TAIL "):]).encode()
            lines = lines[1:]
        marker = b"@F "
    else:
        lines = lines[2:]
    raw = []
    for line in lines:
        if line.startswith(marker):
            path = root + json.loads(line[len(marker):]).encode() + suffix
        else:
            assert path and re.match(rb"^[1-9][0-9]*:", line)
            raw.append(path + b":" + line)
    return b"".join(raw)


def capture(base, candidate, output):
    rg = shutil.which("rg")
    assert rg
    binaries = [base.resolve(strict=True), candidate.resolve(strict=True)]
    with tempfile.TemporaryDirectory(prefix="lodecut-search-successor-") as tmp:
        workspace = Path(tmp)
        env = {k: v for k, v in os.environ.items() if not k.startswith(("LODECUT_", "CODEX_RTK_"))
               and k not in {"RTK_RECALL", "RTK_TEE", "RIPGREP_CONFIG_PATH"}}
        env["LODECUT_OBSERVE_DISABLE"] = "1"
        cases = []
        for name, files, rows, deep in (("small", 2, 3, False), ("diverse", 80, 1, False),
                                       ("deep-unique", 160, 1, True), ("deep-repeated", 80, 16, True)):
            cwd = workspace / name
            for i in range(files):
                folder = cwd / (f"{PREFIX}/module-{i:03}" if deep else f"module-{i:03}")
                folder.mkdir(parents=True)
                data = "".join(f"needle READY_{i:03}_{j:03} evidence={sha(f'{i}:{j}'.encode())[:12]}\n"
                               for j in range(rows))
                (folder / "verification-cases.txt").write_bytes(data.encode())
            anchor = f"READY_{files//2:03}_{rows//2:03}"
            argv = [rg, "-n", "-H", "--color", "never", "--sort", "path", "needle", "."]
            raw = run(argv, cwd, env)
            assert raw.returncode == 0 and not raw.stderr
            heading = run(argv[:3] + ["--heading"] + argv[3:], cwd, env)
            assert heading.returncode == 0 and not heading.stderr
            captured = cwd / "saved.out"
            captured.write_bytes(raw.stdout)
            planned = run([rg, "-F", "--color", "never", anchor, "saved.out"], cwd, env)
            assert planned.returncode == 0 and anchor.encode() in planned.stdout
            captured.unlink()
            arms = []
            for i, binary in enumerate(binaries):
                isolated = dict(env, LODECUT_STATE_DIR=str(workspace / f"state-{name}-{i}"))
                actual = run([str(binary), "terminal", "Search", "--", *argv], cwd, isolated)
                assert actual.returncode == raw.returncode and actual.stderr == raw.stderr
                displayed = actual.stdout
                lookup, query, full = "", b"", None
                if displayed.startswith((b"@LDC-RG-1 ", b"@LDC-RG-2 ")):
                    assert unpack(displayed) == raw.stdout
                    ident = HANDLE.search(displayed).group(1).decode()
                    rv = run([str(binary), "recall", ident, "--full"], cwd, isolated)
                    assert rv.returncode == 0 and rv.stdout == raw.stdout
                    full = sha(rv.stdout)
                    # Charge the actual program path printed in the view, not
                    # a fixed shorthand. Known-fact capture is measured separately.
                    command = displayed.split(b"[full output: ", 1)[1].split(b" --full]", 1)[0]
                    lookup = command.decode() + f" --find '{anchor}'"
                    rv = run([str(binary), "recall", ident, "--find", anchor], cwd, isolated)
                    assert rv.returncode == 0 and anchor.encode() in rv.stdout
                    query = rv.stdout
                else:
                    assert displayed == raw.stdout
                arms.append(dict(view=displayed.decode(), lookup=lookup, query=query.decode(), full_sha=full))
            cases.append(dict(name=name, rows=files*rows, raw=raw.stdout.decode(), heading=heading.stdout.decode(),
                              anchor=anchor, planned=planned.stdout.decode(), arms=arms))
        output.write_text(json.dumps(dict(os=os.name, binary_sha=[sha(x.read_bytes()) for x in binaries],
                                          cases=cases), ensure_ascii=False), encoding="utf-8")


def score(path, output):
    import tiktoken
    enc = tiktoken.get_encoding("o200k_base")
    token = enc.encode_ordinary
    count = lambda s: len(token(s))
    def clipped(s):
        ids = token(s)
        return s if len(ids) <= 4096 else enc.decode(ids[:2038])+ "\n[modeled middle omitted]\n"+enc.decode(ids[-2038:])
    data = json.loads(path.read_text(encoding="utf-8"))
    cases = []
    for c in data["cases"]:
        anchor = c["anchor"]
        raw, heading = c["raw"], c["heading"]
        # Planned retrieval knows one middle fact up front; not equivalent to
        # full search browsing. Count both command strings and the actual row.
        planned = sum(map(count, ("rg -n -H needle . > saved.out", f"rg -F {anchor} saved.out", c["planned"])))
        r = dict(case=c["name"], rows=c["rows"], raw_tokens=count(raw), heading_tokens=count(heading),
                 raw_middle_visible=anchor in clipped(raw), known_fact_native_tokens=planned)
        for arm, entry in zip(("baseline", "successor"), c["arms"]):
            view = entry["view"]
            visible = anchor in clipped(view)
            cost = 0 if visible or not entry["lookup"] else count(entry["lookup"]) + count(entry["query"])
            r[arm] = dict(full_view_tokens=count(view), modeled_view_tokens=count(clipped(view)),
                          retrieval_tokens_when_needed=cost, middle_available=visible or cost > 0,
                          modeled_total_when_available=count(clipped(view))+cost if visible or cost > 0 else None,
                          fully_recovered=entry["full_sha"] is not None, exact_sha=entry["full_sha"])
        cases.append(r)
    report = dict(os=data["os"], binary_sha=data["binary_sha"], tokenizer="o200k_base", cases=cases,
                  scope="Native output and one explicit narrow lookup if modeled host clipping hides the fact. No whole-session billing or model task claim.")
    output.write_text(json.dumps(report, indent=2)+"\n", encoding="utf-8")
    print(json.dumps(report))


if __name__ == "__main__":
    p = argparse.ArgumentParser(description=__doc__)
    subs = p.add_subparsers(dest="mode", required=True)
    cap = subs.add_parser("capture")
    for arg in ("baseline", "candidate", "output"):
        cap.add_argument(arg, type=Path)
    sc = subs.add_parser("score")
    for arg in ("capture", "output"):
        sc.add_argument(arg, type=Path)
    args = p.parse_args()
    if args.mode == "capture":
        capture(args.baseline, args.candidate, args.output)
    else:
        score(args.capture, args.output)
