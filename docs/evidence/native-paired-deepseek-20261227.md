# Repeated real-workload acceptance: Dev.4, Dec 27, 2026

**Candidate:** installed optional Dev.4 Windows binary SHA-256 6ffc6e5fbac743131e31e0b90a06fd7086a0a4e2043d7e158351e51c51dc4668. Source 5969baf. Actual normal stable installation remains 1.6.2. No active hook/profile changed. This is not a claim of universal or competitor-leading savings.

## 1. Deterministic replay: a genuinely separate public repository

The frozen Lodecut corpus (a1bcb43ccc1a2f0081e6d4227b9c1c24d105c674) ran five times on native Windows and three times on native WSL. Every run recovered exact originals, all 114 history rows and field ordering, an initially withheld fact and compound tail, and raw/failed controls. The independent Lodestar holdout uses public tag v3.1.2 / 343a1e2e5624a771f73afaf2a089826aa3e5c903, confirmed against its remote tag. Different languages, source files, log history and sizes. Three repetitions of 3/12/24 source files and 20/100/144 history rows; default machine JSON and actual failed Git producer exit, stdout and stderr preserved. Sixteen additional search/history replay checks plus all corresponding raw/failure controls passed for the Lodecut Windows and WSL repetitions; nine second-repository workload groups passed as well. Source corpora and scoring oracles independently regenerated with byte-identical frozen history; freeze seven-character IDs from full SHA rather than depend on Git's moving abbreviation defaults. Temporary path spelling affects the exact proxy counts, not the facts.

| Actual workload | Proxy input savings including initial command + selected recovery (o200k_base; not DeepSeek usage) |
|---|---:|
| Lodecut real source search, 5 repeats | 52.7–53.8% |
| Lodecut selective history, 5 repeats | 71.1% |
| Lodecut exhaustive history, all pages, 5 repeats | 15.6% |
| Lodecut mixed compound + withheld tail, 5 repeats | 88.2–88.6% |
| Lodestar 3-source search (three repeats) | 53.4–54.2% |
| Lodestar 12-source search | 59.7–60.3% |
| Lodestar 24-source broad search | raw, about 34 proxy tokens of wrapper overhead |
| Lodestar 20-record history | raw, about 34 overhead |
| Lodestar 100-record history | 64.4–64.5% |
| Lodestar 144-record history | 74.5% |

The broad 24-source search (about 192–197 kB) is a useful non-win. A direct Go probe on the actual public output found three lines that activated the existing secret-content detector, no fold marker, and a potentially exact encoding; search-safe eligibility correctly refused. Do not weaken the privacy guard to increase the score. Ordinary short/raw operations should bypass the wrapper. Native platform qualification is separately recorded in [native candidate platforms](native-candidate-platforms-dev4.md); no reruns of unchanged package tests were necessary.

## 2. Genuine autonomous Native DeepSeek Full tool use

One pilot and four subsequent dedicated fresh sessions; exact provider/model deepseek-official/deepseek-flash, native Full with Max reasoning. Two compact trials (B1, C2) each answered **127/127** scored fields, ordered ID positions and length after selected/whole-output recovery, using four actual pwsh calls initially and four or five after the withheld/exhaustive question. Actual result bytes matched the driver trace for the measured shell commands, and the raw bypass suffix prevented secondary native transformation. The two autonomous compact answers recovered all 114 history IDs in order. Each nevertheless chose full compound recall (13,720 B) when narrow recovery was possible; exhaustive history needed three continuation pages. C2 also used a shell-only array-count check. These costs count.

