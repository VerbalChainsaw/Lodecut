---
name: lodecut-output
description: Recover exact terminal evidence from shortened or repeated Linux Codex shell results with Lodecut recall references.
---
Run ordinary supported shell commands. A compact Lodecut view is not raw machine data; the original producer still executes. Follow the actual executable path and recall ID printed with the result. Use narrow `recall ID --grep 'text' --context 2` or `--full` when necessary. `recall --all` searches the current working folder. For sensitive or machine-consumed output, append `# raw`; it bypasses Lodecut retention but does not hide terminal output from the calling agent. Unsupported or small commands remain raw. Do not rerun a producer solely to recover a stored detail, and do not infer a command's exit status from a summary that explicitly says status is unavailable.

Search views headed `@LDC-RG-2` list a shared `@LDC-ROOT`, optionally `@LDC-TAIL`, followed by per-file `@F` parts. Join root + part + tail literally for each path; following rows retain the original line numbers and text. The printed recall handle verifies the full original when needed.

For large text or log inspection use `lodecut run --pick TEXT [TEXT...] -- EXECUTABLE ARGS` (or --focus with exact literal/regex selectors); batch selectors. Query the original handle instead of re-executing.

For large JSON/NDJSON investigation:
- Known facts, no later need: direct native filter; tiny commands stay ordinary.
- Known facts, expensive producer or later evidence: `lodecut run --query JSON_OPS -- EXECUTABLE ARGS`. Later-unknown facts: `lodecut run --catalog -- EXECUTABLE ARGS`, then one `lodecut recall HASH --lookup JSON_OPS` per actual question. Do not rerun the producer.
- Example JSON_OPS: `[["select","id",["A","B"],["status","path"]]]`. Use exact string fields/IDs. Output fields appear once; match groups follow request order; [] means absent. Each row is [original 1-based ordinal,[field values],optional 1-based missing-field positions]. A null placeholder is missing only when explicitly marked. Other typed operations: get, count, related, sum, group. Use the Focus skill for concrete syntax. If a query cannot apply, original stdout plus a warning is returned; no handle means no retention. Preserve failed commands, private/machine data and full original output when needed.
