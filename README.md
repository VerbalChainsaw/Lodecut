# RTK-Codex

Current Windows Core preview: **1.2.1-rc.2** ([download and SHA-256](https://github.com/VerbalChainsaw/RTK-Codex/releases/tag/v1.2.1-rc.2), [benchmarks](docs/LONG-INVESTIGATIONS.md), [local deployment](docs/RC2-LIVE-MONITOR.md)). Stable: **1.2.0**.

A native Windows x64 Codex hook that reduces repetitive terminal output while preserving the facts needed to diagnose a build or inspect Git history. Runs locally with no daemon, model call or extra runtime installation.

RTK-Codex is built for long, messy investigations: repeated scans, verbose logs, and gap checks. [See what the benchmarks actually measured](docs/LONG-INVESTIGATIONS.md).

## Install

Download the Windows ZIP and SHA-256 from [the RC2 release](https://github.com/VerbalChainsaw/RTK-Codex/releases/tag/v1.2.1-rc.2). Verify the checksum, extract it, and run from PowerShell 7.2 or newer:

~~~powershell
./scripts/install.ps1
~~~

RC2 has one download: Core, the independent native adapter. Older Full releases also carried the pinned RTK 1.3.0 engine for older SQLite recall entries and its original license texts. Existing managed Full installations retain the engine when upgraded from Core. Review the RTK hook once if Codex shows it as new or modified, then start a fresh session.

## Use

Run normal supported commands such as npm test, go test ./..., git log -20 and git status. The hook preserves exit status, every distinct diagnostic, and the original order and fields of repeat/template records. It checks estimated savings before adding recovery metadata. Unknown and structured output remains raw. Long automatic terminal logs may include a small original diagnostic excerpt and a direct recovery command near the start to help when Codex clips tool results.

Append # raw to bypass when exact presentation or privacy matters, or when another program consumes the result. On 1.2.0 PowerShell wrappers combine output as terminal text. In the local RC a supported bare executable keeps stderr separate. Existing explicitly combined pipelines still follow their original PowerShell semantics.

For a long structured terminal result you expect to inspect rather than pipe, use `npm test # rtk-evidence` in the RC. Follow its real recall command, replacing `--full` with `--find 'ID'`. Normal structured stdout stays raw; the explicit view is not machine data. If you already intend to archive and inspect a file, native redirection and a local query can be cheaper.

## Recovery

Follow the executable path and hash shown with the output. Prefer a narrow query to fetching everything:

~~~powershell
$rtk = "$HOME/.codex/skills/rtk-output/rtk-codex.exe"
& $rtk recall HASH --grep 'warning|error|assertion' --context 2
& $rtk recall HASH --from 10 --lines 20
& $rtk recall HASH --full
~~~

Manual structured views are available with filter --table and filter --outline. They are explicit presentation formats. Use the adapter's field queries for outline evidence and raw JSON/CSV/XML for machine consumers.

[Release evidence and research](docs/RELEASE-1.2.0.md) · [Commands](docs/FEATURES.md) · [Privacy, retention, builds and installation](docs/RUNBOOK.md) · [Third-party terms](THIRD_PARTY.md)
