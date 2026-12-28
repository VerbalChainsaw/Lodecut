# Lodecut: end-to-end token economy research program

**Director request:** 2026-12-28, five workstreams (compound commands, query-first, tool schema/round trips, file-first, optimized-stock comparison).
**Owner/checkpoint:** existing Lodecut checkout and candidate branch; source predecessor e188a55, evidence head 108d4ea. This is a research program inside the canonical repository, not a second service, daemon or tracker. Stable 1.6.3 and active agent profiles are untouched. No model calls used for the first research pass.

## Findings and quantitative starting point

At 08:24 CT the installed local `savings --opportunities` and `savings` returned 16,216,408 observed original bytes, 15,677,807 shown bytes and 123,809 known retrieval bytes: **414,792 net bytes (2.56%, 103,698 bytes/4 proxy tokens)**, 7,615 completed comparisons, 4,224 unknown and 54 changed results. Claude compound 8,707,535 unchanged bytes, Codex compound 3,599,245 unchanged bytes, combined **12,306,780 = 75.89%** of measured original bytes. These cumulative bounded receipts include old adapter policy and intentional raw bypass, not a census of compressible commands; one receipt inaccessible and one near cap. This is not provider token accounting. The nightly exact result matrix is [here](../evidence/overnight-20261228.md).

New research control: real native PowerShell/Bash compound program has a non-idempotent side effect (one append), prints two sections and executes a real read pipeline. Both arms start independently with the same fixture. The late-eight selectors are chosen outside the initial displayed output. The source then changes. Recovery must still return the old snapshot, no rerun. Stock optimized arm captures stdout once to a file using ordinary Python subprocess redirection and uses native rg for the initial and late questions. Raw comparison also recorded. No inference. Exact failed exit 7, stdout/stderr, absence, original hash and counter all checked.

| Host | Raw evidence + argv | Lodecut view + batched lookup + argv | Stock capture + 2 rg queries + argv | Result |
|---|---:|---:|---:|---|
| Windows o200k_base proxy tokens, 96/384/1024 rows pooled | 25,628 | 1,496 | 1,358 | 94.16% below raw; **10.16% above optimized stock** |
| WSL native Linux UTF-8 bytes, same fixture sizes | 76,489 | 4,024 | 2,980 | 94.74% below raw; **35.03% above optimized stock** |

6/6 exact compound runs, one execution each; selected late facts 48/48; absent 6/6; producer failure exit/streams 6/6, original full recall 6/6; stock exact 6/6. The stock arm uses one capture and two retrieval invocations; those can be grouped in two model steps. Do not count command count as a measured model-round advantage. Stock baseline can be even cheaper with native exact byte-preserving redirection. Both preserve source identity across mutation; Lodecut supplies automatic identity, context, diagnostics and retention. Those features must justify their overhead rather than be assumed superior.

Reproduce using [research-compound-once.py](../../tests/research-compound-once.py) and the exact binaries in [overnight qualification](../evidence/overnight-20261228.md). [Windows receipt](../evidence/research-economy-20261228/compound-win.json), [Linux receipt](../evidence/research-economy-20261228/compound-linux.json).

## A. Compound result plane (highest current coverage opportunity)

**Question:** can one completed original execution produce a profitable human-readable result while preserving all exact evidence and the host contract? Never split arbitrary shell syntax, add a pipeline that changes exit/stderr semantics, replay a command to recover output, or bypass an approval.

