# Paired RTK-Codex workload audit

Windows PowerShell, Python 3.11+, tiktoken (the measured report used 0.14.0), Git, Node/npm, pytest, Go and tsc are required. The audit uses disposable directories and a private per-run RTK state directory. It never rewrites the installed Codex profile.

Run from the canonical checkout with an immutable candidate executable and its companion auto.ps1. Preserve the historical v1.1.0 published Windows ZIP at outputs/builds/RTK-Codex-v1.1.0-win-x64.zip. The ZIP supplies only the unchanged repository-suite source fixture and its historical engine, preserving the old workload shape instead of measuring a changed test suite.

~~~powershell
python -B scripts/workload-audit/audit.py --candidate src/rtk-codex.exe --output outputs/reports/fidelity-new
~~~

Use --group git, build or stress to rerun an affected group. The build group also contains the ten same-run Tee controls. Reuse the same executable with --resume if interrupted. The output-directory candidate digest guards continuation. Keep another directory for a different build.

The original local aggregate evidence, when present, is read from outputs/reports/fidelity-audit-2026-12-21/evidence. Use --baseline-evidence to point to a separately preserved copy. Baseline counts are historical and labeled as such. The freshly measured raw result is the comparator for each case. Live Git repositories can change; the receipt records stability. Git status and history are read-only in user repositories. Git mutation occurs only in newly created conflict and rich-history temporary fixtures.

## What the audit measures

The matrix comprises 20 Git cases, 15 paired build/test cases, 10 same-run Tee cases, 21 stress cases, and a supplementary noisy npm assertion fixture from the live-session audit. It preserves the original defect-triggering fixtures, including structured formats, warning-only long logs, Unicode, synthetic secrets, binary, invalid UTF-8, and output beyond the filter limit. The fixture-local pytest.ini isolates discovery from the owner’s home-directory pyproject.toml, which otherwise scanned sibling temporary directories and reproduced a collection race on both raw and wrapped runs. All measured token counts use o200k_base and include the actual executable-path recall hint.

The independent view decoder expands repeated blocks, numeric templates, typed successful records and Git author dictionaries. It checks original facts before and after expansion, validates critical diagnostic lines, and compares expanded normalized output when possible. A differing independent run can contain different elapsed test times or terminal formatting. The same-run Tee captures and deterministic direct-filter/Git cases establish stronger byte-exact recovery evidence. Silent successful TypeScript legitimately produces no Tee file.

Full recall is verified locally whenever a hint appears. Those verification reads are separate from the ordinary-task savings denominator. Two recovery scenarios are reported, using all measured full-recall tokens, and charging full recall only when decoded facts are missing. These are modeled costs. Fresh-session receipts measure actual model-triggered recovery and account for additional tool turns. Neither output-token measurements nor these scenarios establish billing savings on their own.

The report stores counts, SHA-256 digests, status and factual coverage. It does not publish raw private Git output or log data.
