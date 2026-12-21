# RTK-Codex v1.2.0 · fidelity research and release evidence

## Findings from the v1.1 audit

The first audit tested 20 Git cases, 15 real build/test executions, 10 same-run Tee controls and 21 stress cases. Git abbreviated IDs and paths survived, but only 47/230 sampled nonblank commit body lines remained in compact history. Seven stress cases lost 16 immediately visible tested facts, despite local recoverability. Diverse build logs sometimes grew in token count after a recovery hint. One fresh routine debugging pair saved 91.7% of command-output tokens with the same correct answer. In the long-log pair, raw Codex could not see the truncated middle. RTK retrieved every needed fact, but a missing PATH command caused four extra shell calls, 39.31 s elapsed versus 18.75 s, and much higher aggregate reported input tokens.

A full-copy recovery strategy can erase the savings. For seventeen selected stress cases the raw total was 189,315 tokens, the v1.1 visible total 89,783, and fetching the entire original for all seven missing-fact cases would raise that total to 205,341 before tool-call overhead.

## Research and selected approach

| Approach | Evidence | Decision |
|---|---|---|
| Repetition and exact templates | [CLP, OSDI 2021](https://www.usenix.org/conference/osdi21/presentation/rodrigues) exploits repeated log structure for lossless compression and search. [Logzip, ASE 2019](https://arxiv.org/abs/1910.00409) studies semantic log compression. [A FAST 2021 evaluation](https://www.usenix.org/conference/fast21/presentation/wei) demonstrates why workload and startup cost matter. These studies measure log storage/processing. | Fold exact repeated blocks and preserve field values of verified templates directly in the visible text. Keep unknown records unchanged. |
| Learned log templates | [Drain reference implementation](https://github.com/logpai/logparser/blob/main/logparser/Drain/Drain.py) groups log messages by similarity and generalizes variable positions. | Avoid fuzzy clustering on the automatic path. Use bounded literal templates, match the whole record, preserve every varying field and verify reconstruction. |
| Semantic prompt compression | [LLMLingua-2, ACL 2024](https://arxiv.org/abs/2403.12968) evaluates selective token compression on language tasks. Exact recovery of arbitrary build diagnoses does not follow from those evaluations. | Reserve summaries that omit fields for an explicit request. Preserve the raw log locally and permit narrow queries. |
| Token accounting | [tiktoken](https://github.com/openai/tiktoken) uses BPE and byte/token ratios depend on content. [OpenAI prompt caching](https://developers.openai.com/api/docs/guides/prompt-caching) explains prefix caching and usage categories. | Use a cheap conservative lexical estimate on the hot path with a 15% margin and minimum estimated savings after the actual hint. Use o200k_base for paired measurements and count recovery output/extra model turns separately. |
| Native Codex hook | [Codex hook contract](https://learn.chatgpt.com/docs/hooks) documents PreToolUse input rewrites. | Continue to preserve the normal command and nested tool-result contract. No proxy, daemon, or second model call. |

The selected mechanism is structural redundancy, not searching out apparently unimportant log statements. For the original compiler fixture, the independent research prototype reduced 18,048 LF-normalized tokens to 4,936 including a realistic hint, with all 1,200 numeric IDs and five diagnostics preserved. This motivated the production numeric template view.

For net task measurement, use raw output tokens minus the sum of view output tokens, recovery output tokens and corresponding added tool-call arguments; true session input, cache-read/cache-write, output and wall time require actual turn evidence. The benchmark uses output text accounting and explicit recovery scenarios. The live session receipts expose actual aggregate model usage and time; cache conditions vary.

## Implementation

- Exact repeated blocks up to eight lines are run-length represented, including failed commands. Reversible recognized numeric progress templates retain all changing decimal spellings in order and keep constant terms literal. Every field is independently reconstructed before committing the view. Go/Cargo successful records use explicit field labels only when identities and timing remain present and net estimates are favorable.
- The automatic upstream cap is retired. Native gzip entries provide byte-identical local recovery, including the raw preview; legacy SQLite recall remains available with the optional pinned engine.
- The default parser conservatively protects structured JSON, JSONL, XML, CSV and TSV even after package/build preambles. A Node assertion object's property commas must not accidentally disable repetitive diagnostic folding.
- Native Git executes the source command once. Any author dictionary expands to the exact author line, while the full commit ID, dates, subject, body, merges and order are retained. Status and diff are raw.
- Large otherwise-uncompressed automatic terminal text retains the original and adds a direct executable/hash plus bounded verbatim diagnostic excerpt near the beginning. Large compressed results move the verified hash to the beginning. Narrow contextual grep returns ordered overlapping windows without duplication. This protects against the observed model-facing truncation and avoids rerunning the producer.
- A single native dispatcher retains the v1.1 startup design. Unprofitable groups are scanned only once even when all rows share the same shape. Long raw streams over 8 MiB remain pass-through; no unbounded capture is introduced.
- Core needs neither the vendor executable nor Node.js. Full preserves the prior optional vendor engine and notices for older SQLite entries. No public adapter license change is implied by the owner's authorized private GitHub release.

## Acceptance criteria

Rerun the original full 66-case matrix against the exact release binary. Review the independent view-decoder checks, same-run Tee recovery, structured guards, observed status, and literal diagnostics; count the actual visible recovery hint. Verify a fresh model can answer routine repetitive diagnostics without recovery, the templated long compiler failure without hidden facts or rerunning, and a unique result clipped by Codex through a single context query. Preserve negative findings. Release only the runtime whose hash matches the benchmark and installed acceptance.

## Final workload benchmark

Release executable SHA-256 A94CE74957989C95F14D3CE35983D0D6DBAAA872DDE3B742132AD19B34BF38D0. The Windows x64 release harness ran the original 66 cases plus the live Node assertion shape. All 67 exit statuses matched. All 3,543 checked fact instances survived literal output or independent decoding. All required byte-exact bypass checks passed, with zero decoder errors. Exact same-run Tee capture and deterministic filter recall were verified separately from independently executed timing and CRLF differences. The pytest fixture was anchored with a local pytest.ini after both raw and wrapped runs reproduced a race collecting unrelated temporary paths under a home-directory config.

| Workload | Raw tokens | v1.2 output tokens | Saved |
|---|---:|---:|---:|
| Git 20 cases | 31,423 | 30,689 | 2.34% |
| Build/test 15 cases | 20,042 | 19,076 | 4.82% |
| Git and build together | 51,465 | 49,765 | 3.30% |
| Same-run Tee 10 controls | 19,285 | 18,110 | 6.09% |
| Selected 17 stress cases (same exclusions as prior audit) | 189,315 | 104,824 | 44.63% |
| All 21 stress cases including large raw binary/oversize controls | 2,790,218 | 2,705,727 | 3.03% |
| Long 1,200-record compiler log with warnings | 24,060 | 3,832 | 84.1% |
| Actual automatic long compiler failure | 18,058 | 3,822 | 78.8% |
| Actual repetitive assertion fixture, exact same-run | 4,521 | 408 | 91.0% |

The historical v1.1 log aggregate saved 69.0% by losing metadata and body lines. The v1.2 Git path uses all original metadata. Status was exact and unchanged. The new 44.63% stress reduction retained every checked fact after decoding; v1.1 saved 52.6% gross while seven cases lost checked facts. The original 1.1 audit and final measurements have different Git revisions and independent run durations, so compare each candidate to its own fresh raw output.

Diverse build output excluding the noisy repeated fixture grew 18,571 to 18,782 tokens (1.14%). Most of this is the PowerShell terminal formatting difference between direct native LF output and pipeline CRLF, plus independent timing noise. Same-run diverse outputs were raw and carried no recovery hint. The savings gate deliberately bypasses marginal views rather than assuming byte changes imply token savings.

For the extra exact same-run repetitive assertion fixture, a real targeted lookup returned 136 tokens and its command text cost 75 tokens. Raw 4,521 versus view 408 plus query 75 plus response 136 equals 3,902 tokens saved (86.31%). Fetching the complete original would instead cost another 4,521 tokens and eliminate the initial saving. The live routine required no lookup. [Summary](evidence/v12-benchmark-summary.json) · [per-case counts](evidence/v12-workload.csv) · [narrow-recovery receipt](evidence/v12-routine-recall.json).

## Fresh sessions through the installed release binary

Identical prompts from the original audit were run in new GPT-6.2-Sol sessions at low reasoning, using the Desktop-bundled Codex CLI 0.179.0-alpha.5.1. The command did not mention compression. The hook definition remained byte-for-byte identical; the installer updated its target.

| Task / mode | Shell calls | Output tokens | Command-text plus output tokens | Time | Model result |
|---|---:|---:|---:|---:|---|
| Routine raw | 2 | 4,536 | 4,667 | 19.97 s | Correct |
| Routine v1.1 | 2 | 377 | 567 | 17.22 s | Correct |
| Routine v1.2 | 2 | 412 | 602 | 17.92 s | Correct |
| Long build raw | 1 | 18,058 | 18,123 | 18.75 s | Middle diagnostics unavailable due host truncation |
| Long build v1.1 | 5 | 4,224 | 4,826 | 39.31 s | Correct after failed PATH recovery and further calls |
| Long build v1.2 | 1 | 3,807 | 3,931 | 17.52 s | All requested diagnostic details correct, no recall |
| Additional unique log v1.2 | 2 | 32,195 | 32,436 | 22.59 s | Both hidden values recovered in one narrow query |

The long build's original producer exit was 3; raw PowerShell reported 1, while the wrapper retained 3. Routine and long builds ran once each and kept every requested detail. For the extra unique log, the original producer yielded 32,022 tokens. Codex's host clipped the middle; the view's front hint supplied the actual executable and the model used one grep/context command costing 77 response tokens. This adds 173 recorded output tokens (0.54%) to the raw producer but delivers the requested facts without a producer rerun. Recoverability of this otherwise-uncompressible stream is the reason for the small supplement. Full recall independently matched each of the three exact producer-content hashes.

For the long build, command-plus-output tokens fell 18.5% compared with successful v1.1 recovery and the wall-clock time fell 55.4%. Compared with the incomplete raw path, recorded command-plus-output fell 78.3%. Routine command-plus-output fell 87.1% versus raw.

Actual turn.completed aggregate input tokens for routine were 106,425 raw / 86,983 v1.1 / 87,122 v1.2; long-log counts were 121,420 raw / 215,974 v1.1 / 61,176 v1.2. These individual observed totals include cache and extra model turns. Cache usage differed materially. They cannot establish a general billing reduction. [Fresh-session receipts](evidence/v12-live.json).

## Dispatch and streaming benchmark

31 interleaved warm process launches per request on the same machine, v1.1 native versus v1.2 native. Medians (old → new) were 7.42→7.66 ms for bypass, 7.69→8.02 ms for npm test, and 7.94→8.22 ms for Git status. The native hook remains near 8 ms. Three paired slow fixtures per version measured median first visible progress 0.964→0.951 s and median completion 3.433→3.360 s; all markers appeared exactly once and the 300 repeated lines folded. These are isolated launch/stream measures, not all-build wall time. [Samples](evidence/v12-startup.jsonl).
