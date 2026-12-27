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
- `run [--raw] [--] EXE ARG...` for an explicit native executable from any shell-capable client, including Hermes and other manual-only routes. Preserves stdin, distinct stdout/stderr, argument boundaries and producer exit; only complete profitable human stdout is folded, with exact retained recall. Structured/binary/private/failed/partial results stay raw. `--raw` inherits terminal streams directly, with no saved copy or savings credit. Use it for machine consumers, interactive programs and sensitive commands.
- `setup hosts --json` lists native CLI/profile discovery, capability mode and preview action, without exposing config paths or credentials.
- `doctor --host HOST` checks the selected local integration and returns failure if its configuration or executable receipt is absent or inconsistent; full `doctor` separately reports historical receipt coverage. Neither command establishes actual host loading.
- filter --table shows an explicitly requested ordered JSON array or NDJSON table with preserved field values and types.
- filter --outline gives an explicitly requested supported structured summary with exact row retrieval by --path, --test, --severity and --line.
- recall HASH --grep REGEX --context N (0–20), --from N --lines N or --full. Context is for native gzip entries. Legacy SQLite entries use the original RTK driver.
- recall --list, recall-dir, prune and version.

Automatic structured results stay byte-exact at the adapter boundary. The wrapper obtains formatted PowerShell text, so an independent direct native invocation can have LF where the wrapper has CRLF. Use a raw command when framing is part of the contract.

Explicit bare-command structured views support bounded literal `recall HASH --find TEXT` and independent native stdout/stderr transport.

## Explicit terminal modes

Verbose native Python unittest selects reversible separate stderr automatically when its exact format and cost gate qualify. A supported bare command may request the stderr view with `# lodecut-stderr`, complete reversible JSON/NDJSON pages with `# lodecut-pages`, or a session-scoped exact comparison with `# lodecut-repeat`. Every comparison reexecutes the producer. Exact recall and native machine bypass remain available.

## First runs of tests, builds and linters

- Passing tests that differ only by name are listed under one heading, such as `[6 passing, each as: tests/test_cart.py::NAME PASSED]`. Every name stays, and skipped tests are not listed as passing. A test that took a second or more keeps its own line with the time. Names that only count up are written once, as in `case {0..39} of the shop`. Suites of `node --test` in which everything passed are listed as the suite and its tests, without a mark and a time on each, and the eight totals go on one line.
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
- The last line says whether the result is the same as before, how many lines were hidden, how many of those mention warnings and how many earlier failure lines are gone. It says "same as before" only when nothing but times differs. When the run before was stopped or could not be recorded, it says that and names the older run it compared with.
- A line counts as unchanged only in the same place: after the same test or section and the same line before it. The same text under another test shows.
- Tests that passed last time and neither pass nor fail now are listed. So are tests that failed last time and did not report now.
- If the full output cannot be stored, or looks sensitive, the hidden lines are printed instead.

A complete copy of each result is kept for this. `recall --all` lists the copies. Results under about 200 tokens are not kept. `# raw` bypasses Lodecut for one command and does not keep a Lodecut copy. The calling agent still receives the terminal output. Inside Codex's sandbox, where a command can only write to the project and the temporary folder, the copies go to the temporary folder; `recall` looks in both places.

Commands that run some of the tests are covered too, for example `npm test -- src/cart.test.ts`, `npm run test:unit`, `npx jest src/cart.test.ts -t 'adds tax'`, `go test ./src -run TestLogin`, `pytest tests/test_cart.py::test_total`, `cargo test cart::adds_tax` and `dotnet test --filter 'Name~Cart'`. Every command is compared only with earlier runs of exactly the same command. An option that is not on the list in `src/targeted.go` leaves the command alone. Commands that mention words such as auth, token or json remain raw.

## Output while a command runs

Output is held back only briefly so that repeats can be folded. After 2 seconds without new output, or 10 seconds of steady output, everything so far is shown. A command that hangs or is stopped has therefore shown what it printed, except for the last few seconds of steady output.

A plain command returns normal and error output as one stream in the original order. The explicit modes `# lodecut-evidence`, `# lodecut-stderr`, `# lodecut-pages` and `# lodecut-repeat`, verbose unittest and search still keep the two apart. Two seconds after a command ends, output from processes it left running is no longer waited for, and the result says so. Those processes go on.

## Claude Code

`lodecut.exe claude install` adds hooks for the Bash and PowerShell tools. Folding, comparison, storage and recall are the same code as for Codex. There are two ways to a shorter result:

