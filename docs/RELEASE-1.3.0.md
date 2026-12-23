# RTK-Codex 1.3.0 (release candidate, not published)

The 1.3.0 candidate expands the Windows-native terminal evidence adapter from
Codex to Claude Code and several additional coding agents. It is intended for
long, exploratory development sessions with repeated tests, builds, and logs.
Every producer still runs; RTK changes the presentation, not the command's
meaning. Exact original bytes remain available for eligible recoverable views.
There is no background service, account, or model call in the adapter.

## Changes and why

- Compact first passing test groups and compare subsequent runs in the same
  session, working directory and command. Keep changed diagnostics and totals;
  distinguish a prior passing run from the most recent run.
- Give repeated, structured or large terminal results bounded views and an exact
  recovery command; avoid unnecessary context for output that is already small.
- Add Claude Code integrations for PowerShell and Git Bash. Plain eligible
  test/build commands preserve their text and append an output pipe; other
  successful calls can be summarized by a post-tool hook.
- Optional agent installation for Gemini CLI, Qwen Code, Copilot CLI and OpenCode.
  These use post-command results where supported; see the host limits.
- Harden output retention, recognition of known credential shapes, interrupted
  command handling and installer ownership. An installer must not trample
  unrelated host settings.
- More useful recovery after compaction: list kept outputs and search the current
  project's history. RTK and Lodestar remain independent products.

See [the changes since 1.2.1](CHANGES-SINCE-1.2.1.md) and [feature contracts](FEATURES.md).

## Measured research and qualification

| Measurement | Observed result | Boundary |
| --- | --- | --- |
| Producer's matched 376-command corpus, Claude Code output form, o200k tokens | 267,095 to 111,871, approximately 58% fewer output tokens | Recorded test/build/lint runs, not session billing or user productivity. |
| Context Mode 2.2.24 on the same recorded jobs | 217,055 tokens, about 19% fewer | It was better in selected targeted text/JSON queries; not a universal comparison. |
| Maxwell's Windows PowerShell replay of the recovered Test 4 source with independent focused corrections | 267,095 to 114,149, 57.3% reduction; 376 runs, 344 pipe-path cases, zero recall mismatches | The exact Test 5 runtime is different; this is a separate local comparison, not the final package claim. |
| Independently rerun Test 5 | 11/11 checks passed; 30 changed-part Go tests passed | Binary-only Test 5 kit, not the final 1.3.0 build. Includes upgrading/uninstalling while the old executable is running. |

No real model has used the 1.3.0 candidate yet. Existing stand-in model checks
establish integration rather than real inference savings. Native Windows
qualification must be repeated against the exact final binary after Test 5 source
is available. The original Test 4 failure and independent alternative fixes
are preserved; do not merge program changes blindly or claim a new build
contains fixes before checking its exact revision.

## Installation

Follow [install and upgrade](INSTALLATION-1.3.0.md). The current publicly
published release remains [1.2.1](https://github.com/VerbalChainsaw/RTK-Codex/releases/tag/v1.2.1).
The release-prep archive is a rehearsal, not the published download.

## Known limitations

- Credential detection is heuristic. Use `# raw` for sensitive commands and
  machine consumers. Recoverable outputs may contain private information.
- PowerShell can wait for a server left by a test; RTK warns and does not pipe
  that command again. Certain server-oriented commands are excluded.
- Codex hooks do not supply a reliable command exit code for every result;
  unsupported shell syntax stays unchanged. Qwen cannot replace a failing
  command's output. Cursor is passthrough.
- A local Codex SKILL.md has changed since its original installation on the
  Director's system; resolve ownership and preserve local edits before upgrading.
- Core is independent of the optional legacy engine; the public adapter license
  decision must be made by the owner before release. Full is mixed-license
  and remains separate.
