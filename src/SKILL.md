---
name: rtk-output
description: Automatic RTK compression for Windows Codex. Use for noisy build and test output, Git overviews and recovery of compressed terminal text.
---

With the PreToolUse hook trusted, issue ordinary standalone PowerShell commands such as git status, git log -20, npm test, node --test, python -m pytest and cargo test. Set the tool working directory instead of prepending Set-Location. Do not double-wrap commands.

Append # raw to skip automatic processing for exact results, sensitive logs, structured data and output for other programs. Git summaries can omit details. Inspect the raw command for exact review. A missing line is not proof of success. Never replay a side effect to recover output.

RTK may keep original text locally. To resolve a full-output hint, set $rtk = Join-Path $(if ($env:CODEX_HOME) { $env:CODEX_HOME } else { "$HOME/.codex" }) 'skills/rtk-output/rtk.cjs' in the same call. Use node $rtk recall HASH --full or narrow with --grep, --from and --lines. No global rtk command is needed.

For an unsupported noninteractive native executable use node $rtk run EXE ARG. It merges stdout and stderr and returns the child exit code. For already captured text use Get-Content ./build.log | node $rtk filter and check producer status separately.
