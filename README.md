# RTK-Codex

**Release candidate: 1.3.0 (unpublished, qualification pending).** Current published Windows Core release: **1.2.1** ([download and SHA-256](https://github.com/VerbalChainsaw/RTK-Codex/releases/tag/v1.2.1), [qualification and measurements](docs/TERMINAL-1.2.1.md)).

[Release page and splash](https://verbalchainsaw.github.io/VerbalChainsaw/rtk/) | [Installation and operations guide](https://verbalchainsaw.github.io/VerbalChainsaw/rtk/guide.html) | [Research and normalized-impact brief](https://verbalchainsaw.github.io/VerbalChainsaw/rtk/research.html) | [Evidence](https://verbalchainsaw.github.io/VerbalChainsaw/rtk/evidence.html)

A native Windows x64 terminal-output adapter for Codex, Claude Code and additional supported agents that reduces repetitive terminal output while preserving the facts needed to diagnose a build or inspect Git history. Runs locally with no daemon, model call or extra runtime installation.

RTK-Codex is built for long, messy investigations: repeated scans, verbose logs, and gap checks. [See what the benchmarks actually measured](docs/LONG-INVESTIGATIONS.md).

## Install

For the current public version use [v1.2.1](https://github.com/VerbalChainsaw/RTK-Codex/releases/tag/v1.2.1). For a verified 1.3.0 local candidate use its own ZIP and matching SHA-256, not the public 1.2.1 file. See [1.3.0 installation and upgrade](docs/INSTALLATION-1.3.0.md). Verify the checksum, extract it, and run from PowerShell 7.2 or newer:

~~~powershell
./scripts/install.ps1
~~~

The public release has one download: Core, the independent native adapter. Older Full releases also carried the pinned RTK 1.3.0 engine for older SQLite recall entries and its original license texts. Existing managed Full installations retain the engine when upgraded from Core. Review the RTK hook once if Codex shows it as new or modified, then start a fresh session.

## Use

Run normal supported commands such as npm test, go test ./..., git log -20 and git status. The hook keeps the command exit status and is designed to preserve distinct diagnostics, original order and fields of repeat/template records. A short view is not raw machine-readable output; verify important facts by recalling the actual original. It checks estimated savings before adding recovery metadata. Unknown and structured output remains raw. Long automatic terminal logs may include a small original diagnostic excerpt and a direct recovery command near the start to help when Codex clips tool results.

Literal `rg -n` searches may automatically group repeated file paths with exact line-numbered rows and a retrievable original. Small, diverse, failed, previewed or machine-directed searches remain raw. If planning the search yourself, `rg --heading -n` is often cheaper. Run separately batched independent shell calls when practical. Shell pipelines keep their own semantics.

The [optional local usage monitor](scripts/usage-monitor/README.md) tracks verified output comparisons, observed recovery costs, and bounded native hook decisions and stream-byte counters.

From its second run in a session, the same test, build or lint command shows only what earlier runs did not: failures, new lines, totals and the exit status, plus a command that recalls the full output. The tests still run every time. To make that possible the full output is kept on your PC, and the result says so.

Append # raw to bypass when exact presentation or privacy matters, or when another program consumes the result. A plain supported command returns normal and error output as one stream, in the order they were printed. Existing explicitly combined pipelines still follow their original PowerShell semantics.

For a long structured terminal result you expect to inspect rather than pipe, use `npm test # rtk-evidence` to request a recoverable view. Follow its real recall command, replacing `--full` with `--find 'ID'`. Normal structured stdout stays raw; the explicit view is not machine data. If you already intend to archive and inspect a file, native redirection and a local query can be cheaper.

## Claude Code

The same executable has a separate adapter for Claude Code, on Windows with either its PowerShell or its Git Bash tool:

~~~powershell
./src/rtk-codex.exe claude install
./src/rtk-codex.exe claude uninstall
~~~

It adds its hooks to `~/.claude/settings.json` and its own folder, `~/.claude/rtk-output`. A plain test or build command keeps its text and gets a pipe behind it, so failing runs come out short too, with their real exit status. Your deny, ask and allow rules still see the command itself and decide as before. The installer adds allow rules only for the parts RTK adds. The Codex installation is not touched. [Details and limits](docs/FEATURES.md#claude-code).

`recall --all --grep REGEX` searches every kept output of the current folder at once. After Codex or Claude Code compacts a conversation, a short note names the outputs that can still be read.

## Gemini CLI, Qwen Code, GitHub Copilot and OpenCode

~~~powershell
./src/rtk-codex.exe agent install gemini      # or qwen, copilot, opencode
./src/rtk-codex.exe agent uninstall gemini
~~~

These agents let a hook replace a result after the command has ended, so the command itself is never changed. The installer adds one hook to the agent's own settings, puts the program in `~/.rtk-codex`, and refuses files it cannot edit safely. [What each agent supports](docs/FEATURES.md#agents).

## Any command

Eligible results are also shortened by structure: reversible JSON tables, grouped searches, patterned logs with unusual lines, and recent identical output references. Small, unsupported, machine-directed and sensitive results remain raw. Source code and diffs stay whole. [How this works](docs/FEATURES.md#any-command).

## Recovery

Follow the executable path and hash shown with the output. Prefer a narrow query to fetching everything:

~~~powershell
$rtk = "$HOME/.codex/skills/rtk-output/rtk-codex.exe"
& $rtk recall HASH --grep 'warning|error|assertion' --context 2
& $rtk recall HASH --from 10 --lines 20
& $rtk recall HASH --full
~~~

Manual structured views are available with filter --table and filter --outline. They are explicit presentation formats. Use the adapter's field queries for outline evidence and raw JSON/CSV/XML for machine consumers.

[1.3.0 candidate release notes and measured evidence](docs/RELEASE-1.3.0.md) · [Commands](docs/FEATURES.md) · [Privacy, retention, builds and installation](docs/RUNBOOK.md) · [Third-party terms](THIRD_PARTY.md)
