# Defects

Windows Codex owns the v1.0.0 release. The original missing-command false success, reporter matching, unverified recovery and oversize stream handling have regression checks in [adapter tests](../tests/adapter.test.cjs). Locked-file rollback and configuration conflicts are covered by [installer tests](../tests/install.ps1).

Open limitations include Node launch latency, buffered progress and local recall retention. See [impact and reproduction](DESIGN.md). Report issues with versions, an anonymized command and exit status. Do not attach private logs or recall databases.
