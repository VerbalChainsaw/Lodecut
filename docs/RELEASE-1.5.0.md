# Lodecut 1.5.0 | Native Linux and open Core

Local terminal evidence compression and recall for Windows x64 and native Linux x64. Original Core is MIT-licensed; the optional vendor engine is excluded.

- Windows Codex retains its existing PowerShell installer.
- Linux Codex has its own Bash hook installer and native file-lock implementation. Simple supported test/build commands execute every time; unrecognized shell syntax remains raw.
- Claude Code uses its separate native adapter on both platforms.
- Install from the checksummed archive and review hooks in the target host. No daemon, separate model or proprietary engine is required.

[Installation](https://github.com/VerbalChainsaw/Lodecut/blob/main/docs/INSTALLATION.md) | [Research and measurement scope](https://github.com/VerbalChainsaw/Lodecut/blob/main/docs/RESEARCH.md)

The 57.9% recorded-output reduction belongs to the historical 1.4.0 workload, not a measured whole-session or billing reduction for this release. Linux support is scoped to the documented core paths.

## Verification scope

The Windows extracted-package smoke exercises the installed disposable Codex hook, real Node producer, success, byte-exact recovery, unique failure, raw bypass and removal. Native x64 Linux under WSL exercises both installed Bash-hook pipelines with 180 real Node unit tests, including repeat, recovery of the final fact, a deliberate failure, raw and compound bypass, reinstall and uninstall with unrelated configuration preserved. Hook event payloads are controlled fixtures, not live model sessions. This verifies native package behavior, not a broad performance or model-quality claim.
