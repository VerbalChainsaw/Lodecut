# Limitations and regression coverage

Windows Codex owns this integration. The [PowerShell tests](../tests/adapter.test.cjs) reproduce the old false-success issue for missing executables, exercise pipeline and chain behavior and check fallback. [Streaming tests](../src/filter_test.go) and [recall tests](../src/recall_test.go) cover early progress, byte recovery, limits and concurrent use. The [installer suite](../tests/install.ps1) covers migration, file conflicts and rollback.

Remaining limits include buffered producers, a 4 KiB maximum preview, lossy Git overviews and heuristic secret detection. Raw output may still be stored by Codex itself. Recall entries can already exist if a final diagnostic check rejects compressed text. Profile isolation is local filesystem separation. History is retained on uninstall. Treat private logs accordingly. Report sanitized commands, versions and exit status without private data.
