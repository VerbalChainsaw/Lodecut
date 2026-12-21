# 1.2.1-rc.1: bounded terminal evidence

**State:** local Windows x64 **Core** release candidate based on `fea3b09`. The released/live version remains 1.2.0. Candidate executable SHA-256: `741377e87b7a338d968251cb4cce5bf7ac5412d503b36652cbb1931fee79e634`. Baseline executable: `a94ce74957989c95f14d3ce35983d0d6dbaaa872dde3b742132ad19b34bf38d0`. This work neither publishes nor authorizes a public Full redistribution.

## Use the smallest tool that meets the job

- Need all machine data? Keep the original pipeline, file redirect, or use `# raw`. If you know before running that you need a file, **native redirection and a local slice were cheapest** in this comparison.
- Expect a long structured terminal result but want to ask one question? Run e.g. `npm test # rtk-evidence`. If the output is complete recognizable CSV, TSV, XML, JSON or JSONL, eligible for the existing store, and at least 8 KiB (maximum 8 MiB), the explicit view shows a prefix, format, byte size, exact recall handle and recovery instructions. A case-sensitive `--find 'ID'` yields the first match plus up to 80 bytes each side, an absolute byte range and whether another occurrence exists. No guessed latest entry; no producer rerun. An ambiguity indicator is not an assertion that all matches agree. Full recovery is exact stdout, not a merge of stderr.
- Nonzero structured producers retain their complete body, front-loaded recovery hint and separate stderr. Bare supported native commands use the actual executable, not a text-transcoding PowerShell pipeline. Recognized external npm-style CLI shims in a node_modules installation use their actual PowerShell file. Unknown wrappers/functions follow their original call. Legacy compound/Tee/Select paths preserve the shell consumer's own stream semantics. The shell may map an unpropagated native exit to 1; the comparison control explicitly propagates `$LASTEXITCODE`.
- Small, malformed/unknown structured input, binary, denied store, disabled recall and synthetic sensitive matches are not given a structured view. Default eligible structured output is unchanged and may silently be retained under existing quotas. If the data is private, opt out **before** running: heuristics are not an exhaustive privacy detector. Huge output that cannot be stored is streamed as before; no fake handle is emitted. Raw mode by itself cannot recover a fact after the host clips it.
- Need a commit overview? Use native `git log --format='%H %s'`, then `git show -s --format=fuller <full-sha>` when you actually need details. We did not add a second Git query language, strip commit bodies by default, or revive the old lossy summary.

## What was measured

[Portable counts, status and exact-output checks](evidence/terminal-gold.json). All 67 observations matched producer exit status; **3,528 checked fact instances** were visible or recovered by independent decoding, with 0 decoder errors and 0 failed mandatory byte-exact checks. The original 21 stress-case names and ordering matched the historical set. All 33 stress facts survived, including the 16 that v1.1's visible view missed across seven cases. The controlled failing build was **18,058 to 3,820 output tokens**, exit 3, with its diagnostics visible. The old 26.9% headline was a separate 31-case mix, largely from incomplete Git output. These counts are from fresh execution, not a transplant of SOL's 3,543 facts; mutable Git/status workloads can differ.

Real installed hook plus actual Windows shell, using `npm test` for each of three formats, with a fresh random answer next to a known middle record. Output-token budgets were 2,048 (CSV) and 10,000 (XML and single-line JSON); these are **shell-tool budget units**, not o200k token counts. Each raw, old and default visible answer lost that record and lacked a usable handle. Each opt-in view kept the handle and recovered the new answer in one bounded query. Exact full retrieval and no rerun were verified separately.

| Task | Full raw request + output, before clipping | Visible raw incl. cap notice, no answer | RC view + one query, both requests and responses | Native preplanned file + one slice |
|---|---:|---:|---:|---:|
| CSV | 9,626 | 4,119 | 356 | 125 |
| XML | 15,029 | 14,661 | 325 | 109 |
| One-line JSON | 23,019 | 14,443 | 327 | 112 |

Independent fourth producer: a 34,308-byte TSV became a 448-byte view, then a 259-byte literal answer. Exact full recovery, ordinary stream parity and failing exit 7 checked independently. Windows byte, privacy, limits, machine consumers, nonzero and retention controls are in the receipt. Text redirection by a PowerShell script can normalize line endings; redirected and Tee bytes were compared to the identical *unwrapped redirection/Tee*, not to a pipe with different shell semantics.

All reported token counts use tiktoken o200k_base. The raw clipped totals independently replay the identical producer bytes through the same capped terminal and count its actual returned message (including notice). Command text and follow-up outputs count; common task prompt, transport framing, validation-only full reads and billing do not. This is **not** a measurement of unscripted agent uptake, cache billing, whole-session savings or end-to-end developer time. Real model sessions on 1.2.0 are documented [separately](RELEASE-1.2.0.md). When everything is requested the user pays the full payload, the view and another command; narrow recovery is the improvement.

For Git, a pinned 50-commit local history took 6,469 tokens for native fuller history; full hashes/subjects plus one verified exact fuller detail took 2,042 including both commands. In the RTK six-commit history the same comparison was 783 vs 390. Keep native Git.

## Reproduce locally

Build and test `scripts/build.ps1`, `go test ./src`, `node --test tests/adapter.test.cjs`. Package Core via `scripts/package.ps1`; pass the resulting Core ZIP to `scripts/smoke-core.ps1 -Zip <zip>`. The RC has a different filename/version from 1.2.0. Verify the ZIP SHA-256 sidecar. For an independent run:

1. Extract original 1.2.0 Core and RC into distinct directories. In an empty scratch root install each via its own `scripts/install.ps1 -CodexHome <root>/raw` and `... -CodexHome <root>/candidate2`. Do not aim at a live profile.
2. `python scripts/workload-audit/audit.py --candidate <root>/candidate2/skills/rtk-output/rtk-codex.exe --output <new-report-dir>` runs the 67 matrix. Preserve original fixtures and fixture-local pytest configuration.
3. `python scripts/workload-audit/terminal-evidence.py prepare <root>`. For each of csv/xml/json, run `terminal-evidence.py run <root> <case> <mode>`: raw, old, default, view, query, native-save, native-query. Each is a separate command; apply the actual shell response caps listed above. Check the random answer is absent before clipping recovery and present on one lookup; never reuse an old working directory. `terminal-evidence.py verify <root> <report.json>` independently compares full bytes, exit and producer counts.
4. `python scripts/workload-audit/terminal-controls.py <root> <new-report-dir>` exercises binary/status/privacy/machine edges and native Git overview. Full Git comparisons use the existing local audit repos; the application itself has no dependency on those repos.
5. Roll back in the disposable profile by running the original release installer there; restore RC using the extracted RC installer and uninstall normally. Never copy the scratch architecture-review binary. For any change in source, manifest or Go toolchain, recheck the reported candidate digest and rerun affected evidence.

The raw detailed reports live locally in ignored `outputs/reports/v1.2.1-rc.1/`: `gold-matrix/`, `capped-host.json`, `structured.json`, `scope-controls.json`, `native-git.json`, and `distribution.json`. Archive and SHA sidecar: `outputs/builds/RTK-Codex-v1.2.1-rc.1-core-win-x64.zip[.sha256]`. No persistent daemon, extra dependency, store or experimental PostToolUse hook.
