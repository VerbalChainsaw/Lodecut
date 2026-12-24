"""Exact native previous-to-new Pi/OMP installation without touching a live home."""
import hashlib
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile

old, new = (Path(p).resolve(strict=True) for p in sys.argv[1:])
digest = lambda p: hashlib.sha256(p.read_bytes()).hexdigest()
with tempfile.TemporaryDirectory(prefix="lodecut-pi-migrate-") as tmp:
    home = Path(tmp) / "home"
    scratch = Path(tmp) / "scratch"
    scratch.mkdir()
    pi, omp = home / ".pi" / "agent", home / ".omp" / "agent"
    pi.mkdir(parents=True)
    omp.mkdir(parents=True)
    env = {k: v for k, v in os.environ.items()
           if not k.startswith(("LODECUT_", "RTK_", "CODEX_RTK_"))}
    env.update(HOME=str(home), USERPROFILE=str(home), PI_CODING_AGENT_DIR=str(pi),
               APPDATA=str(home / "AppData" / "Roaming"), LOCALAPPDATA=str(home / "AppData" / "Local"),
               LODECUT_STATE_DIR=str(home / "state"), TEMP=str(scratch), TMP=str(scratch), TMPDIR=str(scratch))
    def run(exe, *args, ok=True):
        proc = subprocess.run([str(exe), *args], env=env, cwd=home, capture_output=True, timeout=45)
        if ok:
            assert proc.returncode == 0, (args, proc.stdout, proc.stderr)
        else:
            assert proc.returncode != 0 and b"belongs to something else" in proc.stderr, (args, proc.stdout, proc.stderr)
        return proc
    run(old, "setup", "install", "pi", "omp")
    runtime = home / ".lodecut" / ("lodecut.exe" if os.name == "nt" else "lodecut")
    pi_file, omp_file = [p / "extensions" / "lodecut.ts" for p in (pi, omp)]
    prior = {f: f.read_bytes() for f in (pi_file, omp_file)}
    assert digest(runtime) == digest(old)
    # The old file with a changed byte is not owned, even if the marker remains.
    modified = prior[pi_file] + b"// user edit\n"
    pi_file.write_bytes(modified)
    run(new, "setup", "plan", "install", "pi", "omp", ok=False)
    run(new, "setup", "install", "pi", "omp", ok=False)
    assert pi_file.read_bytes() == modified and omp_file.read_bytes() == prior[omp_file] and digest(runtime) == digest(old)
    pi_file.write_bytes(prior[pi_file])
    # Check the same generated script in the opposite line-ending form.
    opposite = prior[omp_file].replace(b"\r\n", b"\n")
    if opposite == prior[omp_file]:
        opposite = opposite.replace(b"\n", b"\r\n")
    omp_file.write_bytes(opposite)
    run(new, "setup", "plan", "install", "pi", "omp")
    assert digest(runtime) == digest(old) and pi_file.read_bytes() == prior[pi_file] and omp_file.read_bytes() == opposite
    run(new, "setup", "install", "pi", "omp")
    assert digest(runtime) == digest(new)
    assert b'tool_execution_end' in pi_file.read_bytes() and b'tool_execution_end' in omp_file.read_bytes()
    installed = {f: f.read_bytes() for f in (pi_file, omp_file)}
    run(new, "setup", "install", "pi", "omp")
    assert all(f.read_bytes() == b for f, b in installed.items())
    run(new, "setup", "remove", "pi", "omp")
    assert not pi_file.exists() and not omp_file.exists() and not runtime.exists()
    print(json.dumps(dict(old=digest(old), new=digest(new), pi=True, omp=True,
                          line_endings=True, preview_unchanged=True, user_edit_refused=True,
                          native_upgrade=True, repeated_install=True, clean_remove=True)))
