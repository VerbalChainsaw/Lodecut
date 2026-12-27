# Codex day-to-day usage monitor

The usage monitor is a local, read-only observer of Codex rollout transcripts and Lodecut recovery metadata. It runs outside the shell-hook hot path and uses no model calls. Lodecut records bounded, metadata-only native hook observations. The observer is independently installed and optional.

## Install and run

Use Windows PowerShell 7.2+ and the existing local Python 3.11+ environment with tiktoken and the locally available o200k_base encoding. Run the installer with an optional report mirror. The default is the profile's lodecut-output-state/usage-monitor/reports directory. The following example uses the canonical repository's ignored output directory.

~~~powershell
./scripts/usage-monitor/install.ps1 -ReportDir "$PWD/outputs/reports/usage"
~~~

The dedicated per-user Task Scheduler entry Lodecut Usage Monitor runs every 15 minutes while signed in, without a visible console, with overlapping runs ignored. It backfills available recent rollout files in bounded batches, incrementally reads complete appended records, and atomically replaces latest.md, latest.json and last-run.json. Use the same installer to update. Use -Uninstall to remove scheduling while preserving the derived metrics. No runtime binary, hook trust, login setting, session or recall content is modified.

Manual collection for troubleshooting:

~~~powershell
python scripts/usage-monitor/collect.py --codex-home "$HOME/.codex" --report-dir "$PWD/outputs/reports/usage" --history-days 7 --initial-hours 168 --max-mib 2048
~~~

Initial coverage depends on available session records and scan budget; missing days in the report mean no observed records. Normal scheduled runs are incremental and use a 192 MiB budget. Install and run receipts are local to the user.

## Accounting contract

- Counts use tiktoken o200k_base offline on recorded tool arguments and tool-result text. Non-text/media, partial or clipped data remain flagged. Tool-result tokens measure text recorded for the model and can include execution wrappers.
- For an actual eligible literal producer with a single unambiguous native full-output hint, verify the retained gzip original and SHA-256 prefix and compare that full original's tokens to the recorded view text. Whole result envelopes are conservatively included. A hypothetical uncompressed Codex result could itself have been clipped, so the difference is a full-original comparison, not a measured change in billed input. Complete legacy SQLite records have separate integrity and confidence handling.
- For confirmed literal recovery commands record both tool argument and output text tokens. Subtract observed recovery costs, including failed and unmatched recoveries; mark unknown costs. An absent comparison is unknown. A valid measured zero or negative savings is reported explicitly.
- For usage counters, bind each physical rollout UUID, skip inherited parent history in forked streams until the child's own settings boundary, and validate cumulative increments against last_usage. Duplicate and unverifiable increments are not counted. Aggregate input includes context reprocessing and cached input; billing depends on actual pricing and cache behavior.
- Real day-to-day work and explicitly recognized Lodecut development/validation sessions are reported separately. The parser conservatively identifies literal calls and known code-mode envelopes. Grouped, computed and ambiguous calls are not guessed. Current recovery entries with no matched view are counted separately and never converted into speculative savings.
- Only derived metrics are retained: counts, timestamps, local categorical labels, hashed call/output fingerprints, cursor metadata and recovery IDs. Raw commands, tool output, source, credentials and transcript copies are not written by this monitor. Original content stays in Codex and its existing recall store. A local SQLite database retains 90 days of derived event records. The report window is seven local calendar days.

## Deployment cohort

At a verified local adapter installation, write deployment.json to the observer's existing state directory with version, exact SHA-256, and timezone-aware UTC deployed_at. The accounting_started_at timestamp records the new observer installation. The report preserves the rolling seven-day view and separately measures day-to-day events since the deployment and since accounting start. The deployment date is a cohort boundary; it does not attest the execution version of every command. Earlier or unmarked records remain visible as coverage gaps. Existing database and cursors remain intact.