All three raw attempts (pilot A1; later B2 and C1) finished a native model turn **without executing even the first tool**. They returned progress-only answers, no facts. These failures occurred before the raw/compact output could be exposed, so they cannot be attributed to the codec. Record all three, do not silently rerun or exclude from the reliability narrative. **There is no completed matched autonomous raw-vs-compact pair, and no autonomous cost-superiority claim.** A fresh Full session's first native request registered 222 tools and injected runtime/skill instructions; all checked arms had that same tool count. A no-tool pilot still processed 95,927 input tokens. A fresh session removes previous conversation history, but not tool/instruction overhead or provider prefix caching. A subsequent read of the actual A1/D1/F1 `request/header` records confirmed 222 model tool definitions and 251,655 serialized schema bytes, plus substantial injected text. See [the follow-up measurement](retrieval-curve-dev5.md#native-full-overhead-measured-without-paying-for-more-inference); this is not an attribution of all 95,927 tokens to tools.

| Native arm | Result | Uncached input | Cache-read input | Output |
|---|---|---:|---:|---:|
| A1 raw pilot | no tools | 81,719 | 14,208 | 188 |
| B1 compact | 127/127 | 88,836 | 881,792 | 5,225 |
| B2 raw | no tools | 14,869 | 81,024 | 70 |
| C1 raw | no tools | 14,869 | 81,024 | 96 |
| C2 compact | 127/127 | 39,388 | 1,044,608 | 8,255 |

These counts are summed across actual native assistant requests, not unique context tokens or user bills.

## 3. Controlled matched native evidence trials

To isolate model comprehension and actual provider usage from the failed autonomous tool admission, supply the **actual** raw or compact command results to the same native DeepSeek Full profile in a fresh turn. No model tools or naked API. Exact controlled recall outputs are supplied only when the later question is asked. Same prompt schema and frozen gold within each pair, reverse order on repeat. This mode measures reading and recovery, not autonomous query selection. Two development-corpus pairs (initial, selective and exhaustive follow-up), and two further held-out Lodestar pairs (initial, omitted exact later record and absent commit control). The raw arm can use its original prior context, compact arm is charged all supplied recovery evidence, including command labels. Gold locked before requests. No account identifiers or raw private logs are published.

| Pair (order) | Raw accuracy | Compact accuracy | Raw cumulative input | Compact cumulative input | Input reduction | Raw output | Compact output | Est. raw / compact USD |
|---|---:|---:|---:|---:|---:|---:|---:|---:|
| Lodecut D (raw first) | 126/127 | 127/127 | 318,454 | 292,839 | 8.04% | 8,099 | 6,619 | .013340 / .010209 |
| Lodecut E (compact first) | 126/127 | 126/127 | 316,539 | 292,150 | 7.70% | 5,533 | 6,407 | .004419 / .005293 |
| Lodestar F (raw first) | 7/7 | 7/7 | 223,070 | 199,223 | 10.69% | 515 | 450 | .010456 / .006822 |
| Lodestar G (compact first) | 7/7 | 7/7 | 222,942 | 199,204 | 10.65% | 345 | 408 | .000965 / .000961 |
| **Total** | **266/268** | **267/268** | **1,081,005** | **983,416** | **9.03%** | **14,492** | **13,884** | **.029180 / .023284** |

Two development selective prompt IDs were supplied as lookup anchors, not blind recall questions. Excluding those four scored anchor positions per arm gives 262/264 raw and 263/264 compact; the exhaustive ordering still includes the known IDs. The independent holdout did not supply the requested date/subject. The historical aggregate and measured usage are unchanged.

Uncached input 117,293 raw / 81,656 compact; cached read 963,712 raw / 901,760 compact; no cache writes in these receipts. Cumulative total processing 1,095,497 / 997,300 (8.96% lower). Estimated direct-tariff cost 20.2% lower pooled, **not reliable universal dollar savings**: reverse Lodecut pair cost more even while input decreased. One compact exhaustive ID was wrong in one repeat despite exact codec recovery; both raw development runs returned null on a known compound fact. No statistical superiority claim from that small difference. Both holdout arms correctly recovered the initially omitted real record and reported null for an absent commit in both orders. Exact recoverability of the codec is not the same as perfect model recall.

