"""Exercise installed Codex and Claude registrations without model calls or live profiles."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import tempfile
import uuid

HINT = re.compile(rb"recall ([a-f0-9]{32}) --full")
HOSTS = ("codex", "claude", "gemini", "qwen", "copilot", "opencode", "pi", "omp")


def verify(exe, source):
    with tempfile.TemporaryDirectory(prefix="lodecut-successor-hosts-") as tmp:
        root = Path(tmp)
        home = root/"home"; home.mkdir()
        proj = root/"project"; proj.mkdir()
        env = {k: v for k, v in os.environ.items()
               if not k.startswith(("LODECUT_", "CODEX_RTK_", "RTK_"))
               and k not in {"RIPGREP_CONFIG_PATH", "XDG_CONFIG_HOME", "COPILOT_HOME", "CLAUDE_CONFIG_DIR", "CODEX_HOME"}}
        env.update(HOME=str(home), USERPROFILE=str(home), POWERSHELL_TELEMETRY_OPTOUT="1")
        for folder in (".codex", ".claude", ".gemini", ".qwen", ".copilot", ".config/opencode", ".pi/agent", ".omp/agent"):
            (home/folder).mkdir(parents=True)
        (home/".claude/settings.json").write_text('{"includeCoAuthoredBy":false}\n')
        env["CODEX_HOME"] = str(home/".codex")
        env["CLAUDE_CONFIG_DIR"] = str(home/".claude")
        if os.name == "nt":
            stage = root/"package"
            (stage/"scripts").mkdir(parents=True)
            (stage/"src").mkdir()
            for f in ("pre.cjs", "auto.ps1", "lodecut.cjs", "SKILL.md", "pipeline.toml"):
                shutil.copy2(source/"src"/f, stage/"src"/f)
            shutil.copy2(source/"scripts/install.ps1", stage/"scripts/install.ps1")
            current = Path(shutil.copy2(exe, stage/"src/lodecut.exe"))
            shell = [shutil.which("pwsh"), "-NoProfile", "-NonInteractive", "-Command"]
        else:
            # WSL often reads a candidate ELF delivered by Windows. The
            # executable/profile and its default recall state must be native.
            current = Path(shutil.copy2(exe, root/"lodecut"))
            current.chmod(0o700)
            shell = ["/bin/sh", "-c"]
        def run(args, input=None):
            return subprocess.run([str(x) for x in args], cwd=proj, env=env, input=input, capture_output=True, timeout=70)
        def ok(args, input=None):
            p = run(args, input)
            assert p.returncode == 0, (args, p.returncode, p.stdout, p.stderr)
            return p.stdout
        suffix = ".exe" if os.name == "nt" else ""
        def profiles():
            return {str(p.relative_to(home)): hashlib.sha256(p.read_bytes()).hexdigest()
                    for top in home.glob(".*") for p in top.rglob("*") if p.is_file()}
        before = profiles()
        ok([current, "setup", "plan", "install", *HOSTS])
        assert before == profiles(), "preview changed a host profile"
        ok([current, "setup", "install", *HOSTS])
        doctor = ok([current, "doctor"]).decode()
        assert sum("match the installation receipt" in line for line in doctor.splitlines()) == len(HOSTS), doctor
        config = lambda p: json.loads(p.read_text(encoding="utf-8-sig"))
        codex = home/".codex/skills/lodecut-output"/("lodecut"+suffix)
        claude = home/".claude/lodecut-output"/("lodecut"+suffix)
        digest = hashlib.sha256(exe.read_bytes()).hexdigest()
        assert all(hashlib.sha256(path.read_bytes()).hexdigest() == digest for path in (codex, claude))
        hooks = config(home/".codex/hooks.json")["hooks"]
        registered = hooks["PreToolUse"][0]["hooks"][0]["command"]
        claude_hook = config(home/".claude/settings.json")["hooks"]["PostToolUse"][0]["hooks"][0]
        for i in range(150):
            p = proj/f"deep/terminal/investigation/subsystem/contracts/component-{i:03}/verification-cases.txt"
            p.parent.mkdir(parents=True)
            p.write_bytes(f"needle READY_{i:03}\n".encode())
        rg = shutil.which("rg")
        args = ["-n", "-H", "--color=never", "--sort", "path", "needle", "."]
        command = "rg " + " ".join(args)
        raw = ok([rg, *args])
        event = dict(hook_event_name="PreToolUse", session_id=str(uuid.uuid4()), tool_name="Bash",
                     tool_use_id="verify-local", cwd=str(proj), tool_input=dict(command=command))
        rewrite = json.loads(ok([*shell, registered], json.dumps(event).encode()))["hookSpecificOutput"]["updatedInput"]["command"]
        native = ok([*shell, rewrite])
        assert native.startswith(b"@LDC-RG-2 "), native[:300]
        identity = HINT.search(native)[1].decode()
        assert ok([codex, "recall", identity, "--full"]) == raw
        event.update(hook_event_name="PostToolUse", tool_response=dict(stdout=raw.decode(), stderr="",
                     interrupted=False, isImage=False, exitCode=0))
        updated = json.loads(ok([claude_hook["command"], *claude_hook["args"]], json.dumps(event).encode()))
        view = updated["hookSpecificOutput"]["updatedToolOutput"]["stdout"].encode()
        assert view.startswith(b"@LDC-RG-2 ")
        identity2 = HINT.search(view)[1].decode()
        assert ok([claude, "recall", identity2, "--full"]) == raw
        ok([current, "setup", "remove", *HOSTS])
        assert not codex.exists() and not claude.exists()
        assert config(home/".claude/settings.json")["includeCoAuthoredBy"] is False
        print(json.dumps(dict(platform=os.name, binary_sha=digest, setup_doctor_hosts=len(HOSTS),
                              installed_codex_hook="native search, exact full output recovery",
                              installed_claude_hook="native post-result, byte-exact full recovery",
                              raw_rows=len(raw.splitlines()), no_model=True, uninstall=True), indent=2))


if __name__ == "__main__":
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("candidate", type=Path)
    p.add_argument("--source", type=Path, default=Path(__file__).resolve().parents[2])
    a = p.parse_args()
    verify(a.candidate.resolve(strict=True), a.source.resolve(strict=True))
