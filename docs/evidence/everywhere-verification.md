# Everywhere candidate verification (review-only)

**Runtime source under test:** c73166109052c7c83e09c7fd131d117631f97e3e, descended from public main 6404f98a10a8e2541e0eb4bc78e0b3e0f05293db. The final bundle includes this code unchanged plus this receipt. No push, tag, release, license change or real user-profile installation occurred for Job 4.

## Built distributions

All five architecture builds used Go 1.27.5, CGO_ENABLED=0, go build -trimpath -buildvcs=false -ldflags="-s -w". Packages used existing Windows and extended native archive builders; package checksums and embedded executable hashes matched at assembly. All five archives have zero broken relative documentation file links.

| Platform | Execution evidence | Qualified executable SHA-256 | Local candidate archive SHA-256 |
|---|---|---|---|
| Windows x64 | Ran native Codex hook and Node producer, upgrade, installer and app fixture | 74298675f78d9b2ea7520b7dcf4e501146df149d190f38f21792037ec01c94d7 | e265b40273a1d9e6f4da4c40c3faad338a7151f0783a0f20b561cedd47243b78 |
| Linux x64 / native WSL 2 | Ran Linux ELF; Codex and Claude native Bash hook fixtures | 8a3a2bcd1dd40b2da70472b32214abafc30a02daf057b55db2579b9f6c0debe8 | 7d984ba985c411cdb2726e3490e9e568a7fabafb81bbc26a688e5c39a0e41003 |
| Linux arm64 | Ran actual arm64 ELF in QEMU 10.2.1 user emulation on x64 WSL; **not physical ARM** | f9cd5c28a14ee91be170660dd001f530e2c8b35f5a3dfda75b797c5027b906d2 | 034ce3db0377175370ac49e693cf40b915123bdbe83e2a7588bdc037e8b86c96 |
| macOS x64 | Built only, no native Mac available | 8cc50c8bb1f064e301cc2dce533e97aff83ae8b90b28a1cff8426f2731bcef51 | 1b7c47e1eeb96ac35c6769ea3398755a461b2f7182e27645511fe34d04a19dee |
| macOS arm64 | Built only, no native Mac available | a8445474da35647add24636696688e2972f1669b433c61d896dda77771e5f6f4 | 5214da21281b470b440aa1e8c07e14dfa8bba6d9afc77e5ef50e3372fbb83abc |

The existing MIT license and separately licensed Full engine terms are unchanged from the base. No paid CI, account, external service, telemetry, model call or new daemon is required.

## Changed behavior and actual acceptance

| Requirement | Delivered and observed |
|---|---|
| Unified setup | Windows and WSL temporary-profile preview only, selection, install, repeat install, remove; exact displaced config backup; refuses malformed selected config before applying adjacent change. Windows package-root recovery text; no permission grants added. Actual 1.4 release ZIP SHA matched 7c5a463...4df7; installed Windows Codex+Claude in temporary profiles, captured a 4,520-byte original, 231-byte compact view and exact full recovery before and after candidate upgrade. Installed candidate binary hashes match. Linux published 1.5 x64 upgraded to candidate in native temporary profiles, original exactly recovered. Old OpenCode 1.4/1.5 and Copilot generated configuration migrate without overwriting substantive edits. |
| Native store separation | Native Linux state and installation profile in /tmp; WSL /mnt/c path rejected, no directory written. Forced unsafe state returns byte-identical raw terminal output. Windows existing named mutex and POSIX flock remain native. Shared/network paths refused rather than unsafe multi-OS writes. |
| Real command semantics | Windows extracted Core smoke, installed hook -> real Node via PowerShell -> matching success, byte-exact recovery, repetitive failure details, raw bypass, native Git, uninstall. WSL x64 controlled host events through configured Codex and Claude Bash hooks ran 180 real Node tests twice (10 then 11 view lines), then failing invocation (35 lines), exit status 1 and unique failure retained. Narrow recall found fact 179 on every run. Claude explicit existing ask rule for npm test left it raw, as intended; alternate npm run test exercised pipe. Raw and unrelated settings preserved. ARM64 emulated setup/install/repeat/doctor/actual Bash producer/recall/remove worked through both Codex and Claude hooks. |
| Logs and savings | WSL x64 actual fixture: 6 changed runs, 2 failures, 6 charged narrow recalls, one unmeasured bypass. 47,195 original measured bytes -> 3,752 presented + 1,960 retrieval bytes = 41,483 net measured bytes. Codex/Claude grouped under same hashed project, zero rejected receipt files; no model tokens or billing claim. Native Pi and OMP contract fixture demonstrates negative total after full recall, not inflated savings. |
| Doctor | All eight installed Windows temporary adapter markers and native executable receipts matched; WSL Codex and Claude matched; absent hosts identified, receipt count and native state status reported. Read-only, not proof of native hook trust or active model session. |
| Find one fact | New recall --all --about query ranks retained current-project output, outputs exact source ID/line, tests multi-term rank and unrelated-project exclusion; recall-everywhere explicitly broadens scope. Bounded existing originals, no new FTS/embedding service. |

