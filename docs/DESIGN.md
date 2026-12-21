# Architecture review · v1.0.0

## What happens on an ordinary command

1. Codex starts pre.cjs for a Bash shell event. A short allowlist recognizes a single literal command. Unknown syntax emits nothing. Codex retains its original invocation.
2. Git status and simple Git log requests use RTK directly. Tests and builds run exactly once inside a PowerShell script block. The block records status in the producing scope before a successful filter can clear it.
3. auto.ps1 merges text streams. rtk.cjs buffers at most 8 MiB plus the current input chunk, then streams through with backpressure. Below 2 KiB it returns the input. Above that threshold it checks encoding, binary content, likely credentials and structured text.
4. The engine runs locally with a specific pipeline directory. The hook claude subcommand is a JSON protocol for RTK. It does not invoke a model. The terminal chain strips ANSI escapes, handles progress, collapses repeats, elides base64 and limits long output.
5. The adapter accepts shorter text only with a terminal recall hint, preserved recognized failure lines and a byte-identical full recall. A failed check returns the original filter input. It never reruns the producer. The two engine calls have separate five-second deadlines.

## Evidence and costs

In fresh ephemeral sessions using the Desktop-bundled 0.179.0-alpha.5.1 executable the identical single Node command produced these results. The request never mentioned compression. One execution event was observed per session.

| Hook state | Repeated lines shown | Output tokens | Exit |
|---|---:|---:|---:|
| Modified and skipped | 250 | 1,468 | 1 |
| Approved prototype | 1 plus count | 244 | 1 |
| Hardened release | 1 plus count | 243 | 1 |

That is 83.4% less output on this synthetic failure. The release recall returned 8,635 bytes including all 250 messages and the unique error. The original command event used different newline formatting. Counts use o200k_base and exclude instructions, tool input, retries and any subsequent recall. A separate real Git log sample retained 20 IDs and went from 1,652 to 559 tokens. Neither represents total account savings.

Ten direct Node launches per path measured 109–138 ms for bypass and 119–134 ms for rewrite, medians 124.5 and 123.5 ms on the test workstation. These isolate the decision process. They exclude the shell, engine, verification and Codex scheduling. At that rate 100 bypasses cost roughly 12 seconds of serial startup. A build with little output can cost more time than it saves.

## Findings and priorities

| Priority | Finding | Action |
|---|---|---|
| Fixed | A missing executable returned success | Capture producer status inside the block and test both native and PowerShell failures |
| Fixed | Previous matching included output reporters and arbitrary assignments | Restrict flags and skip unrecognized forms |
| Fixed | A recall-shaped string could be accepted without recovery | Compare full recovered bytes, including the final newline |
| Fixed | The prototype assumed a machine-specific Node path | Discover Node during installation and forward process.execPath |
| Next | Every shell event pays Node startup | Benchmark a small compiled dispatcher against the same grammar before adding another binary. Target under 25 ms median, with unchanged negative cases |
| Next | Buffered output delays live feedback | Measure time to first output on long builds. Evaluate a bounded prefix preview with no duplicated lines and no command replay |
| Next | Recall is shared local state | Evaluate per-profile retention and storage boundaries with the upstream engine. Avoid silently deleting shared history |
| Defer | Complex scripts and mixed pipelines | Keep raw until the host offers a result replacement contract that preserves nested callers |

## Boundaries

The adapter sees shell text, not the caller’s intended use. Plain Git summaries can be lossy without a recovery hash. Machine consumers should request raw output. The terminal check covers PowerShell-formatted input, not original OS stream ordering or binary fidelity. Some test scripts can start watch mode even under a standard command. Use raw mode for those. Data may already be in local storage if a post-compression check rejects the result. Credentials not covered by the heuristics may still be retained. Hook configuration trust does not establish integrity of every external script. Verify release checksums before upgrades.
