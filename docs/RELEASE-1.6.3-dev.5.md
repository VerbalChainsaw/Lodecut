# Lodecut 1.6.3-dev.5 (development candidate)

- Explicit selective structured preview: `lodecut run --pages-preview -- EXECUTABLE ARGS...` shows a profitable first page when a human or agent expects to inspect a few rows, not the whole table. Original `--pages` still applies all-page cost accounting. Complete original and subsequent pages are recoverable. No automatic change to machine data.
- Existing recall supports batching exact records via one `--grep 'ID1|ID2|ID3'`. Prefer it when several facts are required; direct/raw when exhaustive.
- New native `explicit_pages_preview_reduced/raw` opportunity categories, actual failure status and raw fallback.
- [Third-corpus matched workload, cost curves and native request header proof](evidence/retrieval-curve-dev5.md). Native x64 Windows and Linux executed; prior Dev.4 macOS and ARM64 package proof is historical, Dev.5 not yet qualified there. Stable 1.6.2 remains unchanged.
- [Matched autonomous native model comparison](evidence/native-model-comparison-20261227.md): Sol, Terra, Luna and Flash all exact; Codex 8.49% aggregate input reduction, Flash total input increased because it needed an additional recovery round. Model-native evidence, not a universal billing claim.
