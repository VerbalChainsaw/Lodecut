# Current candidate architecture

See [1.2.0-rc.1 findings, alternatives and measured behavior](RELEASE-CANDIDATE.md). The preserved v1.1 measurements below are not new results.

# RTK-Codex 1.1.0 architecture and benchmarks

## Startup cost on the release binary

The benchmark alternated the unpacked v1.0.0 Node hook with the installed native v1.1.0 executable on one Windows x64 machine. Each row uses 31 process launches per version after one warmup. The timer includes process creation, JSON input, the decision, output and exit. It excludes Codex scheduling, shell startup and the command itself.

| Request | v1.0 median | v1.1 median | v1.0 p95 | v1.1 p95 | Median reduction |
|---|---:|---:|---:|---:|---:|
| Get-Content README.md, bypass | 40.59 ms | 7.94 ms | 44.50 ms | 8.95 ms | 80.4% |
| npm test, rewrite | 41.30 ms | 8.05 ms | 46.40 ms | 9.51 ms | 80.5% |
| git status, rewrite | 41.71 ms | 8.17 ms | 43.87 ms | 11.54 ms | 80.4% |

The initial v1.0 investigation measured about 125 ms under different machine conditions. We could not reproduce that exact median. Use the same-run comparisons for speedup. Earlier development runs varied from 8 to 20 ms for the native executable. This is a per-command startup measurement, not a claim about wall time for entire builds.

## Time to first feedback

A Node test printed a progress line, paused for three seconds and then wrote 300 repeated messages and a final line. The harness started a new PowerShell process with each generated command and read stdout as lines arrived. Three runs per version used the sequence old, new, new, old, old, new.

| Median | v1.0 | v1.1 |
|---|---:|---:|
| First progress | 3.425 s | 0.961 s |
| Completion | 3.451 s | 3.432 s |

Each trial produced the first and final markers exactly once and compressed the repeated lines. The improvement was earlier feedback. Completion times were similar. A producer that buffers its own output cannot be forced to flush. Codex may also batch what the interface displays. See [raw samples](evidence/benchmark.jsonl) and [benchmark script](../scripts/benchmark.py).

## Fresh Codex acceptance

A new ephemeral session of the Desktop-bundled Codex 0.179.0-alpha.5.1 received a request for two ordinary test commands with no compression instruction. Both execution events contained the PowerShell wrapper. The first test returned 244 output tokens from 1,468. The second used a terminal Tee-Object pipeline and returned 243 from 1,468. Both retained exit 1, UNIQUE_ERROR_462 and [x250]. Both hashes restored all 250 repetitions. The file written by Tee-Object matched all 8,634 recovered bytes. Counts use o200k_base on command text output only. They exclude tool inputs, context, recall calls and billing effects.

## Runtime design

1. The native Windows executable receives a PreToolUse event. It ignores unrelated events, malformed or oversized input and disabled sessions. The allowlist recognizes the complete literal PowerShell expression. Unrecognized commands receive no rewrite. No persistent process is needed.
2. Git overviews run the pinned engine with isolated tracking. For other supported commands PowerShell executes the original expression once. Capture happens after any approved pipeline consumer. Exit status is sampled in the producer scope before the filter can change it. PowerShell merges formatted stdout and stderr.
3. The native filter previews the first available complete line after 750 ms, then additional eligible lines at five-second intervals, up to 4 KiB. It stops previewing consecutive duplicate lines. At EOF it emits the compressed suffix only when it matches the preview, allowing for CRLF differences. Otherwise it emits the original remainder. Above 8 MiB it switches to raw streaming. Small, binary, likely credential-bearing and structured payloads bypass compression.
4. The local RTK hook protocol processes terminal text using the pinned pipeline. A successful reduction requires a strict hash hint, preserved recognized failure lines and full byte-for-byte recovery. A failed check preserves the original formatted text. It never retries the producer.
5. Each recall entry has a separate engine-created SQLite database under a marked profile directory. A Windows mutex serializes publication, retrieval and pruning. Recent entries are protected while recovery is verified. When capacity is unavailable, the output stays raw. See [retention limits](RUNBOOK.md).

The optional Node scripts support legacy invocations. A fresh installation executes neither on the automatic path. The source release uses Go's standard library and the separately pinned RTK executable. The native hook changed the trust identity once during migration.

## RC2 architecture

The local native runtime adds a positive-format bounded stderr presentation, whole-result-cost-gated page planner and explicit exact snapshot comparison index. Both stream stores reuse native gzip recall and its retention lock. Pages are independently decodable. Snapshot scope is native session/executable/argv/cwd with exact separated bytes/status and one producer execution each time. [RC2 architecture and evidence](TERMINAL-SAVINGS-RC2.md).

## Dev.3 native object reliability

Retain v1 immutable gzip content identity and legacy DB format. Verify full decoded bytes and content address, reuse exact objects under the native retention lock, sync newly encoded bytes before publication, refuse nonregular paths and detect changed file identity on open. Keep format compatibility and retention policy; no migration/new daemon/index. Storage report derives directly from owned entries, distinguishes native integrity checks, legacy count, expired/unsafe objects and pending writes. See [engineering evidence](evidence/storage-compound-dev3.md).
