# December 28 offline native compression matrix

Target source **e188a55fa389a656a6972e8052c5f47652955aaa**; baseline installed stable 1.6.3 (public release tag source 1086ffa; main checkpoint a970ee9 recorded in baseline JSON, not a binary build stamp). A finite local batch on GIGAFLEX, not a recurring job, no model/provider calls, paid CI, installed-profile changes, or release promotion. All fixtures are generated deterministically, not private user data. Three seeds (11, 71, 181), four sizes (24, 96, 384, 1024 records), seven workload families: ordinary logs, missing final LF, CRLF, high-entropy logs, structured NDJSON, one later oversized row, oversized first row. Structured records include Unicode, nested fields, missing/null/literal hyphen, literal @0, and integers above IEEE-754's exact range. The benchmark compares actual executable invocations and independently calculated row identities and fields.

## Observed defect and root repair

Stable `--pages-preview` rejected the entire corpus if **any** later record exceeded the page bound, although a useful bounded first page and exact retained original were possible. Twelve matched oversized-middle cases per host: zero reduced on stable, all twelve reduced after changing only the explicit selective-preview admission. The new preview states that continuation is not offered, points to exact grep/full fallback, and omits the misleading next-page command. Exhaustive `--pages` stays raw; a first row that cannot fit stays raw. Sensitive, malformed, failed, ordinary machine-facing and disabled-recovery paths retain their existing behavior. No forced conversion of native tool output.

## Native measurements

| Evidence | Windows x64 | Native WSL Linux x64 |
|---|---:|---:|
| New corpus cases | 84/84 | 84/84 |
| Explicit mode invocations with exact original/raw proof | 120/120 | 120/120 |
| Reduced outputs with byte-exact full recovery | 84 | 84 |
| Exact raw-bypass outputs | 36 | 36 |
| Complete structured page-walk records independently decoded | 3,024 | 3,024 |
| Stable oversized baseline cases | 12/12 | 12/12 |
| Later oversized preview: stable -> candidate total selective cost | 385,378 -> 51,762 proxy tokens | 1,295,217 -> 105,218 bytes |
| Later oversized preview improvement (including retrieval and command argv) | 86.57% | 91.88% bytes |
| Normal NDJSON complete exhaustive page walks (9 cases) | 116,595 -> 55,353 proxy tokens | 408,967 -> 128,465 bytes |
| Normal NDJSON complete selective-page walks (9 cases) | 116,595 -> 57,994 proxy tokens | 408,967 -> 138,565 bytes |

Windows uses cached o200k_base token estimates including command argv; Linux uses UTF-8 bytes including argv (no local tokenizer). These are *evidence* costs, not native model/provider usage, fixed system/tool-schema costs, or billed savings. All selected later facts, absent controls, explicit focus overlapping counts, printed page fields, and original full/failed outputs were independently checked. Direct raw vs actual wrapped producer failures preserve exit 7 and both streams. Structured unmarked execution passed byte-for-byte.

**Known-selector control:** direct producer filtering in two small queries won all 120 candidate comparisons on each host. Do not send a large preview when the selector is already known and the producer can safely answer it. On the synthetic later-selector workload, focus modes lowered evidence cost 97.5–98.5% versus exhaustive raw Windows output; normal NDJSON selective mode 94.0%, oversized-middle 86.6%. Those gains do NOT beat direct query-first. Full exact replay after a reduced preview costs more than initial raw; it is a correctness check, not claimed savings. The first-oversized raw fallback costs the extra wrapper command. No claim about autonomous model tool-round selection or provider bills.

## Test execution and limits

- Windows full Go suite: 256 pass events, 4 skips, no failures, exit 0; actual candidate supplied to helper/drain then 2/2 passed, resolving those two skips. Remaining skips: child-only fixture and native Codex safety test (not this Windows lane). go vet passed.
- Linux test binary built for Linux AMD64 with Go 1.26.12 on Windows, executed in actual WSL Ubuntu. Initial full invocations: 251 pass, 3 failures from missing pinned Full-vendor engine, 4 skips. Prior dev3 qualification already documented the three Full-only tests; no substitute engine or download. Native Core rerun excluding precisely those three named Full-only tests, with actual candidate supplied for child/drain: 253 pass events, 2 expected skips, zero failures, exit 0. Do not call this Linux Full proof.
- Windows candidate SHA256 ed43f1f35d45863a833af7f0ae095298388635e466ea374ba8501fb4f40219e5.
- Linux candidate SHA256 fa11232fbaa0eb6fece27566077050e6910630106b05cc46ff5bd8ec53af92c8.
- Baseline stable binary identities and exact fixture hashes in the per-scenario JSON.
- No new authenticated provider verification; previous provider and ARM/macOS proof stays scoped to its original revision.

## Reproduce

Build from exact source `e188a55` using `go build -buildvcs=false -o <candidate> ./src` (working copy uses an external worktree, VCS stamp detection failed; explicit source SHA and binary digest recorded). For Linux set GOOS=linux GOARCH=amd64 and run the resulting binary on actual Linux.

```sh
python -B tests/overnight-compression.py --exe <stable> --kind oversize --revision <stable-source> --report <baseline.json>
python -B tests/overnight-compression.py --exe <candidate> --expect-oversize-preview --revision e188a55fa389a656a6972e8052c5f47652955aaa --report <candidate.json>
go test -buildvcs=false -count=1 ./src
```

For actual helper/drain tests set LODECUT_TEST_PROGRAM to candidate. Native Linux Core excluding only TestRecallIsolationAndRecovery, TestRecallRetentionProtectsFreshAndEvictsOld and TestRecallConcurrentAndCleanup (no pinned Full engine). Raw local receipts: outputs/reports/overnight-20261228 (ignored, no user logs). Source-backed full numerical receipts: [Windows candidate](overnight-20261228/candidate-win.json), [Linux candidate](overnight-20261228/candidate-linux.json), [Windows stable](overnight-20261228/stable-oversize-win.json), [Linux stable](overnight-20261228/stable-oversize-linux.json).

Next: reduce repeated tool-schema/round-trip overhead on disposable native harness profiles rather than optimizing only byte percentages. Use known direct filters when possible; qualify a novel later-unknown task with an actual model only on explicit finite user authorization. Candidate and stable remain separate until approved release workflow.