Existing ownership:
- `src/claude.go` already preserves response object fields and replaces only stdout with `updatedToolOutput` on eligible finished foreground calls. `src/claude_compound.go` has distinct rejection reasons (machine, source, small, private, incompatible, stderr, edit, previously viewed) and literal-line excerpts. Successful post-result processing is fundamentally safer than a new shell parser.
- Codex `src/main.go`, rewrite logic, and `src/hook_observation.go` intentionally admit a narrow command grammar. Compound shell inputs are often counted but not transformed. [Current Codex hook contract](https://learn.chatgpt.com/docs/hooks#posttooluse) documents input updates and feedback, not a transparent structured result rewrite. Blocking can reject nested code-mode promises; stop feedback is not a general-purpose codec. Do not use it to fake a success.
- [Claude Code official hook reference](https://code.claude.com/docs/en/hooks#posttooluse) documents completed result replacement; installed CLI reports 2.1.357. The existing adapter uses it. Host-truncated/persisted output, background tasks, images, failures, nonempty stderr and edit-related fields constitute different contracts. Installed version and source are not a new authenticated host result-replacement test.
- DeepSeek native SDK result middleware is already qualified for complete output and exact native shape [root repair](../evidence/root-repair-20261227.md); Pi/OpenCode/Gemini retain their actual existing qualified or limited routes. Do not promise every host can intercept every tool.

**Compare mechanisms:** (1) explicit standalone single execution + retained original (now demonstrated on both native OSs); (2) native completed-result transform with identical envelope (Claude/DSH priority, only where host contract allows); (3) automatically rewrite/split arbitrary commands (reject: side effects, shell status variables, pipe/error semantics, quotes, traps, alias/env/cwd, permission and truncation hazards).
**Decision:** prioritize 1/2, not automatic command replay. Upgrade diagnostics from historical coarse compound to actual refusal reasons and byte totals. Identify *eligible* human evidence by verified completion, content and caller intent. Keep raw controls on failure, secret/private, source/diff, machine consumers, binary or clipped evidence. Store exact original before any compact result. Explicit excerpts must identify omissions without claiming individual command success. For shell state that must persist in a live session, use the host's own completed-result boundary; a new shell is not equivalent.

**Proposed acceptance:** at least 50% measured reduction of eligible converted compound evidence (not all 12.3 MB), exact original/exit/stream identity, no duplicate side effects, no negative net cost against optimized stock for a declared task class, zero misrepresentation of missing/clipped output. Test quotes, CRLF/UTF-8, conditional and pipeline statuses, stderr warnings, exit 7, background process, terminal timeout, write-once effect, interrupted/clipped results, machine/source output, recovery failure, multiline PowerShell/Bash and native nested tool caller. Current research proof is explicit focus, not automatic live coverage.

## B. Query first with exact batch recovery

**Hypothesis:** known, bounded, literal selectors are cheaper at the producer than filtering a giant transcript. [Prior stock control](../evidence/native-model-comparison-20261227.md#offline-one-shot-known-selector-control-dec-27-2026) exact 860 bytes, 18/18; overnight direct two-query stock won all 120 comparisons per platform. The new file-first stock control wins even when the source later mutates.

**Mechanisms:** (1) direct stock query that expresses all known selectors in one invocation, with explicit absent results; (2) bounded Lodecut focus on a captured, immutable original, one batched recall for later selectors; (3) semantic summarizer or an extra LLM planning round before every tool (reject as default: cost, omissions, latency). Prefer 1 where query contract is understood and read-only user intent explicit. Prefer 2 for volatile/expensive/stateful producers, unknown future selectors, exact source/time identity or large results with diagnostic context that cannot be pushed down. Do not infer intent from a shell regex or alter a side-effecting command. Safe deterministic adapters can compile an explicit selector object into typed argv for rg/Git/structured JSON/SQL-read only, with proper literal escaping, stable ordering, missing/duplicate semantics, and bounded limits; defer arbitrary shell. Existing focus/grep/full APIs already cover the capture fallback.

**Next experiment:** compare a small typed selector protocol or host-local skill instruction against direct rg/jq on equal tasks. Test combined present/absent, overlapping selectors, regex/literals, arrays/nested fields, invalid input, selector discovered after initial result, changed/deleted source and high recall density. Early abstain/raw when expected overhead dominates small results; estimate first-view plus one batch, allow full recovery but never count full replay as free. If stock captures once and answers in two calls, Lodecut must win on actual context, replay safety/maintainability or latency, not artificial reexecution assumptions.

## C. Reduce fixed model context and round trips

**New lead from primary contracts and installed SDK:** [DeepSeek official tool calls](https://api-docs.deepseek.com/guides/tool_calls/#deferred-tool-loading) documents Flash deferred loading through Anthropic Messages or Responses formats, not Chat Completions. [DeepSeek caching](https://api-docs.deepseek.com/guides/kv_cache/) describes prefix caching. [OpenAI tool search](https://developers.openai.com/api/docs/guides/tools-tool-search) and [Claude Code architecture](https://code.claude.com/docs/en/how-claude-code-works) document native deferred discovery; distinct products and versions, not universal CLI availability. [MCP tools contract](https://modelcontextprotocol.io/specification/2025-11-25/server/tools) distinguishes discovery from invocation; lazy context must preserve identities and permissions.

Actual installed DSH 0.3.0-rc.4 modules:
- `dsh-llm/lib/index.js` exports `projectToolUpdates` and resolves model capability `toolUpdate`. It maintains declaration/history updates and strips deferral for an unsupported route.
- `dsh-llm-deepseek/lib/index.js` serializes `deferLoading` as `defer_loading` and history references as `tool_addition`/removal where applicable.
- `dsh-tools` accepts deferral and native `dsh-agent-loop` passes session tool history. Existing registry/preset and programmatic tool composition are alternatives; do not change the user's Full agent or create a proxy.

**Actual offline SDK probe:** four assertions using the installed module, artificial two/three schema catalog: deferred late definition, preserved activation history, immediate tools on unsupported route, current-list fallback when historical update missing. [Receipt](../evidence/research-economy-20261228/dsh-projection.json), [executable test](../../tests/research-dsh-projection.mjs). This proves projection code, **not actual outgoing account route or provider token savings**. Native account model catalog must attest the supported update mode, and real request-header/wire qualification must confirm the initial vs activated definition before adoption. The native prior Full header contained 222 tools (251,655 serialized bytes), not just MCP: five MCP definitions 8,150 bytes, one shell 3,507, remaining 216 definitions 239,775. Disabling MCP alone cannot solve this.

Prior [actual paired model results](../evidence/native-model-comparison-20261227.md): Flash Full raw=198,024, compact=292,810 processed input, difference **+94,786**, one more shell call and inference round; uncached input -40.7%, both 20/20 exact. Codex three pairs -8.06 to -8.96% total input. Do not conflate billing with cached reprocessing. Under a simplified equal-profile comparison with all other behavior unchanged, common fixed savings S per inference request reduce the extra-round disadvantage by only S: it takes >94,786 tokens/request to erase that observed difference by fixed-prefix reduction alone. This is sensitivity arithmetic, not a forecast; changed request behavior, cache, output, history and native tokenization matter. 251,655 schema bytes are not 251,655 tokens. **Avoiding one needless round is the primary target.**

**Compare mechanisms:**
1. Fixed task profile with essential named tools and native scoped restrictions before first request: low-risk immediate upper bound; must demonstrate task tool availability and actual request header, compare equivalent profile stock/compact.
2. Native deferred loading via known capability, deterministic discovery and batched activation before dependent calls, preserving cache/history/permissions; preferred longer term if account route actually supports it. Use the existing SDK, not a new broker service.
3. Dynamic broad generic tool proxy or rewrite raw model requests: reject unless supported route and proven benefit; hides argument schema/security boundaries and can cause costly search/permission loops. Native programmatic tool batches for safe read-only dependent queries can cut round trips when authorized by host; never hide writes/approval steps.

**Next proof:** use a disposable Full-derived native profile; no account switch, Flash only. First inspect actual selected route capability and synthetic native header with offline mock. Compare count/serialized schema bytes, route, activation and missing-tool behavior; admit one safe task with each arm only after finite authorized actual Flash test. Then matched optimized-stock/task variants with same profile/effort, reverse order, cold and warm cache, count every provider attempt and tool call. User interactive profile remains unchanged; no paid or unattended calls.

## D. File-first evidence for text and images

Use the same retained-origin contract for large output, not a second storage service. `src/store.go`, `src/focus.go`, `src/pages.go`, existing vision/delta helpers already own capture/recovery. Actual image evidence: [file-first capture](../evidence/file-first-vision-host.md) 1,158,642 delivered bytes raw versus 398,102 overview+exact crop (-65.6%); 4,214 versus 1,269 estimated patches (-69.9%), exact source preserved. Actual repeated changed frame recovered 24 changed pixels; identical current/retained reference no new image. Bytes vs patches vs provider bill are different.

| Artifact | First result | Exact follow-up/guard |
|---|---|---|
| Screenshot | local original, size and current hash, budgeted overview if needed | exact crop/atlas current frame; never omit if reference not genuinely model-visible |
| Terminal logs/builds | command/status, original line numbers, diagnostics/failed tests + bounded nearby context | batched exact selected rows, full stdout/stderr via existing retained object; no rerun |
| JSON/NDJSON | schema, row counts, stable IDs, compact lossless table/paged view; known query first | exact selected lines (minified arrays may require full/structured parser), all fields/missing/null/int values; raw on machine use |
| Test reports | count plus literal failed case/source/diagnostic and exit status | exact omitted cases/stack; failure raw when completeness uncertain; no success fabricated |
| General large tool result | native supported complete file/structured result boundary, compact manifest | ensure original available in same security scope; exact read with bounded batch; raw when host can't replace |

For legitimate file-first capture choose provider/client-native supported transport or explicit local output. Do not claim to remove images already sent inline, inspect host-owned paths without supported scope, retain sensitive data without authorization, or convert machine-readable results into lossy prose. Enforce immutable hash, original byte count, capture time/source identity, content type, authorized project scope, retention budget, corruption detection; avoid reusing stale snapshot as fresh. Existing local store and vision controls are authoritative; no duplicate storage infrastructure. New text file-first proof is the compound experiment above. Next evaluate build/test/structured tool files generated by real producer (using separate disposable copies, not user data), preserve success/failure and exact original. Include latency/CPU/disk overhead plus retrieval, and test absent reference and oversize.

## E. Pre-registered task-level measurement

Four comparison arms with same oracle and normalized workload: exhaustive stock (diagnostic only), optimized stock (direct bounded query when known; stock file capture + rg/jq for later-unknown/volatile), current stable, candidate adaptive. Existing competitors may be compared only through their documented normal path and the same corpus/retention/failure semantics; no cherry-picking. Use no hidden prior results in fresh model sessions. For compound workload, same fixture and distinct isolated side-effect counter per arm. Use separate identical host profiles for tool deferral trials; comparing stripped candidate vs full stock does not isolate compression. Profile savings is a separate factor. Record deterministic and actual provider accounting distinctly.

| Workload | Held-out oracle / required negative controls |
|---|---|
| Known fact query | 20 exact fields, duplicates and explicit absent; direct stock most competitive |
| Later-unknown real Git/search/log investigation | selector revealed only after first observation; source mutation and missing ID; exact same original across recovery |
| Build/test failure | exact failed case, exit status, stderr, diagnostic line and unchanged output; no repeated side-effect, no hidden failed test |
| Structured/oversize | null/missing/Unicode/large integers, malformed row, first/late oversize, machine default exact |
| Image review | independently predetermined readable text/region, identical/repeated changed frame, fresh reference unavailable |
| Tool-discovery-heavy mixed task | correct tool chosen, required tools reachable, no permissions widened; initial versus loaded schema, number of calls/retries |

Run offline deterministic checks first on Windows + native Linux, reuse existing ARM/Mac and installed host evidence with exact limits. Hold out novel real public corpora and separate expected facts from model prompts until appropriate. For each native model/pair (Flash only for DeepSeek, existing Codex profiles, actual Claude if explicitly authorized) fix effort and run order, alternate cold/warm and reverse order, report individual rows not pooled cross-provider percentages. Native authenticated testing is a later explicit finite authorization, not an unattended job. Measure: task exactness/completion, bytes, model input (cached read/write and uncached), output/reasoning if available, tool-schema/request counts, model rounds including retries, actual or estimated price with tariff/source/date, wall time/CPU/disk, retained original/retrieval counts and failures. Compare same successful tasks; failed runs count in cost and quality; never discard failed setup arms invisibly. No claims for unsupported or untested platforms.

**Acceptance gates for engineering, not bureaucracy:** 100% exact deterministic oracle/absence/failure and no duplicate effect; positive net provider/task reduction vs best optimized stock for the declared workload, no worse quality; aim >=10% total processed input improvement on selected high-volume tasks and fewer rounds; report counterexamples and refuse unprofitable transformation. Billing/subscription savings only if observed through appropriate accounting. Proposed targets not promises. Reuse previous receipts rather than repeat unchanged proof.

## Sequence / next material actions

1. **First:** classify fresh compound receipt reasons by host without persisting command/output text, target previously raw *eligible* high-volume cases; prefer native Claude/DSH completed-output transforms and explicit wrapper on Codex. Verify the six synthetic side-effect/failure scenarios and selected native host contract. Keep user profiles stable.
2. **Parallelizable next phase when authorized:** probe actual DSH route capability and disposable native header projection; establish reduced/full equivalent task profile, not a new service. Measure the one-round break-even; prioritize explicit batched selection. No live inference until finite approval.
3. Improve the existing file-first and typed query/recovery ergonomics against the new **stock file-first winner**, not just exhaustive raw. Reuse exact store and guard. Test novel real build/test and structured-result examples before candidate release.
4. Conduct finite matched model trials only after offline admission is qualified and budget is explicitly set. Use exact host paths and full receipt accounting. Promote only a verified authorized successor; stable candidate distinction remains.

### Current verdict

Research kickoff and first falsifiable experiments complete; production changes are not authorized by this research-only work. Compound explicit single-execution recovery is demonstrably safe in tested cases, but Lodecut loses to improved stock file-first on evidence-only cost. Native SDK deferral is a concrete implementation opportunity, not live-qualified. File-first visual/text work has real boundary proof; optimized-stock complete-task model trial is outstanding, with exact scope and acceptance above. Stop here rather than buy or simulate provider results. No recurring schedules created.

## Phase 2 completed

[Actual fresh metadata, native result boundary and deferred wire research](../evidence/research-economy-phase2-20261228.md). Current observed protected/machine/ineligible/failure categories dominate; no safety relaxation. Historical Flash 59,435 schema proxy tokens vs 764 shell-only; five SDK wire/mock checks passed. Next: optimize typed capture vs file-first stock and qualify disposable native route.

## Phase 3 completed

[Typed Pick, exact recovery, strongest native stock comparison and finer guard reasons](../evidence/research-economy-phase3-20261228.md). Pick improved Focus proxy by 18.73% on Windows but still loses to minimized native stock. Next prioritize actual native disposable profile and larger selected evidence; no forced compaction.

## Phases 4–6 completed

[Phase 4 native AgentLoop scoped admission](../evidence/research-economy-phase4-20261228.md); [Phase 5 real selected structured evidence](../evidence/research-economy-phase5-20261228.md); [Phase 6 actual local Qwen and deterministic lookup](../evidence/research-economy-phase6-20261228.md). Exact lookup is 16/16 per native host; actual local model broad matrix accuracy failed, targeted lookup evidence 15/16 and 607 actual input tokens. No paid calls; stable untouched.

## Phases 7–9 completed

[Capture once, relation batch, actual native local planner](../evidence/research-economy-phase9-20261228.md). Opt-in schema-only catalog, one exact semijoin query for late-discovered related records, actual local model as typed-query planner. Candidate 1,517 vs prior 5,515 Windows proxy; strongest stock 1,478. Native Windows/Linux exact plus real Go-event holdout, 3/3 local model planner/command results each arm. Model planner input 699 vs 540 stock. The throughline is exact projection with minimal evidence and bounded recovery, not blanket compression.

## Phases 10–12 completed

[Short and long session economy, actual Qwen failures and native RG repair](../evidence/research-economy-phase12-20261228.md). One-shot query, exact bounded sum/group and order-independent typed lookup; 804 real Git rows, 4 short + 6 long exact each native host. Candidate 3,084 proxy vs favorable raw-once 30,059, stock 3,064; cumulative evidence replay 11,865 vs 210,413. Actual 32 small-model trials failed general planning accuracy; no auto-router. Real RG 201 vs 5,748 raw, pre-existing stock helper 191. Next actual file/search boundary and targeted schema economy.

## Native DSH file/search tranche completed

[Real native Workbench, file/search and observation-only measurements](../evidence/research-economy-phase13-20261228.md). Same six scope skips conceal 51,390 vs 411 visible bytes on matched broad vs exact target, 58,805 vs 7,143 actual two-request fixture wire bytes. Observer-disabled native response equality proven; no new model tool or prompt, no compression from observer. Actual production 118 skips not retroactively measured. Next real scoped profile and actual total session usage with authorization; no active mutation.
