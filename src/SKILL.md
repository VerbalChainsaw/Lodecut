---
name: rtk-output
description: Reduce Codex context use on Windows for verbose builds, test runs, repeated terminal logs, and compact Git summaries. Use for noisy diagnostic commands when exact output is unnecessary.
---

Use PowerShell 7. Set $rtk = "$HOME/.codex/skills/rtk-output/rtk.cjs" in the same call.
Prefer a narrow query first. For verbose noninteractive native commands use
`node $rtk run python -m pytest` or `node $rtk run node --test`.
Pass arguments separately. This merges stdout and stderr, buffers up to 8 MiB and returns the child exit code.
For PowerShell text use `Get-Content ./build.log | node $rtk filter` after checking any producer status separately.
For a Git overview use `node $rtk git status`, `node $rtk git log -10` or `node $rtk git diff`. These use RTK's specialized filters and can omit details. Use plain Git for exact review.
For a terminal recovery hint use `node $rtk recall HASH --full` or narrow with --grep, --from and --lines.
Keep secrets, sensitive data, interactive programs, structured data, source reads, searches, and output consumed by other code off this path. RTK stores original text locally for recall. Do not assume missing lines succeeded. Inspect original failures and exit status. Never repeat a side effect to recover output.

## Automatic use

When the user hook is trusted, issue ordinary standalone PowerShell commands directly. Examples include git status, git log -20, npm test, npm run build, node --test, python -m pytest, go test ./..., cargo test, and dotnet build. Avoid prefixing commands with Set-Location. Use the tool working directory instead. The PreToolUse hook routes selected Git summaries to RTK and passes build/test output through auto.ps1. Do not double-wrap. A trailing PowerShell comment such as # raw prevents automatic rewriting. Use that for exact results, sensitive logs or machine-readable output. Raw terminal text may persist in RTK recall storage after compression.
