# Phases 7–9: capture once, discover relationships, answer exactly

Source candidate **fe452284bc77bb3350d3e2bd42340221472066f3**. Three sequential experiments follow the successful Phase 6 exact-lookup path rather than treating arbitrary compression as the goal. All changes are opt-in candidate behavior; stable 1.6.3, installed hooks, user settings and provider profiles unchanged. No paid calls, no new daemon or scheduler. Reuse the pinned 696-row public Git-history corpus, but new independent late-selected relation queries and an actual held-out native Go test stream. Strong stock control is a single producer capture into a file, minimal manifest, then one batched local query; not an intentionally wasteful baseline.

## Phase 7: schema-only file-first capture

New explicit human mode:

```text
lodecut run --catalog -- EXECUTABLE ARGS...
```

A complete successful eligible ordered JSON array or NDJSON becomes only the exact record count, schema fields, a no-rows-sampled notice and the real recovery command. No invented values or arbitrary samples. The stored content hash supports the existing exact original and projection operations. Retains bytes once, only after positive cost admission and successful durable storage. Existing raw, default, pages, failed producer, disabled recall, invalid/malformed/duplicate-field, sensitive, binary, small and storage-failure behavior is preserved. The catalog is deliberately *not* an automatic replacement for machine-consumed JSON.

On three matching public-history capture tasks, one producer per arm with a real one-byte side-effect witness. Final Windows o200k_base proxy including command argv: initial catalog **93** vs selective page **1,361** (-93.17%). Payload only 60 vs 1,327. Strong stock exact file+schema capture is 74 (payload 20); catalog carries more recovery metadata. Native Linux 264 vs 3,638 UTF-8 bytes including argv, stock 172. Original can be recovered even after source changed. No claims for actual paid-provider tokenizers.

## Phase 8: same-snapshot relation queries, one batch instead of two

New typed operation alongside get/count, on the existing `recall HASH --lookup JSON_OPERATIONS`:

```json
[
  ["related",[["path","src/compact.go"]],"commit",["commit","path","added","deleted"]],
  ["count",[["path","absent/definitely-not-present.go"]]]
]
```

The operation selects exact string seed rows, finds their distinct string join values, then projects every related row from the *same* snapshot, in original order, only once. Seed hits and related hits are distinct, zero is explicit, missing projected fields omitted and null retained. No arbitrary code, schema changes, model-side inference or additional producer execution. A matching seed without a string join field is an error (no partial result), not silently dropped. Original ordered array/NDJSON parser bounds and exact integer lexeme handling remain. This fills a real use case: discover which commits changed a named file and inspect all their related changes without a separate model round to obtain the identifiers.

Three targets revealed only after the initial capture; one seed/5 related rows, two seeds/19 related rows, and absent/0. Three exact per host. Legacy get-seed then batch-get matched stock and candidate independently. Full recall stayed byte exact after mutating the source. Win/Linux actual CLI cases cover eight raw/failure protections and four malformed or non-string join failures per host. Existing get/count regression reused two Phase 6 tasks: 16/16 facts each host, all previous missing/null/Unicode/huge-integer/absent and invalid-field checks.

| Three complete task workflows | Windows proxy tokens including command argv and returned evidence | Native Linux UTF-8 bytes including argv and evidence |
|---|---:|---:|
| Old page then two lookup rounds | 5,515 | 15,111 |
| Page then new relation batch | 5,321 | 14,654 |
| Catalog then relation batch | **1,517** | **4,532** |
| Strong stock capture+manifest then relation batch | **1,478** | **4,238** |

New workflow saves 72.49% vs old Windows candidate and 70.01% of Linux evidence bytes. Relation query cost alone 1,238 vs 1,432 proxy (-13.55%); one follow-up request instead of two, so potential provider processing savings are larger, but not measured here. Stock remains 2.64% cheaper than Lodecut by Windows proxy and 6.94% cheaper by Linux bytes. Lodecut's advantage over manually writing and maintaining query scripts is built-in retained provenance, bounds, recovery and portable semantics, not proven universal token superiority.

### New holdout: actual native Go test output

Generated once via `go test -json -count=1 ./src -run TestCompactPagesCostGateAndPassThrough` on Windows (exit 0), 44 real events / 9,050 bytes. [Captured public-repo test trace](research-economy-phase9-20261228/go-events.ndjson), SHA256 98eee1027e897e603fa26cfe42a7386db7e24039a51a92f903b3db8211cbe2b9. Both candidate binaries actually queried it: catalog 196 bytes, one query result 586 bytes. 91.36% less returned evidence bytes than exhaustive raw, excluding commands; stock exact equality independently verified. Four events for the selected actual test, zero failures. Deleted original fixture after capturing, exact lookup and full recall still matched. A genuine package-level pass event lacks Test, so selecting all pass rows then joining by Test correctly refuses rather than inventing a relationship. [Windows](research-economy-phase9-20261228/holdout-win.json), [WSL Linux](research-economy-phase9-20261228/holdout-linux.json).

