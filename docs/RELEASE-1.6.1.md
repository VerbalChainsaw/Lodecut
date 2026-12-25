# Lodecut 1.6.1

Download the [1.6.1 package and checksum](https://github.com/VerbalChainsaw/Lodecut/releases/tag/v1.6.1) for your platform. If you installed 1.6.0 fresh in Claude Code, upgrade: that version could make Claude Code refuse a test command that you had already allowed.

## Fixed since 1.6.0

- **Allowed commands run again in Claude Code.** The installer adds the permission rules for Lodecut's own parts of a command, and no others. Your own allow, ask and deny rules stay. Installing 1.6.1 over 1.6.0 adds the missing rules. Uninstall takes out only Lodecut's rules, also when its folder was deleted by hand first.
- **A linked Claude profile works.** The profile folder itself may be a symbolic link or a Windows junction to a local folder. Links below it, and links to a network folder, are refused.
- **An empty settings file is accepted** and treated as `{}`. Broken JSON is still refused before anything is written.
- **Codex installer on Windows:** a failed uninstall or an edit made at the same time no longer leaves hooks and program files out of step.
- **Honest numbers:** output that the app had already cut short is counted as unmeasured, not as saved. Exact recall output is never shortened again.

## New

- **Savings in the client:** `lodecut display on` shows a short line after each result that Lodecut made smaller, for you and not for the model. `all` also shows unchanged results, `off` is the default. `lodecut savings --app NAME` shows one app, and `scripts/usage-monitor/live-savings.ps1` opens a live window on Windows.
- **Long results of combined commands in Claude Code** can be shown as an excerpt. Left-out line ranges are named, errors and headings stay, and the whole original can be recalled.
- **`lodecut setup hosts`** lists the apps on this computer without changing anything.
- **DeepSeek Harness** by explicit opt-in: `lodecut setup dsh prepare FOLDER`.
- **`lodecut vision`** estimates image tokens and makes a smaller overview or an exact crop as a new file.

## Changed behavior

- `setup install` without names installs only for apps whose command is on PATH. Name the app to install for a desktop or custom profile, for example `setup install claude`.
- Gemini CLI is observed only: its hook would report a successful command as failed.
- A process that a command leaves running can write to Lodecut's pipe for 5 more minutes (`LODECUT_DRAIN_MAX_SECONDS`, up to 3600). Send the output of a long-running helper to a file.

## Choose and verify

Use the archive and its SHA-256 file from the same release. On Windows x64, extract the whole ZIP and run `.\src\lodecut.exe version`, then `.\src\lodecut.exe setup`. On Linux or macOS, extract the tarball to a local folder and run `./lodecut version`, then `./lodecut setup`. The program must report **Lodecut 1.6.1**. Preview first, install with `setup install HOST`, then run `doctor` and start a new session. See [install, upgrade and remove](INSTALLATION.md) and the [runbook](RUNBOOK.md).

On Linux x64, Claude Code 2.1.358 ran an allowed `npm test` through the installed hooks, against a stand-in model service. A replay of 376 recorded test, build and lint runs went from 267,095 to 112,169 tokens (58.0% less), and every kept original was recalled exactly. This is not a whole-session or billing saving. The published macOS arm64, macOS x64 and Linux arm64 downloads each passed [22 checks on GitHub's hosted machines](https://github.com/VerbalChainsaw/Lodecut/actions/runs/51750210920): install, upgrade from 1.6.0, shortened test runs, exact recall and uninstall. No live Claude Code or Codex session was run there.
