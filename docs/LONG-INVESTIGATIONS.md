# When research gets messy, keep the evidence and cut the noise

Long investigations rarely produce one neat answer. You run a scan, read a wall of output, chase a gap, change something, and run the scan again. The twentieth result may be thousands of tokens long even though most of it hasn't changed. But the one line you need could be in the middle, where a terminal output cap cuts it out.

RTK-Codex is for that kind of work. It gives Codex a compact view of supported output, keeps the original locally, and prints a way to retrieve the exact missing lines. A repeated scan still runs: the opt-in repeat mode only references an earlier result after checking that the relevant output is unchanged. New failures keep their real exit status, and changed evidence remains retrievable. This is output compression, not a command cache.

## What we measured

| Workload | Native or raw tokens | RTK tokens | Reduction |
| --- | ---: | ---: | ---: |
| RC2: four repeated 80-row checks in fresh Codex sessions, including a change and a nonzero exit | 10,884 | 5,905 | 45.7% |
| RC2: eight native requests with the installed hook, including exact evidence retrieval | 15,727 | 9,332 | 40.7% |
| RC1: one long diagnostic build, initial view only | 18,058 | 3,820 | 78.8% |
| RC1: 31 comparable ordinary Git and build workloads | | | about 3.7% |

The first two rows count task-required recovery requests and responses. The build row measures the initial view, not the cost after retrieval. The RC2 fidelity matrix also matched all 67 exit statuses, preserved 3,548 checked fact instances, and passed 18 required byte-exact controls. See the [RC2 benchmark protocol and results](TERMINAL-SAVINGS-RC2.md), [installed-hook receipt](evidence/rc2-local-deployment.json), and [RC1 comparison](TERMINAL-EVIDENCE-RC.md).

## Tests, builds and linters (not yet released)

47 real commands in 9 languages were each recorded in 8 states: passing, passing again, one bug, the same bug again, a second bug, fixed, a compile error, and passing once more. The 376 recordings were then replayed in that order through both versions. Tokens are counted in o200k_base.

| Output | Tokens | Reduction |
| --- | ---: | ---: |
| Original | 284,348 | |
| 1.2.1 | 283,752 | 0.2% |
| This version | 105,323 | 63% |

First runs shrink by 33%, repeated passing runs by 81%, runs with a bug by about 60%, the same bug again by 66%, and compile errors by 54%.

| Example, all 8 states together | Original | This version | Reduction |
| --- | ---: | ---: | ---: |
| go test -v ./... | 13,749 | 1,514 | 89% |
| node --test | 29,521 | 4,941 | 83% |
| npx vitest run | 16,335 | 3,934 | 76% |
| pytest -v | 16,128 | 3,968 | 75% |
| cargo test | 10,338 | 3,200 | 69% |
| npm test (Jest) | 10,762 | 3,881 | 64% |
| npm run lint (ESLint) | 5,702 | 1,745 | 69% |
| mvn test | 9,396 | 3,539 | 62% |
| pytest | 6,841 | 3,127 | 54% |
| ruff check | 25,916 | 13,241 | 49% |
| dotnet test | 2,903 | 2,010 | 31% |
| make | 876 | 898 | -3% |

Short results cannot shrink. In Claude Code all runs together shrink by 59%: passing runs by 69% and failing runs by 52%. Before failing runs went through a pipe, all runs together shrank by 28%.

Limits: the project is made up, with 12 test files and 72 tests per language, and the tools ran on Linux. Results were counted in full, although an agent may clip very long ones. Current Jest and Vitest versions detect a coding agent and then print only totals for passing tests. They were recorded without that.

## Compared with context-mode

[context-mode](https://github.com/mksglu/context-mode) 2.2.24 stores large results in an index and gives the model the best matching parts. We ran both on the same results in December 2026, on Linux, and counted what reaches the model (o200k tokens). Both change with time, so repeat this before relying on it.

| Work | Plain | RTK | context-mode |
|---|---:|---:|---:|
| 376 test, build and lint runs | 267,095 | 110,521 (59% less) | 217,055 (19% less) |
| Of these, the failing runs | 161,913 | 77,950 (52% less) | 161,913 (unchanged) |
| Finding one fact in 10 larger results, all replies counted | 41,579 | 32,741, found 10 of 10 | 25,702, found 8 of 10 |
| Tool descriptions per session in Claude Code | | 0 | 2,081 |

RTK is better at repeated and failing test runs, at logs (the error is in the first reply, without a second call) and where the whole text is needed: reading a source file completely took 3,613 tokens with RTK and 3,973 with context-mode.

context-mode is better at finding one fact in a medium-sized text: 332 tokens against 1,904 for a part of a source file, 126 against 1,210 for a README, 386 against 2,825 for a JSON file. RTK leaves source code and prose whole on purpose, because a model that is about to edit a file needs all of it. RTK needed a second call, `recall --about`, for two of the ten facts. context-mode did not show two of them within three calls.

The jobs replay recorded results with fixed questions. They do not show how a model behaves with either tool over a long session.

## When to reach for it

Use RTK when you're investigating something messy: repeated scan results, verbose build and test logs, structured inventories, or gap checks where you can't predict which evidence you'll need next. If you already know the exact field or line you need, redirecting to a file and querying it directly is often cheaper. Keep raw output for machine consumers, and don't compact sensitive commands you don't want retained locally.

These are measured terminal request and response costs, not total session tokens, usage-limit savings, or a billing estimate. The narrower claim is the useful one: stop paying to reread the same bulky evidence during a long investigation, without throwing away the evidence itself.
