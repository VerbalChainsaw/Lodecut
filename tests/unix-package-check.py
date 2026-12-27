"""Check a Linux or macOS Core download of Lodecut on the computer that it is for.

python3 tests/unix-package-check.py Lodecut-vX-core-PLATFORM-ARCH.tar.gz VERSION [--old LODECUT-1.6.0]

It works in a new scratch folder and home, and does not touch the real Codex or
Claude Code. It needs bash, Node and npm. --old names the program of 1.6.0, for the
check of the upgrade. The exit status is 0 when nothing failed.
"""
import argparse
import hashlib
import json
import os
from pathlib import Path
import platform
import re
import shutil
import subprocess
import sys
import tarfile
import tempfile

parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
parser.add_argument("archive", type=Path)
parser.add_argument("version")
parser.add_argument("--old", type=Path)
args = parser.parse_args()
scratch = Path(os.path.realpath(tempfile.mkdtemp(prefix="lodecut-check-")))
failed = 0


def check(name, passed, info=""):
    global failed
    failed += not passed
    print(("ok   " if passed else "FAIL ") + name + ("" if passed or not info else "\n     " + str(info)[-1500:].replace("\n", "\n     ")), flush=True)


def home(name):
    folder = scratch / name
    (folder / ".claude").mkdir(parents=True)
    (folder / ".codex").mkdir()
    return folder


def run(where, *command, cwd=None, given=None, path_prefix=None):
    env = {"HOME": str(where), "PATH": os.environ["PATH"], "LANG": "C.UTF-8"}
    if path_prefix is not None:
        env["PATH"] = str(path_prefix) + os.pathsep + env["PATH"]
    return subprocess.run([str(part) for part in command], cwd=cwd or where, input=given, env=env, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, timeout=120)


def same(path, before):
    return json.loads(path.read_text()) == json.loads(before)


def allowed(folder):
    return json.loads((folder / ".claude/settings.json").read_text())["permissions"]["allow"]


