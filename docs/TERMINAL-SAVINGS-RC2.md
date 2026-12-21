# 1.2.1-rc.2 — native terminal savings candidate

Subsequent Director-authorized local installation and continuously updated usage accounting are documented in [RC2 live deployment and monitoring](RC2-LIVE-MONITOR.md). The following acceptance evidence describes the pre-install candidate.

**State:** local integration candidate, based on e75f030 (including the usage monitor) and preserving b32d0c1. The published and live adapter remains 1.2.0. The Director authorized implementation, full fidelity and fresh-session acceptance, with publication held. This candidate is separate from the public packaging lane.

Candidate executable SHA-256 A7F3DB46A48C26F09D42192A0EF286417863EB3F8788A3320B0FD5C838601B34. The normal Core installer was used only for a disposable fresh-session Codex home. No live profile or public release change occurred. [Portable verified totals](evidence/rc2-savings.json).

## Behavior

- Bare verbose Python unittest commands automatically select the separate stderr path. The strict format recognizes complete unittest reports, folds contiguous successful method names under exact class and newline metadata and dictionaries repeated literal stack paths. Failure lines, varying frames and original ordering remain recoverable. It verifies independent expansion and native gzip publication before compacting. Both streams remain separate and the exit status propagates. Bounded early previews retain literal text. The final stderr view has both a beginning and a labeled tail recovery handle so combined terminal clipping cannot strand it. Other supported bare commands can opt into this mode with # rtk-stderr.
- Use # rtk-pages or filter --table-pages for a complete structured record task. Each page is independently decodable, including exact ordered field values, missing vs null, large integers, Unicode and nested JSON. The 3,600-byte bound includes recovery and continuation hints. The aggregate lexical cost gate compares all pages, repeat metadata and requests with compact native JSON and the ordinary table, requiring a conservative margin. Raw fallback makes no completeness guarantee if the host clips its display; native file paging is appropriate in that case. Native failure output stays raw and structured page mode is explicit.
- # rtk-repeat is explicit within a verified native Codex session ID. It executes the resolved native command every time, scopes by session/argv/executable/cwd, checks exact stdout, stderr and exit against intact retained originals and never uses a previous result as a command cache. Each changed qualifying large stream carries its original and recall handle. The changed large stderr handle also appears at the tail. Verified unchanged large streams carry their own bounded references. Small, ambiguous, ineligible, corrupt, disabled, overflow or storage-failure paths preserve original output and status. The existing gzip store and lock govern recovery. The bounded metadata index follows existing age/entry limits with a 24-hour/256-key ceiling. This explicit comparison buffers both streams up to the combined 8 MiB limit, so it is suited to bounded polling. It does not establish live cross-stream chronology or predict unknown task intent.

Use raw mode for machine consumers and private outputs. For known narrow facts, a native planned file query is frequently cheapest. No general automatic savings or whole-session billing claim follows from these workload results.

## Full baseline and targeted measured net cost

The exact candidate passed the complete original 67-case gold audit with 67 matching exit statuses, 3,548 checked fact instances, all 18 required byte-exact raw controls, zero missed decoded facts, zero decoder errors, and verified printed recovery commands. The complete Go suite and seven Node adapter tests passed. The gold audit output includes a bounded real command baseline and historical counts; source content and raw private logs are excluded from portable evidence. Fact totals may vary with mutable read-only Git fixtures.

Across the 33 previously captured public-source real workloads, the actual native integrated candidate preserved producer status and single execution on every replay. Seven stderr views were independently decoded and exactly retrieved. Raw request/stream count 284,486, prior RC 274,422, candidate 191,169. Charging all seven changed-stderr narrow lookups (698 tokens) gives 191,867, 30.08% less than the previous RC on this selected corpus. These are replay comparisons with real captured workloads, not a random population of normal users. A genuine fresh subprocess unittest test also verified exact retained stderr.

Actual CLI complete-record paging across the 32/100/140/500 repetitive fixtures saved 43.5–45.0% over planned native complete paging, counting every continuation. A real 195-row .NET inventory was correctly rejected by the cost gate; its raw display could clip, so no complete-task savings claim is made. Repeated-result reference replay completed all 72 polls, status and once, with exact full stdout/stderr recall. The 120-row task cost 32,793 raw vs 17,355 candidate including five required lookups (47.08%), with planned native capture/query at 1,419. Small output remains raw. The long raw capped task was incomplete.

## Actual fresh Codex sessions

