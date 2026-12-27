# Matched native model comparison: Sol, Terra, Luna, DeepSeek Flash

Dec 27 2026, same public ripgrep 15.1.0 corpus pinned to `af60c2de9d85e7f3d81c78601669468cf02dabab`, first 130 actual commit records, one real out-of-window commit as absent control. Candidate Dev.5 `ab7a5c3`, same executable SHA d248428c196c37eec42582b59eab94117eced2fd41a8825331874ab77906f9ea. Each model independently performed actual native shell calls; raw/compact fresh sessions, same question and oracle, no prior history. The 8 supplied IDs are **lookup anchors, not scored answers**. Twenty scored values: three first-record fields, sixteen initially withheld dates/subjects, and one explicit null for the real outside-window ID. Compact first view retained the exact original and all eight requested records separately recovered together. Actual tool-output SHA-256s matched the real producer's output in every admitted command. No private corpus, interactive profile change, paid API substitution or stable promotion.

## Native measured input and task outcome

These are native main-thread cumulative input counters (cached reads included), not unique tokens, subscription quota charges, or invoices. Codex CLI 0.179.0 logged in through ChatGPT subscription; exact model and High reasoning verified from each original native `turn_context` journal. Native DeepSeek Full explicitly verified `deepseek-official/deepseek-flash` Max from its actual assistant messages. Efforts are equivalent within each pair, not necessarily equivalent across providers. Codex hooks and user config were disabled just for these disposable invocations to avoid secondary compression; shell approval used supported `--approve-for-me`, workspace-write sandbox, never a bypass.

| Actual native model | Raw input | Compact input | Net input reduction | Raw/compact correct | Tools raw/compact | Output raw/compact | Seconds raw/compact |
|---|---:|---:|---:|---:|---:|---:|---:|
| GPT-6.2 Sol High | 71,436 | 65,678 | 8.06% | 20/20 each | 2/2 | 520/520 | 22.48/23.45 |
| GPT-6.1 Terra High | 68,038 | 62,268 | 8.48% | 20/20 each | 2/2 | 531/519 | 21.19/23.02 |
| GPT-6 Luna High | 66,776 | 60,790 | 8.96% | 20/20 each | 2/2 | 898/729 | 28.97/29.27 |
| Native DeepSeek Flash Max | 198,024 | 292,810 | **-47.87%** | 20/20 each | 1/2 | 1,733/2,083 | 23.50/14.37 |

Codex pooled main-thread input **206,250 -> 188,736 (-8.49%)**, 60/60 per arm. Including Flash, 80/80 per arm; do not pool usage across different hosts/models to claim one overall savings rate. All 12 successful Codex command completions matched independent producer SHA: initial raw 12,794 bytes, compact 3,575; each batched exact lookup 896 bytes. Raw Codex also chose to run the redundant batch lookup, in all 3 models, whereas Flash needed only one raw tool command. Total evidence bytes 13,690 vs 4,471 (-67.3%) on Codex. These are model-specific decisions, not hard-wired call counts. Model output, latency, reasoning and cache usage differ.

| Model | Uncached raw | Uncached compact | Cached raw | Cached compact |
|---|---:|---:|---:|---:|
| Sol | 14,936 | 7,705 | 56,500 | 57,973 |
| Terra | 10,612 | 11,945 | 57,426 | 50,323 |
| Luna | 15,320 | 12,203 | 51,456 | 48,587 |
| Flash | 39,432 | 23,370 | 158,592 | 269,440 |

