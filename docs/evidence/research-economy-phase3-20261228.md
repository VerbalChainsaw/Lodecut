# Phase 3: typed capture, strongest stock control, exact recovery and diagnostic clarity

Research successor after [Phase 2](research-economy-phase2-20261228.md). Production candidate source **a5eb2db1d8c30d52c74e021ec7ce4de1c575aa23** (initial Pick 55d800c; final exact-path guard, diagnostic change and tests a5eb2db). Stable 1.6.3 and user profiles remain unchanged, no paid model or CI calls. The candidate is opt-in, not an automatic replacement.

## Implementation and decision

`lodecut run --pick TEXT [TEXT | --find TEXT | --grep REGEX ...] [--context 0-20] -- EXECUTABLE [ARGS...]`

Example:

```text
lodecut run --pick "file-0031 " "absent-key " --grep "WARN|ERROR" --context 1 -- <producer> <args>
```

Multiple plain positional selectors are literal; explicit --find supports dash-prefixed values; --grep compiles a regex before launching; --context supplies neighboring lines. The required -- separator keeps process argv boundaries intact. No parser for arbitrary shell syntax and no repeated producer execution. Existing Focus selection logic, original-line ordering, overlapping counts, absence and retention guards are shared. Header is compact: union matched/total, omitted count, optional prior/ctx, hits in selector order counting overlap per selector. Exact numbered lines and full-hash recovery hint remain present. Existing verbose --focus unchanged.

**Recovery handle:** the short `lodecut recall HASH --full` is used only if PATH resolves to the actual executable and its parent is the same physical directory as the running executable (the parent also determines default storage scope). Merely matching a file's identity is insufficient: hardlinks to the same binary in different directories can have distinct stores. Textual path comparison alone wrongly refused equivalent Windows path spellings in an intermediate test, so the final guard compares actual file and parent identity. If not the same, quote the actual executing binary path rather than assuming the side-by-side copy is named lodecut.exe. The short hint is a point-in-time check, not a permanent guarantee when PATH or scope later changes. Keep same state scope; if lookup fails, use original runtime, no arbitrary rerun. Actual printed absolute fallback was executed on both hosts and recovered byte-identically. All older --focus behavior preserved.

## Matched benchmark, strengthened baseline (important correction)

Original phase 1 compared direct raw, Lodecut, and a Python capture plus rg workflow. Phase 3 first established compact formatting savings. An early comparison using absolute temp filenames gave an optimistic candidate advantage; that was insufficient. The final comparator deliberately uses **the best stock native redirection and initial rg in a single actual shell command**, with ordinary rg on the retained file for the late eight IDs. On Windows pwsh 7.7 native stdout redirection was verified byte-exact; Linux uses Bash. For *all* arms use short verified executable aliases and relative fixture filenames when possible. Exact same raw SHA, one append/execution, absence, late source mutation, exact retained original and exit 7+streams independently checked. Both optimized stock and Lodecut can capture/query in one first step and one later step. No model-round advantage is assumed.

| 3 matched workloads per host (96,384,1024 records) | Windows proxy tokens | Linux UTF-8 bytes |
|---|---:|---:|
| Exhaustive raw incl producer argv | 25,508 | 76,396 |
| Previous Focus incl late retrieval + argv | 1,169 | 3,130 |
| Final Pick incl late retrieval + argv | 950 | 2,464 |
| Optimized stock Python capture + 2 rg queries | 878 | 2,527 |
| Stronger native stock capture+rg (actual invoked argv) | **791** | **2,194** |
| Stronger stock inner shell command accounting (lower bound, no wrapper) | 767 | 2,140 |

Pick saves **18.73% vs Focus on Windows**, **21.28% vs Focus on Linux** (bytes, not tokens); **96.28% vs unfiltered raw** on Windows. But it costs +20.10% vs strongest measured stock argv on Windows, +12.31% bytes on Linux. Thus no superiority claim. The initial, weak comparator was superseded by the final fair baseline. The full-hash provenance, explicit absence, automatic exact retention and recovery guard cost something. For already-known facts or ordinary file captures, use existing native rg/typed queries where they are cheaper; don't force Lodecut. Pick is a useful opt-in when original provenance, volatile output, coupled side effects, or automatic retention matter; the broader opportunity is reducing content and inference rounds beyond what stock already does, not another header-only optimization.

