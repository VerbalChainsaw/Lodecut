# Operations

## Installation and upgrade

See [installation steps](INSTALLATION.md). Download the platform-specific Core archive and checksum from the Lodecut release page. The current download does not bundle the legacy engine. For Windows use x64, PowerShell 7.2+ and Codex with PreToolUse command replacement. Run scripts/install.ps1 from the extracted directory. For a custom profile pass -CodexHome or set CODEX_HOME. Review the exact hook command under /hooks if it is new or modified. Start a new session. No Node.js, Go or vendor engine is required for normal Core operation. Linux x64 uses the native tar.gz and ./lodecut codex install or ./lodecut claude install, with a separate Linux profile. An existing managed Full upgrade with Core retains its verified legacy engine and licenses.

Repeat the installer command for later releases. -AdoptExisting explicitly takes ownership of a known prior prototype. Changes to managed files and conflicting hook definitions are refused. Installation and uninstall have per-file atomic replacement with rollback on caught errors. Preserve the installation manifest if diagnosing a failed upgrade.

## Recovery and retention

The full-output hint prints the executable path for the actual profile. Use it directly. Prefer --grep REGEX --context 2, --from N --lines N or structured row selectors before using --full. Context windows overlap without duplication. Full returns the original stream the adapter received. Old SQLite hashes remain readable when the optional engine is available.

| Environment variable | Default | Effect |
|---|---|---|
| LODECUT_DISABLE | unset | 1 disables hook rewrites |
| LODECUT_OBSERVE_DISABLE | unset | 1 disables native hook observation receipts |
| LODECUT_RECALL_DISABLE | unset | 1 disables new recoverable output views |
| LODECUT_RERUN_DISABLE | unset | 1 stops comparing repeated commands with earlier runs |
| LODECUT_STATE_DIR | profile path | Absolute parent directory for lodecut-output-state |
| LODECUT_RECALL_MAX_ENTRIES | 200 | 1 to 10,000 entries |
| LODECUT_RECALL_MAX_MB | 256 | 1 to 16,384 MiB of completed entries |
| LODECUT_RECALL_MAX_DAYS | 30 | 1 to 3,650 days since last use |

Legacy `CODEX_RTK_` variables remain compatible when the corresponding `LODECUT_` variable is unset.

Invalid limits use defaults. Cleanup runs when entries are accessed/written or through prune. A fifteen-second grace protects recent publications. If capacity cannot accept a verified entry, output remains raw. Interrupted pending records older than 24 hours can be removed. Recall storage uses marked profile directories with a Windows mutex or native Linux file lock. Native entries are gzip archives with content-derived IDs. Existing SQLite entries remain in the same indexed retention area. No service or separate database server is required.

Test, build and lint commands keep the output of every finished run of about 200 tokens or more, including the first, so that a later run has something to compare with. A shortened result shows its recall command, and `recall --all` lists everything that is kept. It uses the store and limits above. Comparisons expire after 24 hours. Output that contains a recognized password, key or token is not kept. JSON and other structured results are kept only when an explicit mode such as `# lodecut-evidence` asks for it.

For Claude Code the store is `~/.claude/lodecut-output/.lodecut-output-state`. `claude uninstall` removes the hooks, the rules it added and the program, and leaves kept output there; delete the folder to remove it.

Use `# raw` for sensitive material and machine consumers. It skips Lodecut and its retained copy, not the calling agentâ€™s terminal visibility. Compression heuristics cannot reliably detect all private content. Old pre-v1.1 global engine hashes remain in their original store and need explicit legacy rtk.exe recall. Uninstallation preserves recall history.


## Configuration and accounting in 1.6.0

`setup` is a read-only preview; `setup install` and `setup remove` operate on detected or named hosts. Existing settings and permissions remain separate from Lodecut's own hooks. A changed configuration keeps its last exact displaced copy under the profile's .lodecut-backups directory, outside hook discovery. To recover from a configuration mistake, preserve the current config, compare with the backup, and restore the intended prior file while the host is not actively editing it. Use ordinary remove/reinstall for the runtime files and receipts rather than deleting unrelated profile contents.

Native Linux (including WSL), Windows and macOS have distinct state/profile paths; network and foreign-mounted filesystem locations are refused. Do not set LODECUT_STATE_DIR to shared Windows/WSL data. Use a native location and access old outputs through their original host. Projects may reside on other volumes.

`doctor` performs read-only local checks, including installed executable receipt match (not proof a running model loaded it). `savings` reads capped local observation files grouped by app/project with retrieval cost. Native receipt logs and supplemental observations each cap at 2 MiB per UTC day, retain up to 30 days with opportunistic pruning, do not record raw command, output or query text, and can be disabled by LODECUT_OBSERVE_DISABLE. No scheduled task or service is needed. Existing optional Windows monitor remains compatible.