## Application matrix

"Ran it" means documented native tool/host or actual configured hook pipeline with local fixture events and real commands, not an autonomous model session. See [primary host contracts and why exclusions exist](everywhere-apps.md).

| Context Mode Engine host | Windows | Linux/WSL | Result |
|---|---|---|---|
| Codex | Ran installed hook + actual PowerShell Node output | Ran native hook + actual Bash Node output; arm64 emulated | Native pre/post/session hooks; command executes. |
| Claude Code | Ran actual install/upgrade; focused Go hook scenarios | Ran native installed Bash hook + actual npm; arm64 emulated | Native pipe/post/session hooks; no new allow/ask/deny changes. |
| Gemini CLI | Built; installed/removed temporary profile; focused event fixture | Built | Native AfterTool; no live Gemini host session. |
| Qwen Code | Built; installed/removed temporary profile; focused event fixture | Built | Success replacement, failure raw. |
| Copilot CLI | Built; temporary configure/remove, event and migration | Built | Completed shell result, host-declared failure reason. |
| VS Code Copilot | Built only via shared Copilot contract | Built only | Modern shared Copilot hooks; legacy local harness not claimed. |
| OpenCode | Built; exact old plugin migrate/remove, event contract | Built | No native OpenCode process in this check. |
| Pi | **Ran it** with installed Pi 1.10.0 extension loader/native Bash, 180 actual tests: 7,026 -> 404 characters | Built | Exact recovery, actual failure, raw/structured/incomplete/nested results untouched; text and duplicate structured result updated together when eligible; exit unchanged. |
| Oh My Pi (OMP) | Built; installed and exercised documented shaped event with real producer output: 7,026 -> 405 chars; native OMP absent | Built | No native OMP session claim; raw for errors/incomplete/nested. |
| Kiro | Not possible for automatic safe result replacement | Not possible | Observational post hook cannot replace completed output; pre-wrapper changes args seen by host rules. Explicit manual CLI remains. |
| ZCode | Not possible for automatic safe result replacement | Not possible | Same documented host limitation; no automatic replacement that weakens permission semantics. |

Pi/OMP exact final fixture: each 1 changed, 4 raw, 1 host-declared failure counted without fake exit, 1 full recall charged, net negative (-476 and -478 bytes). Both temporary install/remove succeeded.

## Historical 1.4.0 provenance and comparable replay

Exact public tag source 55cfe5fb4d0043683caaf25af49fd6a1bb12a722 cannot run GOOS=linux go vet ./src (exit 1: undefined syscall.NewLazyDLL at recall.go:190). The previously supplied producer 1.3 benchmark build script explicitly invokes a Go overlay; recovered mkoverlay.py SHA-256 ac85281cd71f048e3394ab79224ad8a827d6204d92bf4f6479a4b7fd4a02c414, stubbing Windows API references and replacing Windows mutex with Linux flock. Exact original 1.4 Linux executable/overlay hash is not included in the public source or supplied 1.4 kit. Original 57.9% is producer-reported, NOT a reproducible unmodified native Linux build result. Branch docs correct this while preserving original tag.

Reconstructed 1.4 source using recovered earlier overlay, built ELF c5c66ae9a20c0cf5ded15e1fe394a41548cb058a5418d079ccf372a8f50d424c (not the missing original binary). Replayed the exact recovered 376 records (47 commands x 8 states; manifest 3e73cc906a98046af666c89fc098c2d40d136a127d6e0c0c26ef5316ea19be63), historical order, Bash hook+pipe and same clipping (failure 10,000 chars; successful host >30,000 uses 2,000 char preview), o200k_base tokenizer via tiktoken. Candidate is unmodified native Linux x64. Environment/path/tokenizer implementation differences can change reference token counts. No causal model task or billing estimate.

| Replay | Original tokens | View tokens | Output reduction | Piped | Returned recall handles | Recall mismatches |
|---|---:|---:|---:|---:|---:|---:|
| 1.4.0 producer reported, exact binary missing | 267,095 | 112,341 | 57.9% | not independently established | not independently established | producer reports 0 |
| 1.4.0 overlay reconstruction | 267,095 | 113,567 | 57.48% | 344 | 170 | 0 |
| Everywhere exact candidate Linux ELF | 267,095 | 113,128 | 57.65% | 344 | 171 | 0 |