- A plain test, build or lint command gets a pipe: `npm test` runs as `set -o pipefail; npm test 2>&1 | '.../lodecut.exe' claude-view KEY RUN` in Bash and as `npm test 2>&1 | .../view.ps1 KEY RUN` in PowerShell. This also shortens failing runs, which a hook cannot do afterwards. The exit status is the command's own.
- Searches, `git log` and commands after `cd FOLDER &&` are shortened after they succeeded. Their failing runs arrive in full. The local compound-result successor also supports a bounded, recoverable PostToolUse excerpt of long completed human inspection text, with explicit omitted line ranges; see [measured evidence and limits](https://github.com/VerbalChainsaw/Lodecut/blob/v1.6.1/docs/evidence/claude-compound-results.md).

Permission rules: Claude Code checks each part of a line on its own, so rules for `npm test` decide as they did before. Lodecut never returns a permission decision. The installer adds allow rules for Lodecut's own parts only: `set -o pipefail`, `claude-view`, `view.ps1` and `recall`. A command stays as it is where the pipe could change a decision:

- A deny or ask rule in a settings file matches the command or the added parts, or a settings file cannot be read.
- The line already has `cd FOLDER &&` or `2>&1`, because a rule can name such a line as a whole.
- PowerShell in any mode other than auto and bypass, or with an allow rule for exactly this command. Such a rule does not cover the command once `2>&1` follows it.

An MCP tool that runs commands would not do: Claude Code checks such a tool by its name, and the server cannot see rules given on the command line.

Limits:

- A test that leaves a server running keeps the pipe open. In Bash, Lodecut notices that the command itself has ended, finishes a few seconds later and lets the server run. In PowerShell the shell itself waits for the pipe, so Lodecut says so and does not pipe that command again. `dotnet`, `gradle` and `msbuild` never get the pipe, because they leave build servers.
- In PowerShell the folder of the installation must have no spaces, and lines from stderr can move a little relative to stdout.
- Cursor and Grok Build load Claude Code's hooks by themselves. Lodecut does not change commands there.
- `cd FOLDER && COMMAND` and a trailing `2>&1` are understood. Commands with a pipe, `;` or `||` are never rewritten; their aggregate exit is not learned as a test status. A complete successful human terminal result may receive a recoverable view after it has finished; machine/private/source/diff data, native clipped previews and uncertain results remain raw. Claude host-owned persisted paths are not reopened or replaced; they are counted as unknown, and native retrieval remains the host's responsibility. Exact Lodecut recall is never compressed a second time.

## Any command

After a command has ended, its result is shortened by what it contains, not by the command's name. This applies in every supported agent. In Codex it covers the commands that Lodecut did not wrap before they ran.

| Result | What the model gets |
|---|---|
| JSON or one JSON object per line | The same values in a shorter layout. Objects with the same fields become rows, and a field with one value in every row is named once |
| Search results | Each file name once, with its lines below |
| A log: most lines have a time or a level | One line per pattern with its count and ranges. Lines that fit no pattern, problems and the last two lines are shown with their number. An exit status, an HTTP status or a number after a word like `code` or `failed` is never summed up into a range, and neither is a number that is the same in nearly every line |
| Exactly the result this command printed up to 30 minutes ago | One note. Whoever runs the command once more gets the text. The memory of what was shown ends when the conversation is compacted. Not used for subagents or Gemini CLI |
| Too large for the agent, which would show a preview | A log view, an outline of the JSON, or the first and last lines with the ones that mention a problem and the matches per file |
| Source code, SQL, diffs, tables, CSV, directory listings and all other text | Unchanged |

A result is left alone when it is under 2,000 characters, when the shorter form saves less than 15%, when the command already picks lines (`grep`, `jq`, `awk` and similar, for logs), after `# raw`, and when the command or the result looks like it holds a secret: a password, key or token by its name, by its form or in an address, or a password typed in a command. This is a list of known shapes, so it cannot find every secret.

`recall ID --about "WORDS"` finds the lines closest to a few words, for when the exact text is not known. Rare words count more than common ones, `checkoutError` also matches `checkout error`, and simple endings are ignored.

## Agents

| Agent | Tests, builds, linters | Other commands and boundaries |
|---|---|---|
| Codex (Linux x64 / native WSL) | Passing and failing simple literal runs | Bash native wrapper; compound, quoted and unsupported syntax remains host-controlled. |
| Claude Code (Linux x64 / native WSL) | Passing and failing supported Bash runs | Separate profile and Bash adapter; optional host hooks are not live-qualified on Linux. |
| Codex (Windows) | Passing and failing runs | Native Windows command adapter. Unknown syntax remains raw. |
| Claude Code (PowerShell or Git Bash) | Passing and failing supported runs | Post-command views for eligible successful commands; shell rules still decide whether piping is allowed. |
| Gemini CLI | Observe-only | Native deny changes successful shell execution to a failure; preserve native output and status. |
| Qwen Code | Passing runs; a hook cannot replace a failing result | Eligible successful commands. |
| GitHub Copilot CLI | Eligible post-command view (contract/fixture) | Native current CLI detected; fresh offline native session was not qualified. Modern VS Code Copilot shares the hook contract; no native VS Code session was verified. |
| OpenCode | Eligible post-command view (contract/fixture) | Native host executable not present in latest verification. |
| Pi | Successful complete Bash or supported PowerShell results | Native Pi loader and real Bash producer qualified on Windows and WSL; failing, truncated or nested programmatic results remain raw. |
| Oh My Pi | Successful complete Bash results | Extension verified with a shaped event and a real shell producer; actual OMP host not yet verified. |
| DeepSeek Harness (DSH) | Completed native foreground successful stdout-only Bash/PowerShell via explicit overlay | Actual Windows native loader and PowerShell producer qualified. Canonical value/status unchanged; existing Workbench activation blocks Lodecut. No automatic profile mutation. |
| Hermes Agent | No qualified automatic Lodecut replacement | Generic automatic replay did not save net tokens; manual CLI only. |
| Kiro / ZCode | No safe automatic output replacement | Explicit manual CLI use only; observational hooks cannot replace output without changing native permission semantics. |
| Cursor / Grok Build | No independent rewriting route | Unsupported as separate Lodecut adapters. |

These are host adapter capabilities, not a claim that every model, host version or command produces savings. Check [installation](INSTALLATION.md) for each adapter and [measurement scope](EVIDENCE.md) for the output-token comparison.

## Local diagnostics and accounting

`doctor` reports local native profile/storage, registration markers, native PATH/profile distinction, installed hash receipt and bounded log status, without editing or triggering a model. `savings` groups measured adapter-boundary bytes per app and hashed project, including measured recall output/argument bytes. Tokens are approximate bytes/4, not model-token counts or billing. `savings --project` selects the current project. Unknown streams are not treated as zero. Changed result counts include reductions and expansions, with the actual signed byte delta retained. [Accounting details and limitations](evidence/portable-metrics.md).

## Search and the note after compaction

- `recall --all` lists the kept outputs of the current folder with their command, age, exit status and size. `recall --all --grep REGEX [--context N]` and `--find TEXT` search them, the newest first, and show a repeated line once.
- Candidate `recall --all --about "WORDS"` ranks lexical matches across retained output of the current project and returns exact recall IDs and line numbers; no new index or model.
- `recall-everywhere` does the same for all folders. It is a separate command, so that an allow rule for `recall` does not open the outputs of other projects.
- After a compaction, a SessionStart hook in Codex and Claude Code names up to 8 outputs of this session and how to read them. Nothing is added when there is nothing to name.
- Labels are kept in `entries/saved-outputs-v1.json`. A command that looks like it holds a secret is not written there.

## Search and hook observation

Literal `rg -n` or `rg --line-number` with safe flags can use ordered, reversible file-path groups. The native codec verifies its reconstruction and retained exact original before showing a profitable view. The qualified 1.6.0 implementation can factor one literal shared directory and optional filename once: in an `@LDC-RG-2` view join `@LDC-ROOT` + each `@F` part + optional `@LDC-TAIL` for the exact path, then read the original line-numbered rows beneath it. More detail in the [paired qualification](https://github.com/VerbalChainsaw/Lodecut/blob/v1.6.0/docs/evidence/successor-20261223.md). Native heading, machine outputs, compound commands, failed searches and unprofitable or already-previewed results retain their original presentation. The local observer separately records coarse hook decisions and supported terminal stream-byte counts. See [local usage accounting](https://github.com/VerbalChainsaw/Lodecut/tree/main/scripts/usage-monitor).

## In-client savings notices

Each installed adapter has a local display mode: `lodecut display on` prints a short native user-only notice when a measured output shrinks; `lodecut display all` also shows unchanged or unmeasured results; `lodecut display off` silences notices; `lodecut display status` reports the selection. Run the installed executable for the intended profile, not an unrelated build. The default is off; mode only changes the local adapter state, not host permissions, prompts or model settings. The synchronous hook's `systemMessage` is separate from model-visible tool output and does not add `additionalContext`. Savings are per result, before retrieval; use `lodecut savings` for measured cumulative net savings and unknown coverage. Native terminal/SDK transport is verified; the Desktop Code engine is shared but the GUI shell has no documented arbitrary status panel API. No claim that a permanent third-party toolbar exists. The optional local dashboard remains useful for totals.

## Visual budget helpers

`lodecut vision info IMAGE` estimates Claude high-resolution vision tokens from dimensions. `vision preview IMAGE NEW.png [max-edge]` creates an explicitly lossy antialiased overview at 1280 px by default; `vision crop IMAGE NEW.png X Y WIDTH HEIGHT` creates an unscaled detail crop in original coordinates. PNG/JPEG input, PNG output, no overwrite, original unchanged; no provider calls. Neither mode silently modifies a Read/MCP image or claims visual/billing savings. Use the optional [lodecut-vision skill](https://github.com/VerbalChainsaw/Lodecut/blob/v1.6.1/skills/lodecut-vision/SKILL.md) for deliberate preview-first visual QA, expanding to full detail when necessary. Native Windows and native WSL checks cover dimensions, transparent crop pixels, source preservation and overwrite refusal.

Pi 1.10 native interactive footer shows the last finalized shell result's gross output-byte reduction from the text reaching this adapter to the native end event, not the session aggregate or billing. A candidate alone cannot earn savings; if another extension restores the original, savings are zero, and an unmatched final result is unmeasured. Existing display on/all/off controls it and headless sessions emit no user-only footer. [Native final-result chain proof](https://github.com/VerbalChainsaw/Lodecut/blob/v1.6.1/docs/evidence/pi-final-recipient-20261224.md).


### Development successor: budgeted images and exact changed regions

`vision budget IMAGE NEW.png TOKENS [standard|high]` fits a requested patch budget, and `vision diff BEFORE AFTER [NEW.png [padding]]` compares separate preserved images locally. It reports byte identity or decoded-pixel equality, exact changed bounds, and optionally creates an exact current-image crop or compact changed-tile atlas with the source coordinate map. No output on identical images or unprofitable whole-screen changes. See [candidate scope and evidence](evidence/vision-retrieval-dev1.md); public 1.6.2 has info, preview and crop only. Do not interpret atlas coordinates as source coordinates, or suppress an image when its visual reference is no longer available. Match-centered retrieval in this candidate exposes the relevant original bytes instead of clipping off a match near the end of a long line; unavailable/partial searches say so.
## Dev.2 focus and opportunity map (candidate)

`run --focus --find TEXT [--find TEXT | --grep REGEX ...] [--context N] -- EXE ARGS...` explicitly selects original matching stdout lines and bounded neighbors from a complete successful producer; complete original is exactly retained before the smaller view can appear. Multiple selectors OR; unprofitable/structured/failure/private/incomplete cases stay raw. Preserve the native producer exit, stdin and separate stderr. Direct narrow source queries can be cheaper for known facts. `savings --opportunities` derives measured unchanged/unknown reason buckets from existing accepted receipts with no additional storage. [Actual native and local model proof](evidence/focus-accuracy-dev2.md).

## Dev.3 interleaved exact evidence and storage visibility

A repeated long line is defined once in a verified stdout view. Bare @L references stand for one occurrence of that full line at the corresponding original position. All unique original lines remain visible. Run `storage` or `storage --verify` for per-store counts, expiry, unsafe entries and native hash verification; `savings --opportunities` separates actual compound raw reasons. No automatic raw suppression for failed or protected material.

## Dev.4 portable exact human views

Run --search for complete human search rows; run --pages for successful JSON array/NDJSON inspection. These are explicit human-facing views, not machine data replacements. Follow printed continuation/exact recall; unsupported and failed results remain raw. Opportunity map distinguishes explicit search/pages raw/reduced results.
## Dev.5 selective structured preview

`run --pages-preview -- EXECUTABLE ARGS...` is an explicit first-page view for sparse human inspection, retaining exact original and subsequent pages. Ordinary --pages preserves its exhaustive cost gate; default machine and failed outputs remain raw. The savings map separates this presentation. [Evidence](evidence/retrieval-curve-dev5.md).
