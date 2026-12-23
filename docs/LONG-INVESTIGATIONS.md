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

## Repeated test runs (not yet released)

Six runs of one test command in a row: passing, passing again, one bug, the same bug again, fixed, passing again. Tokens for all six results together, counted in o200k_base:

| Command | Raw | 1.2.1 | With run comparison | Reduction from raw |
| --- | ---: | ---: | ---: | ---: |
| node --test | 87,540 | 89,109 | 16,051 | 82% |
| go test -v ./... | 54,160 | 54,788 | 9,708 | 82% |
| pytest -v | 36,336 | 36,690 | 6,932 | 81% |
| npx jest | 45,012 | 45,012 | 12,498 | 72% |
| go test ./... | 2,834 | 2,834 | 1,093 | 61% |
| npx vitest run | 23,626 | 23,626 | 8,240 | 65% |
| pytest | 3,180 | 3,180 | 1,365 | 57% |

The output came from the real test runners, on a made-up project of 40 test files with 320 tests, a quarter of which log a warning in the JavaScript suites. The first run costs about 70 tokens more, for the line that says its output was kept, so longer sequences save more and a single run saves nothing. Every failing run still showed the failing test and its values.

In Claude Code the same six `pytest -v` runs went from 28,750 to 11,040 tokens, 62% less, measured in Claude Code 2.1.356 with scripted model replies. Passing runs shrink as above. Failing runs do not, because Claude Code does not accept replacement output for them. It already cuts those to about 10,000 characters itself.

Limits: these ran on Linux with the Windows mutex replaced by a stub, and without the PowerShell wrapper. Results were counted in full, although Codex clips very long ones. Current Jest and Vitest versions detect Codex and print only totals for passing tests, so they leave little to save.

## When to reach for it

Use RTK when you're investigating something messy: repeated scan results, verbose build and test logs, structured inventories, or gap checks where you can't predict which evidence you'll need next. If you already know the exact field or line you need, redirecting to a file and querying it directly is often cheaper. Keep raw output for machine consumers, and don't compact sensitive commands you don't want retained locally.

These are measured terminal request and response costs, not total session tokens, usage-limit savings, or a billing estimate. The narrower claim is the useful one: stop paying to reread the same bulky evidence during a long investigation, without throwing away the evidence itself.
