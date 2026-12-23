# Industry comparison, 2026-12-23

Director requested an independent competitive assessment against current context
engines. This is a dated research note, not a product claim or a new release.

## Verdict

RTK-Codex remains differentiated as a deterministic, native terminal-evidence
specialist for long messy investigations. A universal industry cost or token
lead is not established. Its strengths are native Codex/Windows behavior,
recoverability without rerunning the producer, explicit raw fallback, exit and
diagnostic preservation, low overhead and no additional model/daemon/proxy.
Exact recall by itself is not unique.

## Evidence with comparable denominators

- [RTK Core 1.2.1 qualification](../TERMINAL-1.2.1.md): 67/67 matched exits,
  3,577/3,577 facts, 18/18 byte-exact controls, zero decoder errors; 9,549 of
  24,128 terminal-evidence tokens saved after observed retrieval costs (39.6%).
  Ordinary 31-workload baseline ~3.7%. The [long-investigation study](../LONG-INVESTIGATIONS.md)
  reports 15.27% normalized fresh-token reduction on two controlled native tasks;
  cache-inclusive modeled denominator yields 1.92%. Not a population-wide bill saving.
- [Context Mode Engine](https://contextmode.ai/docs/engine/benchmarks): local
  sandbox, FTS/indexed retrieval; vendor median 98.8% of bytes kept out of context
  for outputs >=10 KB. Output-byte avoidance is not end-to-end tokens or cost.
- [Context Mode Gateway](https://contextmode.ai/docs/benchmarks): broader prompt,
  caching, recall and retrieval; vendor paired Claude Code tasks reported 21.9%
  lower server-log investigation cost (9 pairs), 10.3% lower for repository
  investigation (9 pairs), 32.2% lower fixing a Ruby test (2 pairs). Their
  comparison is selected tasks, not a matched Codex A/B.
- [Headroom](https://github.com/headroomlabs-ai/headroom): reversible compression
  of terminal/structured/file/RAG/history context, local library/proxy/MCP.
  Broad compression and recoverable originals make exact recall an increasingly
  necessary property rather than an exclusive differentiator.
- [Upstream RTK](https://github.com/rtk-ai/rtk/blob/develop/CLAUDE.md) now
  distinguishes output reduction from billed cost and has optional optimizer
  paths. [Independent JetBrains study](https://blog.jetbrains.com/ai/2026/07/rtk-claude-code-token-savings/)
  on original Rust RTK v0.43.0, not RTK-Codex, observed +7.6% actual cost on
  low-effort Claude tasks and approximately flat high-effort cost, unchanged
  quality. Repeated calls and clipping can erase output savings.
- [JetBrains Context](https://blog.jetbrains.com/ai/2026/07/introducing-jetbrains-context-repository-intelligence-for-coding-agents/)
  uses semantic/incremental repository retrieval; [Context7](https://github.com/upstash/context7/blob/master/docs/overview.mdx)
  supplies current library documentation. Those reduce or enrich exploration,
  complementary to reversible terminal evidence rather than the same codec.

## Next technically defensible move

Do not build another gateway or dilute native terminal evidence semantics. First
recover Test 4's exact source and resolve the two actual missing-evidence built-in
regressions documented in [the qualification](claude-test4-20261223/README.md).
Keep 1.2.1 installed until qualified. Then compare stock Codex, RTK-Codex, upstream
RTK, Context Mode local engine and Headroom on identical long messy investigations.
Use actual native workflows when model budget allows; deterministic replay can
measure evidence integrity and retrieval overhead, not behavior on its own.

Report correct task outcome/required evidence, original and retrieved data,
fresh/cache/output tokens, repeated producer executions and lookup overhead,
time and latency, with applicable model/harness version and clipping counterfactual.
Preplanned exact source selection is often cheaper; distinguish that from RTK's
ability to rescue unplanned clipped output. A competitive win requires measured
cost or effort reduction without degraded completion, not just smaller output.