Actual Flash raw answered every fact accurately without looking up again, while compact needed a second shell command to retrieve withheld data. That extra inference step reprocessed a huge fixed Full context; it outweighed the smaller evidence. Full has 222 tool definitions and 251,655 serialized schema bytes in previously verified request headers. This is a genuine compression non-win on total processed input, not a codec or accuracy failure. Uncached Flash input nevertheless fell 40.7%, and output rose 20.2%. Under previously checked Sunday Flash tariff ([$0.15 miss/$0.003 hit/$0.60 output per million](https://api-docs.deepseek.com/quick_start/pricing/)), estimated model cost about $0.00743 raw versus $0.00556 compact, about $0.013 combined, not invoice and not universal. No cache write tokens in any trial. Codex main-thread counters do not include any separate auto-review usage; subscription quota is not directly derivable from these counters.

Luna consumed the fewest input tokens among the three Codex models on this workload but produced more reasoning/output and took roughly 29 seconds. Terra had the lowest latency and output near Sol; Sol and Terra tied answer fidelity. One task per arm, not a leaderboard; a second workload or reversed order for all models is needed for generalization. Exact recovered records and direct native model differences are verified, not a claim Terra is intrinsically superior. Pair order Sol raw-first, Terra compact-first, Luna raw-first, Flash raw-first; cache effects are visible in their own counters. For cheap investigation prefer one direct query when scope is known; a compact preview is beneficial when it avoids sending repetitive evidence without adding extra model round trips. Design next savings around that decision, rather than maximize compression blindly.

## Failed admission attempts (do not hide)

The initial normal workspace-write Codex invocations were non-interactive with a human approval reviewer. Sol, Terra and Luna each returned without any executed producer; failed tool attempts were visible in native logs (`approval request failed`). Their requested model/effort were verified but only one guessed null matched the oracle, **no demonstrated fact accuracy**. Total 177,258 cumulative main-thread input across those three unsuccessful starts; not part of the valid paired comparison. A subsequent attempt to combine the CLI's `--approve-for-me` and `--sandbox` exited argument validation before admission and had no provider usage. Resolved using `--approve-for-me` alone (documented workspace-write auto-review path). All six valid Codex runs thereafter actually executed both commands. No model substitution. Raw and compact Flash both executed actual native tools for the first time in a completed autonomous matched pair; prior four-command autonomous starts had been unqualified. This proves the smaller two-command task, not arbitrary Full-harness autonomy.

## Reproduction and receipts

Use the public shallow clone and exact candidate described in [Dev.5 retrieval curve](retrieval-curve-dev5.md). **Obtaining model answers requires explicit authorization to consume the relevant subscription or API budget; no automatic schedules.** A report directory is single-use; failed/uncertain attempts are preserved. These scripts retain JSONL and output receipts locally; no credentials, session IDs or private journals are published.

```
python tests/native-codex-model-pairs.py CANDIDATE RIPGREP_CHECKOUT REPORT_DIR sol terra luna
python tests/native-codex-model-pairs.py CANDIDATE RIPGREP_CHECKOUT REPORT_DIR flash-fixtures
node tests/native-paired-turns.mjs H1 REPORT_DIR/flash-raw REPORT_DIR/flash-raw/flash-receipt.json --native-prompt-file REPORT_DIR/flash-raw/prompt.txt
node tests/native-paired-turns.mjs H2 REPORT_DIR/flash-compact REPORT_DIR/flash-compact/flash-receipt.json --native-prompt-file REPORT_DIR/flash-compact/prompt.txt
python tests/score-native-model-comparison.py REPORT_DIR
```

Use actual absolute native fixture paths for the two DeepSeek calls. Stop after the first arm if it fails admission, has unexpected tool calls, wrong/unknown usage or times out; reconcile the exact session, never silently resubmit. The Flash runner verifies exact native provider/model on each message; new receipts emit hashes of actual returned tool text. Historic H1/H2 hashes were independently obtained from the exact scoped native journal and matched to trace; proof only contains lengths/hashes/error status. Independently regenerated the fixtures and confirmed the exact prompt and history file byte hashes. Models were asked to do two commands maximum, not instructed to purchase additional inference or run unrelated tools. All selected models returned exact data under the approved comparison. Further tests should vary sparse and exhaustive intent, and native Full tool profile, retaining this as a fixed baseline.

## Offline one-shot known-selector control (Dec 27, 2026)

The native model comparison above remains valid for its prescribed opening command. It deliberately asked each model to request a dump or preview first, even though the eight lookup keys were already given. That is not the most efficient stock workflow. Before another paid trial, test stock **query-first**, not just unfiltered stock output.

Reproduce without any AI calls:

~~~sh
python tests/native-known-query-baseline.py CANDIDATE RIPGREP_CHECKOUT
~~~

The same pinned public ripgrep history is read through actual Git. The producer sees exactly the first 130 records, not the entire repository. The genuine negative ID is outside that set but exists at record 201. Compare three single-response routes: plain bounded producer selection; the same filtered producer wrapped by the current ordinary Lodecut CLI; and an orchestration that calls Lodecut selective preview, recovers the whole SHA-verified snapshot privately, then selects before returning any evidence to the model. The third route uses existing commands, not a new native selection feature. It preserves recall within the disposable experiment; it incurs local process, storage and decoding overhead. All three return byte-identical exact answers including the first row, eight requested date/subject pairs and explicit null.

| Host | Plain stock query | Lodecut on direct query | Lodecut capture/recover privately |
|---|---:|---:|---:|
| Windows x64 | 96.36 ms | 115.75 ms | 145.78 ms |
| Native WSL Linux x64 | 119.76 ms | 146.01 ms | 161.96 ms |

Median of three repetitions per route/host with rotated order and fresh recoverable state per repetition; timing is local end-to-end route execution, not provider latency. 18/18 exact outputs. All return **860 UTF-8 bytes**, SHA-256 b6feb326923cfb7c1933b3df0ca0dee8328f55b643971dde468c4d918ee6562b. Original raw data is 12,794 bytes and 4,359 estimated o200k tokens; answer 286 estimated tokens, 93.4% lower. These are evidence-only estimates, excluding command text, schemas, prompts and model replies. No API or model requests were submitted; no additional model or subscription usage is measured. Native Windows candidate SHA matches the original A/B; native Linux binary SHA 73198836d196b2d12bc0b6b99281fa216b8787eb368d0f179bc99dff614a919b. Private preview/recall moved 3,575/12,794 bytes on Windows and 3,571/12,794 on WSL internally, not into the returned evidence.

**Decision:** for fully known, safely queryable selectors, a direct bounded producer query is the simplest strongest baseline. Lodecut cannot claim additional savings over a stock query already emitting the same 860 bytes. Do not design a special selective API or pay to retune page size on the assumption that compression beats that baseline. For later-unknown selectors, preview + exact recovery remains a distinct workload: the original full result is valuable if re-running the producer is expensive or not repeatable. The [Dev.5 retrieval curve](retrieval-curve-dev5.md) measures the cost of those withheld lookups; a future model A/B should hide selector identity until after the first observation and charge all retrieval turns. Keep the unfiltered native model result separate from the new stock query-first control. No changes to active profiles, runtime or installed binaries.
