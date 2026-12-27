# Frozen real-world benchmark and native usage receipts

The candidate and producer history must be pinned separately. The standalone benchmark now derives the four actual public source blobs using git show from a1bcb43ccc1a2f0081e6d4227b9c1c24d105c674 and 114 actual public Git history rows from that same commit. It never switches the current checkout. This allows later candidate commits to be measured against identical logical evidence. Absolute temporary path spelling can still alter proxy token counts.

Run tests/standalone-targets.py with a named candidate executable. It verifies search exact original and target line, page reconstruction and a deliberately later selected record, mixed actual source search and Git history with an initially withheld tail fact, and tiny/failed raw controls. The mixed producer explicitly expands source indentation before printing a human-oriented report; original output in this test is that formatted report, not the original source file bytes. An initial tabular-looking mixed result stayed raw as designed.

Windows installed dev.4, exact facts and full recall; o200k_base proxy includes actual initial command and all model-visible selected output, plus retrieval commands/results as applicable. Independent full-byte validation commands are test-only, not credited as agent input.

| Route | Plain proxy tokens | Compact proxy tokens including requested recovery | Savings |
| --- | ---: | ---: | ---: |
| Source search plus exact lookup | 1,854 | 862 | 53.5% |
| Selective history, first page plus later record | 4,098 | 1,186 | 71.1% |
| Entire history, all pages | 4,098 | 3,457 | 15.6% |
| Mixed compound inspection plus withheld tail | 3,894 | 451 | 88.4% |
| Tiny raw control | 28 | 60 | Negative: do not wrap trivial calls |

Failed producer remained raw with original exit status. On native WSL exact search 3,954 to 1,727 bytes, history 15,359 to 3,588 first-page bytes with all three pages exactly reconstructed, compound 12,454 to 413 first-view bytes and exact later tail. No WSL tokenizer estimate; no API call in this replay.

## Native provider usage

The earlier actual DeepSeek Full result receipt omitted numeric usage, but the native session journal records numeric usage on each assistant message. The optional read-only scripts/usage-monitor/native-deepseek-usage.mjs consumes the exact prior peer receipt (session ID, request ID, floor) and sums only the single completed unsteered turn's verified native DeepSeek assistant events. It refuses mixed or incomplete turns; unknown counters are not zero. It validates each total as input plus cache read/write plus output. The previous test has six native provider messages and five shell calls. Usage numbers are cumulative processing across messages rather than unique tokens or billing. User-specific native receipt totals remain local, not published. This is a single existing compact-run attribution, not a matched raw versus compact provider comparison.

## Next matched native comparison

Use fresh, separate same-model native sessions with the same plugins and tool profile, not the large existing persistent peer conversation. Freeze candidate binary SHA and the producer ref above, record order/recall counts, and prevent unrelated tools from emitting extra output. Counterbalance raw/compact order, capture every assistant usage event across initial and withheld follow-up prompts, and record cache reads, writes, uncached input and completion separately. Measure exact answer and retrieval completion before claiming savings. Include exhaustive versus selective history and raw control. Do not reuse the already-completed provider request or substitute a bare API-only model response. A provider comparison requires additional native model turns and should be explicitly cost-bounded; no additional provider calls were made for this benchmark.
