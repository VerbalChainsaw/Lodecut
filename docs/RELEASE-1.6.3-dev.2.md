# 1.6.3-dev.2 — intent-based terminal evidence (development snapshot)

This successor extends dev.1. Stable v1.6.2 remains installed for automatic native hook use. Candidate local helper and optional skill are explicit opt-in, not a new stable release or native hook replacement.

- `lodecut run --focus --find TEXT [--find TEXT | --grep REGEX ...] [--context 0-20] -- EXECUTABLE ARGS...` selects every matching original line and requested neighbors, while preserving complete exact stdout for recall. Multiple selectors use OR. Invalid queries are refused before the producer runs; stdin, stderr, exit and argument boundaries are unchanged. Incomplete/failure/structured/private/unprofitable cases remain raw. Do not use Focus as machine-consumed output or an implicit substitute for all evidence.
- `savings --opportunities` ranks unchanged output byte buckets and unmeasured counts by host/reason, using the same validated and deduplicated receipts. No second ledger, new daemon, telemetry, or speculative bill savings.
- Development candidate now retains visual budget/delta and match-centered retrieval from dev.1.

[Matched native and actual local-model evidence](evidence/focus-accuracy-dev2.md). [Competitive roadmap](ROADMAP-SUPERIORITY-20261227.md).
