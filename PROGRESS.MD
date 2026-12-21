# v1.0.0 verification

The Desktop-bundled Codex executable rewrote an ordinary node --test invocation in a fresh ephemeral session. The hardened build retained exit 1 and the unique diagnostic. Recall restored all repeated lines. See [measurements](docs/DESIGN.md).

The adapter suite covers seven groups including negative and failure cases. The installer suite exercises both Windows command hosts, adoption, conflicting files, reinstallation, rollback and removal in disposable homes. GitHub release availability and checksums can be verified from the [release](https://github.com/VerbalChainsaw/RTK-Codex/releases/tag/v1.0.0).

## Published release receipt

GitHub returned the published Windows ZIP and checksum for v1.0.0 at commit 02a29d1ebfb6419d9bbeb5418895c8a694706e06. The 7,471,028-byte ZIP matched SHA-256 11c159544860b300fac2692c620cdc55eaaa06d09665b5bbf4e1bab49a48917b. Every downloaded src payload file matched the installed copy. The extracted installer suite passed Windows Command Prompt and PowerShell invocation, conflicting-file protection, locked-file rollback, installation, adoption, reinstall and removal. No user hook approvals were embedded in the package.
