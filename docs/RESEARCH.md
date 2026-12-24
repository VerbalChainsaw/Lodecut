# Lodecut research: less terminal text, recoverable evidence

## Research question

Can deterministic views keep useful terminal evidence available without asking the coding model to read the same long output again? Lodecut targets the investigative loop: run a build, inspect failures, change code, run it again, discover which earlier detail matters, and recover that detail. The output of each real producer still matters. The adapter is not a general conversation compressor, project memory system, or replacement for a model.

## Mechanism and why it helps

1. The host adapter recognizes supported commands or completed eligible results. Small, private-looking, machine-directed, unsupported and unprofitable results can remain raw.
2. The Core runs eligible producers through a native wrapper, or receives completed output from the host. It preserves the available exit status and distinctive diagnostics. The original command executes on every run; a repeated view is not a cached execution.
3. Deterministic layouts fold repeated lines, group related search rows, or present supported structured views. Repeated tests can show changes instead of another wall of passing records. The algorithms work best when repetition is high and information density is low.
4. A stored eligible original has a recovery reference. The adapter verifies the recoverable original before substituting supported views; exact recall and selected line, regex or text queries provide a path back to details. The original can expire according to retention settings, so this is not a permanent backup.
5. Session compaction can surface a short list of earlier retained outputs. Core stores evidence locally and needs no remote model, proxy, separate server or upstream engine. Lodestar is independent project memory.

This is deterministic evidence selection, not semantic equivalence guaranteed for arbitrary output. No claim is made that every detail must remain visible in a shortened view. The value proposition is a useful initial view plus a way to inspect what the view omits.

## Evidence: separate denominators and editions

| Measurement | Baseline | Presented output | Reduction | Scope |
| --- | ---: | ---: | ---: | --- |
| 1.4.0 (producer-reported) | 267,095 tokens | 112,341 tokens | 57.9% | Historical Linux-hosted overlay replay; exact executable unavailable |
| 1.4.0 (independent overlay reconstruction) | 267,095 tokens | 113,567 tokens | 57.48% | Same recovered 376 recordings; Bash/clipping/o200k_base, 170 exact recall handles, no mismatches |
| 1.3.0 | 267,095 tokens | 113,057 tokens | 57.7% | Same reported Git Bash replay form |
| 1.3.0 | 267,095 tokens | 114,320 tokens | 57.2% | Separate Windows PowerShell replay; 344 piped runs |
| Context Mode 2.2.24 | 267,095 tokens | 217,055 tokens | 18.7% | Reported comparison on the recorded jobs, not a head-to-head model session |
| 1.2.1 | 24,128 tokens | 14,579 tokens | 39.6% | Earlier native terminal evidence workload, including measured retrieval cost |

The recorded corpus covers 47 commands across nine language ecosystems and eight states in synthetic projects using real runners; token counts use o200k_base. The 1.4.0 producer replay reports zero recall mismatches; the independently reconstructed overlay also verifies every returned handle. The Windows 1.3.0 replay also reports zero recall mismatches. These are version-specific measurements, not a prediction of every workload, not complete session tokens, not billing reductions and not real-model task completion. The original 376-recording dataset was recovered from the previously supplied benchmark handoff and is not currently in the public repository; the released reports and scripts allow inspection of methods, but an exact external rerun requires that dataset.

The earlier 1.2.1 native qualification reports 67/67 matching exits, 3,577/3,577 required facts, 18/18 byte-exact controls and no decoder errors. With 52,972 fresh work tokens and a counterfactual 9,549 additional terminal tokens, the inferred whole-work reduction is 15.27% (cache-inclusive approximately 1.92%); this is counterfactual accounting, not a randomized causal experiment. One deliberately narrow native query took 67 tokens where a broad Lodecut view took 4,225. If the question is known, ask the narrow question.

