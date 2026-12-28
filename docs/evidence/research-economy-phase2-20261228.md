# Phase 2: native compound eligibility and deferred-tool wire qualification

Dec 28 2026. Successor research checkpoint after [Phase 1](../research/END-TO-END-TOKEN-ECONOMY.md) / 29bd454. Stable 1.6.3 and all user profiles remain unchanged. No new model/provider calls, no daemon, no external proxy, no paid CI. Windows x64 and actual WSL Linux x64 binary receipts from e188a55 reused.

## 1. Fresh observation slice changes the priority

Read only the defined numeric adapter ledgers for UTC 2026-12-28. Three files: 132 Codex decision/completion rows (31,103 B), 248 Codex portable rows (47,880 B), 54 Claude portable rows (14,500 B). Used native savings join over a disposable metadata-only snapshot, not a new shadow estimator. Two merged daily files accepted; zero rejected/near cap; no project IDs, command, output or query exported. Latest observed receipt **05:59:55Z** (23:59:55 CT Dec 27); no later receipts in this slice. Thus not a live activity census.

| Current UTC-day category | completed | original bytes | interpretation |
|---|---:|---:|---|
| Claude machine compound | 15 | 309,299 | protected machine contract |
| Claude private command | 33 | 284,094 | do not capture or compress |
| Claude compound ineligible | 2 | 81,586 | reason too coarse to establish safe eligibility |
| Claude producer failed | 2 | 15,306 | keep raw failure |
| Claude compound no profitable view | 1 | 2,821 | intentionally raw |
| Codex compound | 96 | 18,986 | mean 198 B; detailed category absent |
| Codex other measured | 26 | 6,646 | raw/unprofitable, unchanged, private |
| **Total** | **175** | **718,738** | zero net observed savings; 13 unknown |

Machine/private/ineligible/failure alone cover 690,285 bytes (96.04% of this slice). This does **not** imply the earlier 12.3 MB cumulative compound opportunity can all be compressed; current coverage strongly supports preserving guards. Codex's fresh compound commands are mostly small in aggregate (mean ~198 B, not a per-result distribution). Do not wrap an already tiny answer. Actual live profile after the last receipt is unknown. [Numeric receipt](research-economy-phase2-20261228/fresh-receipts.json); [reproduce](../../tests/research-receipt-window.py).

**Root of diagnostic ambiguity:** `src/claude_compound.go::compoundBlockReason` returns one `compound_ineligible` code when `everydayEligible` is false. `src/everyday.go::everydayEligible` and `src/filter.go::eligibleNative` combine hard size/encoding/recovery state and sensitive-output checks. Existing metadata intentionally records neither command nor content; two historical rows cannot be reconstructed or safely attributed. Next implement only reason subcategories at the exact guard (oversize, encoding/binary, recovery unavailable, sensitive; never whether a specific secret/value was present), retain the exact existing decision. Verify synthetic cases do not regress. For known nonsecret numeric metrics, an explicit typed query/export is preferable to relaxing broad sensitive-output rules. Do not retrospectively open real raw outputs.

## 2. Real producer -> Claude adapter: 14/14 focused checks

Executed actual disposable PowerShell/Bash commands, once per case, each with a one-append side effect. Handed the actual result shape to the native `claude-hook` executable via stdin. Prehook produced no rewrite and did not execute anything; posthook never added another side effect. Exact recovery and envelope equality checked on the compact case. Machine/private/sensitive-fixture/source/small/failure cases had no replacement or retained gzip object and returned the expected reason. Actual exit 7/stderr preserved by leaving the original envelope unchanged. Synthetic secret-like marker only, no private corpus.

| Host | eligible human compound | savings of view bytes (not retrieval/model) | controls |
|---|---:|---:|---:|
| Windows | 10,711 -> 1,996 B | 81.36% | 6 protected/raw, 1 reduced |
| native WSL Linux | 10,550 -> 1,975 B | 81.28% | 6 protected/raw, 1 reduced |

All **7/7 each host**, exact once/no reexecution, original/raw, and metadata. This proves actual producer-to-adapter entrypoint and expected classification, not an authenticated Claude Code session. Reuse phase 1 full-task stock-file-first baseline and prior Go/DSH real tool qualification for unchanged paths. [Windows](research-economy-phase2-20261228/claude-win.json), [Linux](research-economy-phase2-20261228/claude-linux.json), [test](../../tests/research-claude-result-boundary.py).

**Engineering conclusion:** native completed-result compression is already effective for eligible human output. Route future machine-looking data to explicit typed human inspection capture, not automatic replacement; preserve exact machine-facing stdout. A future classification improvement must find new eligible classes, not weaken private/binary/source/failed guards.

## 3. Actual historical Flash prefix cost, no service wake

The original same already-settled benchmark A1 (Dec 27, synthetic task) was used for a new calculation. The native RPC endpoint was down (`ECONNREFUSED` on its existing loopback port); stopped rather than restart it. The installed persistence format places compressed journal at a session-ID path beneath its project directory. Found exactly one matching settled A1 journal and read only that bounded compressed file, matched original request/turn/provider/model. Did not read other sessions or export actual schemas or text. [Receipt](research-economy-phase2-20261228/dsh-catalog.json), [reproduction](../../tests/research-dsh-catalog.py).