[Final Windows Pick](research-economy-phase3-20261228/pick-alias-final-win.json), [Linux Pick](research-economy-phase3-20261228/pick-alias-final-linux.json), [Win Focus](research-economy-phase3-20261228/focus-alias-win.json), [Linux Focus](research-economy-phase3-20261228/focus-alias-linux.json). Windows uses o200k_base proxy tokens, Linux bytes; argv/evidence only, not provider accounting or billed savings. Reproduce with `python -B tests/research-compound-once.py --aliases [--pick] --exe <binary> --report <path>` in the actual target OS.

## Native safety and diagnostics

Final candidate actual CLI [15 control groups Windows](research-economy-phase3-20261228/pick-controls-final-win.json) + [15 Linux](research-economy-phase3-20261228/pick-controls-final-linux.json), including six invalid invocations per host that **do not execute** the producer. Literal regex metacharacters, overlapping literal/regex/dash selectors with context, absence, missing final LF, stdout/stderr and stdin, CRLF, invalid UTF-8 and NUL, small/all-selected raw fallback, structured JSON machine raw, disabled recall, exact original, actual Python unittest failure producing extensive stdout plus stderr and exit 1 (only test wall-time text normalized in the independent oracle), and exact printed recovery from side-by-side/hardlinked different-parent copies. Both host aliases matched real binary/store parent; failure with exit 7 preserved in compound comparison. [Independent test](../../tests/research-pick-controls.py).

Phase 2 exposed coarse compound_ineligible. The new reason-only path runs **after the existing guard refuses compression**:
- compound_over_limit: original exceeds existing hard limit;
- compound_nontext: nontext encoding/NUL;
- compound_recovery_unavailable: existing recovery guard;
- compound_protection_guard: other existing protected/ineligible text, intentionally no description of sensitive content.
No change in eligibility or protected bytes. Existing coarse historical rows remain readable, no attempt to reconstruct missing original reason. New categories allowed by the native ledger aggregation; no commands/outputs/secret matching values logged. Red test on prior source failed all four distinctions; revised native Go test verified them and recovery disabled, plus ordinary text remains eligible. [Windows](research-economy-phase3-20261228/diagnostic-win.json), [Linux](research-economy-phase3-20261228/diagnostic-linux.json): 7/7 real shell-to-adapter cases per host, only synthetic named marker reason changed, no retained raw protected output; no host model call. Earlier diagnostic binary predates final Pick recovery-hint fix, but adapter/metrics source unchanged in final commit; scope distinct. Final Pick binary includes both changes.

Focused native Go checks: each Windows/WSL 6 diagnostic/test+subtest pass events (including existing Claude compound guard) and 10 storage/metrics/terminal/pages pass events, zero failures/skips. Windows go vet final passed. Reused prior overnight 511 pass receipts for unaffected code. Native Linux uses cross-built Go 1.26.12 binary on actual Linux. No real account provider activation.

Exact final candidate executable SHA-256:
- Windows 369fdcef17469e02484a23c1ed7b076c4a3d4e7b9fb65ef4581ea6b4405c065a
- Linux b9e751bb922e33783f371d1be535dbfe5392659aee55491b7fc22ac0b3545e06
Final executable build path is ignored under outputs/reports/research-economy-phase3-20261228. Source is a5eb2db. Prior verified stable/focus binaries as in [overnight](overnight-20261228.md). No user hooks, active DSH gateway or stable installation touched.

## Next phase: stop squeezing already-optimal file queries

Choose the next actual experiment based on Phase 2 measured 59,435 actual-schema proxy tokens (historical 222 tools; shell-only 764), not the small 159-token three-case gap to native stock. Qualify a disposable native Full-derived profile with real required capability admission. Do not globally strip tools. Prove actual header availability after explicit native route selection, supported deferred history, and deterministic read-only tool batching. Only finite authorized native Flash live trial after offline profile proof. Use same slim/full profile for stock and compact arms when isolating compression. Separately research structured/large selected evidence representation where reformatting *can* save substantially versus best stock without extra model round, with exact absence/failure and recovery, not just literal query selection. Do not start loops or paid calls. This is a research prototype, not a candidate release decision.
