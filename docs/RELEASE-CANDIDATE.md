# 1.2.0-rc.1: release candidate, not a public release

**Decision:** Use Core by default. Core compacts known success/progress, exactly repeated consecutive blocks, and explicitly requested typed records. Unknown formats, failed/unknown-status producers in automatic mode, large input, unsafe-to-store captures, and a rejected/expired recall publication never justify guessing. No daemon, model, database service, index or application-level dependency was added. An existing Full installation can retain its managed engine to read older records.

## Architecture findings and decisions

1. **High: failed output could be summarized before the caller knew the exit status.** The child exit state now reaches the filter before EOF finalization. Native run uses a channel. The PowerShell proxy uses an empty temporary status file, writes only the digit zero on success, and removes it in finally. If status is missing, raw wins. Early previews are not duplicated. Standalone stdin has no producer status, so it cannot make this guarantee; use run or the hook for subprocesses. A captured file is already downstream of any PowerShell decoding.
2. **High: a successful summary could force a costly rerun to find one hidden item.** Original bytes are gzip-compressed for disk, read back and compared before output, stored under a 32-hex content ID, and checked again on read. Queries decode the original locally and return only exact matching rows; they do not rerun commands. Legacy SQLite entries and native files share one retention lock and quota. IDs are deterministic within or across captures of identical bytes, not access tokens. Local retention is not encryption.
3. **High: the release artifact coupled a vendor engine to ordinary builds.** Core ships without it and works offline. Optional Full uses the checksum-pinned mixed-license binary for Git overviews, v1 SQLite reads and explicitly enabled legacy filtering. No replacement for legacy SQLite is pretended. See [origin and terms](../THIRD_PARTY.md).
4. **Medium: baseline missed heterogeneous passes and short repetition; generic filtering can hide evidence or save bytes without saving tokens.** New bounded recognizers fold Go pass lines, Cargo passes and Ninja object-build progress only. MSVC source echoes must match the object stem. Unknown lines, first/last, counts and order boundaries stay visible. Repetition folding handles periods 1–8 and retains one full occurrence; no global dedup or path renaming. Default generic upstream filtering is off. Windows PowerShell and native run intentionally merge streams; use raw if channels/interleaving, formatted color or TTY matter.
5. **Medium: raw-key repeated JSON is expensive, but destructive automatic rewriting breaks consumers.** JSON/NDJSON stay raw by default. Explicit table mode preserves exact value lexemes, missing vs null, key/row order, nested values and large integers; no float or dictionary coercion. Unknown/duplicate/reordered fields or gain below the benefit threshold fall back. Outline accepts a small severity+path/test schema, retains warnings, declines error/unknown severities, and resolves exact rows by typed equality. No fuzzy match, language-model pruning, scheduler or full-text database. Scans cost O(payload) within 8 MiB/8,192 rows/32 keys; introduce an index only if repeated lookups demonstrate need.
6. **Remaining**: # raw or disable recall for private logs; the pattern check cannot detect every secret. Ineligible commands may still be logged by Codex or the producer. Cross-platform, upstream OSS-edition interchangeability, exact stdout/stderr separation, network transport, and billed tokens are not claimed. A caller who uses full recall incurs preview + raw + call cost. Compressed disk bytes are not model-token savings.

## Paired tool-output replay

Windows x64, Go 1.26.3, Python 3.11.9, tiktoken 0.14.0 / o200k_base. v1.1 baseline 605276efb761430c2b2d493389e66e8d3bbfbcf6; the local candidate includes uncommitted source. SHA-256 binaries: baseline 2e2875957df7d095437b1080dc6a5f992f17296a1611f1405df37b6507003f42, candidate 1f1f755e0923b4abf982dde14e8948cdacd7470c5c6f94b41cad28e5d46e32b3. Same local bytes and tokenizer on both sides. First plus nine interleaved warm launches per arm per case. Times below are warm p50/p95 milliseconds, not producer duration; [all launches and per-input hashes](evidence/rc1-replay.json). The noise floor depends on concurrent work and Windows process startup.

