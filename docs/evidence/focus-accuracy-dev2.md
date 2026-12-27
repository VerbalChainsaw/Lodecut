# 1.6.3-dev.2: measured focus, complete answers and opportunity accounting

## Design decision

The existing automatic filters deliberately retain long diverse human output when exact framing is not profitably reducible, and structured or failed output cannot safely be replaced. For explicitly stated investigations, a query-aware selection is a different mechanism. Considered (1) direct rg/grep: cheapest for known facts and repeatable inexpensive producer, but does not retain the completed entire original for unforeseen follow-up; (2) explicit focus taking advantage of the current bounded native runner and exact recall: one producer, all selected exact lines with explicit scope and valid recovery; (3) automatic whole-output summarization or proxy: potentially broader coverage but would hide unrequested relevant context, risk source/permission and failure semantics, and require a separate inference/traffic layer. Chosen option 2, preserving raw output when focus is not appropriate. No new daemon or paid inference. Direct narrow query remains the right alternative when it can answer everything without a second producer or recovery.

## Actual Windows and native WSL path checks

Two OR selector types (literal and regex), optional exact neighboring lines, no surprise cap of matches; output is smaller by an existing conservative token estimate before the original can be retained. The bounded native process runner continues to pass stdin, separated stderr and producer status. Prior visible progress can remain as an exact prefix; incomplete, private, machine JSON, failed and all-match/unprofitable output retain original bytes. Invalid regular expression refuses before starting producer. No-match result states no matches and retains exactly the complete eligible original.

| Workload | Raw output, o200k_base tokens | Focus initial | Later exact narrow recovery | Raw command args | Focus + later args | Required exact facts |
|---|---:|---:|---:|---:|---:|---:|
| 240 distinct investigation log records, actual Python producer | 7,044 | 199 | 28 | 51 | 77+33 | 4/4 |
| Real Lodecut Git history, actual Git producer, 110 commits | 1,934 | 171 | 23 | 16 | 47+36 | 4/4 |

Total output plus approximate command-argument token proxy: investigation 7,095 vs 337 (95.25% lower); Git 1,950 vs 277 (85.79% lower). Full exact recall was checked separately and is not charged to the narrow-retrieval task. Direct known-fact-only output was 89 and 56 tokens respectively, cheaper than Focus if direct queries are all that is required; Focus keeps the complete producer result available for later unpredictable facts without executing it again. The native WSL proof used 22,792 original bytes -> 591 focused, plus 94 narrow retrieval bytes, 4/4 required facts and byte-identical full recovery. No Linux tokenizer installed, so byte counts only there.

Actual Windows compound PowerShell shell command (unique log plus real repository Git history): 31,001 original stdout bytes -> 514 focused, 8,978 -> 154 o200k_base tokens, both requested facts exact and full original retrieved byte-for-byte. This is explicit focusing of a real compound execution, not automatic substitution of arbitrary compound host outputs.

## Actual local-model accuracy, not a simulated answer

Ran the already installed local Qwen2.5 3B using Ollama, temperature 0, seed 42, 16K context, JSON exact-answer requirement. Identical system and task prompts; baseline gets the original stdout; Focus gets the returned selected evidence and a later exact retrieval result. Two turns each, with initial and follow-up gold answers defined independently of model generation. Model receives the actual native evidence text; provider-equivalent tool-envelope/argument tokens are accounted separately in the proxy table above. No paid API, no external calls, no persistent model load afterward (local model inventory empty). The actual **local prompt-evaluation tokens** are summed across both turns (including resending earlier context). These are not billing figures.

| Task | Raw input tokens | Focus input tokens | Raw output tokens | Focus output tokens | Raw exact facts | Focus exact facts |
|---|---:|---:|---:|---:|---:|---:|
| Investigation (three latency facts plus later fourth) | 18,642 | 771 | 49 | 49 | 4/4 | 4/4 |
| Real Git history (three exact commit subjects plus later fourth) | 4,639 | 722 | 106 | 110 | 3/4 | 4/4 |
| Total | 23,281 | 1,493 | 155 | 159 | 7/8 | 8/8 |

93.59% fewer evaluated input tokens and 92.95% fewer total evaluated input+output tokens. In the Git follow-up the baseline small model gave a nearby commit's subject for the requested hash; focused exact retrieval supplied the correct subject and the model answered it exactly. This is a real matched accuracy/cost result on two tasks for one local model, not statistical proof across all workloads/providers. Do not treat direct selector-based evidence as semantic summarization. Unknown questions still require retrieval or original output.

## Opportunity discovery

The new report uses the same existing validated and deduplicated ledger, not a separate data store. Checked against the ordinary savings totals: completed/unknown counts and original/view bytes agree exactly on actual compound, failed, raw and recovered result controls. Grouping categories expose the largest measured unchanged-byte regions and unknown counts while keeping private/failed/raw-optout distinct, and known retrieval bytes separate. A local historical aggregate identified compound output as the largest measured unchanged category; specific private user activity volumes are not included in this public source report. This tells us where to investigate, **not that every unchanged byte is safely compressible**, especially across mixed historical releases and host-clipped/unknown receipt coverage. Next: qualify the subset of ordinary completed compound output suitable for explicit Focus and exact native views, without intercepting unsupported host schemas or silently eliding failures and machine data.

Actual focused existing Go filter/terminal/recall/ledger checks, go vet, Windows/native WSL scenario proof; no new CI or paid provider calls. Candidate source only; stable 1.6.2 native automatic hooks preserved.

Optional explicit development helper installed side-by-side on Windows and native WSL, with opt-in Focus skills for Windows Claude/Codex and native WSL Codex. Existing vision skill points to the same final candidate. Installed helper digest and actual focus/recall verified. Unmodified stable managed native adapters remain 1.6.2. Skills may require new sessions; no live authenticated host activation inferred.
