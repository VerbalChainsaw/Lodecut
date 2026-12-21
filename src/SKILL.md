---
name: rtk-output
description: Native Windows Codex terminal compression, early progress and recall. Use for build logs, tests and Git summaries.
---

Run ordinary PowerShell commands directly. The trusted native PreToolUse hook handles recognized builds, tests and Git overviews. Use the tool working directory. It can handle quoted relative test paths, two supported jobs joined with &&, and a terminal Tee-Object -FilePath or Select-Object -Last stage. Keep unrecognized pipelines intact. Never wrap the same command twice.

Append # raw to bypass for exact source, confidential data and structured output. Compressed terminal originals persist locally. Git summaries can omit details and have no guaranteed recall. Verify exit codes and diagnostics. Never replay a side effect for recovery.

Use the installed adapter for a full-output hint even if it says rtk recall. In PowerShell set $rtk = Join-Path $(if ($env:CODEX_HOME) { $env:CODEX_HOME } else { "$HOME/.codex" }) 'skills/rtk-output/rtk-codex.exe' then run & $rtk recall HASH --full in the same call. Also supports recall --list, recall-dir, prune, and filter for captured text. For a noninteractive executable use & $rtk run EXE ARG with separately passed arguments.