The local 0.179.0 CLI ran fresh GPT-6.2-Sol low-reasoning sessions separately, using a disposable raw profile and installed candidate profile with only vetted test hooks. All six paired task results were correct, with original command, complete returned text and task-required lookup commands charged in o200k_base. Each producer executed once per intended invocation. The native paging baseline was rerun with explicit UTF-8 native writes after the independent decoder found the initial Windows default print encoding corrupted non-ASCII fields. The table below uses the fidelity-passing native rerun.

| Fresh task | Native request and result tokens | RC2 request and result tokens | Saved |
|---|---:|---:|---:|
| Automatic verbose CPython unittest, 66 tests | 1,568 | 793 | 49.43% |
| Complete 140 structured records, native 3 pages vs 4 compact pages | 8,907 | 5,010 | 43.75% |
| Four 80-row repeated polls, status 0/0/1/1 | 10,884 | 5,905 | 45.75% |

The automatic unittest prompt used the identical native command in each arm, with no RTK marker or recovery required. Independent decoding of the actual model-view stderr to the exact retrieved original succeeded. The complete page view contained rows 1–44, 45–88, 89–132 and 133–140, and every row and field independently matched the original. The native baseline independently matched all fields after the encoding correction. Three page continuation requests and returned text are included. The repeat task returned two verified unchanged references, retained exact stream recovery and correctly reported both changed content and nonzero exit. Both raw and candidate answered correctly.

An additional actual fresh model session was required to recover a clipped middle fact on each of two long streams. The model received the truncation notice and both handles, and executed two narrow recovery calls. It answered both exact original lines correctly after one producer run. PostToolUse captured the actual capped returned text, counting 2,763 initial returned tokens, 2,796 total returned tokens, 168 original command tokens and 2,964 total. Local full stdout and stderr recovery independently matched original bytes without reruns. This is actual host clipping evidence, not a modeled cap or a valid comparison to an unsuccessful clipped raw task.

The portable receipt excludes provider billing speculation. Actual session usage counters are retained separately in local receipts. Fresh model executions used the vetted hook-trust invocation override and an unrestricted invocation against isolated public-derived/synthetic test fixtures because the workspace sandbox rejected even the benign shell probe. No live configuration was modified. Temporary authentication copies are removed after validation. The prior independent replay and model/host tests distinguish recovery-only value from true measured terminal I/O reduction.

## Reproduction and local evidence

Use the repository worktree for the source and run `scripts/build.ps1`, `go test -buildvcs=false ./src -count=1`, `node --test tests/adapter.test.cjs` using a scratch TEMP outside any Git checkout to preserve the non-repository negative control. The complete gold workload command is `python -B scripts/workload-audit/audit.py --candidate src/rtk-codex.exe --output <new-report-dir>`, with the pinned historical v1.1 source ZIP in outputs/builds as described in [the audit runbook](../scripts/workload-audit/README.md). The legacy Go tests use the already present pinned optional engine; the disposable installed Core profile contains only Core files.

Exact local raw evidence is retained below outputs/reports/ in this candidate worktree:

- rc2-validation/gold-matrix-tail-final/summary.json and case JSON, plus go-tests-tail-final.txt and adapter-tests-tail-final.txt.
- rc2-validation/stderr-tail-final/results.json, mixed-cap/results.json, and the reproducible stderr-dev/native-replay.py and stderr-tail-final/mixed-replay.py.
- rc2-pages-final-a7f3db46/FINDINGS.md, replay-results.json and benchmark-pages.py.
- snapshot-native-bench/README.md and run-tail-final/results.json, verify.json and bench.py.
- rc2-validation/fresh-run1/summary.json, fresh-pages-native-utf8/summary.json, fresh-mixed2/{events.jsonl,hook-events.jsonl,post-events.jsonl,answer.txt}, fresh-verification.json. The earlier malformed mixed telemetry was improved with exclusive append and a second fresh session; both receipts remain inspectable.
- rc2-validation/prepare-fresh.ps1, run-fresh.ps1, fresh-savings.py and verify-fresh.py. These are local validation helpers with fixture-only commands. Use fresh disposable homes and an authenticated Codex CLI, verify the pinned binary and hook definitions, then run fresh-savings.py against the isolated runtime root. The UTF-8-corrected baseline and actual mixed-cap acceptance use separate output folders; verify-fresh.py validates every field, original hash, actual cap and model answer. Do not reuse test authentication or copy it into a repository.
- Existing stage-only public-derived references remain separate; the earlier public launch decision and RC1 candidate report remain source handoffs.

This candidate is verified for its targeted behaviors and the original fidelity workload. Publication and live cutover remain held. The auxiliary usage monitor conservatively marks ambiguous/multiple stream hints unmeasured; it does not infer a causal whole-session or billing rate from the new views.
