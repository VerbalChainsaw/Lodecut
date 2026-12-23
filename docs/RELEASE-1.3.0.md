# RTK-Codex 1.3.0

Version 1.3.0 expands the Windows-native terminal evidence adapter from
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
| Producer's matched 376-command corpus, Claude Code output form, o200k tokens | 267,095 to 113,057, 57.7% fewer output tokens, on the combined source with the Git Bash form | Recorded test/build/lint runs, not session billing or user productivity. |
| Context Mode 2.2.24 on the same recorded jobs | 217,055 tokens, about 19% fewer | It was better in selected targeted text/JSON queries; not a universal comparison. |
| The same runs, Windows PowerShell form, on the release program | 267,095 to 114,320, 57.2% fewer; 376 runs, 344 piped, zero recall mismatches | Same boundary. |
| Windows check of the release program | 11/11 checks and 30/30 Go tests of the changed parts passed; package smoke check passed | Includes upgrading and uninstalling while the old program runs. |

The release program has SHA-256
`733ebb594b7845576e85b07a09eb409da032a73d6541a9b8623ed29df90feafb`, built with
Go 1.27.5 by scripts/build.ps1. No real model has been measured with 1.3.0 yet.
Checks with a stand-in model establish integration, not real inference savings.

## Installation

Follow [install and upgrade](INSTALLATION-1.3.0.md). The previous release stays
available as [1.2.1](https://github.com/VerbalChainsaw/RTK-Codex/releases/tag/v1.2.1).

## Known limitations

- Credential detection is heuristic. Use `# raw` for sensitive commands and
  machine consumers. Recoverable outputs may contain private information.
- PowerShell can wait for a server left by a test; RTK warns and does not pipe
  that command again. Certain server-oriented commands are excluded.
- Codex hooks do not supply a reliable command exit code for every result;
  unsupported shell syntax stays unchanged. Qwen cannot replace a failing
  command's output. Cursor is passthrough.
- An installed SKILL.md that was edited stops an upgrade on purpose. See
  [an edited SKILL.md](INSTALLATION-1.3.0.md#an-edited-skillmd).
- Core is independent of the optional legacy engine. The original adapter has no
  public license yet, see [third-party terms](../THIRD_PARTY.md). Full is
  mixed-license and remains separate.