| Actual historical header or text | serialized/text bytes | o200k proxy tokens |
|---|---:|---:|
| 222 tool schemas | 251,655 | 59,435 |
| pwsh only (counterfactual, not loaded) | 3,509 | 764 |
| system prompt | 69,993 | 15,006 |
| agent instructions | 19,333 | 4,013 |
| runtime context | 881 | 211 |
| skill catalog | 46,805 | 10,013 |
| user task text | 1,015 | 209 |

**58,671 proxy tokens** in non-shell tool definitions alone (98.71% reduction in schema proxy if shell-only were sufficient). These are actual stored serialized definitions measured with a different tokenizer, fewer than actual Flash's 95,927 provider input. They are not Flash-native token accounting. The historical header has zero deferred flags and no recorded route tool-update mode; the narrow shell profile has *not* been loaded. Prior actual Flash matched tasks operated through pwsh only, so a temporary shell-investigation profile is a strong first test. It is not a universal profile and does not justify disabling other capabilities.

Earlier Flash extra inference round caused +94,786 processed input. Even 58,671 proxy tokens of schema savings would not by itself cover that measured difference on a like-for-like comparison with unchanged behavior; different units and cache/rounds make this an indicative sensitivity calculation only. Avoiding redundant rounds and reducing giant repeated system/skill catalogs without dilution are complementary. No changes to Director's instructions or active skills.

## 4. Actual installed serializer and provider-boundary mock, five cases

Installed DSH SDK **0.3.0-rc.4** has default Flash `toolUpdate: "addition-only"`; `dsh-llm::projectToolUpdates` and `dsh-llm-deepseek::DeepSeekAdapter` were executed in a sterile temporary home. No actual provider, real key, or loopback service. Overrode global fetch with in-process fixture peer before module load; only the synthetic .invalid origin accepted; valid bounded SSE fixture returned and consumed. Route model metadata obtained from built-in local catalog (not the authenticated account's negotiated listing). Existing account catalog can override capability; actual route remains unqualified. [Primary DeepSeek contract](https://api-docs.deepseek.com/guides/tool_calls/#deferred-tool-loading) distinguishes Messages/Responses support from Chat Completions.

| synthetic 222-schema catalog | wire declarations | marked deferred | immediately offered declarations | wire schema bytes |
|---|---:|---:|---:|---:|
| full | 222 | 0 | 222 | 264,503 |
| fixed slim | 12 | 0 | 12 | 14,271 |
| deferred catalog | 222 | 210 | 12 | 268,913 |
| add one | 222 | 210 | 12 + 1 activated by history | 268,913 |
| unsupported route | 222 | 0 | 222 | 264,503 |

5/5 installed adapter wire/mock stream checks. Addition emits one `tool_addition` with exact native `tool_reference.name` plus the expected tool-change protocol header. Full declared schema list was byte-structure identical between initial and activation cases. The model-level effect is not proved by a mock; deferral actually increases wire payload slightly when all definitions remain declared. The fixed slim profile reduces serialized bytes by 94.6% on this synthetic catalog, while deferral may lower model context without shrinking HTTP. Unknown/unsupported route explicitly strips deferred markers and keeps full immediate set; no false "savings" or disappearing tools. [Receipt](research-economy-phase2-20261228/dsh-wire.json); [test](../../tests/research-dsh-wire.mjs).

**Key distinction:** the built-in SDK capability and actual wire serializer are confirmed; no live provider acceptance, actual native Full-derived profile loading, tool invocation authorization, cache reuse or billed result is claimed. Next use existing native registry/preset control in a disposable Full-derived profile, choose shell for bounded shell-only workload or explicitly retain required tools, and inspect the actual request header before paid inference. Confirm route model and toolUpdate metadata from existing supported host; no naked API substitution or active-profile edit. The prior stopped RPC service was not revived.

## 5. Next phase selected from evidence

1. **Highest-value offline implementation/prototype:** compact typed query/capture interface and batched exact retrieval that can beat phase-1 optimized stock 1,358 proxy tokens, rather than merely reducing a wasteful dump. Existing explicit focus overhead was 138 tokens across three cases (~46/case); shorter provenance/recovery framing and one bounded selector batch are falsifiable targets. Test novel real build/test/JSON/volatile source; raw machine and failure contracts unchanged.
2. **Eligibility diagnostics:** safe reason-only instrumentation for future actual results, preserving existing guard outcomes. With only two coarse historical ineligible events, no reliable assumption that these are compressible. Fresh receipts suggest auto compound coverage alone may be smaller than fixed-context opportunity.
3. **Native tool admission:** disposable profile with actual route capability, real header and exact allowlisted shell/read-only tool availability. Test missing tool discovery and retention of approvals. Use known schema numbers as hypothesis, not paid-saving promise.
4. **Finite native task trial:** after offline admission, same exact optimized stock and adaptive Lodecut workflow under full vs matched slim/deferred profile, charge every request/retry and retrieval. Flash only, no unattended paid calls, verify actual model route and finite budget before testing. Compare cold/warm and reversal; one fewer inference round is a stronger objective than greater compression percentage.

Phase 2 evidence complete within offline research scope, production changes not made. Further native account/provider confirmation has an external/authorization boundary, not a reason to stop independent file-first or query-first research. Stable versions unchanged; no scheduled work started.
