# Phases 10–12: short-session routing, long-session exact facts, real search and planner failures

**Mission:** reduce end-to-end processed input in realistic short and long sessions while preserving task correctness, original evidence, failure semantics and current native workflows. Not a blanket compressor or percentage contest. Source candidate **5f23e88f0ba501bc3e39c937ed403658819fc7ed**; stable 1.6.3, active profiles, provider and installed hooks unchanged. New work uses public Lodecut Git history pinned to 8d5698fd83709e604f4fce4296bbfe6992dcb5bf, 110 nonmerge commits, 804 actual textual file-change records (binary Git numstat excluded explicitly), SHA256 5d5e25f960e2c8fcae14e458f8c0c998858d0ecadb747e6035b4d553ad145d11. Strong controls include directly queried stock Python and native search, not intentionally wasteful raw repeated commands.

## Phase 10: short sessions, remove a round rather than compress tiny data

New `lodecut run --query JSON_OPERATIONS -- EXECUTABLE ARGS...` is an explicitly human-facing one-shot exact-query view. Known predicates and fields run through the same safe typed query engine on the completed producer **once**. The real recovery hint accompanies an ordinary JSON result; only eligible, profitable and durably retained output is replaced. Invalid operation shape fails before running the producer. Unknown fields, unsafe or unsupported data, unavailable store, disabled recall and uneconomic results preserve raw stdout; successful un-applied explicit queries receive a fixed stderr notice. Real failed producer preserves exact stdout/stderr and status. No implicit native tool mutation; machine consumers stay raw.

Four short tasks, 4/25/80/180 real rows, exact requested sums/group counts. One-shot source process and one-byte side-effect witness per independent arm; full recall exact for transformed result. Costs include actual command argv plus stdout/stderr at Windows o200k_base proxy boundary:

| Rows | Raw evidence alone | Direct optimized stock | New query | Old catalog + lookup |
|---:|---:|---:|---:|---:|
| 4 | 167 | **89** | 229 (raw fallback + notice) | not eligible |
| 25 | 1,035 | **90** | 97 | 151 |
| 80 | 3,417 | **88** | 96 | 151 |
| 180 | 7,273 | **126** | 134 | 190 |

The three admitted one-call views total 327 vs 492 previous two-call proxy (-33.54%); already-optimized stock 304 still wins. For tiny or already-targeted known facts use direct stock and avoid the overhead entirely. Of four short tasks, all four recommended direct stock; this is a routing conclusion, not an implemented universal intent classifier. Never penalize a short task just to say Lodecut ran. One-shot Lodecut is useful where a reusable exact stock helper is not available or immutable provenance is needed.

A measured isolated `savings --opportunities` check confirmed 453→506 bytes classified `expanded_view` (53 byte fallback notice counted only as view), 19,980→237 bytes classified `explicit_query_reduced`. Zero known retrieval bytes in this check, no bill claim. Successful stderr diagnosis initially attempted to write a closed child pipe; repaired to caller-facing stderr and proved exact receipt accounting, with failure producer still unchanged.

## Phase 11: long sessions, do not make the model reconstruct known arithmetic

Typed `--lookup` now supports:

```json
[["sum",[],["added","deleted"]],["group",[["date","2026-12-28"]],"path"]]
```

Sum has exact signed integer arithmetic via big.Int, no float64 rounding, 128-byte per-integer bound. Each matching field must be an integer; missing/null/noninteger refuses rather than silently drops. An absent selection yields zero sum and zero hits. Group requires string field for every matching row, returns `groups:[["value",count],...]` in first occurrence order; no repeated JSON key strings. Empty where explicitly permitted only for sum/group; existing get/count/related semantics retained. Entire response is bounded; invalid operations fail before producing partial answers. Same read-only snapshot and exact full recovery; no new index, daemon or duplicate producer.

One retained capture and six successive late-discovered questions, including all-record totals, per-date/path/commit grouping, related records and exact absence. All six exact on Windows and Linux, same independently computed answers and matching optimized stock. Prior projection-only workflow measured by actually retrieving the exact projected inputs and independently reducing them; it is not the strongest stock. Favorable raw-once control sends raw only once, assumes six subsequent model requests keep the evidence, does NOT rerun or reread it, and has unmeasured answer accuracy. Each subsequent replay proxy includes earlier visible evidence; no caching or actual provider usage claim.

