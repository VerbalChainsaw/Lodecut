# Development and distribution

## Build, test and package

Use Go 1.26.12+ targeting Windows amd64 and PowerShell 7.2+. Source-only checks require Node 22+ for the adapter fixture and Python with tiktoken for benchmark scripts. For full vendor-related regression tests first run scripts/prepare.ps1 to hydrate the pinned optional engine. The Core build itself does not need the engine. Use ./scripts/build.ps1 for the public-version build, or ./scripts/build.ps1 -ExpectedVersion 1.6.1-dev.3 for this explicitly identified local development version; package scripts still require the public release version. Run go vet ./src, go test ./src, node --test tests/adapter.test.cjs and ./tests/install.ps1. On WSL run all Core tests; only TestRecallIsolationAndRecovery, TestRecallRetentionProtectsFreshAndEvictsOld and TestRecallConcurrentAndCleanup require the pinned Windows Full engine. Set LODECUT_TEST_PROGRAM to the actual platform build if the Go compiler is not in the test process PATH, so descendant survival is still tested. The failing fixture intentionally fails. Run the full workload audit using scripts/workload-audit/audit.py --help and the focused search comparison using scripts/workload-audit/search-activation.py --help. Package Core with ./scripts/package.ps1 -ExpectedBinarySha256 HASH, using the digest recorded for the qualified executable. The legacy local-only Full builder also requires this digest and -IncludeEngine.

Verify the ZIP's SHA-256. Use scripts/smoke-core.ps1 -Zip ZIP on the extracted Core, and the installer suite on extracted Full. Test fresh Codex commands against the actual installed version. Download published assets and compare checksums and runtime hashes. To roll back to v1.1 uninstall the current release, install the previous ZIP, and reverify the hook. Existing data remains.

## Multi-platform release builds

Cross-build Go with CGO_ENABLED=0 on windows/amd64, linux/amd64, linux/arm64, darwin/amd64 and darwin/arm64. The package-linux.py script accepts --platform linux|macos and --arch x64|arm64; it checks architecture/magic and executable digest and preserves executable mode in the tar.gz. Use the versioned package and checksum for the authorized target release; never overwrite older release assets. Verify host capability using disposable homes; macOS remains build-only without a native Mac. Use `scripts/workload-audit/replay-claude.py capture` with the recovered historical 376-record corpus, and `score` with tiktoken o200k_base to compare recorded output. The exact original 1.4 benchmark binary is not available, so retain distinct reconstruction/candidate results.

## Native Linux Core

Build with Go 1.26.12+ and `GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -buildvcs=false -ldflags="-s -w" -o outputs/builds/lodecut-linux-amd64 ./src`. Use `python scripts/package-linux.py outputs/builds/lodecut-linux-amd64 SHA256` to package the qualified ELF; the tar carries executable mode and a checksum. Exercise the extracted binary on Linux, its installed Codex and Claude Bash hooks with a noisy real test producer, repeated runs, full recall, failure status, raw bypass, reinstall and uninstall. Verify unrelated hooks and rules remain unchanged. Windows continues to use the existing package smoke.

## Local 1.2.1-rc.1

Use the RC Core archive from `outputs/builds/` and check its matching SHA-256. For a disposable profile: extract, run `scripts/install.ps1 -CodexHome <disposable>` and use that profile�s actual registered PreToolUse hook. To roll it back, install the original 1.2.0 Core into the same profile. Remove the managed adapter with `scripts/install.ps1 -CodexHome <disposable> -Uninstall`. No automatic migration, public upload, or live-profile change. [Structured command and benchmark instructions](TERMINAL-EVIDENCE-RC.md).

## RC2 local operations

Use [the exact build, verifier and disposable Core fresh-session procedure](TERMINAL-SAVINGS-RC2.md). For stderr use its labeled original handle; for full pages follow each printed continuation; for an unchanged reference retrieve the exact prior stream when a fact is missing. Every snapshot poll executes its producer.
