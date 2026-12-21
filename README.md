# RTK-Codex 1.1.0

Automatic build and test output compression for Windows x64 Codex. A native executable handles hook decisions, streaming and recovery. The runtime needs neither Node.js nor Go. It runs without a daemon or a DeepSeek Harness installation.

## Install or upgrade

Download the [Windows ZIP and checksum](https://github.com/VerbalChainsaw/RTK-Codex/releases/tag/v1.1.0), compare the ZIP SHA-256 with the checksum file and extract it. From the extracted folder in PowerShell 7.2 or newer, run

~~~powershell
pwsh -NoProfile -File ./scripts/install.ps1
~~~

Review the specific PreToolUse entry ending in rtk-codex.exe in Codex Settings → Hooks or /hooks. Start a fresh session. Version 1.0.0 users also need this one-time review because the executable changed. The installer migrates the old entry in place and leaves unrelated hooks and trust settings alone.

## Check it

Use a fresh session in the tests directory. Ask Codex to run this ordinary command once. The example needs Node.js for the test fixture only.

~~~powershell
node --test failure.fixture.cjs 2>&1 | Tee-Object -FilePath full.txt
~~~

Expect exit 1, [x250], UNIQUE_ERROR_462 and a recovery hash. The file gets all 250 lines. Use an unused filename. The next commands run from the extracted release folder and target the default installed profile.

~~~powershell
$rtk = "$HOME/.codex/skills/rtk-output/rtk-codex.exe"
& $rtk recall --list
& $rtk recall HASH --full
& $rtk prune
~~~

**Append # raw for exact output or sensitive logs.** Recognized Git overviews are lossy. Terminal originals may persist locally for recovery. By default the profile keeps up to 200 recall databases, 256 MiB total, for up to 30 days since last use. Cleanup runs on use or explicit prune. See [controls and recovery](docs/RUNBOOK.md).

**Third-party engine** · RTK 1.3.0 from dsh-rtk-workbench-win32-x64 1.3.2. The ZIP includes the Apache 2.0 notice and **Business Source License 1.1 for rtk-engine** in src/LICENSE and src/LICENSE-ENGINE. Review [third-party terms](THIRD_PARTY.md).

[Benchmarks and architecture](docs/DESIGN.md) · [Coverage](docs/FEATURES.md) · [Build and uninstall](docs/RUNBOOK.md) · [Index](docs/INDEX.md)