try:
    print(f"{platform.system()} {platform.release()} {platform.machine()}, {args.archive.name}")
    expected = Path(f"{args.archive}.sha256").read_text().split()[0]
    check("the download matches its SHA-256 file", hashlib.sha256(args.archive.read_bytes()).hexdigest() == expected)
    package = scratch / "package"
    package.mkdir()
    subprocess.run(["tar", "-xzf", str(args.archive.resolve()), "-C", str(package)], check=True)
    new = package / "lodecut"
    check("it holds the licenses, the guides and the release notes", all((package / name).is_file() for name in ("LICENSE", "THIRD_PARTY.md", "notices/GO-LICENSE", "docs/INSTALLATION.md", f"docs/RELEASE-{args.version}.md")))
    told = run(scratch, new, "version")
    check(f"it starts and reports {args.version}", told.returncode == 0 and told.stdout.decode().strip() == f"Lodecut {args.version}", told.stdout.decode())

    if args.old:
        user = home("from-160")
        (user / ".claude/settings.json").write_text('{"permissions":{"allow":["Bash(npm test)"]}}')
        run(user, args.old.resolve(), "claude", "install")
        first = allowed(user)
        done = run(user, new, "claude", "install")
        second = allowed(user)
        check("upgrade from 1.6.0: adds the rules that 1.6.0 left out", first == ["Bash(npm test)"] and done.returncode == 0 and second[:2] == ["Bash(npm test)", "Bash(set -o pipefail)"] and sum("claude-view *" in rule for rule in second) == 1 and sum("recall *" in rule for rule in second) == 1, second)
        run(user, new, "claude", "uninstall")
        check("upgrade from 1.6.0: uninstall takes out only those rules", allowed(user) == ["Bash(npm test)"], allowed(user))

    user = home("home")
    settings, hooks = user / ".claude/settings.json", user / ".codex/hooks.json"
    settings_before = '{"permissions":{"allow":["Bash(npm test)"],"deny":["Bash(rm *)"]},"hooks":{"Stop":[{"hooks":[{"type":"command","command":"echo mine"}]}]},"model":"opus"}'
    hooks_before = '{"hooks":{"PreToolUse":[{"matcher":"^Other$","hooks":[{"type":"command","command":"echo mine"}]}]}}'
    settings.write_text(settings_before)
    hooks.write_text(hooks_before)
    done = run(user, new, "setup", "install", "claude", "codex")
    claude, codex = user / ".claude/lodecut-output/lodecut", user / ".codex/skills/lodecut-output/lodecut"
    check("installs for Claude Code and Codex", done.returncode == 0 and claude.is_file() and codex.is_file() and "claude-hook" in settings.read_text(), done.stdout.decode())
    check("a fresh install adds the rules for its own parts, and keeps the others", allowed(user)[0] == "Bash(npm test)" and len(allowed(user)) == 4 and json.loads(settings.read_text())["permissions"]["deny"] == ["Bash(rm *)"], allowed(user))
    installed = settings.read_bytes(), hooks.read_bytes()
    run(user, new, "setup", "install", "claude", "codex")
    check("a second install changes nothing", installed == (settings.read_bytes(), hooks.read_bytes()))
    done = run(user, claude, "doctor", path_prefix=package)
    check("doctor finds no problem", done.returncode == 0, done.stdout.decode())

    if tuple(map(int, args.version.split("-",1)[0].split("."))) >= (1, 6, 2):
        # Exercise only the changed standalone and selected-host boundaries on
        # the actual downloaded architecture, without a provider or extra job.
        env = {"HOME": str(user), "PATH": os.environ["PATH"], "LANG": "C.UTF-8"}
        separate = subprocess.run([str(new), "run", "--", "python3", "-c",
                                   "import sys; print(sys.stdin.read()); print('error only', file=sys.stderr); sys.exit(7)"],
                                  cwd=user, input=b"stdin reached", env=env, capture_output=True, timeout=30)
        check("standalone preserves stdin, distinct stderr and exit",
              separate.returncode == 7 and separate.stdout.strip() == b"stdin reached"
              and separate.stderr.strip() == b"error only", separate)
        producer = ["python3", "-c", "print('repeated build message\\n'*400+'last-visible')"]
        original = subprocess.run(producer, cwd=user, env=env, capture_output=True, check=True)
        view = subprocess.run([str(new), "run", "--", *producer], cwd=user, env=env, capture_output=True, timeout=30)
        handle = re.search(rb"recall ([0-9a-f]{8,64}) --full", view.stdout)
        exact = run(user, new, "recall", handle[1].decode(), "--full") if handle else None
        check("standalone compacts eligible output with exact recovery",
              view.returncode == 0 and len(view.stdout) < len(original.stdout)
              and exact is not None and exact.returncode == 0 and exact.stdout == original.stdout)
        discovery = run(user, new, "setup", "hosts", "--json")
        selected = run(user, new, "doctor", "--host", "claude")
        modes = {row["name"]: row["mode"] for row in json.loads(discovery.stdout)["hosts"]}
        check("setup discovery and selected receipt remain distinct from activation",
              discovery.returncode == selected.returncode == 0 and modes["gemini"] == "observe-only"
              and modes["deepseek"] == "explicit-opt-in" and modes["hermes"] == "standalone-only"
              and b"Host trust/loading not verified" in selected.stdout)

    project = user / "project"
    project.mkdir()
    (project / "package.json").write_text('{"name":"p","scripts":{"test":"node t.js"}}')

    def tests(fail):
        (project / "t.js").write_text('for(let i=0;i<300;i++)console.log("ok "+(i+1)+" - case number "+i+" does the thing");' + ('console.log("not ok 301 - broken expected 1 got 2");process.exit(3)' if fail else ""))

    def through(program, arguments, session, number):
        """Run npm test as the app does: through the hook and the command that it gives back."""
        event = {"tool_name": "Bash", "session_id": session, "cwd": str(project), "permission_mode": "default", "tool_use_id": f"t{number}", "turn_id": "x"}
        ask = lambda extra: run(user, program, *arguments, cwd=project, given=json.dumps({**event, **extra}).encode()).stdout
        command = json.loads(ask({"hook_event_name": "PreToolUse", "tool_input": {"command": "npm test"}}))["hookSpecificOutput"]["updatedInput"]["command"]
        raw = run(user, "npm", "test", cwd=project)
        view = run(user, "bash", "-c", command, cwd=project)
        text = view.stdout.decode()
        if view.returncode and arguments:
            ask({"hook_event_name": "PostToolUseFailure", "tool_input": {"command": command}, "error": f"Exit code {view.returncode}\n{text}"})
        else:
            ask({"hook_event_name": "PostToolUse", "tool_input": {"command": command}, "tool_response": {"stdout": text, "stderr": "", "interrupted": False, "isImage": False} if arguments else text})
        return raw, view, text

    # The first npm run in a new home can print a notice about npm itself, once. Get it
    # out of the way, because the check compares the original of one run with another run.
    tests(False)
    first, second = (run(user, "npm", "test", cwd=project).stdout.decode() for _ in range(2))
    extra = [line for line in first.splitlines() if line.strip() and line not in second.splitlines()]
    print("     only in the very first npm run: " + (" | ".join(extra) or "nothing"))
    check("npm prints the same in the next run", first.replace("\r", "").startswith(second.rstrip()) or first == second, extra)

    for app, program, arguments in (("Claude Code", claude, ("claude-hook",)), ("Codex", codex, ())):
        session = "01a299c7-8680-7a33-ac40-8363ddae9b7e"
        tests(False)
        raw, view, text = through(program, arguments, session, 1)
        check(f"{app}: the first test run is shortened", view.returncode == raw.returncode == 0 and len(text) * 4 < len(raw.stdout), f"{len(raw.stdout)} -> {len(text)}\n{text}")
        ids = re.findall(r"recall ([0-9a-f]{12,32})", text)
        back = run(user, program, "recall", ids[-1], "--full").stdout if ids else b""
        check(f"{app}: the whole original comes back exactly", back == raw.stdout, f"{len(raw.stdout)} and {len(back)} bytes")
        raw, view, text = through(program, arguments, session, 2)
        check(f"{app}: a repeated test run is shortened", view.returncode == 0 and len(text) * 8 < len(raw.stdout), f"{len(raw.stdout)} -> {len(text)}\n{text}")
        print(f"     {len(raw.stdout)} -> {len(text)} bytes")
        tests(True)
        raw, view, text = through(program, arguments, session, 3)
        check(f"{app}: a failing run keeps its exit status and its error", view.returncode == raw.returncode != 0 and "not ok 301 - broken expected 1 got 2" in text and len(text) * 4 < len(raw.stdout), f"{view.returncode}, {raw.returncode}\n{text}")
    done = run(user, claude, "savings")
    check("savings counts the runs", done.returncode == 0 and re.search(r"Measured net: [1-9]\d* B", done.stdout.decode()) is not None, done.stdout.decode())

    done = run(user, new, "setup", "remove", "claude", "codex")
    check("uninstall restores the settings and removes the programs", done.returncode == 0 and same(settings, settings_before) and same(hooks, hooks_before) and not claude.exists() and not codex.exists(), f"{done.stdout.decode()}\n{settings.read_text()}\n{hooks.read_text()}")
    # Kept output, its lock and one copy of the settings stay on purpose.
    kept = re.compile(r"\.lodecut-backups/|\.lodecut-recall\.lock$|lodecut-output(?:-state)?/|\.npm/")
    left = [str(path.relative_to(user)) for path in user.rglob("*") if path.is_file() and not str(path.relative_to(user)).startswith("project/") and path not in (settings, hooks)]
    check("nothing else is left behind", not [path for path in left if not kept.search(path)], "\n".join(left))

    user = home("linked")
    shutil.move(str(user / ".claude"), str(user / "dotfiles"))
    (user / ".claude").symlink_to(user / "dotfiles")
    (user / "dotfiles/settings.json").write_text("")
    done = run(user, new, "claude", "install")
    program = user / "dotfiles/lodecut-output/lodecut"
    there = program.is_file()
    again = run(user, new, "claude", "uninstall")
    check("a linked profile and an empty settings file work", done.returncode == again.returncode == 0 and there and not program.exists(), done.stdout.decode() + again.stdout.decode())
finally:
    shutil.rmtree(scratch, ignore_errors=True)
print("\n" + (f"{failed} failed" if failed else "0 failed"))
sys.exit(1 if failed else 0)
