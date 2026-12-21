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

## When to reach for it

Use RTK when you're investigating something messy: repeated scan results, verbose build and test logs, structured inventories, or gap checks where you can't predict which evidence you'll need next. If you already know the exact field or line you need, redirecting to a file and querying it directly is often cheaper. Keep raw output for machine consumers, and don't compact sensitive commands you don't want retained locally.

These are measured terminal request and response costs, not total session tokens, usage-limit savings, or a billing estimate. The narrower claim is the useful one: stop paying to reread the same bulky evidence during a long investigation, without throwing away the evidence itself.
