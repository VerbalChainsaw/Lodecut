---
name: lodecut-output
description: Recover exact terminal evidence from shortened or repeated Linux Codex shell results with Lodecut recall references.
---
Run ordinary supported shell commands. A compact Lodecut view is not raw machine data; the original producer still executes. Follow the actual executable path and recall ID printed with the result. Use narrow `recall ID --grep 'text' --context 2` or `--full` when necessary. `recall --all` searches the current working folder. For sensitive or machine-consumed output, append `# raw`; it bypasses Lodecut retention but does not hide terminal output from the calling agent. Unsupported or small commands remain raw. Do not rerun a producer solely to recover a stored detail, and do not infer a command's exit status from a summary that explicitly says status is unavailable.

Search views headed `@LDC-RG-2` list a shared `@LDC-ROOT`, optionally `@LDC-TAIL`, followed by per-file `@F` parts. Join root + part + tail literally for each path; following rows retain the original line numbers and text. The printed recall handle verifies the full original when needed.
