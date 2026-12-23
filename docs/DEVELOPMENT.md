# Development and distribution

## Build, test and package

Use Go 1.26.12+ targeting Windows amd64 and PowerShell 7.2+. Source-only checks require Node 22+ for the adapter fixture and Python with tiktoken for benchmark scripts. For full vendor-related regression tests first run scripts/prepare.ps1 to hydrate the pinned optional engine. The Core build itself does not need the engine. Use ./scripts/build.ps1, go vet ./src, go test ./src, node --test tests/adapter.test.cjs and ./tests/install.ps1. The failing fixture intentionally fails. Run the full workload audit using scripts/workload-audit/audit.py --help and the focused search comparison using scripts/workload-audit/search-activation.py --help. Package Core with ./scripts/package.ps1 -ExpectedBinarySha256 HASH, using the digest recorded for the qualified executable. The legacy local-only Full builder also requires this digest and -IncludeEngine.

Verify the ZIP's SHA-256. Use scripts/smoke-core.ps1 -Zip ZIP on the extracted Core, and the installer suite on extracted Full. Test fresh Codex commands against the actual installed version. Download published assets and compare checksums and runtime hashes. To roll back to v1.1 uninstall the current release, install the previous ZIP, and reverify the hook. Existing data remains.

## Local 1.2.1-rc.1

Use the RC Core archive from `outputs/builds/` and check its matching SHA-256. For a disposable profile: extract, run `scripts/install.ps1 -CodexHome <disposable>` and use that profile�s actual registered PreToolUse hook. To roll it back, install the original 1.2.0 Core into the same profile. Remove the managed adapter with `scripts/install.ps1 -CodexHome <disposable> -Uninstall`. No automatic migration, public upload, or live-profile change. [Structured command and benchmark instructions](TERMINAL-EVIDENCE-RC.md).

## RC2 local operations

Use [the exact build, verifier and disposable Core fresh-session procedure](TERMINAL-SAVINGS-RC2.md). For stderr use its labeled original handle; for full pages follow each printed continuation; for an unchanged reference retrieve the exact prior stream when a fact is missing. Every snapshot poll executes its producer.