The actual evidence content before retrieval was 34,298 B raw vs 5,776 B compact on Lodecut (83.2% reduction); compact selected retrieval 310 B plus exhaustive continuation 7,497 B, still 13,583 B versus 34,298 B (60.4% less, before wrapper prompt text). The Lodestar holdout was 51,630 B raw vs 19,827 B compact initially plus 249 B of exact selective recovery (61.1% less evidence, before command labels). Native input reduction is smaller because the unchanged Full agent context dominates each request.

[DeepSeek public Flash rates](https://api-docs.deepseek.com/quick_start/pricing/) as checked this Sunday: $0.15 uncached input, $0.003 cached input, $0.60 output per million. [Default provider prefix caching](https://api-docs.deepseek.com/guides/kv_cache/) means fresh sessions aren't provider-cold; record actual categories, not just totals. Estimates assume direct off-peak tariff, zero cache-write tokens, and journal-observed requests only, not billing reconciliation. The observed experiment, including all 3 unsuccessful autonomous starts, used 13 sessions, 27 native user turns, 44 assistant messages and 17 shell calls. Observed usage across all attempts: 438,630 uncached input, 3,968,128 cache reads, 42,210 output; **estimated $0.103** of direct Flash model tokens. No other paid tools were instructed/used; invoices not read.

## 4. Reproduction

No automatic live tests, schedules or additional spend are triggered by this code. Use an explicitly authorized native test budget and isolated Full sessions, not the user's interactive chat. The examples are PowerShell, in this repository. Have the exact public Lodestar tag available in a local clone; use any directory but never mutate the real library or profiles.

1. For deterministic repeat: python tests/standalone-targets.py CANDIDATE_EXE (repeat 5 times); python tests/frozen-lodestar-targets.py CANDIDATE_EXE LODESTAR_CHECKOUT 3. On native Linux use the native binary and an actual git checkout with the pinned history. Check process exits and exact receipts.
2. For real native sessions: python tests/prepare-native-pairs.py CANDIDATE_EXE EMPTY_FIXTURE_DIR > REPORT_DIR/oracle.json. Use an empty fixture outside other projects; do not give the oracle to the model. Start Full on the existing native port 3080. Invoke node tests/native-paired-turns.mjs B1 FIXTURE REPORT_DIR/B1.json, then B2, C1, C2. Each receipt refuses a duplicate filename; a timeout means reconcile the original request from its native journal, not resubmit. Pilot A1 used the earlier prompt and is retained as a failed attempt. All later requests use the checked runner.
3. For controlled evidence: python tests/prepare-native-evidence.py FIXTURE REPORT_DIR/oracle.json REPORT_DIR; invoke node tests/native-paired-turns.mjs D1 FIXTURE REPORT_DIR/D1.json REPORT_DIR/D1-evidence.json; repeat D2, E1, E2 in that order. The script checks the exact native provider/model per assistant message and records every usage counter. Stop for missing usage, excess processing or unexpected tool calls, without silently rewriting trials.
4. For independent holdout: python tests/prepare-native-holdout.py CANDIDATE_EXE LODESTAR_CHECKOUT EMPTY_HOLDOUT_DIR REPORT_DIR; invoke the same native runner with F1, F2, G1, G2 and their evidence JSONs, using the independent fixture cwd. This is read/recall comprehension only; no external model tool use.
5. python tests/score-native-pairs.py REPORT_DIR compares the independently materialized gold and exact ordered IDs, including explicit null for the absent fact, and emits numeric results plus mismatch keys. Keep raw receipts private. Compare actual uncached, cached and output categories as well as aggregate input; do not treat missing counts as zero.

**Conclusion:** Reproduced on two unrelated public software corpora, multiple volumes, two orderings, and several native platforms. The codec's exact recovery and deterministic work are strong; the controlled native evidence tests give a measured, consistent 7.7–10.7% processed-input reduction at nearly equal answer accuracy. The autonomous Full harness is not reproducibly accepting raw tool tasks and its massive tool/skill context dilutes savings. Next: isolate that failure and test a reduced tool profile in an explicitly approved disposable native session; compare more independent repositories, long-run retrieval mixtures, screenshots and other providers before making universal cost claims. Do not make release promotion contingent on misleading claims about model perfection.
