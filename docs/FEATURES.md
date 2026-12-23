# Command coverage

The native hook accepts complete commands in a restricted literal PowerShell grammar. Unknown syntax stays raw.

| Request | Behavior |
|---|---|
| git log or git log -20 | Full metadata, subject and body in order. Repeated author lines may use an exact dictionary; local recall restores original bytes |
| git status and manual git diff | Exact original Git output and status |
| npm test, npm run build, node --test, python -m pytest, go test ./..., cargo test, ninja | Execute once, preserve status, fold exact repeats and verified ordered progress templates when profitable |
| node --test "space name.cjs" | Literal quoted relative path |
| npm run build && npm test | Original PowerShell short-circuit behavior |
| npm test 2>&1 | Same as npm test, since both streams are read in order anyway |
| node --test 2>&1 followed by a pipe to Tee-Object -FilePath full.txt | File receives original pipeline data. The terminal result alone can compact |
| cargo build 2>&1 followed by a pipe to Select-Object -Last 250 | Apply the original consumer first, then filter its terminal result |
| Complex or machine-consumed pipelines, unknown flags, source reads, shell expansions | Leave unchanged |

The grammar also recognizes selected pnpm, yarn, bun, unittest, dotnet, Maven, Gradle, TypeScript, ESLint, Vitest run, Jest, Ruff, CMake, Make and MSBuild commands, and Mocha, Playwright, CTest, RSpec, PHPUnit, mypy and Pyright. Append # raw to bypass.

## Native commands

- filter for explicitly captured terminal text; filter --automatic includes large-output recovery assistance and is the automatic wrapper entry point.
- run EXE ARG for a noninteractive native executable with separate arguments.
- filter --table shows an explicitly requested ordered JSON array or NDJSON table with preserved field values and types.
- filter --outline gives an explicitly requested supported structured summary with exact row retrieval by --path, --test, --severity and --line.
- recall HASH --grep REGEX --context N (0–20), --from N --lines N or --full. Context is for native gzip entries. Legacy SQLite entries use the original RTK driver.
- recall --list, recall-dir, prune and version.

Automatic structured results stay byte-exact at the adapter boundary. The wrapper obtains formatted PowerShell text, so an independent direct native invocation can have LF where the wrapper has CRLF. Use a raw command when framing is part of the contract.

Local RC 1.2.1 adds an explicit bare-command structured terminal view, bounded literal `recall HASH --find TEXT`, and independent native stdout/stderr transport. See [the contract and measurements](TERMINAL-EVIDENCE-RC.md).

## RC2 human-terminal modes

Verbose native Python unittest selects reversible separate stderr automatically when its exact format and cost gate qualify. A supported bare command may request the stderr view with `# rtk-stderr`, complete reversible JSON/NDJSON pages with `# rtk-pages`, or a session-scoped exact comparison with `# rtk-repeat`. Every comparison reexecutes the producer. Existing exact recall and native machine bypass remain available. See [the measured contract](TERMINAL-SAVINGS-RC2.md).

## First runs of tests, builds and linters

- Passing tests that differ only by name are listed under one heading, such as `[6 passing, each as: tests/test_cart.py::NAME PASSED]`. Every name stays, and skipped tests are not listed as passing. A test that took a second or more keeps its own line with the time.
- Lines that only announce a passing test, or give details of one, are left out (`=== RUN`, `# Subtest`, TAP duration blocks). A test that was announced but did not report a pass there keeps its line.
- A block that already appeared above, word for word, becomes `[same 31 lines as above, from: ...]`. A broken import, for example, makes some runners print the same page of help once per test file.
- Color codes are removed.

The printed recall command returns the exact original.

## Repeated runs

A bare test, build, lint or type-check command is compared with earlier runs of the same command, executable, folder and session. The comparison is not a command cache: the command runs every time.

- A passing-test line is hidden if the last recorded run or the last passing run printed it. Durations and order are ignored.
- Any other line is hidden if the last passing run printed it, at least as many times. For builds and linters, lines that mention an error are never hidden this way.
- When a failure repeats, only empty lines, rulers and stack frames of a runtime or an installed package may be hidden, and the first frame of a stack stays. Everything else about the failure shows again.
- Failure lines, totals and new lines are always shown, as soon as they are printed. The view does not rely on the earlier output still being in context.
- The last line says whether the result is the same as before, how many lines were hidden, how many of those mention warnings and how many earlier failure lines are gone. It says "same as before" only when nothing but times differs.
- Tests that passed last time and neither pass nor fail now are listed.
- If the full output cannot be stored, or looks sensitive, the hidden lines are printed instead.

A result that is kept for comparison without being shortened ends with `[RTK rerun: output kept for comparison]`. Results under about 200 tokens are not kept. `# raw` bypasses one command and keeps nothing.

Commands that run some of the tests are covered too, for example `npm test -- src/cart.test.ts`, `npm run test:unit`, `npx jest src/cart.test.ts -t 'adds tax'`, `go test ./src -run TestLogin`, `pytest tests/test_cart.py::test_total`, `cargo test cart::adds_tax` and `dotnet test --filter 'Name~Cart'`. Every command is compared only with earlier runs of exactly the same command. An option that is not on the list in `src/targeted.go` leaves the command alone. Commands that mention words such as auth, token or json are skipped, as before.

## Output while a command runs

Output is held back only briefly so that repeats can be folded. After 2 seconds without new output, or 10 seconds of steady output, everything so far is shown. A command that hangs or is stopped has therefore shown what it printed, except for the last few seconds of steady output.

A plain command returns normal and error output as one stream in the original order. The explicit modes `# rtk-evidence`, `# rtk-stderr`, `# rtk-pages` and `# rtk-repeat`, verbose unittest and search still keep the two apart. Two seconds after a command ends, output from processes it left running is no longer waited for, and the result says so.

## Claude Code

`rtk-codex.exe claude install` adds a PostToolUse hook for the Bash and PowerShell tools. Folding, comparison, storage and recall are the same code as for Codex. The hook sees the output only after the command succeeded, so it never changes a command, a permission decision or a timeout.

- Failing commands are not shortened, because Claude Code accepts replacement output only for successful ones.
- Results over 30,000 characters are left alone, because Claude Code already replaces them with a preview and a file.
- `cd FOLDER && COMMAND` and a trailing `2>&1` are understood. Commands with a pipe, `;` or `||` are left alone, since their exit status may not be that of the tests.


## 1.2.1 automatic search and hook observation

Literal `rg -n` or `rg --line-number` with safe flags can use ordered, reversible file-path groups. The native codec verifies its reconstruction and retained exact original before showing a profitable view. Native heading, machine outputs, compound commands, failed searches and unprofitable or already-previewed results retain their original presentation. The local observer separately records coarse hook decisions and supported terminal stream-byte counts. See [the release contract](TERMINAL-1.2.1.md).
