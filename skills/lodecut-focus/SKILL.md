---
name: lodecut-focus
description: "Choose direct filtering or explicit Lodecut focus for known questions on large public text. Recover exact evidence from a printed handle."
---

Use the native command for private or unclassified data, unknown questions, small results, interactive work, machine consumers and complete evidence. Never capture private or unknown output for later recall. For a known field, ask the producer for just that field or use a bounded search, e.g. Select-String -LiteralPath .\README.md -Pattern 'Install' -Context 1.

Use explicit focus only for large, confirmed public, human-readable text with known selectors when a single retained snapshot is useful and direct filtering cannot cheaply supply the evidence. Batch OR selectors with minimal context. Keep independent commands and their exit statuses separate when a combined result could hide evidence.

```text
lodecut run --focus --find "known fact" --grep "ERROR|WARNING" --context 1 -- EXECUTABLE ARG...
```

Use the installed 1.6.4-dev.1 or successor canonical CLI. Multiple selectors report exact match counts in request order, including zero and overlaps.

The producer runs once. Focus preserves separate stderr, stdin and exit status. Actual matching lines and requested neighbors are original text; all omitted stdout is recoverable with the printed exact handle. An unprofitable, unsafe, failed or incomplete result stays raw. Do not treat omitted lines as nonexistent. For a follow-up fact use the same executable's `recall ID --grep REGEX --context 1` or `--from N --lines N`, not another producer run.

Count the whole sequence, including headers, follow-up reads, elapsed time and producer reruns. If recall is unavailable, evidence is incomplete or the sequence costs more, use native filtering or raw output. A raw fallback has no guaranteed handle. Never infer absence from omitted lines or rerun a side-effecting command for missing evidence.

`savings --opportunities` exposes measured unchanged and unknown receipt buckets; protected/raw bytes are not promised savings. Never infer billed tokens from these estimates.

For broad exact searches, lodecut run --search -- rg -n ... groups path affixes when profitable. For humans inspecting actual consistent JSON arrays or NDJSON, lodecut run --pages -- EXECUTABLE ARGS... exposes compact independent pages. Use ordinary/raw mode for machine data. Follow exact handles; all page costs matter.
Use `lodecut run --pages-preview -- EXECUTABLE ARGS...` for large structured data when only a few records will be needed. It is not an exhaustive savings promise. For several known IDs, one `recall ID --grep "ID1|ID2|ID3"` is cheaper than separate calls; quote/escape literal patterns. Use `--grep` for exact full rows, `--find` only for a bounded excerpt. If all original text is needed verbatim, use raw directly.

## Structured exact query and batched recovery (1.6.4-dev.1)

Use ordinary direct queries for small or known read-only facts. If the complete producer must execute once and later details matter, use one of:

```text
lodecut run --catalog -- EXECUTABLE ARG...
lodecut run --query '[["select","id",["a","b"],["status","path"]]]' -- EXECUTABLE ARG...
lodecut recall HASH --lookup '[["select","id",["a","b"],["status","path"]]]'
```

Pass the JSON operation list as one argument using native shell quoting. The producer is executed only once. Catalog returns field names/count and recovery handle, not sample rows. Select returns field names once and match groups in input-selector order. Every row has its original 1-based ordinal and values in field order; a third array, if present, marks 1-based missing field positions. Empty group is exactly absent; actual null is not missing. All original bytes remain recoverable with --full. Use up to 128 distinct exact string selectors, up to 32 projected fields. No guessing, partial results, or silent truncation.

Other exact operations, combinable in one array:
- `["get",[["id","a"]],["status"]]` and `["count",[["id","a"]]]`.
- `["related",[["id","a"]],"commit",["path","status"]]`: same-snapshot string semijoin.
- `["sum",[],["added","deleted"]]`: exact integer totals; `["group",[],"status"]`: string counts. Replace [] with string-equality predicates as required.

Select is useful when dozens of IDs arise after a large capture, not for routine tiny queries. Retain original only when safe and profitable; read the explicit raw fallback notice and never invent missing facts. Native file/search tools should use narrow offset/limit, grep or glob first. File-tool observation in DSH measures finalized visible bytes, not model billing or full source length.
