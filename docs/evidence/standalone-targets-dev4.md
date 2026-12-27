# Dev.4: real public source/history and native DeepSeek qualification

## Scope and approach

Reuse the already-proven compactSearch and compactPagedTable codecs rather than new representations. Expose explicit human-oriented standalone flags across any shell/provider. Preserve the single Run process path (bounded capture, separate stderr, original exit, receipt accounting). Default structured data stays verbatim. Explicit pages wait for complete successful stdout, use existing 8 MiB capture and 3,600-byte page bounds, and fall back raw if unprofitable/unsafe. Search keeps normal progress preview and only groups complete unpreviewed eligible results.

### Actual public source and Git history, Windows

Repository pin a1bcb43, 114 existing public commit records. Actual ripgrep output searching for return in native_state.go, platform_windows.go, platform_unix.go and storage_report.go. Absolute paths were profitable; relative paths and broader mixed-output searches correctly stayed raw. Table data derives exact id, date and subject from real git log without invented fields.

| Actual workload | Raw proxy tokens | First view proxy tokens | All view and requested retrieval costs | Exactness |
| --- | ---: | ---: | ---: | --- |
| 36 real source search rows | 1,304 | 561 | 595 including one exact grep output, excluding command args | Full output byte-identical; exact selected line |
| 114 real NDJSON history records | 4,052 | 1,027 | 3,340 including all four pages and continuation arguments | Every field reconstructed in original order; full byte-identical recall |

o200k_base proxy, not DeepSeek tokenizer or billed usage. Search saves 57.0% before recall; page one 74.7% smaller and complete page traversal saves 17.6%. Fetch only relevant records for larger first-page advantage. Failed pages producer preserved raw stdout and exit 7; default run left NDJSON raw. Opportunity categories explicit_search_reduced, explicit_pages_reduced and producer_failed verified. Reproducible [tests/standalone-targets.py](../../tests/standalone-targets.py); optional tiktoken only for proxies.

### Independent native DeepSeek run

Full web host started without opening a browser; verified live deepseek-official/deepseek-flash. Bounded dedicated request completed in 45,490 ms; five actual pwsh tool calls OK. Binary SHA-256 E580D19958A2E53CCFE92B7C18D64CDEDD29BA341D7B167FFDD952EF0FBE718D (before version/receipt category stamping, same codec paths). Relative-path search stayed raw, absolute-path search used @LDC-RG-2; 36 rows (10 + 6 + 8 + 12). DeepSeek selected return nativeFilesystem(resolved) at line 22, verified via exact --find and --grep. History page 1 contained records 1-37 of 114; DeepSeek correctly identified a1bcb43, 2026-12-27, "Record extended native package and matched accuracy qualification"; targeted recall and direct original first row agreed. No provider or tool failure, no repeated provider prompt, no project edit. One actual native provider turn, not API-only review. Provider actual token/billing comparison was not available from receipt.

### Platform qualification and limits

Windows and native WSL targeted Search/Table/Paged/Standalone/Terminal/Portable/Claude/Rerun checks passed; Windows go vet passed, final stamped dev.4 real source/history test passed. WSL used disposable native Linux clone from exact public Git bundle because Windows linked worktree's Git directory pointer is Windows-specific. Native WSL rg results 3,378 -> 1,688 bytes; history 15,359 -> 3,542 first-page bytes; all three pages reconstructed each record/field in order; exact full recall. Linux tokenizer absent; no invented token estimate. Existing dev.3 broad verification reused for unchanged paths. Real provider work was Windows DeepSeek, not proof of all other providers, Mac/ARM native execution or stable promotion.

Subsequent read-only audit of the exact native provider journal established numeric usage exists per assistant event; the initial relay did not expose it. [Frozen producer and per-turn usage audit](frozen-native-benchmark.md). This does not change the unmatched-provider limitation.
