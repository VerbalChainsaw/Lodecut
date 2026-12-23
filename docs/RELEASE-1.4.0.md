# Lodecut 1.4.0

This version gives RTK-Codex its own name. What it shortens, and how, is the same as in [1.3.0](RELEASE-1.3.0.md).

## What changed

- The program is `lodecut.exe`, the skill and its folder are `lodecut-output`, and notes in results start with
  `[Lodecut`.
- The installers for Codex, Claude Code, Gemini CLI, Qwen Code, Copilot CLI and OpenCode take over from RTK-Codex:
  [what happens to its hooks, files and outputs](INSTALLATION.md#from-rtk-codex).
- Markers such as `# lodecut-evidence` and variables such as `LODECUT_DISABLE` have the new name. The old ones still work.

The optional engine of the Full build is still RTK by rtk-ai, under its own name and terms. See
[third-party terms](../THIRD_PARTY.md).

## Checked

**Provenance clarification:** the 1.4.0 public source at this tag cannot build natively for Linux without a platform overlay. The recovered earlier 1.3.0 measurement harness explicitly builds with a Linux-only Go overlay replacing Windows syscall/mutex dependencies. The exact 1.4.0 Linux replay executable and overlay hash are not included in the release or the supplied source package. Its reported historical figures are therefore not independently attributable to the unmodified public source or reproducible from the public tag alone. This is an output-replay result, not proof of native Linux support. Do not present it as such. A reconstruction from exact 55cfe5f source and the recovered earlier overlay script (SHA-256 ac85281cd71f048e3394ab79224ad8a827d6204d92bf4f6479a4b7fd4a02c414) built an ELF with SHA-256 c5c66ae9a20c0cf5ded15e1fe394a41548cb058a5418d079ccf372a8f50d424c. A replay of all 376 recovered recordings using the same Bash/clipping/o200k_base methodology yielded 267,095 to 113,567 output tokens (57.48%), 344 piped runs, 170 recall handles, zero recall mismatches. This is a reconstruction, not proof of the original benchmark binary or exact reported 57.9%. The later native Linux qualification uses actual platform-native source.

- The replay of the 376 recorded runs in the Claude Code form with Git Bash, on Linux: 267,095 to 112,341 tokens, 57.9%
  less, no recall mismatch. 1.3.0 had 113,057. The small difference comes
  from the names in the recall commands.
- The replacement of RTK-Codex 1.3.0 for Claude Code, and the Go tests for the other agents, on Linux.
- `tests/windows-check.ps1` holds the Windows check, with the replacement of a real RTK-Codex 1.3.0 in Codex and
  Claude Code.

No real model has been measured with this version. The original adapter has no public license yet.