| Long-session workflow | Windows visible evidence+argv proxy | Cumulative replay proxy across 7 requests |
|---|---:|---:|
| Raw once, then no additional evidence | 30,059 | 210,413 |
| Prior catalog plus projected rows/full when needed | 46,757 | 226,203 |
| New catalog + typed exact aggregates/related | **3,084** | **11,865** |
| Strong stock capture + same exact typed queries | **3,064** | **11,708** |

New candidate vs favorable raw-once removes **89.74%** visible and **94.36%** cumulative *evidence-only* proxy; vs the prior projection workflow removes 93.40% visible. Versus strongest stock, overhead remains 0.65% visible, 1.34% cumulative replay. Native WSL bytes 8,348 vs 8,238 stock, 81,729 raw-once; 33,725 vs 33,039 stock and 572,103 raw-once cumulative. Both byte-level and token proxy controls include initial manifest and every actual retrieval. Real-world fixed headers and output reasoning can dominate these evidence savings; six hypothetical repeated 59k-schema headers from older DSH evidence cannot be called actual current session usage. For illustration only, seven 59,435-proxy-token headers plus the above results reduce raw-once 626,458 to candidate 427,910 (31.69% proxy under that assumption), not 94.36% of total inference.

Compact group tuples further improved prior version 3,516→3,084 visible proxy on same six tasks; existing JSON get/related/count unaffected. All integer/zero/unknown/wrong-type, duplicate predicate/projection, no producer on malformed plans, whitespace, disabled storage, signed >2^53, exact error and full recovery checked. [Windows final](research-economy-phase12-20261228/windows-final-verified.json), [Linux final](research-economy-phase12-20261228/linux-final-verified.json).

## Phase 12: actual local inference and direct file/search path

### Genuine small-model weakness, don't ship an unreliable planner

32 actual local Qwen2.5:3B calls (two finite 16-call experiments; no paid, cloud, downloads or new services). Two short separate tasks per arm plus six successive long questions per arm, prior real returned answers/plans included in local prompt; model plans, actual candidate/stock query executes, independent oracle, no second model fact restatement. Model digest pinned in receipts, temperature 0, seed 1701, num_ctx 8192. Generic constrained grammar model got the operation wrong (count instead of group, misplaced projection/join and swapped operation order). A second direct tuple/example format with numbered requests and common pre-execution plan validation still failed long tasks. First stock reference accepted some malformed operations the candidate refused, so first experiment is a failure diagnosis, not fair success comparison. Second shared validation correctly refuses malformed plans rather than inventing a result. No third model retry.

| Actual Qwen trial | Candidate short exact /2 | Stock short exact /2 | Candidate long exact /6 | Stock long exact /6 | Candidate / stock long planner input |
|---|---:|---:|---:|---:|---:|
| Generic grammar | 0 | 0 | 1 | 0 | 3,144 / 3,056 |
| Direct tuple examples | 1 | 1 | 0 | 0 | 3,361 / 3,414 |

These are **failed model quality trials**. The lower input counts are misleading without accuracy; invalid plans reduced actual tool traffic. Do NOT auto-run an untrusted weak model planner or use it to infer exact facts. Keep deterministic operations directly accessible to competent agents and humans, use validated explicit plans and fail closed, and qualify actual live stronger model/harness with finite permission before any automatic router. Phase 9 specialized one-relation prompt was successful, but general multi-operation planning did not generalize. Both local owned servers cleaned up and no process remained. [Initial trial](research-economy-phase12-20261228/model-session.json), [direct tuple trial](research-economy-phase12-20261228/model-session-dsl.json).

### Real underlying file/search tool, directly relevant to Director's live DeepSeek receipt

