"""Native absent-host, stale ownership and malformed-input boundary checks."""
import hashlib
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile

exe=Path(sys.argv[1]).resolve(strict=True)
with tempfile.TemporaryDirectory(prefix="lodecut-autoconfig-") as tmp:
    root=Path(tmp)
    home=root/"home"; home.mkdir()
    scratch=root/"scratch";scratch.mkdir()
    env={k:v for k,v in os.environ.items() if not k.startswith(("LODECUT_","RTK_","CODEX_RTK_","PI_CODING_AGENT_DIR","OMP_","CODEX_HOME","CLAUDE_CONFIG_DIR","GEMINI_CLI_HOME","COPILOT_HOME","XDG_CONFIG_HOME","DSH_HOME","HERMES_HOME"))}
    env.update(HOME=str(home),USERPROFILE=str(home),APPDATA=str(home/"AppData"/"Roaming"),
               LOCALAPPDATA=str(home/"AppData"/"Local"),TEMP=str(scratch),TMP=str(scratch),
               TMPDIR=str(scratch),PATH=str(root/"no-cli"),LODECUT_STATE_DIR=str(home/"state"))
    def run(*args, input=None, exit=0):
        p=subprocess.run([str(exe),*args],env=env,cwd=home,input=input,capture_output=True,timeout=45)
        assert p.returncode==exit,(args,p.returncode,p.stdout,p.stderr)
        return p
    for args in [("setup","plan","install","omp"),("setup","install","omp")]:
        p=run(*args,exit=1)
        assert b"no detected profile or CLI" in p.stderr
    omp=home/".omp"/"agent"
    runtime=home/".lodecut"/("lodecut.exe" if os.name=="nt" else "lodecut")
    receipt=runtime.parent/".lodecut-install.json"
    for remove_args in [("omp",),()]:
        omp.mkdir(parents=True,exist_ok=True)
        run("setup","install","omp")
        shutil.rmtree(omp)
        before=receipt.read_bytes()
        run("setup","plan","remove",*remove_args)
        assert runtime.exists() and receipt.read_bytes()==before
        run("setup","remove",*remove_args)
        assert not runtime.exists() and not receipt.exists()
    profile=home/".qwen";profile.mkdir()
    settings=profile/"settings.json"
    data=b'{"hooks":'
    settings.write_bytes(data)
    for args in [("setup","plan","install","qwen"),("setup","install","qwen")]:
        run(*args,exit=1)
        assert settings.read_bytes()==data and not runtime.exists()
    # Invalid and oversized input should fail open, with only diagnostic category.
    secret=b"SYNTHETIC_DO_NOT_LOG_0123456789"
    p=run("agent-hook","pi",input=b'{"command":"'+secret)
    assert not p.stdout and secret not in p.stderr
    p=run("agent-hook","pi",input=secret+b"x"*(16*1024*1024))
    assert not p.stdout and secret not in p.stderr
    raw=b"".join(f.read_bytes() for f in (home/"state"/"lodecut-output-state"/"runtime-observations").glob("*.jsonl"))
    events=[json.loads(line) for line in raw.splitlines()]
    assert secret not in raw and {r["event"] for r in events}=={"hook_input_invalid","hook_input_oversize"}
    assert all(set(r)=={"id","at","event","app"} and r["app"]=="pi" for r in events)
    print(json.dumps(dict(binary=hashlib.sha256(exe.read_bytes()).hexdigest(),
          missing_plan_and_apply_refused=True, explicit_stale_removed=True, auto_stale_removed=True,
          plans_read_only=True, malformed_config_preserved=True, hook_fail_open=True,
          log_events=sorted(r["event"] for r in events), payload_absent=True)))
