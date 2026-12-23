# Changes since 1.2.1

State of the branch `repeated-test-savings` on December 23, 2026. It starts at 2932e62, the public main after release 1.2.1. It is not released. The original handoff reported version 1.2.1; the separate release-prep branch now reports 1.3.0.

## What is new

| Part | What it does | Main source |
|---|---|---|
| Repeated tests, builds and linters | The second run of the same command shows only what changed, the failures, the totals and the exit status. The command always runs | `src/rerun.go`, `src/targeted.go` |
| First runs | Passing tests that differ only by name share one heading, repeated blocks are named once | `src/compact.go` |
| Any command | JSON as a table, searches by file, logs as patterns, an identical result as one note | `src/everyday.go`, `src/about.go` |
| Claude Code | A pipe behind plain test and build commands, so failing runs get shorter too, and a hook for other results | `src/claude.go`, `src/claude_view.go`, `src/view.ps1`, `src/claude_rules.go`, `src/claude_setup.go` |
| Gemini CLI, Qwen Code, Copilot CLI, OpenCode | One hook after the command, with their own installer | `src/agents.go`, `src/agent_setup.go`, `src/opencode.js` |
| Recall | Search over all kept outputs, closest lines by words, a note after compaction | `src/saved.go`, `src/fold.go` |
| Store | A second store in the temporary folder where Codex's sandbox blocks the usual one | `src/store.go`, `src/snapshot.go` |
| Safety | More kinds of secrets, a helper that a command left running goes on, one installation at a time | `src/secret.go`, `src/process*.go` |

[Features and limits](FEATURES.md) describe the behavior in detail.

## Results so far

| Check | Program | Result |
|---|---|---|
| 376 recorded test, build and lint runs, Claude Code form, o200k tokens | before the two fixes after test 4 | 267,095 to 111,871, 58% less, passing runs 67%, failing runs 52% |
| The same runs with context-mode 2.2.24 | | 217,055, 19% less |
| Windows test 3 on a Windows PC | before the scan's fixes | 129 passed, 0 failed |
| Codex 0.163 on Windows with a stand-in model | before the scan's fixes | 28 passed, 0 failed |
| Windows test 4 on a Windows PC, run twice | commit 9ecb2d2 | 162 passed, the same 3 failed; live Codex all passed |
| Windows test 5 on the same PC: those 3 again, and what the fixes touch | commit f890813, the current program | 11 passed, 0 failed |
| Codex 0.180 on Linux with a stand-in model | before the two fixes after test 4 | 26 passed, 0 failed |
| Named Go tests for each change, Linux | current | pass |

No real model has worked with this version yet. Gemini CLI, Qwen Code, Copilot CLI and OpenCode were checked with the real programs on Linux only, before the scan's fixes.

## The adversarial scan

Five independent agents tried to break RTK and reported about 30 problems. None hid the line of a failing test. Each was confirmed with a failing test before the fix. The tests are named `TestScan...`, `TestRerunPlaces`, `TestLastRunIsTheLastRun`, `TestHelperSurvives`, `TestClaudeHeldPipe`, `TestLongRerunIsQuick` and `TestSmallRerunCostsNothing`.

- Repeated runs: lines are compared by place, "same as before" is only said of the last run, and a failed test that stopped running is named.
- Logs: a rare exit or HTTP status is never part of a range. Tables, SQL, diffs, CSV and listings stay whole. Addresses and versions are not decimals.
- `recall --grep 'text$'` finds the end of a line.
- Secrets: many more names, forms and password options, in output and in command lines.
- Installers: a lock, no leftovers, and other tools' values in `hooks.json` stay as written. A file with comments is refused.
- Gemini and Qwen: a program's own line `Exit Code: 0` is not taken for the agent's.
- A comparison of 80,000 lines takes about a tenth of the time.

## Tried and dropped