All returned handles fully verified against the original text using historical newline normalization. Fetching **all** full handles costs 185,391 additional tokens for candidate, yielding 298,519 total vs 267,095 baseline. Stress cost, not real use or net savings; normal narrow retrieval costs much less. Runtime savings tracks actual observed retrieval bytes and labels estimated tokens. Original corpus recovered from supplied 1.3 benchmark handoff, not in public repo. Candidate and reconstructed overlay score files included as aggregate evidence without raw outputs. Use scripts/workload-audit/replay-claude.py capture CORPUS NATIVE_BINARY CAPTURE.json then score CAPTURE.json SCORE.json with tiktoken; for historic overlay Linux executable naming add --program-name lodecut.exe. Historical 57.9% not reproduced exactly; candidate 57.65% measured in controlled corpus. No new competitor model-session comparison.

## Command and verification receipt

- Go 1.27.5 cross-build windows/amd64, linux/amd64, linux/arm64, darwin/amd64, darwin/arm64: 5/5 builds; matching architecture/hash and package checksums.
- Integrated Windows focused Go: go test ./src -run '^(TestPortable|TestUnifiedSetupConfigSafety|TestNativeCodexSetupSafety|TestOpenCodeOldConfigUpgrade|TestCopilotOldConfigUpgrade|TestAboutSavedRanksProjectAndKeepsExactRecovery|TestHookObservation|TestClaude(Hook|Pipe|View|Setup)|TestAgentSetup|TestAgentHooks|TestSetupReplacesRTKForClaude|TestSetupReplacesRTKForAgents)' -count=1: exit 0; 20 named cases, one designed Windows skip for native Unix Codex (PowerShell real package checked). Earlier dedicated native WSL accounting/retention and setup/migration focused cases passed. Legacy optional Full tests require excluded vendor executable and did not run successfully; not a Core pass. No full suite.
- scripts/smoke-core.ps1 -Zip [candidate win-x64 ZIP]: PASS.
- Actual release 1.4 temp install, unified preview/install/all-app configure/doctor/savings/malformed input/uninstall: PASS. Native Linux published 1.5 -> candidate original recovery: PASS. Native Unix setup and storage guard/unsafe-state raw fallback: PASS. QEMU arm64 package install/upgrade/run/recall/remove: PASS under emulation.
- Native Pi/OMP fixture against final SHA 74298675...94d7: PASS (Pi native loader; OMP shaped event only).
- replay-claude.py capture and score: both candidate and reconstructed overlay 376 rows, zero recall mismatches. No raw corpus/user-local output committed.
- Windows/WSL package relative Markdown links checked across all five distributions: zero missing. No Mac runtime, no native ARM hardware, no real model calls. Direct installed Windows executable gives package-root recovery guidance for setup; use extracted package.

## Comparative choices and remaining limits

Current local Context Mode Engine supports eleven documented agents, broader indexed file/tool retrieval and integrated installation. Its [agent documentation](https://contextmode.ai/docs/engine/agents), [installer](https://contextmode.ai/docs/engine/install) and [benchmarks](https://contextmode.ai/docs/engine/benchmarks) are primary sources; its Elastic-licensed code/text was not copied. Lodecut adds native safe terminal adapters for 9 named environments including shared VS Code; 2 lack safe replacement. Native discovery/preview, per-host config backups, bounded local diagnostics and recall-inclusive savings fill adoption gaps. Ranked project recall reduces need to know exact search term; lexical bounded terminal output, not persistent FTS5, web/file sandbox, MCP gateway, conversation memory, embeddings or provider service. These lie outside local terminal adapter scope; broader platform introduces another authority/dependency. Actual comparative model-task completion and adoption remain unknown.

Other known limits: Mac built only; physical ARM unavailable; optional agents besides Pi not natively run for this precise candidate, OMP shaped fixture only; custom shared Pi/OMP environment override intentionally not automatically selected to avoid cross-wiring. Host permission/trust remains host-controlled; native event simulation not proof of model loading. User-edited generated files refused rather than overwritten. Setup is per-host atomic config replacement with exact preimage checks and one last displaced copy, not an all-host transaction or lock on independently editing apps. Logs bounded and local, not comprehensive tracking when hosts omit events, clips or status, disable hooks, hit caps. Output tokens are recorded replay measurements; runtime tokens approximate bytes/4, not tokenizer or bill. No guarantee of subscription savings. Exact original overlay binary remains unavailable. Harmless trailing blank line in embedded Pi extension is whitespace-only diff advisory, not functional defect.
