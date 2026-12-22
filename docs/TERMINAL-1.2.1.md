# RTK-Codex 1.2.1 qualification

## Architecture

The native PreToolUse hook can rewrite a literal shell invocation before execution. It has no general-purpose supported way to replace a completed arbitrary tool result. A PowerShell script containing assignments, multiple statements, data pipelines or redirection therefore remains under its original shell semantics. Splitting independent calls at the caller's batching boundary gives the hook separate opportunities. Retain complex and machine-consumed commands as raw.

Literal ripgrep searches with explicit line numbers now qualify for a reversible path-grouped presentation. A successful producer runs once. The codec checks the flat path, line and match grammar, preserves the order and row bytes, reconstructs the candidate, and saves the original only if the reduction clears a conservative cost threshold. Small results, unsupported rows, nonzero exits, previewed output or unverified retention remain raw. The full original and narrow query are available through the real printed handle. Native `rg --heading -n` is often a more economical planned command. When the target is known, native capture and a narrow query is usually cheaper still.

The optional observation ledger records invocation decisions and native stream-byte completion counters. It explains an unsupported or compound bypass and tracks missing completion observations. It cannot substitute for a model-visible output comparison. Git and legacy wrapper paths record decisions. Search, Store, View and Pages count stdout only; Stderr and Repeat can count both streams. The observer keeps the actual transcript comparison and recovery accounting separate. See [local usage monitor](../scripts/usage-monitor/README.md).

This release incorporates RC2 stderr evidence, structured pages and explicit scoped snapshot reuse, together with the RC3 patched Go toolchain, host-shell resolver and installation/rollback hardening. Distribution is Windows Core.

## Reproducible workload evidence

The integrated executable SHA-256 is `0e28dbc17c39a1555f82afcf1cd1fce653d74079dbe846bb284bd1d37f0d5826` (Go 1.26.12, Windows amd64). All 67 workload exits matched, all 3,577 checked facts survived, all 18 required byte-exact controls passed, and there were zero decoder errors or missed facts. Live repository contents vary between runs. The same-run Tee controls are the exact-byte check for dynamic producers. The long diagnostic fixture fell from 18,058 to 3,812 initial tokens. The previous 31 ordinary-workload baseline was about 3.7% savings. The very large structured/machine controls remained raw.

The focused [search benchmark](../scripts/workload-audit/search-activation.py) uses bounded synthetic files, actual ripgrep, sorted deterministic output, the actual PowerShell wrapper and native recall. Counts use o200k_base and include the initial request and returned text. Full reconstruction and separately executed full recall are fidelity verification, with task-required lookup costs listed separately.

| Workload | Rows | Raw | Native heading | RTK initial | RTK reduction |
| --- | ---: | ---: | ---: | ---: | ---: |
| Short | 6 | 246 | 180 | 246 | 0% |
| Ordinary repeated paths | 42 | 1,648 | 1,038 | 1,165 | 29.3% |
| Diverse paths | 80 | 3,126 | 3,128 | 3,126 | 0% |
| Long repeated paths | 1,440 | 56,042 | 31,768 | 31,929 | 43.0% |

For the long search under a **modeled** 4,096-token visible cap, the compact view plus a narrow lookup cost 4,225 tokens and returned the exact middle fact. The planned native capture/query cost 67 tokens because the fact was known in advance. Native heading and raw capped results alone cannot supply a missing middle fact. The full-output and capped workloads are different cost comparisons.

Thirty interleaved hook launches per command and arm compared RC3, 1.2.1 with observation enabled and 1.2.1 with observation disabled. Incremental enabled-versus-disabled median latency was 0.44–1.14 ms across four command families on the qualification host. The comparison measures native hook launch, excluding child-producer and model response time.

Fresh normal trusted Codex execution verified automatic search and unittest stderr, an exact narrow lookup for each, a raw read and a raw pipeline. All six statuses and the task answer matched. The verified full-original comparison after recorded retrieval costs was 3,206 net tokens for search (38.2%) and 509 for stderr (32.7%). The installed executable matched the qualified digest and native observations included six decisions and two complete matching stream receipts. Full originals, actual model-facing recorded tool results and retrieval request/result tokens were counted. The fixture validation is separate from routine usage. See the [portable receipt](evidence/v121-validation.json).

A second fresh session verified all three reversible pages (140 exact records, including large decimal strings, missing fields and nulls) and two actual snapshot polls with the exact unchanged reference. All six tool statuses matched and five producer completions across both sessions matched their recorded decisions. Pages saved 3,668 of 8,741 original tokens after continuation costs (42.0%). Repeat saved 2,166 of 5,430 after lookup (39.9%). Across the two controlled sessions the four qualified modes saved 9,549 of 24,128 original terminal-evidence tokens after observed retrieval costs (39.6%).

## Build and verify

```powershell
./scripts/build.ps1
go test ./src
go vet ./src
node --test tests/adapter.test.cjs
./tests/install.ps1
python scripts/usage-monitor/scan_test.py
python scripts/usage-monitor/report_test.py
python scripts/usage-monitor/collect_test.py
python scripts/usage-monitor/hook_observations_test.py
python scripts/workload-audit/audit.py --candidate src/rtk-codex.exe --output outputs/reports/qualification
python scripts/workload-audit/search-activation.py --candidate src/rtk-codex.exe --output outputs/reports/search-qualification
./scripts/package.ps1 -ExpectedBinarySha256 (Get-FileHash src/rtk-codex.exe).Hash
```

See [runbook](RUNBOOK.md) for hydration of the optional local vendor engine, extracted Core smoke, rollback, and publication checks. Local derived monitor reports and transcripts remain outside the repository. Qualification is a terminal evidence utility measurement. Model context reuse, session totals and billing require separate evidence.