- An MCP tool that runs commands for Claude Code. Claude Code checks such a tool by its name only, so rules for `npm test` would not apply.
- Replacing the whole command in Claude Code's hook. A deny rule for the command could then stop matching. The pipe keeps the command's text.
- Shortening details of a failure that showed before. It hid lines that mattered. Only empty lines, rulers and frames of a runtime or an installed package are hidden.
- Hiding numbered source lines in failures. It saved less than one percent and could hide a table of results.
- A notice on every first run that its output was kept. It cost more tokens than it was worth.
- Building for Cursor. Its hooks cannot replace what a shell command printed.
- Beating context-mode at one fact in a medium-sized file. RTK leaves source code and prose whole on purpose.

## Known limits

- Claude Code in PowerShell waits for a server that a test leaves running. RTK says so and does not pipe that command again.
- Secrets are recognized by a list of known shapes. Use `# raw` for private output.
- A test tool's exit status 5 stays 5, where `pwsh -Command` would turn it into 1.
- Copilot CLI and OpenCode do not number their calls. If one sends the same result twice, the second gets the note for a repeat.
- Qwen Code cannot replace the result of a failing command. Codex does not tell a hook the exit status.
- Uninstalling restores the content of a settings file, not its indentation.

## Found by Windows test 4

- Uninstalling or upgrading failed while the installed program still ran, for example as the helper of a server that a
  test left running. Windows does not delete or overwrite a running program. It is now renamed into the folder for
  temporary files, and the next installation deletes it. This holds for Codex, Claude Code and the four other agents.
- With two compile errors, fixing the first moved the second one up. RTK then took the second for a new error and did not
  say that one was gone. Fixed errors are now counted by their text.
- Two expectations were out of date, one in a Go test and one in the kit: names that count up are shown as one range,
  `case-{1..49}`. Nothing was lost.

## Small findings left as they are

| Finding | Why it stays |
|---|---|
| Exit status 5 of a test tool stays 5, where `pwsh -Command` gives 1 | It is the true status |
| Copilot CLI and OpenCode: an event that arrives twice gets the note for a repeat | They send no number for a call, so it cannot be told from a second call |
| An uninstall changes the indentation of a settings file | The content is the same |
| Claude Code in PowerShell waits for a server that a test leaves running | The shell itself waits. RTK says so and does not pipe that command again |
| A secret in an unknown form is kept | There is no complete list of forms |
| A line can be split when output passes 8 MiB | No byte is lost |
| A renamed old program stays in the temporary folder until the next installation | It may still run |
| The live Codex check leaves its scratch folder next to the test | It can be deleted by hand |

## Open

1. On hold by the Director's word on December 23: installing in his real Codex and Claude Code, and publishing, wait
   until this branch, Maxwell's corrections and the 1.3.0 package are one final source. Nothing of this branch is
   installed. His Codex still runs 1.2.1.
   The first attempt was refused before it changed anything, because the description line of the installed
   `skills/rtk-output/SKILL.md` was edited on December 23. That line is to be kept:
   `description: "Recover omitted exact terminal output or compressed log evidence with RTK handles; use lossless views for repetitive search, build and test logs. Applies to native Windows Codex with the installed RTK adapter."`
2. A release needs a new version number in `src/main.go`, `scripts/build.ps1`, `scripts/package.ps1` and `scripts/smoke-core.ps1`, updated release documents and a qualified hash.
3. `scripts/package.ps1` names the files of the Core package. This document is not in that list yet.
4. On the Director's PC, branch `fix/rtk-claude-test4-qualification` at 07fc323, in
   `Development\RTK-Codex-qualification-worktree`, holds Maxwell's own corrections of two of the test 4 failures. One
   file there is not committed. It has not been compared with this branch yet.
5. Not built: a Cursor adapter, and shorter first looks into source code and prose. A link with Lodestar waits for the
   Director's word.

## Test

`go test ./src -run 'NAME'` runs single tests. Without the optional engine from `scripts/prepare.ps1`, three tests cannot pass: `TestRecallIsolationAndRecovery`, `TestRecallRetentionProtectsFreshAndEvictsOld` and `TestRecallConcurrentAndCleanup`.