A missing or duplicate owned hook, missing config with a remaining install receipt, or rejected accounting row makes doctor return status 1. Preserve the current config before reapplying setup to that host. A customized legacy Copilot/OpenCode file must be preserved outside host discovery and its desired settings reapplied manually. A damaged tail is retained for diagnosis; the next valid receipt remains usable. No log deletion is necessary. See the [historical hardening receipt](evidence/everywhere-final-hardening.md).

## Troubleshooting

Re-run the matching package installer for upgrades or remove it via the host-specific uninstall command in [installation](INSTALLATION.md). Keep the install manifest for troubleshooting conflicts. If a result has no recall reference, use the original command or its saved output; unsupported and small output may be raw. For developer operations, see [development and distribution](https://github.com/VerbalChainsaw/Lodecut/blob/main/docs/DEVELOPMENT.md).

## Local Claude display and compression successor

In the Windows Claude profile: `& "$HOME\.claude\lodecut-output\lodecut.exe" display status`; use `display on`, `display all` or `display off` as desired. Default is off for other profiles. Notices are emitted only via the documented synchronous hook user-facing message; do not send a model prompt to collect metrics. For an aggregate window run scripts/usage-monitor/live-savings.ps1. Exact public v1.6.0 installer can roll back the executable using `setup install claude` without deleting recall data; the new marker can be disabled before rollback, and the older runtime ignores it. No third-party app binaries, auth, billing or permission settings are modified. See [compound evidence](https://github.com/VerbalChainsaw/Lodecut/blob/v1.6.1/docs/evidence/claude-compound-results.md).

## Images

Visual optimization is opt-in: [lodecut-vision](https://github.com/VerbalChainsaw/Lodecut/blob/v1.6.1/skills/lodecut-vision/SKILL.md) teaches overview then exact detail. Do not globally resize screenshots or deduplicate visually different scenes. Native `vision` utility is standalone and leaves source files unchanged.


### Standalone and selected-host diagnostics

Run `lodecut run -- EXE ARG...` for eligible human-readable stdout where a native adapter is not available; stderr is unchanged. The standalone native runner records comparable bytes at its own boundary, including retrieval through the existing receipt path. Failed/partial output remains raw; the finite drain is only for owned helpers, not for terminating the user's producer. Raw mode is deliberately not measured or retained. `setup hosts --json` is read-only discovery, and `doctor --host HOST` qualifies a selected configured host without conflating its status with historic receipt warnings from another host. Use ordinary `doctor` for overall receipt coverage and process diagnostics.

## Dev.3 storage and health

`lodecut storage` lists local profile-store counts and configured per-store policy without creating a store or touching payload retention. `lodecut storage --verify` decodes and checks native objects; a nonzero exit means an unsafe/unavailable/corrupt store or object. It does not repair or delete anything. Corrupt regular objects can be republished automatically from identical complete producer bytes; nonregular objects are not overwritten. Unix may initialize the existing native lock. Legacy .db objects are counted only. No payload text or private paths displayed. Historical temporary stores and legacy databases remain compatible.

## Dev.4 standalone data and search

Use run --search on flat ripgrep results with repeated paths; run --pages on structured JSON arrays/NDJSON for humans. Use ordinary/raw run for machine I/O. First-page savings do not equal all-page savings. Pages buffer bounded stdout until producer exit, stderr stays separate. Private/incomplete/failed/unsupported views fall back raw.

### Windows Codex: repeated console windows

If each native Bash hook opens a foreground console, use the current Windows installer. It creates an owned GUI-subsystem `lodecut-hook.exe` derivative of the verified unsigned console executable and migrates only the three managed Codex commands. The ordinary `lodecut.exe`, recovery commands, pipes, and exit codes remain unchanged. The host may require a new hook trust review; use Codex Settings > Hooks and start a fresh session rather than bypassing trust or restarting the computer. `lodecut doctor --host codex` checks the exact derivative bytes and configured hooks. Older sessions may retain the previous hook command until they reopen.


On December 29, 2026 the installed stable Windows CLI still used the old installer manifest parser and doctor, even though the windowless hook had been repaired. The local maintenance build **1.6.3+windows.1** uses published v1.6.3 (`1086ffa8986f86507004b9a4f01c6f9ecab3fb80`) with only the doctor and installer fixes from `457722689971cc54e6cb51c6f9b8fa3df12fa125` and a distinct version string. It retains the verified stable assets and engine, never replaces the published 1.6.3 archive, and does not promote 1.6.4-dev.1. On Windows the CLI, Codex, Claude and Pi receipts agree; all three Codex hooks are trusted and an actual native Git rewrite succeeds. The original configurations are unchanged. The setup plan now succeeds. A historical receipt coverage warning is separate from runtime integrity; do not delete or invent receipts to silence it.

Local recovery ZIP: `outputs/builds/Lodecut-1.6.3-windows.1/Lodecut-1.6.3-windows.1.zip`, SHA-256 `b2d8f93dc7b27f9326f4bcd119ac1860d80ec1796dd6d9984e6265a0dfe8548f`. The archive includes its per-file inventory, source provenance and normal installer. The focused Go doctor check and Windows installer migration, rollback and native-hook checks passed.
