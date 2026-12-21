# RTK-Codex

Automatic terminal compression for Windows x64 Codex. Ordinary commands such as `node --test` trigger a user-level PreToolUse hook. The local RTK engine reduces repeated output and supplies a recovery hash. No daemon, API key, DSH installation or extra prompt is required.

**Pinned third-party engine** · RTK 1.3.0 from dsh-rtk-workbench-win32-x64 1.3.2. The release carries the upstream Apache 2.0 notice and **Business Source License 1.1 for rtk-engine** in src/LICENSE and src/LICENSE-ENGINE. Review [third-party terms](THIRD_PARTY.md) before redistribution.

## Install

Use Windows x64, PowerShell 7.2+, Node.js 22 or newer and a Codex build with PreToolUse input rewrites. Open PowerShell in the extracted [release](https://github.com/VerbalChainsaw/RTK-Codex/releases/latest) folder.

~~~powershell
pwsh -NoProfile -File ./scripts/install.ps1
~~~

Review the RTK PreToolUse entry once in Codex Settings → Hooks or /hooks. Open a new session. No trust settings are written by the installer. If installing from a source checkout, first run ./scripts/prepare.ps1 to fetch and verify the pinned engine.

## Verify

In a fresh session with tests as the working directory ask Codex to run only the following command. The failure is intentional.

~~~powershell
node --test failure.fixture.cjs
~~~

Expect exit 1, [x250], UNIQUE_ERROR_462 and a recall hint. For exact text, append **# raw** to a command. Never repeat a side effect to recover output.

~~~powershell
node ./src/rtk.cjs recall HASH --full
pwsh -NoProfile -File ./scripts/install.ps1 -Uninstall
~~~

**Privacy** · Compressed originals may persist locally. Use raw mode for private logs and sensitive commands. The filter skips several credential patterns but cannot identify all secrets. Disabling the hook leaves existing recall history intact.

[Architecture and performance](docs/DESIGN.md) · [Supported commands](docs/FEATURES.md) · [Operations](docs/RUNBOOK.md) · [Project index](docs/INDEX.md)
