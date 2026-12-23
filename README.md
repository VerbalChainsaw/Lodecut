# Lodecut

Current Windows Core release: **1.4.0** ([download and SHA-256](https://github.com/VerbalChainsaw/Lodecut/releases/tag/v1.4.0), [release notes](docs/RELEASE-1.4.0.md)).

**Lodecut was called RTK-Codex until version 1.3.0.** [rtk-ai/rtk](https://github.com/rtk-ai/rtk) is a different program, so this one has a name of its own now. The installer takes over from RTK-Codex, [see how](docs/INSTALLATION.md#from-rtk-codex). Its sibling is [Lodestar](https://github.com/VerbalChainsaw/Lodestar), a project management tool. Each works without the other.

Pages from the time of RTK-Codex 1.2.1: [release page](https://verbalchainsaw.github.io/VerbalChainsaw/rtk/) | [operations guide](https://verbalchainsaw.github.io/VerbalChainsaw/rtk/guide.html) | [research brief](https://verbalchainsaw.github.io/VerbalChainsaw/rtk/research.html) | [evidence](https://verbalchainsaw.github.io/VerbalChainsaw/rtk/evidence.html)

A native Windows x64 terminal-output adapter for Codex, Claude Code and additional supported agents that reduces repetitive terminal output while preserving the facts needed to diagnose a build or inspect Git history. Runs locally with no daemon, model call or extra runtime installation.

Lodecut is built for long, messy investigations: repeated scans, verbose logs, and gap checks. [See what the benchmarks actually measured](docs/LONG-INVESTIGATIONS.md).

## Install

Download the [1.4.0 Core ZIP and its SHA-256](https://github.com/VerbalChainsaw/Lodecut/releases/tag/v1.4.0). To upgrade or to add Claude Code and other agents, see [installation and upgrade](docs/INSTALLATION.md). Verify the checksum, extract it, and run from PowerShell 7.2 or newer:

~~~powershell
./scripts/install.ps1
~~~

The public release has one download: Core, the independent native adapter. Older Full releases also carried the pinned RTK 1.3.0 engine for older SQLite recall entries and its original license texts. Existing managed Full installations retain the engine when upgraded from Core. Review the Lodecut hook once if Codex shows it as new or modified, then start a fresh session.

## Use

Run normal supported commands such as npm test, go test ./..., git log -20 and git status. The hook keeps the command exit status and is designed to preserve distinct diagnostics, original order and fields of repeat/template records. A short view is not raw machine-readable output; verify important facts by recalling the actual original. It checks estimated savings before adding recovery metadata. Unknown and structured output remains raw. Long automatic terminal logs may include a small original diagnostic excerpt and a direct recovery command near the start to help when Codex clips tool results.

Literal `rg -n` searches may automatically group repeated file paths with exact line-numbered rows and a retrievable original. Small, diverse, failed, previewed or machine-directed searches remain raw. If planning the search yourself, `rg --heading -n` is often cheaper. Run separately batched independent shell calls when practical. Shell pipelines keep their own semantics.

The [optional local usage monitor](scripts/usage-monitor/README.md) tracks verified output comparisons, observed recovery costs, and bounded native hook decisions and stream-byte counters.

From its second run in a session, the same test, build or lint command shows only what earlier runs did not: failures, new lines, totals and the exit status, plus a command that recalls the full output. The tests still run every time. To make that possible the full output is kept on your PC, and the result says so.

Append # raw to bypass when exact presentation or privacy matters, or when another program consumes the result. A plain supported command returns normal and error output as one stream, in the order they were printed. Existing explicitly combined pipelines still follow their original PowerShell semantics.

For a long structured terminal result you expect to inspect rather than pipe, use `npm test # lodecut-evidence` to request a recoverable view. Follow its real recall command, replacing `--full` with `--find 'ID'`. Normal structured stdout stays raw; the explicit view is not machine data. If you already intend to archive and inspect a file, native redirection and a local query can be cheaper.

## Claude Code

The same executable has a separate adapter for Claude Code, on Windows with either its PowerShell or its Git Bash tool:

~~~powershell
./src/lodecut.exe claude install
./src/lodecut.exe claude uninstall
~~~

It adds its hooks to `~/.claude/settings.json` and its own folder, `~/.claude/lodecut-output`. A plain test or build command keeps its text and gets a pipe behind it, so failing runs come out short too, with their real exit status. Your deny, ask and allow rules still see the command itself and decide as before. The installer adds allow rules only for the parts Lodecut adds. The Codex installation is not touched. [Details and limits](docs/FEATURES.md#claude-code).

`recall --all --grep REGEX` searches every kept output of the current folder at once. After Codex or Claude Code compacts a conversation, a short note names the outputs that can still be read.

## Gemini CLI, Qwen Code, GitHub Copilot and OpenCode

~~~powershell
./src/lodecut.exe agent install gemini      # or qwen, copilot, opencode
./src/lodecut.exe agent uninstall gemini
~~~

These agents let a hook replace a result after the command has ended, so the command itself is never changed. The installer adds one hook to the agent's own settings, puts the program in `~/.lodecut`, and refuses files it cannot edit safely. [What each agent supports](docs/FEATURES.md#agents).

## Any command

Eligible results are also shortened by structure: reversible JSON tables, grouped searches, patterned logs with unusual lines, and recent identical output references. Small, unsupported, machine-directed and sensitive results remain raw. Source code and diffs stay whole. [How this works](docs/FEATURES.md#any-command).

## Recovery

Follow the executable path and hash shown with the output. Prefer a narrow query to fetching everything:

~~~powershell
$lodecut = "$HOME/.codex/skills/lodecut-output/lodecut.exe"
& $lodecut recall HASH --grep 'warning|error|assertion' --context 2
& $lodecut recall HASH --from 10 --lines 20
& $lodecut recall HASH --full
~~~

Manual structured views are available with filter --table and filter --outline. They are explicit presentation formats. Use the adapter's field queries for outline evidence and raw JSON/CSV/XML for machine consumers.

[1.4.0 release notes](docs/RELEASE-1.4.0.md) · [measured evidence](docs/RELEASE-1.3.0.md) · [Commands](docs/FEATURES.md) · [Privacy, retention, builds and installation](docs/RUNBOOK.md) · [Third-party terms](THIRD_PARTY.md)
