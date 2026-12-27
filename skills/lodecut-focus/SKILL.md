---
name: lodecut-focus
description: "Use query-aware Lodecut focus for large human-readable investigations when you know the facts or patterns needed; retain exact stdout for later recovery without rerunning the producer."
---

For a large completed terminal result, when your question is about specific symbols, error markers, IDs, files, or other exact patterns, use one explicit focus command with OR selectors and narrow context.

```text
lodecut run --focus --find "known fact" --grep "ERROR|WARNING" --context 1 -- EXECUTABLE ARG...
```

Use the installed 1.6.3 or successor canonical CLI. Multiple selectors report exact match counts in request order, including zero and overlaps. Use the normal command instead for interactive work, private material, machine-consumed data, or when you need the entire output. A direct rg/grep or field query can be cheaper if the fact is already known and nothing else will be needed.

The producer runs once. Focus preserves separate stderr, stdin and exit status. Actual matching lines and requested neighbors are original text; all omitted stdout is recoverable with the printed exact handle. An unprofitable, unsafe, failed or incomplete result stays raw. Do not treat omitted lines as nonexistent. For a follow-up fact use the same executable's `recall ID --grep REGEX --context 1` or `--from N --lines N`, not another producer run.

`savings --opportunities` exposes measured unchanged and unknown receipt buckets; protected/raw bytes are not promised savings. Never infer billed tokens from these estimates.

For broad exact searches, lodecut run --search -- rg -n ... groups path affixes when profitable. For humans inspecting actual consistent JSON arrays or NDJSON, lodecut run --pages -- EXECUTABLE ARGS... exposes compact independent pages. Use ordinary/raw mode for machine data. Follow exact handles; all page costs matter.
Use `lodecut run --pages-preview -- EXECUTABLE ARGS...` for large structured data when only a few records will be needed. It is not an exhaustive savings promise. For several known IDs, one `recall ID --grep "ID1|ID2|ID3"` is cheaper than separate calls; quote/escape literal patterns. Use `--grep` for exact full rows, `--find` only for a bounded excerpt. If all original text is needed verbatim, use raw directly.
