# Lodecut 1.6.0: Everywhere

Download the [1.6.0 package and checksum](https://github.com/VerbalChainsaw/Lodecut/releases/tag/v1.6.0) for your platform. Older [1.5.0 assets](https://github.com/VerbalChainsaw/Lodecut/releases/tag/v1.5.0) are preserved. Core is MIT, with bundled notices; no model subscription, daemon or telemetry is required to run it.

## Changes from 1.5.0

- One normal setup command discovers native profiles, previews exact config changes, applies selected integrations and keeps the most recent displaced configuration. Ranked current-project recall can locate a previously retained line without a known handle. Pi and Oh My Pi join the existing host adapters; host-specific limits still apply.
- Local savings totals group completed observations by app/project, deduct retrieval cost, and identify incomplete or rejected rows. Doctor verifies actual registration, executable receipts, accounting and native state without changing them. A broken logging tail no longer hides the next valid row. Saving output does not change the producer's original exit or error.
- The [hardening receipt](evidence/everywhere-final-hardening.md) details upgrade/recovery fixes, targeted rechecks, exact source lineage and prior evidence. [Host matrix](evidence/everywhere-apps.md) distinguishes native use from shaped fixtures and exclusions. Kiro/ZCode are not supported for automatic replacement.

- Corrected native snapshot publication on Linux: a single lock owns both streams and their index, avoiding the five-second self-lock timeout. Child processes that outlive their producer no longer establish an exact repeat or complete-output credit; the original parent exit is preserved.
- Exact broad-search views can factor shared path prefixes and suffixes. The optional monitor understands both view versions. Linux now admits the prevalidated literal `rg --color=never` spelling without changing command text or relaxing shell syntax.

## Choose and verify

Use the archive and matching SHA-256 sidecar from the same release. Normal Windows x64 entry point in the extracted ZIP: `.\src\lodecut.exe version`, then `.\src\lodecut.exe setup`. Native Linux x64/ARM64 and build-only macOS x64/ARM64: extract the matching tarball to a local filesystem, then `./lodecut version` and `./lodecut setup`. The executable must report **Lodecut 1.6.0**. Preview first; apply using `setup install HOST`, then `doctor`. Host trust remains in the host. See [install, upgrade and remove](INSTALLATION.md) and the [runbook](RUNBOOK.md).

The implementation is exactly `ce78580d094ba423cdfe8a856a7af4ff2ee293db`; the release promotion changes documentation only. Windows x64 and native WSL Linux x64 were installed and verified in disposable profiles, including exact registered Codex and Claude hooks, all eight setup/doctor/remove paths, real snapshot failure outcomes and byte-exact recovery. The exact new Linux ARM64 binary was executed under QEMU: real producer exit 37, separate stderr, repeated reference and all 10,320 original stdout bytes recovered exactly. This is emulation, not physical ARM qualification. macOS x64 and ARM64 are cross-built packages only. Fresh model sessions, billing and every provider's runtime are not qualified.

The exact successor native Linux binary replayed 376 historical recorded results (267,095 to 113,567 output tokens, 57.48% less; 170 exact handles, zero mismatches). In a separate 160-file deep-search fixture, compared to the previous 1.6.0 implementation, full output views used 40.3% fewer tokens on Windows and 37.2% fewer on Linux, with byte-exact recovery. A modeled capped Windows view plus narrow recall cost 4,223 tokens (141 retrieval); Linux 4,084 tokens with no lookup required. Native known-fact queries were cheaper. Fetching every full recorded output costs more than raw; neither measurement implies whole-session or billing savings.

[Detailed native evidence and reproduction](https://github.com/VerbalChainsaw/Lodecut/blob/v1.6.0/docs/evidence/successor-20261223.md). The earlier staged candidate and 1.5.0 remain distinct. If rolling back from this release, use the verified previous platform archive and normal uninstall/install procedures in the [installation guide](INSTALLATION.md); do not mix binary and adapter versions or discard retained data.