## Phase 9: actual model as query planner, never fact calculator

Use actual previously installed Qwen 2.5 3B local Ollama, independent temporary loopback-only server, no pull/cloud/paid calls, idle secondary GPU selected. Same three new relation tasks for both candidate and optimized stock. Constrained JSON plan with exact seed field/value, join field, projection and absence predicate. Execute the returned plan directly through the actual candidate process or stock script; compare exact result independently. No fallback or second inference, and no model asked to restate/approximate the result. Reversed order on middle case. Same model digest, temperature 0, seed 1701, 8192 context, output cap 256. These are actual model calls + actual deterministic CLI executions, not a mock.

First six actual calls proved 6/6 plans and answers; catalog planner input 747 vs stock 540. Shorten redundant manifest instructions, preserving truthful no-sample and exact recovery. Final six calls:

| Workflow | Actual local evaluated planner input tokens | Actual generated plan tokens | Exact plans and actual final tool answers |
|---|---:|---:|---:|
| Lodecut catalog + one relation query | 699 | 222 | **3/3** |
| Stock file schema + one relation query | 540 | 222 | **3/3** |

Catalog is 6.43% smaller than its first measured planner manifest, but is still 29.44% more planner tokens than stock. No additional fact-answer model call. Tool-result proxy and model input above are separate measurements, not additive token units. Local Qwen grammar/plan proof is not live native Flash/Codex provider cost proof. Both temporary local inference runs confirmed cleanup true; no remaining Ollama processes observed. [First model trial](research-economy-phase9-20261228/model-plan.json), [final actual trial](research-economy-phase9-20261228/model-plan-final.json).

## Practical throughline and explicit limits

1. **Known facts and stable source:** direct query with native rg/jq/SQL or equivalent first. No initial data dump, no wrapper if stock is cheaper.
2. **Unknown future questions or changing source:** capture once via explicit file-first catalog; retain original. Do not send hundreds of records just to reveal fields. Ordinary text/log/vision opt-in views have separate established contracts.
3. **Ask once, retrieve once:** deterministic batched get/count/related. Let the model translate user intent into a typed query, not reconstruct values. Return exact result directly when possible. If it needs reasoning, send only the projected fields.
4. **Full evidence only when warranted:** exact full recovery or protected/raw fallback (failure, ambiguity, unsupported schema, sensitive output). Existing parser accepts ordered record objects within 8,192 rows/32 keys, not arbitrary nested SQL or malformed schema; no automatic natural-language router, no automatic provider/tool-schema changes. Broad selectors may still be expensive. For opaque machine output use raw.
5. **Next research:** generalized typed aggregations over known scalar fields and robust auto-selection at supported host boundaries. Measure genuinely new workloads, not repeated same setup. Live native Flash Full vs slim with end-to-end usage and quality remains unqualified, requires finite authorization distinct from an offline trial. Stable not promoted merely because these candidate tests pass.

## Reproduction and qualification

Windows and native WSL binaries SHA256 respectively 3b1e27979e96b7bf4d94b40dcc0c6b4a38d017fc322941ccec38bab1a6347968 and 287e22c05b55306204b65630c1d174a297015bf351058ac0383647ce9ea18d81. [Windows matched receipt](research-economy-phase9-20261228/windows-final.json), [Linux matched receipt](research-economy-phase9-20261228/linux-final.json); [Windows get/count regression](research-economy-phase9-20261228/lookup-regression-win.json), [Linux](research-economy-phase9-20261228/lookup-regression-linux.json). 21 focused Go pass events each OS = 42; these ran before final manifest-text-only change, final binaries exercised both hosts and actual local model again. Windows go vet succeeded. No skipped or failed eligible assertions. Initial test harness Windows PATH resolved stable before correction; verified alias thereafter and final exact executable identity. Initial WSL flag parsing failed, corrected argument quoting before successful native test. No model paid usage.

Use [catalog relation test](../../tests/research-catalog-related.py), [stock control](../../tests/research-stock-related.py), [Go holdout](../../tests/research-catalog-holdout.py), [actual model planner](../../tests/research-model-plan.py) and existing pinned [corpus generator](../../tests/research-selected-rows.py). The model test takes `--exe --corpus --fixtures --report` with fixtures emitted by the catalog test. Both Go test and stock script are part of the real path, not LLM-as-judge.
