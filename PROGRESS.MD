# Release verification

Version 1.2.0 finished the Director's fidelity and net-savings work. Exact final native hash A94CE74957989C95F14D3CE35983D0D6DBAAA872DDE3B742132AD19B34BF38D0. Full Go, Node adapter and installer regression suites passed. The final 67-case workload benchmark preserved 3,543/3,543 checked facts and 67/67 exit statuses; all three fresh session checks passed with no rerun. See [release evidence](docs/RELEASE-1.2.0.md).

The existing private GitHub destination is [RTK-Codex](https://github.com/VerbalChainsaw/RTK-Codex). Release [v1.2.0](https://github.com/VerbalChainsaw/RTK-Codex/releases/tag/v1.2.0). The earlier v1.1.0 release and its RC1 work are preserved in the historical records.

## Publication receipt

Published tag v1.2.0 at c93cf7ceceabd6cb97226e14c2c0cd6ceca95a19. The downloaded Core and Full ZIPs matched their SHA-256 sidecars (Core 1edf19fbc2c0fc5df116d75d2140977e9531f17a8f11cd62ec0dfa12cbc895a4 and Full 42c0ca2cd861ad6816bc0c02df0143432df3322dae2330edd29c6cb7553fbc25). Both runtime payloads matched the installed release. Extracted Core smoke and Full installer suites passed. Four assets uploaded and published. See [v1.2.0](https://github.com/VerbalChainsaw/RTK-Codex/releases/tag/v1.2.0).

Local 1.2.1-rc.1 adds opt-in structured terminal recovery. Published 1.2.0 remains the release. [Evidence, state and limits](docs/TERMINAL-EVIDENCE-RC.md).

## Actual-session usage monitoring

The independent observer under scripts/usage-monitor is installed as the user's RTK-Codex Usage Monitor scheduled task. It scans local persisted session transcripts and existing recall entries outside the native hook, stores derived metadata and updates the rolling report every fifteen minutes. A forked rollout inherits parent metadata and copied context; stream identity and the child's settings boundary prevent cumulative counter inflation. A fresh persisted intentional Node failure and direct narrow recall verified gross 1,580 tokens, recovery cost 119 tokens, and net 1,461 tokens in the separately labeled audit cohort. The first available seven-day ordinary-work sample found no validated original/view pairs, so real day-to-day net savings remains unknown until actual valid pairs arrive. See [methodology](scripts/usage-monitor/README.md) and the live local report under outputs/reports/usage/latest.md. The installed RTK binary stays at v1.2.0.

## RC2 local completion

The integrated stderr, reversible paging and exact snapshot modes passed the original 67-case audit (3,548 checked facts, every exit, zero missed facts or required byte-exact checks), full Go suite and seven adapter tests. Exact binary A7F3DB46A48C26F09D42192A0EF286417863EB3F8788A3320B0FD5C838601B34 passed six paired fresh Codex tasks plus actual capped mixed-stream retrieval. Fresh terminal I/O savings were 49.43%, 43.75% and 45.75%. Publication and live cutover are held. See [RC2 verification](docs/TERMINAL-SAVINGS-RC2.md).

## RC2 local deployment

The Director authorized local installation of RC2 and ongoing observation while holding publication. The exact verified RC2 binary A7F3DB46A48C26F09D42192A0EF286417863EB3F8788A3320B0FD5C838601B34 is installed and validated through normal trusted hook behavior. The existing observer has schema-2 RC2 coverage, a deployment cohort, separate audit scope and unchanged 15-minute scheduling. [Local deployment and accounting evidence](docs/RC2-LIVE-MONITOR.md).

## 1.2.1 verified integration

Integrated the RC3 hardening and patched Go toolchain with automatic reversible search and native hook observation. Qualified executable 0E28DBC17C39A1555F82AFCF1CD1FCE653D74079DBE846BB284BD1D37F0D5826 passed 67 workloads, 3,577 checked facts, 18 byte-exact controls, full Go and vet, eight Node and 28 observer tests, and installer rollback checks. The installed ordinary trusted hook passed two fresh fixture sessions covering Search, Stderr, Pages, Repeat and raw controls. The optional local scheduled monitor is upgraded and its existing data is preserved. [Release evidence](docs/TERMINAL-1.2.1.md).

The published Core tag [v1.2.1](https://github.com/VerbalChainsaw/RTK-Codex/releases/tag/v1.2.1) points to 1e8d83a7f0ab2355c5d6162ddc18f5fae514c5d6. The independently downloaded ZIP matched its SHA-256 sidecar and the installed qualified runtime. Core smoke passed from the packaged archive. [Distribution readback](docs/evidence/v121-distribution.json).

## 1.3.0

Published on December 23, 2026. [Changes and results](docs/CHANGES-SINCE-1.2.1.md).

## 1.4.0

The new name, Lodecut, is built. [What changed and what was checked](docs/RELEASE-1.4.0.md).

## 1.5.0 native Linux and open Core

MIT license for original Core; Windows and native Linux x64 packages, independent Codex/Claude adapters, scoped evidence and research. See [release notes](docs/RELEASE-1.5.0.md), [research](docs/RESEARCH.md) and [handoff](docs/HANDOFFS.md). Broader optional integrations, ARM/macOS and matched live-model task research remain separate.

[Verified 1.5.0 delivery receipt](docs/evidence/1.5.0-delivery.md).

## Lodecut 1.6.0 release preparation

Implementation e5e14c6393c6d054a6aeb69f5fee30ce495dfe26 is verified in disposable profiles. The release worktree prepares public-facing documentation; runtime and package tooling remain identical to the reviewed source. The actual user-profile install is separate. Publication is recorded only after the remote release and its assets are verified.

[Executed verification receipt with package hashes and 376-record replay](docs/evidence/everywhere-verification.md).


## Local successor, 2026-12-23 CT

Fixed deterministic native Unix snapshot lock contention and incomplete descendant capture/receipt flags. Added an independently decoded exact search path-affix view and literal Linux color-flag parity. Verified both core native routes and eight disposable setup/doctor configurations on Windows x64 and WSL Linux x64; live model sessions were not run. [Exact receipts, paired measurements and remaining limits](docs/evidence/successor-20261223.md). No source push, release, or real profile modification.

## 1.6.1 release preparation

- Setup: Lodecut's own allow rules are added on install, an empty settings file is accepted, and the Claude profile folder itself may be a symbolic link or a Windows junction to a local folder. Links below it and network folders are refused.
- Claude: recoverable excerpts of long compound terminal results ([evidence](docs/evidence/claude-compound-results.md)), and exact recall that is never shortened again ([audit](docs/evidence/center-audit-20261224.md)).
- Other hosts: guided discovery ([evidence](docs/evidence/host-autoconfig-20261224.md)), DeepSeek Harness by explicit opt-in ([evidence](docs/evidence/dsh-opt-in-20261224.md), [compound results](docs/evidence/dev8-dsh-compound.md)), and Pi accounting of the final result ([evidence](docs/evidence/pi-final-recipient-20261224.md)).
- Windows installer rollback ([evidence](docs/evidence/installer-rollback-20261224.md)), process lifecycle and savings ([evidence](docs/evidence/cross-harness-lifecycle-20261224.md)), and an earlier full regression run on dev.3 ([evidence](docs/evidence/dev3-full-regression.md)).
## 1.6.2 completion cycle

See [current plan](docs/COMPLETION-20261227.md) and [actual standalone and setup proof](docs/evidence/standalone-1.6.2.md). Fixed the generic runner's lost stdin/mixed output and bounded inherited pipe lifecycle; added schema-disclosed host discovery and independent targeted doctor, corrected setup/doctor blank-settings interpretation. Current exact build proof is separate from the immutable previous 1.6.1 release.

## 1.6.2 delivered

Stable [v1.6.2](https://github.com/VerbalChainsaw/Lodecut/releases/tag/v1.6.2) exact merge and all ten downloads verified; Windows and native WSL local installed targets updated; native Mac Intel, Mac ARM and Linux ARM hosted checks passed. [Delivery receipt and remaining real host limits](docs/evidence/1.6.2-delivery.md).

## 1.6.3-dev.1 candidate

[Roadmap and evidence](docs/ROADMAP-SUPERIORITY-20261227.md): budgeted vision, exact duplicate/delta crop/atlas, match-centered recovery and explicit incomplete-query coverage. Actual Windows and native WSL validation; stable 1.6.2 retained.

## Dev.2 measured accuracy and opportunities

8/8 exact facts in two matched local-model tasks, 23,281 -> 1,493 evaluated input tokens; raw 7/8. Explicit focus and selective recovery verified Windows/native WSL; actual compound PowerShell output 8,978 -> 154 proxy tokens. Opportunity map uses existing accepted receipt totals. [Evidence](docs/evidence/focus-accuracy-dev2.md).

## Dev.3 exact interleaved data and native storage

[Candidate and evidence](docs/evidence/storage-compound-dev3.md), [release notes](docs/RELEASE-1.6.3-dev.3.md). Dev.2 4,865 -> dev.3 1,317 proxy evidence tokens; local Qwen two-turn 10,271 -> 3,281 input tokens, exact extracted facts 5/6 -> 6/6. Exact recovery, native publication reuse and corruption detection, compound decision categories, storage inventory. Stable hooks unchanged.

## Dev.4 portable search and data pages

[Measured real-world targets and native DeepSeek receipt](docs/evidence/standalone-targets-dev4.md): 36 actual source rows, 114 actual Git records, first view 1,304→561 and 4,052→1,027 proxy tokens, every original field/line exact. Native DeepSeek Full 5 successful shell calls, both facts verified; native Windows and WSL CLI proof.

## 1.6.3-dev.4 native platform qualification

See [the exact native candidate receipts](docs/evidence/native-candidate-platforms-dev4.md): Linux ARM64 and both Mac architectures verified, Windows ARM64 standalone and managed Core verified; local x64 architecture checks and Full installer regression passed. Stable publication remains separate.

## Dev.4 repeated native accuracy and cost qualification

[Exact repeated workload and matched native evidence](docs/evidence/native-paired-deepseek-20261227.md). Four controlled pairs: 9.03% cumulative native input savings, 267/268 compact vs 266/268 raw scoring (includes four supplied lookup-anchor fields per arm; non-anchor 263/264 vs 262/264); all held-out facts and absent controls correct. Autonomous compact two passes; three raw starts returned no tool calls, so independent autonomous A/B remains unproved. No production release or live profile change.

## Dev.5 selective preview and retrieval cost

[Third independent public corpus and measured cost curves](docs/evidence/retrieval-curve-dev5.md): 260 real ripgrep history records, 40 Rust source files, native Windows/Linux checks, new explicit sparse structured preview and exact batched retrieval. Actual native Full request headers: 222 tool declarations / 251,655 serialized bytes. No additional provider spend or stable promotion.

Dev.5 local package proof: Windows Core SHA c91952543a7077ceaa406608082a2939165585e668d075801ca4730dc037484c (stripped adapter SHA 0013be25c62a72f6cb525dad6b80111b412bff50601b335d1f6824e9ca9c84d8); extracted normal disposable Codex install, real Node success/failure, raw bypass, exact recall, native Git and uninstall, plus actual 130/260-record selective preview and exact original. Linux Core SHA 89147e572d43fb25ec1d4266049eb7d7eb47bd38f8cd0fc495f65d4a46c4e4ff; extracted Linux native version, actual 260-record preview, exact bytes and new docs. Go vet passed. Artifacts are local candidates, not public release downloads.
## Native model comparison (Dev.5)

[Matched autonomous native model evidence](docs/evidence/native-model-comparison-20261227.md): exact Sol 6.2, Terra 6.1 and Luna 6 High, native DeepSeek Flash Max. 20/20 each arm. Native Codex input fell 8.06–8.96%; Flash input rose 47.87% because compact required one extra native model/tool step. Cache and output costs differ. Actual producer/tool SHA match. No active config or stable change.

## Dev.5 offline query-first control

[Measured same-task stock baseline](docs/evidence/native-model-comparison-20261227.md#offline-one-shot-known-selector-control-dec-27-2026): 18/18 exact on Windows and WSL; direct stock, wrapped query, and private capture/recovery all emit identical 860 bytes (286 estimated o200k tokens versus 4,359 raw). Known selectors should use direct producer filtering first. No model spend or runtime changes.

## Root CLI identity and DSH/focus coverage

[Root repair and native proof](docs/evidence/root-repair-20261227.md): canonical Windows stable CLI reconciled; unfiltered doctor detects drift, DSH no-final-LF controlled native proof 11,949 to 8,037 B with exact recovery, focus selector absence/overlap exact. Candidate native Windows/WSL; stable managed native hooks unchanged.

## 1.6.3 public delivery

[Actual release, install and public site receipt](docs/evidence/1.6.3-delivery.md). Public five archives and checksums matched, native Windows/WSL and exact Linux ARM/Mac binaries, local Windows/WSL CLI and managed profiles updated, DSH overlay updated and service ready. Model/provider activation remains distinct.

## December 28 offline successor qualification

[Native compression matrix and exact receipts](docs/evidence/overnight-20261228.md): e188a55 repairs oversized-middle selective preview admission; 84 cases per Windows/Linux, 120 exact mode invocations per host, 511 Go pass events across native lanes, no eligible failures. Actual Windows net selective evidence cost 385,378 -> 51,762 proxy tokens versus stable; direct two-query stock controls still win. Stable 1.6.3 unchanged. No provider calls.

## End-to-end economy research (Dec 28)

[Research and receipts](docs/research/END-TO-END-TOKEN-ECONOMY.md): six actual native compound runs, exact one-execution and late batch, stock file-first wins on evidence cost. Native DSH SDK deferral projection four checks passed offline; account route unqualified.

## End-to-end Phase 2

[Evidence](docs/evidence/research-economy-phase2-20261228.md): 14 native producer/adapter checks; actual historical Flash schema cost and five installed SDK wire tests; fresh adapter metadata 175/13, zero net savings. No new inference; stable unchanged.

## End-to-end Phase 3

[Phase 3 evidence](docs/evidence/research-economy-phase3-20261228.md): a5eb2db Pick and reason-only diagnostics; 30 native control groups, exact compound comparison and four guarded subcategories. Optimized stock still beats literal selected evidence. No stable promotion or inference.

## Phases 4–6

[Native profile](docs/evidence/research-economy-phase4-20261228.md), [structured](docs/evidence/research-economy-phase5-20261228.md), [actual model/lookup](docs/evidence/research-economy-phase6-20261228.md). Source a4de4af, real 696-row corpus and --rows/--lookup candidate, 28 focused Go pass events. Actual Qwen 8 local calls, targeted 15/16 vs broad raw 6/16; deterministic lookup 16/16 per host. No live paid provider proof.

## Phases 7–9: practical exact-query throughline

[Matched native and actual local model evidence](docs/evidence/research-economy-phase9-20261228.md). fe45228 adds opt-in schema-only `--catalog` plus one-batch same-snapshot `related` lookup. 696 public Git records, three exact new task workflows per native host; real 44-event Go holdout exact on both. 1,517 vs 5,515 old Windows proxy, strongest stock 1,478. Actual local planner 3/3 each (699 vs stock 540 input tokens), no model fact restatement. 42 focused Go pass events, 12 real local model calls, zero paid. No stable/profile changes.

## Phases 10–12: short and long session economy

[Native proof, actual model failures and file/search repair](docs/evidence/research-economy-phase12-20261228.md). Candidate 5f23e88. Explicit one-shot query, exact integer sum and grouped tuples, order-independent typed catalog/query for real RG events; strict legacy pages retained. Four short queries exact, direct stock wins all. Six long turns: 3,084 evidence proxy vs 30,059 raw-once, optimized stock 3,064; cumulative 11,865 vs 210,413 raw-once. Actual 32 small-model calls fail general planning quality, no auto-router. Real RG 201 vs 5,748 full, inline stock 293, reusable stock 191. 44 Go passes, zero paid, no stable/profile changes.

## Native DeepSeek file/search tranche

[Actual DSH Workbench + observer and native wire receipts](docs/evidence/research-economy-phase13-20261228.md). Source 757bd24, opt-in context-only patch can coexist with Workbench without transformations. Actual native read/grep/glob broad 51,390B vs targeted 411B; same six scope skips, exact three facts per arm. Actual two serialized request bytes 58,805→7,143, fixture transport only. Observer-off native text and wire byte equality; 7 receipts, one unknown failure, no source retained. Actual skip-only Workbench stats not persisted. Windows shell regression + six Windows/Linux Go passes. No paid or active profile changes.

## Phase 14: batch exact selection

Candidate b36ab5b: compact exact multi-ID lookup reduces repeated predicate and projection labels, one scan, explicit missing/absent and atomic bounds. [Native Windows/WSL proof](docs/evidence/research-economy-phase14-20261228.md): 831 public history records; long evidence proxy 32,422 to 20,628, optimized stock 20,471. 48 actual Go event records and failure controls exact. Stable/active profiles unchanged, no inference.

## 1.6.4-dev.1 installable preview

Qualified candidate aff3212, actual Windows and WSL side-by-side install; stable unchanged. Fixed missing/stale canonical Windows setup helpers and exact ownership migration. Native installed query and rollback passed 17 Windows + 11 WSL checks. [Delivery receipt](docs/evidence/1.6.4-dev.1-delivery.md); no paid inference.

## December 29 source reconciliation

[Canonical Main and historical source disposition](docs/evidence/source-reconciliation-20261229.md): complete qualified 1.6.4-dev.1 development source and evidence integrated; actual stable Windows/WSL 1.6.3 remains installed, side-by-side preview verified. No stable promotion or profile activation.

## 2027-01-02: Windows stable maintenance 1.6.3+windows.2 (Deck #54)

Fixed a real native ordinary-output fidelity defect: after a complete preview followed by a quiet partial line, the recovery header could be inserted between the two halves of that line. Both idle folds and final compaction now preserve incomplete prefixes/suffixes; completed records still fold. The independently generated original is recoverable with the existing full-recall command. Two focused regressions and five affected filter checks passed. No change to accounting, privacy, output retention, permissions or provider routing.

Matched Windows native `terminal Store` on the actual installed stable version and the isolated corrected build: direct 35,556 bytes, stable view 35,881 (split line), corrected 35,892 (intact line; different recovery-path length), exact raw recall and stderr/exit in both; measured wrapper overhead 51.0 vs 71.9 ms over a 4,142.5 ms producer, recall 28.7 vs 19.7 ms. This unique-output workload expands, not saves. On the matched mixed workload (250 identical messages plus 700 distinct records) direct raw 42,556 bytes, retained stable view 35,952 (split line), installed new native view 35,910 (intact, same 250-fold count), both full recall byte-exact. Initial visible-byte reduction 6,604 vs 6,646; once full recall is charged, net is negative by the view size. Wrapper overhead 206.2 vs 263.6 ms over 4,145.1 ms direct, recall 21.6 vs 29.8 ms. Single local measurements, not provider tokens or billing.

Installed Windows CLI and existing Codex profile through normal scoped installers; actual both binaries SHA-256 `005a84a600f8e16b3992573023932ea65f2dfe9bce5d997152e557093f9ec42e`; version readback 1.6.3+windows.2; Codex doctor confirmed managed native runtime/receipt; hooks.json and user PATH unchanged. Independently executed the changed path from the installed Codex binary, without provider inference. Fresh Codex host trust/loading is not claimed. All other profiles remain untouched, and 1.6.3 public release and 1.6.4-dev.1 preview remain separate. Stable build derived from the retained exact 1.6.3+windows.1 source and these two filter changes plus local version string; no unrelated preview promotion. Previous stable package retained for rollback. New package: `outputs/builds/Lodecut-1.6.3-windows.2/package`.

## 2027-01-02: Windows maintenance 1.6.3+windows.3 (Deck #56)

Actual successful native Git history was incorrectly treated as a diagnostic stream because ordinary commit subjects contained words such as "failure" and "expected". The raw supplement copied eight history records and added 1,533 bytes. Known-success raw supplementation now retains the existing early full-recall handle and the original byte stream, but selects explicit severity/logger/stack/compiler diagnostics rather than historical word matches; a fast dated-history record recognition avoids the expensive matcher on those records. Failed or unknown outcomes and compact/structured behavior retain their original diagnostic contract. This is not arbitrary elision: the original stream still follows and is stored byte-exact.

Matched actual native Store workloads on Windows stable 1.6.3+windows.2 and corrected candidate, separate disposable recall states: real Git history 28,198 raw, 29,731 → 28,534 displayed (1,197 fewer generated bytes; eight false diagnostic rows → zero); installed Codex profile reproduced 28,517 displayed, all 28,198 recovered exactly. A success with 800 dated history-like records and a late real warning: 85,644 raw, 87,106 → 86,074 displayed; old excerpt omitted the late warning after filling the cap; new excerpt surfaced it. Failed command: 36,081 merged native stream, exit 7 unchanged, both recover exactly and retain the late ERROR and actual stderr; 36,541 vs 36,552 visible due to 11-byte candidate path difference. Repetitive workload: 28,033 raw, 198 vs 209 visible (same fold and exact recall, path difference). Store with captured stderr intentionally combines the streams; matching used direct merged output with deterministic producer flush. Three interleaved real Git trials median direct 40.2 ms, stable 79.7 ms, candidate 88.1 ms (8.4 ms increase in this sample). No latency-speedup, model billing or universal token savings claim; unique raw output remains slightly expanded for its recovery handle, and full retrieval must be charged. Six focused tests passed, with exact recall and actual native success/failure/repetitive paths.

Installed CLI and existing Codex native profile through normal scoped packages, Windows 1.6.3+windows.3 actual SHA-256 `ea3b9e347cecabfb26eea5e4d8cbdece16be65481e725c0b7622e6220b5aa278`; targeted doctor/receipt and actual installed native Store path passed. Hooks and user PATH byte-identical; no other profiles or public stable release modified. Fresh host hook loading not independently claimed. Exact stable maintenance source is the retained prior windows.2 source plus these scoped filter/supplement/test changes and local version string; no preview promotion. New retained package `outputs/builds/Lodecut-1.6.3-windows.3/package`; prior windows.2 available for rollback.
