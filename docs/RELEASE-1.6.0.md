# Lodecut 1.6.0: Everywhere review candidate

**Release status:** packaged for review; not tagged, installed in a real profile, or released publicly. Version 1.6.0 is distinct from the existing public 1.5.0 downloads. Do not overwrite a 1.5.0 archive. Core is MIT, with bundled notices; no model subscription, daemon or telemetry is required to run it.

## Changes from 1.5.0

- One normal setup command discovers native profiles, previews exact config changes, applies selected integrations and keeps the most recent displaced configuration. Ranked current-project recall can locate a previously retained line without a known handle. Pi and Oh My Pi join the existing host adapters; host-specific limits still apply.
- Local savings totals group completed observations by app/project, deduct retrieval cost, and identify incomplete or rejected rows. Doctor verifies actual registration, executable receipts, accounting and native state without changing them. A broken logging tail no longer hides the next valid row. Saving output does not change the producer's original exit or error.
- The [hardening receipt](evidence/everywhere-final-hardening.md) details upgrade/recovery fixes, targeted rechecks, exact source lineage and prior evidence. [Host matrix](evidence/everywhere-apps.md) distinguishes native use from shaped fixtures and exclusions. Kiro/ZCode are not supported for automatic replacement.

## Choose and verify

Use the archive and matching SHA-256 sidecar from the same review kit. Normal Windows x64 entry point in the extracted ZIP: `.\src\lodecut.exe version`, then `.\src\lodecut.exe setup`. Native Linux x64/ARM64: extract the matching tarball to a local filesystem, then `./lodecut version` and `./lodecut setup`. The executable must report **Lodecut 1.6.0**. Preview first; apply using `setup install HOST`, then `doctor`. Host trust remains in the host. See [install, upgrade and remove](INSTALLATION.md) and the [runbook](RUNBOOK.md).

Windows x64 and WSL Linux x64 were run in synthetic native profiles. Linux ARM64 was exercised under QEMU, not on physical ARM hardware. macOS x64 and ARM64 are cross-built packages only. The earlier 376-run Linux replay measured 57.65% fewer presented output tokens, with zero recall mismatches; it does not measure this exact release byte-for-byte, API cost, or model productivity.
