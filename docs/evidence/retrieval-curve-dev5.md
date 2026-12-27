# Dev.5: independent corpus, selective retrieval and native request overhead

## Reproducible workload

Third independent open-source corpus: [ripgrep 15.1.0](https://github.com/BurntSushi/ripgrep/tree/af60c2de9d85e7f3d81c78601669468cf02dabab), tag verified against upstream, commit af60c2de9d85e7f3d81c78601669468cf02dabab. A shallow read-only checkout with 260 commits, 40 actual Rust source files and 260 actual history records. No account data, no model calls, no model cost. Actual Windows x64 and native WSL x64 executable paths. Build identity: Windows candidate d248428c196c37eec42582b59eab94117eced2fd41a8825331874ab77906f9ea, Linux candidate 73198836d196b2d12bc0b6b99281fa216b8787eb368d0f179bc99dff614a919b (native execution of cross-built binary and Go test binary). Stable baseline binaries version 1.6.2, Windows 2da2c0a4aea848e9ee22d8b2c3bb9d0254cb139cc157673ebb796f2babfa15aa, Linux 7cd434b3eb9155a00975bdf73f22d4904735d24dfaf694dbd9cf2e706bea8d75. No live profile changed.

## Where the savings disappear and return

All quantities below are o200k_base proxy tokens on Windows, including command strings plus displayed output. They are not DeepSeek tokens, wall time or bills. Raw baseline = direct command and full original output. Stable 1.6.2 explicit standalone kept the results raw. Search rows are encoded, not withheld; repeated lookups are deliberately redundant, measuring the penalty when a reader asks for the original spelling rather than decoding the grouped view. The 130/260 selective history workloads explicitly choose only IDs absent from the first page. Fixed seed 149 picks reproducible, varying locations.

| Workload | Raw | Candidate first view | 16 individual exact lookups | 16 in one regex | 64 in one regex | View plus full raw recovery |
|---|---:|---:|---:|---:|---:|---:|
| Search 8 sources, 102 hits | 2,469 | 1,836 | 3,339 | 2,454 | 4,202 | 4,293 |
| Search 20 sources, 1,192 hits | 28,451 | 18,133 | 19,642 | 18,802 | 20,618 | 46,474 |
| Search 40 sources, 2,421 hits | 59,740 | 38,590 | 40,104 | 39,279 | 41,085 | 98,083 |
| 130 history rows (76 initially withheld) | 4,408 | 1,571 | 3,201 | 2,290 | 4,340 | 5,991 |
| 260 history rows (206 initially withheld) | 8,545 | 1,563 | 3,088 | 2,239 | 4,260 | 10,116 |

A small search is no longer profitable after 16 individual lookups; batching the same 16 saves 885 proxy tokens and stays barely below raw. Large search with 64 batched exact lookups still saves 31.2%. A whole recovery after a compact view costs more than raw by design; do not compress when the entire output is needed verbatim. The 40-row history fit a complete selective-like view under ordinary --pages; explicit Dev.5 preview conservatively returned raw on both OSs.

Actual cause of Windows Dev.4 130/260 history pass-through: the parser accepted both inputs, no secret guard (zero flagged rows), but exhaustive estimated page costs 5,917/11,345 exceeded the required 20% margin over 7,281/14,117. An explicit sparse-inspection use case is materially different from consuming every row. Native Linux's shorter recovery commands made ordinary exhaustive pages profitable on this corpus. Do not generalize one host's admission decision to another.

**Dev.5 adds `run --pages-preview -- EXECUTABLE ARGS...`** for only a few needed records. First page must remain profitable including wrapper cost; all rows must be independently pageable, secure complete originals are stored first, machine default, failed/unsafe and unrecoverable results still pass raw; ordinary --pages retains its exhaustive cost gate unchanged. View explicitly describes initial-only savings. Compared to raw, 130-row initial reduction 64.4%, 260-row initial reduction 81.7%; with 16 actual withheld exact records in one retrieval, 48.0% and 73.8%; with 64, 1.5% and 50.1%. No extrapolation to all tasks. Keep --grep exact row queries grouped by regex alternation instead of repeated --full; --find returns a bounded match-centered excerpt, not a guarantee of complete record text.

Windows and native WSL: every reduced case recovered complete original bytes; all individually selected rows and batch results verified original exact lines/order/no extras. Identical rerun recovered the same immutable gzip object(s) and byte digests. Six machine-data controls (three actual rg JSON streams captured from the very same invocation and three historical NDJSON datasets) plus failed rg and failed preview producer preserved exact streams and exit code; preview metric bucket records reduced/raw and failed producer. Focused Go page tests (including continuation, malformed, sensitive, oversize and failed retention) passed on both native execution paths. WSL uses UTF-8 byte+argv counts rather than tokenizer; 130/260 initial preview 3,762 bytes against raw 12,917/24,706; 16-record batched 5,698/5,515. These are not Windows token values. No standalone stable hook promotion.

## Native Full overhead, measured without paying for more inference

Re-read original settled A1, D1, F1 journal request headers (not registry inventory). Each request header carried **222 model tool definitions, 251,655 serialized JSON bytes**, including pwsh 3,507 bytes; MCP-prefixed five definitions 8,150 bytes; the remaining 216 definitions 239,775 bytes (excluding array separators). A1 no-tool user request text 1,015 bytes; system prompt 69,993, agent instructions 19,333, runtime context 881, skill catalog 46,805 bytes, actual provider input 95,927 tokens. These are actual journaled model declarations and text lengths, not separate measured provider token costs, and cannot by themselves assign the entire token bill to schemas. D1/F1 had the same schema size. The user's interactive profile was not changed. Installed runtime source supports per-Agent tool availability and scoped `restrict`; the installed optional capability broker has a per-agent mask. The tested request header does not include a `capabilities` tool; its mere presence on disk is not proof of activation. Source captures tool declarations before `agent/pre-step`, so test a restriction before first capture, and compare actual header contents. Next paid experiment, if separately authorized: one harmless actual pwsh call per equivalent disposable Full-derived profile first, then matched tasks only if both admit tools. Do not substitute the naked profile or reconfigure the interactive host.

## Reproduction

```
git clone --depth 260 --branch 15.1.0 --single-branch --no-checkout https://github.com/BurntSushi/ripgrep.git RIPGREP_CHECKOUT
python tests/retrieval-curve.py CANDIDATE STABLE RIPGREP_CHECKOUT --preview
node tests/native-header-size.mjs EXISTING_PRIVATE_REPORT_DIRECTORY A1 D1 F1
```

Omit --preview when comparing Dev.4. The script reads Git blobs only, captures producer outputs in disposable state, compares exact original SHA/rows, charges all actual retrieval commands and labels units; tiktoken is optional. Native header reader only inspects three already-settled scoped sessions, emits lengths/counts, never submits requests. Two supplied development lookup IDs in the earlier controlled native prompt were scored; the saved receipt now separately reports the 262/264 raw and 263/264 compact non-anchor fields/positions (the exhaustive ordering includes known IDs; not advertised as entirely blind). See [original native evidence](native-paired-deepseek-20261227.md). No new paid calls.
