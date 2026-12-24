# Claude compound terminal result gap

## Reproduced cause and choice

The installed public Core 1.6.0 binary (Windows SHA-256 `0ac7ebdb5cebbb56ccabb1f732a8b5b22db5e9714fdbcb4dc347aa16917c4080`) recorded 76 actual Claude results, all unshortened: 71 compound, 4 private and 1 host failure. Total 330,635 reported bytes. Match the opaque receipt ID against the session and tool-use identity locally. The actual transcript had duplicate records; deduplicating by receipt identity matched all 76. No matched response had a native persisted-output path; the successful nonempty result text was available to the hook. This was therefore a coverage problem, not primarily host clipping. Common shapes were Git inspection batches, directory/source reads, shell scripts and mixed structured/diff output. Most large results were not one of the existing recognized search/log/path views. No command or transcript data is copied into Git.

CodePlan2 and Reverse CodePlan compare three mechanisms:

- Keep the conservative raw baseline (best when the model needs all exact lines, and for private/structured/source/diff or short output). Cost: no compression on the actual 76 results.
- Intercept or split compound producers before execution, or rerun them as smaller commands. Rejected: changes permission and shell/status semantics; may duplicate side effects. A separate indexing/proxy architecture would add its own persistence and retrieval, more infrastructure and another boundary to verify.
- Use the existing successful PostToolUse result, after the shell runs normally: retain exact original stdout using the existing local content-addressed store, and present a clearly marked head/tail plus complete diagnostic/section lines and their adjacent diagnostic context. Preserve all other response fields and stderr. Explicit range omissions, existing exact recall, no new dependency, no new store, no new permission or host change. Select only profitable inspection output with sufficient lines/bytes; diagnostic-dense input remains whole. Reverse condition: revert the new branch if the independent native client does not adopt the same-shaped updatedToolOutput, if exact recall fails, or if targeted retrieval cost outweighs the measured output reduction.

The new excerpt is limited to successful complete compound terminal inspection text with recognizable command families, >=6 KiB and >=40 lines. Structured detector, private command/output detection, raw opt-out, source file reads, patches, explicit machine formats and masked test status patterns are conservative bypasses, as are nonempty stderr, nonzero status, edit metadata, interrupted/background/image and native persisted-output previews. The new path never learns compile/test success from an aggregate compound exit. It never runs, rewrites, splits or rescans the producer. Existing everyday exact views can still win first for eligible compound results; the prior plain command, native pipe and standalone Codex boundaries are untouched. Global `LODECUT_DISABLE=1` now also skips the Claude adapter. Clip previews with an existing host file are left to the host, not counted as complete retained compound output.

## Matched actual local replay

Read only 76 matching existing result identities; 74 nonempty successful stdout results formed the matched score, 1 host failure and 1 empty result were left out of the token score. Replay the original event payload through exact installed baseline and isolated local candidate, without running its command. Original user records are not changed or persisted into project files. No model call, no network, no live profile writes. Tool output tokens use o200k_base, not Claude provider billing. Recall paths reflect disposable binaries; platform path/name length can shift small totals.

| Measure | Baseline | Candidate |
|---|---:|---:|
| 74 matched successful stdout tokens | 103,114 | 92,315 (-10.47%) |
| 4 actually shortened results | 13,350 | 2,551 (-80.9%) |
| Exact full original recovery for changed results | n/a | 4/4 |
| One actual midpoint single-line retrieval per changed result, including query command | 0 | 327 |
| Matched total after these four retrievals | 103,114 | 92,642 (-10.16%) |
| Fetch every shortened result in full (output tokens only; extra command cost not included) | 0 | +13,350, making this workload worse than raw |

Three Git inspection batches and one other human terminal inspection were selected. Mixed structured/source/private/diff results and uncertain script output were not forced through compression; most calls remain raw. Direct focused native commands can still be cheaper for known-fact questions. This is a matched historical host-output score, not a live-model productivity or cache/billing result.

## Native proof and integration

- Targeted Go tests on Windows: `go test ./src -run 'TestClaudeCompoundHuman|TestClaudeHook|TestEveryday' -count=1` passed. Checks exercise the actual hook and exact recall; raw, private, source, machine, structured, patch, stderr, failure, nonzero, persisted, edit, own recovery and disabled controls.
- Actual disposable native producer once through Windows Git Bash: 15,326 stdout bytes -> 2,402; exact full recall and diagnostic preserved; actual failing producer exit 7 and separate stderr unchanged. PowerShell: 15,530 -> 2,009, same proof. Linux x64 WSL: 15,141 -> 2,375, same proof, Linux executable cross-built with Go and actually executed under Linux.
- No native Claude model calls here. The root session owns separate client adoption/HUD verification, integration, versioning and normal installation; the installed 1.6.0 and public assets are unchanged by this branch.
- The compression result is returned only by `claudeEveryday` or prior `claudeView` / `claudeOversized`: `observeAgentView` receives raw host stdout and selected view before any response. On successful raw fallback with stderr, private optout or edit fields it receives the unchanged stdout+stderr; a separate failure path records host failure; existing pipe path records its own stream/outcome and isn't a second result. A clipped compound native preview returns no replacement, no complete receipt. Preserve these semantics when introducing an informational systemMessage.
- Normal installer and rollback are in [installation](../INSTALLATION.md). Use repo-backed handoff and the existing native Lodecut store only. Do not modify public or installed release based on replay alone.

## 1.6.1-dev.1 native display qualification

Root integrated compound result commit c4ee787 via 20c6d56 and the opt-in display helper. Actual scripted localhost model gateway drove the desktop-bundled Claude Code engine 2.1.355 through real Bash PostToolUse, with no external provider or cost: paired raw request content serialized 19,394 characters versus 2,429 candidate; measured native host stdout 18,901 -> 2,294 bytes (87.9% avoided before retrieval), exactly 18,901 bytes recovered and verified against known fixture and handle digest. Native `system/informational` event contained the numeric user-only notice; the notice was absent from subsequent model-facing request. This proves native transport and adoption, not visual Desktop shell rendering or paid-model savings. Existing standalone CLI 2.1.357 also qualified the documented informational event with a fixture. Native Codex hook with real rg output 18,892 -> 9,808 bytes, 48.1% measured; display off suppresses the message, all reports real zero for unchanged output. Existing affected Go tests passed. No arbitrary toolbar modification, prompt context injection, external provider or CI. Source of exact candidate remains local; public 1.6.0 unchanged. The fixture script retained in ignored outputs/reports/native-claude-local-gateway.py; real user records were not copied.