Primary records: [1.4.0](https://github.com/VerbalChainsaw/Lodecut/blob/v1.4.0/docs/RELEASE-1.4.0.md), [1.3.0](https://github.com/VerbalChainsaw/Lodecut/blob/v1.4.0/docs/RELEASE-1.3.0.md), [1.2.1](https://github.com/VerbalChainsaw/Lodecut/blob/v1.4.0/docs/TERMINAL-1.2.1.md), [long investigations](https://github.com/VerbalChainsaw/Lodecut/blob/v1.4.0/docs/LONG-INVESTIGATIONS.md), [historical industry comparison](https://github.com/VerbalChainsaw/Lodecut/blob/v1.4.0/docs/evidence/industry-comparison-20261223.md).

## How to examine the claims yourself

Download the checksum-verified Core package for your platform. Install in a disposable agent profile using the [installation guide](https://github.com/VerbalChainsaw/Lodecut/blob/main/docs/INSTALLATION.md). Run a noisy real test command twice in the same folder and session; change one test or make it fail. Compare original output, visible view, exit status, unique error and represented records. Use the printed recall ID to retrieve the original and compare bytes against the saved stream where the host supports exact capture. Check raw bypass and the unmodified machine-directed path. Count original, presented and subsequently retrieved text with the same tokenizer; include all retrieval text. An unchanged repeat must execute the producer again. The repository includes [public synthetic corpus utilities](https://github.com/VerbalChainsaw/Lodecut/blob/main/scripts/create-demo-corpus.py) and [workload audits](https://github.com/VerbalChainsaw/Lodecut/tree/main/scripts/workload-audit), separate from the unavailable original recorded dataset.

A stronger competitive study would run matched, long investigative tasks under stock Codex, Lodecut, upstream RTK, Context Mode and Headroom, controlling model, workload, budget, cache and environment. Measure completion correctness, missing evidence, repeated calls, fresh and cached tokens, recovery overhead and wall time. Do not infer complete-task savings from byte-reduction microbenchmarks.

## Competitive fit

| Tool | Best fit | Distinct trade-off |
| --- | --- | --- |
| Lodecut Core | Repeated terminal-heavy engineering, debugging and exploratory coding | Local deterministic views; exact eligible recall; narrow native command coverage and host-specific behavior |
| [Context Mode](https://github.com/mksglu/context-mode) | Broad tool-output retrieval, searchable sandbox/index and context management across agents | Wider retrieval and indexing surface; its [engine benchmark](https://contextmode.ai/docs/engine/benchmarks) reports vendor microbenchmarks on different selected output sizes, not comparable to the table above |
| [Headroom](https://github.com/headroomlabs-ai/headroom) | Compression across broader LLM application, proxy and MCP surfaces | Type-aware compression and original recovery; no matched task-quality comparison established here |
| [Upstream RTK](https://github.com/rtk-ai/rtk) | CLI output compression across supported command families | Different engine and integration; output-byte reduction is not a billing measurement |
| Stock agent and direct queries | Small outputs, known target facts, source inspection and machine data | Often the simplest and cheapest route; no adapter or retained copy required |

Context Mode can be the better tool when broad indexed retrieval is the problem. In historical targeted-fact comparisons, its queries used less text than a broad earlier Lodecut view. Lodecut's advantage is focused: repeated native command execution and recoverable terminal evidence with little additional infrastructure. These tools are not interchangeable, and no overall market-leading performance claim is justified.

The [local successor evidence](https://github.com/VerbalChainsaw/Lodecut/blob/v1.6.0/docs/evidence/successor-20261223.md) adds a matched native Windows/Linux deep-search comparison, a native-heading control, and a known-fact query negative. It measures exact view/retrieval cost rather than attributing vendor microbenchmarks to another workload.

## Platforms and adoption

Core 1.5.0 adds a native Linux x64 executable and a separate Bash Codex installer alongside Windows x64. Claude Code has a separate shell adapter; native Linux and Windows installs use independent profiles. Linux accepts a narrower literal shell grammar than Windows PowerShell. Unsupported shell syntax remains with the host. Optional Gemini, Qwen, Copilot CLI and OpenCode adapters depend on their host hook capabilities; Linux live-host coverage for those optional integrations is not established. macOS, ARM packages, every host version and full live-model productivity are not claimed. WSL counts as Linux when running native Linux agent and binary, not when sharing the Windows agent profile.

The recorded 1.4.0 replay used a Linux-hosted harness. A recovered earlier producer build script uses a Go overlay for Windows-only syscalls, but the exact 1.4.0 Linux executable and overlay hash are unavailable. The unmodified 1.4.0 public source does not build natively for Linux. Treat these figures as historical producer-reported results rather than an independently reproducible public-source Linux benchmark. The 1.5.0 portability work separates Windows mutex and process handling from native Linux file locks. The 57.9% figure remains historical, not a fresh exhaustive 1.5.0 benchmark. [Current release evidence](https://github.com/VerbalChainsaw/Lodecut/blob/main/docs/RELEASE-1.5.0.md) distinguishes package-level native hook verification from actual model sessions.

MIT licensing for original Core, usable release packages and direct installation instructions lower barriers to trying the software. They do not establish adoption or popularity. Publicly shareable benchmark data, matched live-model tasks, macOS/ARM verification and the remaining host-specific checks are meaningful next steps; no daemon or broader product architecture is necessary just to claim more coverage.

## Limitations and privacy

Lodecut saves output, not secrets from the calling agent. Use raw bypass for private or machine-consumed commands; recognized credential patterns are not a comprehensive detector. Original outputs are held locally subject to retention. Recovery may cost more than a direct query. Small or varied output may see little or no reduction. Lodecut does not change model intelligence, provide durable project memory or promise longer subscription quota.

[Core downloads](https://github.com/VerbalChainsaw/Lodecut/releases/latest) | [Product](https://verbalchainsaw.github.io/VerbalChainsaw/lodecut/) | [MIT license](https://github.com/VerbalChainsaw/Lodecut/blob/main/LICENSE)