| Input | Raw tokens | v1.1 | Candidate | v1.1 ms | Candidate ms |
|---|---:|---:|---:|---:|---:|
| go-pass | 504 | 504 | 68 | 8.2/9.3 | 12.5/12.9 |
| go-fail | 535 | 535 | 535 | 7.8/8.7 | 8.2/9.0 |
| cargo-pass | 823 | 823 | 206 | 32.1/33.7 | 13.4/14.7 |
| cargo-fail | 920 | 920 | 920 | 33.1/34.8 | 9.0/10.8 |
| ninja-pass | 672 | 690 | 68 | 69.4/72.8 | 12.6/14.0 |
| ninja-fail | 497 | 497 | 497 | 7.9/9.3 | 8.2/8.8 |
| typed-filter | 4,896 | 4,896 | 4,896 | 11.2/11.6 | 11.3/12.5 |
| typed-table | 4,896 | 4,896 | 2,889 | 11.6/12.5 | 17.9/18.2 |
| typed-outline | 4,896 | 4,896 | 69 | 11.1/11.5 | 17.5/19.3 |
| alternating-block | 1,506 | 862 | 53 | 71.7/77.0 | 13.8/15.8 |
| short-burst | 223 | 223 | 40 | 8.3/10.3 | 12.8/14.1 |
| raw-structured | 1,800 | 1,800 | 1,800 | 9.1/9.7 | 9.0/10.4 |
| unicode | 1,442 | 29 | 43 | 67.9/168.6 | 13.0/17.6 |
| ordinary-diagnostics | 1,269 | 1,269 | 1,269 | 88.1/95.1 | 26.1/28.3 |

**Default-mode total, 12 distinct inputs:** 15,087 raw → 13,048 v1.1 → 10,395 candidate. Savings are 31.10% vs raw or 20.33% vs the prior adapter, not an average of case percentages. Do not add the two optional views of the same 180-record input to this denominator. v1.1 won the Unicode repetition by 14 tokens and several inexpensive inputs were quicker without publication. Baseline Ninja grew from 672 to 690 tokens. A byte-based runtime heuristic is not a token guarantee.

Real local microprojects: 36 independent Go packages, 96 Cargo tests, 42 independently compiled C objects using Ninja/MSVC. Each had a successful and failing run (exit 1, 101, 1); captures are real compiler/test output from deliberately controlled projects, **not historical user sessions**. Remaining cases are generated fixtures. All candidate native handles recovered the original bytes; default structured records/opaque diagnostics and all three process failures were exact raw.

## Did the downstream task still work?

Deterministic tasks compared answers from original captures, v1.1 output and candidate output. Successful Ninja identified item41.obj and 42/42. Go identified TestQueue, unit_test.go:3, expected 17 vs actual 19. Rust identified queue_047 at src/lib.rs:96, actual/expected 1/2, with 95 passing and 1 failing. Ninja identified failed item24.obj, source item24.c:1 and C1189/BUILD_DIAGNOSTIC_24, and reported the stop rather than claiming all objects built. See the task booleans for each arm. These are separate from marker presence and full-recall equality; we did not claim a model evaluation.

**Queryable evidence:** 4,896 raw tool tokens for 180 typed records. The table costs 2,889. The opt-in outline costs 69 including its handle. The checked downstream question was the value of message at src/job05.ts line 79: accepted, recovered by exact conjunction, not present in the outline. End-to-end total 134 = 69 outline + 37 query command + 28 returned tokens (97.26% below raw); 15 path+severity results total 513; an absent line totals 101. All answers cross-checked against independently decoded original rows. The one-row query took 12.018 ms in addition to the outline. No-match returned an empty result, not fabricated data. These overheads include command text, not platform call envelopes, model reasoning, retries, agent latency or billing. Full recall of the outline input needs at least 4,965 tool-result tokens before paying for its call. A narrow query is useful when the question is narrow; if you need everything, use raw.

## Reproduce or supply a workload

Use a fresh directory for captures. Run scripts/create-demo-corpus.py NEW_DIR --ninja ABSOLUTE_NINJA --cc ABSOLUTE_CL from a Windows development terminal with Go, Cargo/MSVC linker and Ninja available. It generates and runs only its own isolated sources; no user project code. Replay with Python and benchmark-only tiktoken:

~~~powershell
python scripts/replay-tool-output.py --corpus NEW_DIR --baseline C:/path/to/v1.1/src/rtk-codex.exe --candidate src/rtk-codex.exe --samples 9 --output result.json
~~~

For private workload inputs, use relative filenames in manifest.json under cases; each case specifies name/file and optionally mode (filter/table/outline), keep markers, producer_exit, typed queries, or a deterministic task pattern and expected captures. Replay reads bytes only; it does not execute recorded commands. Use local de-identified inputs, and do not publish manifests or original captures without authorization. The benchmark runs only the two explicitly selected adapter binaries. Retain a representative mix of concise, failing, cached, structured and verbose commands.

No paid model calls, fresh live Desktop model session, live profile write, or external publish were used. Codex acceptance of a trusted production profile must be checked separately if deployment is authorized. For session-level numbers compare the same tasks with/without the hook in isolated profiles, counterbalance order, distinguish cold cache from warm cache, and collect input, cache-read, cache-write, output, elapsed time, accuracy and retries from actual telemetry (do not infer unavailable fields).
