# Phase 14: compact exact multi-ID selection

Source **b36ab5b8bed9f6ba7aac1472d54d6591c221d8f2**. Builds are candidate-only. This tranche addresses the repeated selector/projection labels and repeated full-table scans that remain even when prior exact `get` operations are batched in a single request. It extends the existing typed query and retained snapshot contract, not the native host or store. No external inference, new settings, or scheduled work.

## New operation and exact contract

Use the existing `run --query` for a known selection or `recall HASH --lookup` for a later selection. Example JSON operation list:

```json
[["select","path",["src/pages.go","src/filter.go","never-present"],["commit","date","added","deleted"]]]
```

An answer is an array, one object per operation. Each select object contains `fields` and `matches_by_selector`. Match groups follow the exact selector request order; empty group means no matching string value. Every group contains row tuples `[ordinal,[values in fields order]]`. If a projected field is absent, the tuple's optional third element lists 1-based missing field positions; a null placeholder without a missing marker is a real JSON null. Each ordinal is 1-based and refers to the retained original. Multiple rows with the same selector are preserved in original order; distinct string values are required, no coercion of numeric, null or missing keys. Nested JSON, Unicode and large integer lexemes survive. Full original bytes remain recoverable.

The entire operation shape is validated before launching any producer: 1–128 distinct string selectors (up to 512 bytes each), 1–32 distinct valid projection fields; invalid input exits 2 without running it. Unknown columns are rejected atomically at lookup. Successful command when query cannot safely apply emits original plus the existing explicit fallback notice. Producer failures preserve stdout, stderr and exit. Query only runs once. Combined result bounded by existing 8 MiB limit; no partial answer if exceeded. Existing raw, machine, private, opt-out and retention guards remain unchanged. Complexity is one scan of records per select batch instead of one scan per requested value, with bounded encoded groups and final serialization.

## Real matched native evidence

New holdout: **831 textual change rows** from 110 public Lodecut Git commits before this feature (pinned aa07cdd0b99c716389bb0921125f2efb6ca8c0f1). SHA256 b0f02d9b1120558492c110ab341f22808dcb6fb9c46ae15c590175e08c1cb96c. No private content retained. Actual Windows candidate and Linux ELF executed under native WSL. Linux was cross-built using the same Go compiler; native Linux Go toolchain absent, not a claim of native compilation.

Same record set and exact fields in three arms: existing repeated `get` in a **single** lookup, new `select` in one lookup, and strongest stock Python dictionary one-pass projection with the same compact output shape and shorter plain CLI arguments. Stock captures stdout exactly once and uses its own retained source. Select chosen after capture; source changed. All arms semantically exact, including absent selectors. No model invocation or additional retrieval round counted. Every producer witness is one byte; full recovery byte-identical. Actual command and result (plus stderr) costs measured as Windows o200k_base proxy tokens, not provider billing; Linux UTF-8 bytes, not mixed units.

| Selectors | Exact matches | Previous | New | Optimized stock |
|---:|---:|---:|---:|---:|
| 2 | 1 | 125 | 99 | 90 |
| 8 | 110 | 4,028 | 2,653 | 2,638 |
| 32 | 302 | 11,360 | 7,273 | 7,234 |
| 64 | 431 | 16,809 | 10,503 | 10,432 |

Known one-shot (3 selectors, 39 exact rows): **1,495 → 1,024** proxy tokens, stock **1,007**; all three producers run once. Direct stock still wins where the fact is known and the snapshot is not needed.

Long session (one initial capture and four successive requests): **32,422 → 20,628** proxy tokens (**36.38% reduction** versus former native typed route), optimized stock **20,471** (candidate 0.77% more). Raw original evidence alone 31,200; full unchanged evidence replay across five assumed requests 156,000; cumulative candidate replay 33,904, previous 52,613, stock 33,559. This replay is a theoretical evidence/command proxy with no claim about actual message pruning, cached tokens, provider context accounting or cost. Linux matched same corpus: 90,101 → 38,106 total bytes (57.71%), stock 37,640; separate units. Native elapsed times recorded independently, not a general speed claim.

| Native supplementary actual corpus | Result |
|---|---|
| Windows `go test -json -run ^TestCompactPages` | 48 real events, 9,824 bytes SHA256 65ad360d67ddea9d5dbcead8604de11cb393bf51ad0e7556579bb1c586ede94f |
| Mixed exact count/select/group, native Windows and WSL | 23 selected events including 12 pass records (one package pass), 2,691 output bytes, independent exact oracle, exact retained original |
| Irregular records and failure paths, both native hosts | Unicode, nested JSON, exact >2^53 integers, missing vs null, nonstring predicate, duplicate matches, absent group, reordered objects; 7 rejected shapes before producer; unknown columns raw notice on run and atomic error on recall; failed producer exit 7 with unchanged stdout/stderr; explicit opt-out |
| Combined bound and malformed originals, both hosts | 7 repeated valid large operations cross 8 MiB; zero partial result, exact original retained; duplicate top-level object key raw with notice, producer once |

Four existing affected Go test suites, including nine subtests, passed per native host; Windows go vet passed. Windows candidate SHA256 35A73483A13D582EA28A8365F785D18E3E53DE885B820C3ECEC74DC8FB5A10C4; Linux candidate SHA256 5F8E33B710C758F138FD84A23ABC3CEFBE0A9F95A1B11D2959843C9654B939C6.

Receipts: [Windows](research-economy-phase14-20261228/windows.json), [Linux](research-economy-phase14-20261228/linux.json), [Windows supplementary](research-economy-phase14-20261228/windows-controls.json), [Linux supplementary](research-economy-phase14-20261228/linux-controls.json). Reproduce from repository root using `tests/research-batch-select.py --exe BINARY --repo . --corpus FILE --generate --report REPORT` (generate once, use same corpus without --generate on second host) and `tests/research-batch-select-controls.py --exe BINARY --events FILE --generate --report REPORT` (real Windows Go test events, same file on native Linux). Use disposable profile/state; no paid inference. First Windows harness mistakenly resolved installed CLI rather than candidate due Windows child PATH executable lookup; corrected by exact executable argument. WSL Go command absent; cross-built and executed native ELF. Neither failure was treated as verification.

## Practical throughline / next step

Use direct native filtering on known tiny requests, batched exact `select` when many late IDs and projected fields arise in one retained structured corpus, never force increased context or many inference rounds. This is close to best ordinary stock at equivalent semantics, not superior in raw evidence cost. Next real model experiment: finite, explicitly authorized native Flash-only paired run on a representative bulk investigation, compare direct and snapshot stock helper, include all tool schemas, actual input/cached/uncached, output and rounds. No live provider call, active profile change, stable installation or CI in this tranche.
