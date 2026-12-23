# Operations (1.3.0 release candidate)

## Installation and upgrade

Use the 1.3.0 local trial archive only in an isolated profile until qualification and release authorization. The current public release is 1.2.1. See [installation steps](INSTALLATION-1.3.0.md). Download the intended Core ZIP and checksum from the RTK-Codex release page after publication. The current download does not bundle the legacy engine. Use Windows x64, PowerShell 7.2+ and Codex with PreToolUse command replacement. Run scripts/install.ps1 from the extracted directory. For a custom profile pass -CodexHome or set CODEX_HOME. Review the exact hook command under /hooks if it is new or modified. Start a new session. No Node.js, Go or vendor engine is required for normal Core operation. An existing managed Full upgrade with Core retains its verified legacy engine and licenses.

Repeat the installer command for later releases. -AdoptExisting explicitly takes ownership of a known prior prototype. Changes to managed files and conflicting hook definitions are refused. Installation and uninstall have per-file atomic replacement with rollback on caught errors. Preserve the installation manifest if diagnosing a failed upgrade.

## Recovery and retention

The new full-output hint prints the executable path for the actual profile. Use it directly. Prefer --grep REGEX --context 2, --from N --lines N or structured row selectors before using --full. Context windows overlap without duplication. Full returns the original stream the adapter received. Old SQLite hashes remain readable when the optional engine is available.

| Environment variable | Default | Effect |
|---|---|---|
| CODEX_RTK_DISABLE | unset | 1 disables hook rewrites |
| CODEX_RTK_OBSERVE_DISABLE | unset | 1 disables native hook observation receipts |
| CODEX_RTK_RECALL_DISABLE | unset | 1 disables new recoverable output views |
| CODEX_RTK_RERUN_DISABLE | unset | 1 stops comparing repeated commands with earlier runs |
| CODEX_RTK_STATE_DIR | profile path | Absolute parent directory for rtk-output-state |
| CODEX_RTK_RECALL_MAX_ENTRIES | 200 | 1 to 10,000 entries |
| CODEX_RTK_RECALL_MAX_MB | 256 | 1 to 16,384 MiB of completed entries |
| CODEX_RTK_RECALL_MAX_DAYS | 30 | 1 to 3,650 days since last use |

Invalid limits use defaults. Cleanup runs when entries are accessed/written or through prune. A fifteen-second grace protects recent publications. If capacity cannot accept a verified entry, output remains raw. Interrupted pending records older than 24 hours can be removed. Recall storage uses marked profile directories with a Windows mutex. Native entries are gzip archives with content-derived IDs. Existing SQLite entries remain in the same indexed retention area. No service or separate database server is required.

Test, build and lint commands keep the output of every finished run of about 200 tokens or more, including the first, so that a later run has something to compare with. A shortened result shows its recall command, and `recall --all` lists everything that is kept. It uses the store and limits above. Comparisons expire after 24 hours. Output that contains a recognized password, key or token is not kept. JSON and other structured results are kept only when an explicit mode such as `# rtk-evidence` asks for it.

For Claude Code the store is `~/.claude/rtk-output/.rtk-output-state`. `claude uninstall` removes the hooks, the rules it added and the program, and leaves kept output there; delete the folder to remove it.

Use # raw for sensitive material and machine consumers. Compression heuristics cannot reliably detect all private content. Old pre-v1.1 global engine hashes remain in their original store and need explicit legacy rtk.exe recall. Uninstallation preserves recall history.

## Build, test and package

Use Go 1.26.12+ targeting Windows amd64 and PowerShell 7.2+. Source-only checks require Node 22+ for the adapter fixture and Python with tiktoken for benchmark scripts. For full vendor-related regression tests first run scripts/prepare.ps1 to hydrate the pinned optional engine. The Core build itself does not need the engine. Use ./scripts/build.ps1, go vet ./src, go test ./src, node --test tests/adapter.test.cjs and ./tests/install.ps1. The failing fixture intentionally fails. Run the full workload audit using scripts/workload-audit/audit.py --help and the focused search comparison using scripts/workload-audit/search-activation.py --help. Package Core with ./scripts/package.ps1 -ExpectedBinarySha256 HASH, using the digest recorded for the qualified executable. The legacy local-only Full builder also requires this digest and -IncludeEngine.

Verify the ZIP's SHA-256. Use scripts/smoke-core.ps1 -Zip ZIP on the extracted Core, and the installer suite on extracted Full. Test fresh Codex commands against the actual installed version. Download published assets and compare checksums and runtime hashes. To roll back to v1.1 uninstall the current release, install the previous ZIP, and reverify the hook. Existing data remains.

## Local 1.2.1-rc.1

Use the RC Core archive from `outputs/builds/` and check its matching SHA-256. For a disposable profile: extract, run `scripts/install.ps1 -CodexHome <disposable>` and use that profile�s actual registered PreToolUse hook. To roll it back, install the original 1.2.0 Core into the same profile. Remove the managed adapter with `scripts/install.ps1 -CodexHome <disposable> -Uninstall`. No automatic migration, public upload, or live-profile change. [Structured command and benchmark instructions](TERMINAL-EVIDENCE-RC.md).

## RC2 local operations

Use [the exact build, verifier and disposable Core fresh-session procedure](TERMINAL-SAVINGS-RC2.md). For stderr use its labeled original handle; for full pages follow each printed continuation; for an unchanged reference retrieve the exact prior stream when a fact is missing. Every snapshot poll executes its producer.
