# Operating RTK-Codex 1.1.0

## Installation

Use the Windows x64 release, PowerShell 7.2+ and a Codex build that supports PreToolUse command replacement. From the extracted directory run ./scripts/install.ps1. For a custom profile pass -CodexHome or set CODEX_HOME. Restart the session after reviewing the exact RTK command under /hooks. Paths with unsafe shell expansions are refused. A spaced installation path uses the system command interpreter for quoting.

Repeat the command for updates. Existing managed 1.0.0 installs migrate from the Node hook to the native hook. Do not use -AdoptExisting unless deliberately taking ownership of an untracked legacy prototype after checking its files. A local modification blocks replacement. Changes use per-file atomic writes with rollback on caught errors. After an interruption, disable the hook and check the installation manifest against the release before repair.

## Recovery and privacy

Set $rtk to the installed skills/rtk-output/rtk-codex.exe under the relevant Codex home. The local engine prints the upstream rtk recall syntax. Use the installed adapter so it resolves the right store.

~~~powershell
& $rtk recall-dir
& $rtk recall --list
& $rtk recall HASH --full
& $rtk recall HASH --from 10 --lines 20
& $rtk recall HASH --grep ERROR
& $rtk prune
~~~

Set these environment variables before launching Codex. Use a separate installation per Codex home for isolation. An explicit common override shares the selected store.

| Variable | Default | Effect |
|---|---|---|
| CODEX_RTK_DISABLE | unset | 1 skips all rewrites |
| CODEX_RTK_RECALL_DISABLE | unset | 1 leaves terminal results raw and skips new recall writes |
| CODEX_RTK_STATE_DIR | Codex home | Absolute parent of rtk-output-state. Relative paths fall back to default |
| CODEX_RTK_RECALL_MAX_ENTRIES | 200 | 1 to 10,000 databases |
| CODEX_RTK_RECALL_MAX_MB | 256 | 1 to 16,384 MiB of entry databases |
| CODEX_RTK_RECALL_MAX_DAYS | 30 | 1 to 3,650 days based on last database modification |

Invalid limits use the defaults. Pruning runs during writes and reads, or explicitly with prune. It does not run on a background schedule. A successful read can refresh the file age. Recent writes have a 15-second grace period for verification. If there is no space, original text passes through. Older interrupted staging directories are eligible for cleanup after 24 hours. Limits apply to completed entries. Temporary writes and engine tracking metadata are separate. This is local storage with filesystem permissions, not encryption. The adapter cannot reliably recognize private data. Always use # raw for that material.

Old v1.0.0 hashes stay in the prior shared RTK store. To retrieve an old hash explicitly, invoke the original engine with & "$HOME/.codex/skills/rtk-output/rtk.exe" recall HASH --full. New lookups never search that store.

## Uninstall and rollback

Run ./scripts/install.ps1 -Uninstall from the current release. This removes managed files and the matching hook, leaving unrelated configuration and recovery history. To return to 1.0.0, uninstall first, then install the older ZIP and review its Node hook. It requires Node.js and uses legacy recall.

## Build from source

Use Go 1.26.3+ targeting Windows amd64, PowerShell 7.2+, and tar.exe. The adapter uses only the Go standard library. Node 22+ is needed for fixtures, the compatibility test and the v1 comparison. Python 3 is needed for the benchmark.

~~~powershell
./scripts/prepare.ps1
./scripts/build.ps1
go vet ./src
go test ./src
node --test tests/adapter.test.cjs
./tests/install.ps1
python scripts/benchmark.py path/to/unpacked-v1.0.0/src src --samples 31
./scripts/package.ps1
~~~

Run the named suite because failure.fixture.cjs intentionally fails. Use a fresh output path for a new archive. The package script refuses an existing ZIP. Verify its checksum, download the GitHub assets and run the extracted installer suite in disposable homes.