The parser recognizes positively attributable native stderr views, independent structured pages and explicit scoped snapshot references. Duplicate hints from one stream count its verified original once. Distinct explicitly labeled verified streams can contribute their original sizes independently. If an untouched companion stream cannot be attributed, the known original stream total is a conservative partial baseline while the entire recorded result is charged. Missing, unsupported, ambiguous, clipped or partial producer views cannot establish a measured comparison. Mode totals charge unambiguously matched retrievals; overall net also charges unmatched and ambiguous-mode known costs once, including page continuations. An incomplete recovery attempt charges observed fragments and flags its unknown remainder. Unresolved grouped or computed recall mentions indicate coverage limits.

The Search parser recognizes the exact native grouped-row view and its verified original. Both initial view and subsequent observed narrow retrieval costs enter the same accounting. Ordinary native heading and raw output need no recovery handle.

Use the day-to-day deployment cohort and its coverage counts when discussing real usage. Validation and development sessions remain separate. An output with no verified comparison stays unknown. The report measures recorded tool text against verified retained originals and known recovery costs; it cannot establish hypothetical whole-session or billing savings.

## Native hook observations

Each supported PreToolUse shell event may write a coarse decision (family, mode, rewrite or bypass, reason and local opaque event ID). Native Search, View and Pages count stdout only, preserving inherited stderr. Store and Rerun merge both streams into stdout and count that. Stderr and Repeat can count both streams. Git and legacy paths have decision coverage. Completion records carry byte counts and status. The optional observer joins them by ID and reports missing or incomplete observations and stream deltas separately from transcript token comparisons.

The ledger stores local session identifiers and opaque event IDs, categorical metadata, times and lengths. It stores no original command, output, path or environment values. Daily files under lodecut-output-state/hook-observations are limited to 2 MiB, read over a bounded 30-day window and pruned by the optional observer. The native write fails open under contention or unavailable storage. Set LODECUT_OBSERVE_DISABLE=1 to disable these receipts. LODECUT_DISABLE=1 disables the hook itself. Ordinary shell pipelines, compound or machine-directed input continue through the original shell.

## Representative waste investigations

The report ranks tool families and representative large outputs, with pseudonymous session and local project labels. It separately counts repeated exact outputs, repeated argument fingerprints, and exact same-call/same-output pairs. These are investigation signals, not guaranteed avoidable tokens.

Prefer a controlled fidelity comparison before introducing a new compressor: narrower bounded reads, state-change-aware polls, verified file-revision reuse, and reversible repeated-template data. Large mixed batches and UI snapshots require provenance and a full-state recovery route; no automatic lossy changes are made by this monitor.

## Tests

~~~powershell
python scripts/usage-monitor/scan_test.py
python scripts/usage-monitor/report_test.py
python scripts/usage-monitor/collect_test.py
python scripts/usage-monitor/hook_observations_test.py
~~~

The focused tests cover forked session identity, native/legacy original checks, gaps and recovery cost, incremental deduplication, atomic cursors, partial records, and metadata-only persistence. Scheduled-task success and fresh persisted Codex validation are checked separately.

## Live savings display (Windows)

Run `powershell.exe -NoProfile -STA -File scripts/usage-monitor/live-savings.ps1` for an on-demand local dashboard; close the window to stop polling. It uses the already-installed `lodecut savings` command every five seconds (or `-RefreshSeconds N`), with no provider calls, watcher service, profile edits or restart. `-Binary` selects an existing executable; `-Snapshot` prints the same validated current measurements as JSON without a window. The display is the adapter's rolling 30 UTC-day window, not session lifetime, and includes retrieval cost and measured/raw/unknown counts per AI client. A zero with measured unchanged receipts is real zero for those receipts, not proof that all host output was measured. Unknown coverage is separate; approximate tokens are bytes/4, not model usage or money. The standalone dashboard is independent of the older optional scheduled transcript observer. An unrecognized or unavailable native report displays an explicit stale/unavailable message instead of zeroing the counters.

## Read-only native DeepSeek turn usage

Run node scripts/usage-monitor/native-deepseek-usage.mjs RECEIPT.json [existing-peer-script] against an exact completed dedicated native DeepSeek peer receipt containing sessionId, requestId and floor. The default uses the existing local DSH peer script; no new session, model call, scheduling, profile change or raw content output. Counts processed input/cache reads/cache writes/output across every verified assistant message; missing/inconsistent usage is unknown, not zero. This is not billing or a paired benchmark without a matched baseline.