Director shared current RTK Workbench UI: bundled rtk 1.3.0, probe/pipeline OK, rewrite and compression enabled; approx 18.8k output tokens saved, 357.8→284.3 KB (21% output reduction), 33 compressions, 9 rewrites, 3.4s. Skips: too small 219, file/search 118, no gain 49. Lifetime 97.4k rough tokens, 157 compressions, 9 rewrites. These are supplied production UI figures, not candidate savings or model/provider usage; no claim about how large the skipped outputs are, rewrites not counted, no precise skip-vs-rewrite overlap assumed. Treat tiny and no-gain skips as generally sensible until measured otherwise. Prioritize file/search by actual bytes and useful facts, not count. User's session identity omitted. The inspected old local stats file did not contain the supplied active session key, so do not claim direct runtime correlation or update active settings.

Actual native ripgrep `rg --json --sort path '^func ' ...` on four real Lodecut source files exposed an admission defect: RG begin/match/end are type,data; the summary is data,type. Existing table parser intentionally rejected reordered keys, so catalog/query sent all output raw. New order-independent **typed lookup/catalog only** parser accepts valid reordered object keys while keeping exact raw, first-seen schema/row order, rejecting duplicate keys. Previous table/page presentation still uses strict parser; no privacy/size guard weakened. The actual source query now exercises 80 events, exact group counts and file-begin records, original hashed full recall. Independent stock runs sort path for stable ordinals; ephemeral RG timing may differ. Small known selector direct rg measured 36 proxy tokens, do not wrap it.

| Real RG task, Windows | Proxy tokens incl argv |
|---|---:|
| Native full JSON | 5,748 |
| Candidate one-shot exact query | **201** |
| Optimized stock inline Python | 293 |
| Reusable optimized stock helper | **191** |

96.50% vs full raw, 31.40% vs writing a one-off optimized inline script. Pre-existing stock reusable helper is still 5.24% cheaper. Native Linux 20,298 raw bytes, candidate 640, inline stock 896, reusable stock 597. Exact original recovered without rerunning its producer. This is a real underlying native file/search process, **not** proof of automatically replacing DSH read/search tool results. [Windows](research-economy-phase12-20261228/search-win-final.json), [Linux](research-economy-phase12-20261228/search-linux-final.json). No changes to RTK Workbench active profile. Next qualify actual DSH file/search boundary via disposable profile, measure skipped bytes and whether targeted read/search or query reduces total sessions. Avoid auto-compressing source code needed for edits, fail exact for unsupported nested queries.

## Practical routing now

- Tiny, exact known fact: native bounded direct query, no Lodecut overhead. Large known structured request: one-shot deterministic query if no cheaper stock helper or provenance matters. Unknown later facts: capture schema only, retain exact, batch typed queries and aggregates. Send only evidence actually needed, favor direct source if stable.
- Short sessions fixed per-request schemas dominate; keep the tool surface task-scoped (Phase 4 real offline SDK proof), no extra model retrieval turn to save a handful of evidence tokens. Long sessions avoid repeatedly processing raw evidence, use exact projections and retained snapshots, but do not assume cache hits eliminate processed-input cost.
- **No automatic native adoption yet.** Candidate has real portable CLI and two-host proof; authenticated DSH/Claude/Codex profile admission and full native matched model/session usage remain distinct. Need actual skipped-byte classification, actual provider usage with profile and model attested, finite explicitly authorized Flash-only native trial (or local fixtures first). No billing or universal savings claim. The program should win where useful and abstain where a direct query is already optimal.

## Reproduction and test scope

Final source binaries SHA256 Windows a916d35b2ea230b982af0ad622a28bd30c01f8f961c332086f1e90515cc9cdb9, Linux 2f9adc4ec2809d9130eb74f3fe474b2f27795ad0740bab59d04a7de7c42aa99a. 22 focused Go pass events per host = 44, Windows go vet passed. Actual final CLI sessions and RG receipts above; previous related/get/count regressions verified both hosts before final parser-only change (focused reordered/duplicate and strict page tests rerun). Local planner trials ran before final explicit protected-notice and nonordered parser changes (unchanged ordered Git data/plan semantics). No unnecessary native paid/provider reruns. [Session test](../../tests/research-session-economy.py) generates the pinned new corpus with --generate --repo ., and --model-fixtures creates the input data. [Stock helper](../../tests/research-stock-session.py), [actual planner](../../tests/research-model-sessions.py) --direct-dsl, [native search](../../tests/research-native-search-query.py). No private corpus, real user catalog or credentials, no active profile edit, no stable promotion.
