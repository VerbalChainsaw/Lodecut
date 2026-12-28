# Phase 6: actual local model effectiveness, deterministic batched lookup

This phase tests the actual answer, not only the codec. User requested phases 4–6 and real testing. Used installed local Ollama and already present **qwen2.5:3b**, no download or paid inference. Verified model files, started only an owned temporary loopback server, disabled cloud, selected idle secondary GPU in child environment, unloaded and terminated owned children on close. Both receipts report cleanup true, no remaining Ollama server processes observed. No user profile edits. Exact model digest and manifest recorded. Temperature 0, seed 1701, 8192 context, 256 output cap, JSON response mode. Two real public Git-history selected-evidence tasks from Phase 5 (16 and 49 rows), same query/independent 8-fact oracle per arm, reversed order. Raw NDJSON, plain optimized stock compact columns, Lodecut dictionary matrix. Exactly six actual local model calls; additional two targeted calls after diagnosed weakness. Actual Ollama prompt_eval_count, not o200k proxy or provider billing.

| Evidence presented | Actual local input tokens (two tasks) | Exact individual facts /16 | Whole tasks exact /2 |
|---|---:|---:|---:|
| Raw | 4,625 | 6 | 0 |
| Stock column matrix | 4,116 | 8 | 0 |
| Lodecut compact rows | **2,480** | 5 | 0 |

Compact saved 46.38% of raw input, 39.75% vs plain stock, **but quality did not hold** for this small model. No arm qualifies as reliable. Stronger stock dictionary was measured deterministically in Phase 5, not run as a model arm here. This is a serious counterexample: smaller evidence is not the same as useful answer accuracy. Never sell that as superior. Actual local model response/oracles retained in [receipt](research-economy-phase6-20261228/local-model.json). This is an actual local inference comparison, not a Flash or Codex bill.

## Root alternative: exact known facts do not need inference

Implemented `lodecut recall HASH --lookup JSON_OPERATIONS` on final candidate a4de4af. A batch of explicit structured operation tuples, exact decoded string conjunction and projected fields, native retained snapshot and no producer rerun. Example:

```json
[
  ["get",[["commit","abc"],["path","src/main.go"]],["added","deleted"]],
  ["count",[["commit","abc"]]],
  ["count",[["commit","absent"]]]
]
```

Returns one JSON result per operation in the same order, hit counts and, for get, all matching source ordinals plus projected exact values. Multiple matches are explicit rather than silently picking one; missing projected fields omitted, null retained, large integer lexemes retained. Typed strict string predicates, duplicate/unknown fields rejected, input/result bounded by established native constraints. No arbitrary SQL/shell, no model, no new stored object. Default raw/machine behavior untouched. If source is already known and safely queryable directly, do that first rather than wrapping; for later facts available only from retained original, this is one deterministic batch. No claim automatic natural-language intent detection.

| Same two actual questions | Windows proxy cost incl argv | Result |
|---|---:|---|
| Existing raw grep (same selected groups) | 3,665 | excess evidence |
| Selected matrix (same groups) | 1,927 | excess evidence |
| Typed lookup (same 8 requested facts) | **549** (158 payload) | **16/16 exact** |
| Stock direct Python on captured original | **535** (160 payload) | **16/16 exact** |

Lookup uses 71.51% less evidence+argv than the compact selected-group route and 85.02% less than raw grep for the *actual task*, while exact facts are deterministic. Direct stock remains slightly cheaper (candidate +2.62%), with provenance/retention benefit when file has changed. Windows/Linux each 2/2 original task cases exact 16/16 facts, after deliberate source mutation raw original still recoverable. Linux 1,540 bytes incl argv vs stock 1,438; exact. Edge cases independently verified duplicate matches, missing/null, escaped Unicode, huge integer, absence, invalid/duplicate fields and null selector refusal. Old mode failed unknown --lookup red test; final source actually ran [Windows](research-economy-phase6-20261228/lookup-win-final.json) and [Linux](research-economy-phase6-20261228/lookup-linux-final.json). [Direct stock](../../tests/research-stock-lookup.py), [test](../../tests/research-lookup.py).

After the failed broad-evidence model tasks, ran two more actual local calls using only the deterministic lookup result as evidence, with explicit operation-format instruction and same questions, same model/deterministic settings. **607 actual evaluated input tokens, 15/16 facts, one whole task exact.** 86.88% lower input than raw broad-evidence arm, 75.52% lower than compact broad-evidence arm. This is a new targeted workflow with a different representation/instruction, not a strict format-only A/B. One model formatting error remains; **the deterministic lookup itself was 16/16**, so do not ask the model to re-infer facts if it can return the exact structured result directly. [Actual targeted receipt](research-economy-phase6-20261228/local-targeted.json). No universal model superiority or provider billing claim.

## Final candidate qualification and limit

Final source a4de4afbb71a52f3533d5c250be9ecb0dd0c41fc. Windows executable SHA256 90ca84b6fa18243ed529bd3683455c810635db5f360cde6d1f1e6ef368594b2e; native WSL Linux b2032a89ead20f19b17f46b4ab32b6770b78d171bf114e9f1a08f473108b9b75. Windows and native Linux targeted source regression 14 Go pass events each, zero failures/skips; Windows go vet passed. Linux test binary executed before final help-text-only change; actual final CLI lookup ran separately. Reuse Phase 3 exact Pick and diagnostic proof; no unnecessary full-suite retest. `tests/research-selected-rows.py --write-corpus ... --model-fixtures ...`, `tests/research-lookup.py --targeted ...`, and `tests/research-local-model.py [--targeted-only]` reproduce from the pinned public corpus and already installed local model. No private corpora or automatically started jobs. Stable 1.6.3 untouched pending release decision. Native Flash authenticated route and whole-agent matched cost remain unqualified; native Phase 4 mock transport and real local inference are different proofs. Next controlled paid/entitlement trial requires finite explicit authorization (same native Flash profile, full vs slim, matched query-first and later-unknown task, actual usage/retries and quality). Avoid broad dumps on known selectors and prefer exact typed outputs.

**Bottom line:** the largest defensible savings opportunity is replacing model-side data searching with exact deterministic queries and reducing per-round tool definitions, not making smaller models read more elaborate compressed prose. Record provenance, retain exact original, and let stock win when it is cheaper.
