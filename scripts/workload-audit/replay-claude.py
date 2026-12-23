"""Replay the historical synthetic Claude Bash output corpus, then score it.
Capture with the native binary on its operating system. Score separately on any
machine with tiktoken; the captured records are synthetic, never live transcripts.
"""
from __future__ import annotations
import argparse
import base64
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess
import tempfile
import shutil

ORDER = ("p1", "p2", "f1", "f2", "g", "x", "c", "p3")
FULL = re.compile(r"recall ([a-f0-9]{12,32})")
KEY = re.compile(r"\bk[0-9a-f]{16}\s+r[0-9a-f]{8}\b")

def cut(text):
    if len(text) <= 10000:
        return text
    return text[:5000] + f"\n\n... [{len(text)-10000} characters truncated] ...\n\n" + text[-5000:]

def captures(corpus, binary, output, program_name=None):
    files = sorted(corpus.glob("*.json"))
    records = [json.loads(p.read_text(encoding="utf-8")) for p in files]
    index = {(r["cmd"], r["state"]): r for r in records}
    commands = sorted({r["cmd"] for r in records})
    if len(files) != 376 or len(index) != 376 or len(commands) != 47:
        raise SystemExit("Expected historical 376-record corpus (47 x 8)")
    manifest = hashlib.sha256()
    for f in files:
        manifest.update(f.name.encode()); manifest.update(b"\0")
        manifest.update(hashlib.sha256(f.read_bytes()).digest())
    with tempfile.TemporaryDirectory(prefix="lodecut-replay-") as temp:
        d = Path(temp)
        exe = d / (program_name or ("lodecut.exe" if os.name == "nt" else "lodecut"))
        shutil.copyfile(binary, exe); exe.chmod(0o700)
        project, home, state = (d / name for name in ("project", "home", "state"))
        for path in (project, home, state):
            path.mkdir(mode=0o700)
        env = {k: v for k, v in os.environ.items() if not k.startswith(("LODECUT_", "CODEX_RTK_"))}
        env.update(HOME=str(home), CLAUDE_CONFIG_DIR=str(home / ".claude"),
                   LODECUT_STATE_DIR=str(state), LODECUT_OBSERVE_DISABLE="1")
        def call(args, data=b""):
            p = subprocess.run([str(exe), *args], input=data, stdout=subprocess.PIPE,
                               stderr=subprocess.PIPE, env=env, cwd=project)
            if p.returncode or p.stderr:
                raise RuntimeError((args[0], p.returncode, p.stderr.decode(errors="replace")[:300]))
            return p.stdout
        def hook(event):
            result = call(["claude-hook"], json.dumps(event).encode())
            return json.loads(result).get("hookSpecificOutput", {}) if result else {}
        captured = []
        for cmd in commands:
            for state_name in ORDER:
                record = index[(cmd, state_name)]
                rb = b"".join(base64.b64decode(chunk[1]) for chunk in record["chunks"])
                raw = rb.decode("utf-8", "replace").rstrip("\n")
                status = record["exit"]
                base = {"tool_name": "Bash", "session_id": "s-1", "cwd": str(project),
                        "permission_mode": "auto", "tool_use_id": f"t{len(captured)+1}",
                        "tool_input": {"command": cmd}}
                rewrite = hook(dict(base, hook_event_name="PreToolUse")).get("updatedInput", {}).get("command")
                view = raw
                if rewrite:
                    m = KEY.search(rewrite)
                    if not m:
                        raise RuntimeError("Unexpected hook rewrite")
                    view = call(["claude-view", *m.group().split()], rb).decode("utf-8", "replace").rstrip("\n")
                if not status:
                    result = hook(dict(base, hook_event_name="PostToolUse",
                                       tool_input={"command": rewrite or cmd},
                                       tool_response={"stdout": view[:30000], "stderr": "", "interrupted": False, "isImage": False}))
                    if not rewrite and len(raw) <= 30000:
                        view = result.get("updatedToolOutput", {}).get("stdout", raw) + result.get("additionalContext", "")
                ids = FULL.findall(view)
                retrieved = None
                if ids:
                    retrieved = call(["recall", ids[-1], "--full"]).decode("utf-8", "replace").rstrip("\n")
                a, b = (cut(raw), cut(view)) if status else (raw if len(raw)<=30000 else raw[:2000], view if len(view)<=30000 else view[:2000])
                captured.append({"cmd":cmd, "state":state_name, "exit":status, "piped":bool(rewrite),
                                 "original":a, "presented":b, "recall":retrieved,
                                 "recall_matches":None if retrieved is None else retrieved==raw})
                if len(captured)%40==0: print("captured", len(captured), flush=True)
        output.write_text(json.dumps({"binary_sha256":hashlib.sha256(binary.read_bytes()).hexdigest(),
                                      "corpus_manifest_sha256":manifest.hexdigest(),"records":captured},
                                     ensure_ascii=False), encoding="utf-8")
        print("capture complete", len(captured))

def score(capture, output):
    import tiktoken
    data=json.loads(capture.read_text(encoding="utf-8"))
    enc=tiktoken.get_encoding("o200k_base")
    groups={}
    for r in data["records"]:
        a,b,c=(len(enc.encode_ordinary(r[k] or "")) for k in ("original","presented","recall"))
        for g in ("all", "failing" if r["exit"] else "passing", r["state"], r["cmd"]):
            row=groups.setdefault(g,{"original":0,"presented":0,"all_full_recall_cost":0})
            row["original"]+=a; row["presented"]+=b; row["all_full_recall_cost"]+=c
    result={"binary_sha256":data["binary_sha256"],"corpus_manifest_sha256":data["corpus_manifest_sha256"],
            "runs":len(data["records"]),"piped":sum(r["piped"] for r in data["records"]),
            "recall_handles":sum(r["recall_matches"] is not None for r in data["records"]),
            "recall_mismatches":[[r["cmd"],r["state"]] for r in data["records"] if r["recall_matches"] is False],
            "groups":groups}
    output.write_text(json.dumps(result,indent=2),encoding="utf-8")
    print(json.dumps({k:v for k,v in result.items() if k!="groups"},indent=2))
    print("all",groups["all"], "output reduction",1-groups["all"]["presented"]/groups["all"]["original"])

if __name__=="__main__":
    p=argparse.ArgumentParser(description=__doc__)
    sub=p.add_subparsers(dest="mode",required=True)
    cap=sub.add_parser("capture");cap.add_argument("corpus",type=Path);cap.add_argument("binary",type=Path);cap.add_argument("output",type=Path);cap.add_argument("--program-name",choices=("lodecut","lodecut.exe"))
    sc=sub.add_parser("score");sc.add_argument("capture",type=Path);sc.add_argument("output",type=Path)
    args=p.parse_args()
    if args.mode=="capture": captures(args.corpus,args.binary,args.output,args.program_name)
    else: score(args.capture,args.output)
