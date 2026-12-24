# Measurement scope and limits

Lodecut is designed to preserve recoverable evidence while presenting less terminal text. The benefit depends on how repetitive the output is, whether a useful view is supported, and how much of the original the agent later retrieves.

## Historical recorded-output comparison

| Workload | Original output tokens | Lodecut output tokens | Reduction |
| --- | ---: | ---: | ---: |
| 376 recorded test, build and lint runs, producer-reported historical Linux overlay | 267,095 | 112,341 | 57.9% |
| Same recovered corpus, reconstructed 1.4.0 Linux overlay | 267,095 | 113,567 | 57.48% |
| Same recovered corpus, prerelease Everywhere native Linux ELF | 267,095 | 113,128 | 57.65% |

Provenance: the exact Linux benchmark executable is not available. The matching earlier producer harness uses a Linux experimental Go overlay for Windows-only code; the public 1.4.0 tag does not build natively on Linux. Treat this as a producer-reported historical replay, not a reproducible public-source Linux binary benchmark. Tokenizer: o200k_base. Zero recall mismatches in the recorded workload. This comparison measures command output text, not model billing, real-model task productivity, overall context usage or Windows-specific savings. The workload is a selected corpus of noisy engineering commands, not a representative sample of every session.

The prerelease Everywhere ELF replay was independently executed and checked before final 1.6.0 configuration/logging hardening; it is not a new full replay on the shipped bytes. Fetching every full recall handle was a deliberately expensive stress case and erased the savings. Actual later retrieval cost depends on use. [Full research and competitive comparison](RESEARCH.md) and [exact historical evidence](evidence/portable-metrics.md) separate measurements from platform and runtime capabilities.

## What improves the odds of a useful reduction?

- Long streams with repeated passing tests, recurring build messages, log patterns or grouped search rows.
- Re-running the same command while investigating changes.
- Discovering that an earlier omitted detail matters and retrieving it instead of invoking the producer again.

Short commands, unique text, source code, machine-consumed output and unknown command forms often remain unchanged. A narrowly targeted native query can cost less than generating a broad view and retrieving it. Extra recall calls carry their own text cost. If a verified original is unavailable or the view is not worthwhile, Lodecut can fall back to raw output.

Use the [optional local usage monitor](https://github.com/VerbalChainsaw/Lodecut/tree/main/scripts/usage-monitor) for your own observed Codex output and retrieval accounting. Do not infer savings from missing measurements. [Release-specific records and historical methodology](https://github.com/VerbalChainsaw/Lodecut/blob/main/docs/HISTORY.md).
