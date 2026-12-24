# Ponytail audit: auto-config, ownership, local failures and logging

Base `b26bfb8d96ba0ca22ff61fd2926f97ef39e42ee4`. Lodecut configures local host adapters, compresses eligible terminal output and retains recoverable exact evidence; expected use is one developer with concurrent host processes. Loaded Ponytail Audit, Director Engineering Cycle and Center Audit. Read-only audit/reproduction first: setup selection, config edit/backup/receipt/ownership and partial-failure paths, previous Pi/OMP migration, hook input/diagnostic bounds, Pi/OMP async transport. Reused prior dev5/dev6, transactional rollback/migration and lifecycle receipts; no full suite or unrelated provider calls.

## Confirmed findings

1. **Must fix: plan/apply disagree on absent explicit host** (`src/setup.go` selector). Actual base Windows CLI with disposable HOME and PATH lacking OMP: `setup plan install omp` exit 0, actual install exit 1. Both now refuse unavailable explicit host before any change; unchanged automatic install skips absent and profile-only clients.
2. **Must fix: removal strands stale ownership** (same selector). Actual base OMP install, remove disposable client profile, `setup remove omp` exit 0 yet shared executable and receipt owners [omp] remain. Fixed explicit removal traverses owned config even when client folder/CLI is gone; unfiltered removal includes known owners from existing shared receipt. Plan preserves all fixture bytes. Existing ownership validation, backup and removal ordering retained. Malformed receipt fails preflight, not guessed ownership.
3. **Must fix: Pi/OMP local transport failure is quiet** (`src/pi_extension.ts`). Actual base Pi SDK loader and core shell/extension chain with only fixture executable temporarily renamed: raw exact, no receipt, no warning. Fixed repeated missing-hook calls raw exact, no false receipt, one categorical stderr warning: "Lodecut pi hook unavailable (local reply unavailable; savings not confirmed)". Local spawn/input/timeout/exit/invalid/oversize reply use same bounded warning path; blank successful response remains normal. No paths, commands, exception detail, stderr, output or payload in warning; no UI/model injection. Finished observer failure after candidate does not falsely promise text reverted. Stop accumulating output when response finished. Other transport branches reviewed but not all induced.
4. **Existing ownership integration**: exact generated dev6 prior template accepted in addition to dev5 for Pi and OMP, using existing exact-text and LF/CRLF ownership matcher. Copilot/OpenCode previous template paths preserved. No marker-only adoption or arbitrary user-edit replacement.

No new daemon, gate, broad refactor, paid/model calls or public release. Existing multi-host apply reports earlier-host effects on failure, not a cross-host transaction; per-host ownership/backup ordering not replaced. Prior rollback and lifecycle receipts reused. Existing malformed/oversize hook-input and diagnostic ledger protections verified rather than rewritten. No other defect elevated without evidence.

## Native changed-path proof

[Auto-config probe](../../scripts/verify-autoconfig-hardening.py): fully disposable native home/temp/PATH; absent explicit plan/apply refuse, stale explicit and automatic remove clean exact owned fixture, preview is unchanged, malformed Qwen config stays byte-exact. Malformed and >16 MiB synthetic Pi inputs fail open. Runtime JSONL consists exactly of hook_input_invalid and hook_input_oversize events (id/time/event/app only); sensitive sentinel absent from stderr and ledger.

[Pi native transport probe](../../scripts/verify-pi-footer.mjs) --transport-only: actual SDK loader, native Bash/core tool call, native extension chain and finalized dispatch. Missing local shared executable fixture, repeated failure, exact raw preserved, no false receipt/model notice, one warning. [Migration probe](../../scripts/verify-pi-migration.py): actual dev6 generated Pi+OMP fixture, alternate LF/CRLF, modified file refusal plan/apply, normal exact upgraded binary, repeated stable install and clean remove. Exact dev5 variant retained. Probe isolation now includes TEMP/TMP/TMPDIR as well as HOME/USERPROFILE/APPDATA/LOCALAPPDATA, avoiding historical shared-runtime or global temp sweep effects. No live profiles edited by this lane.

| OS | Exact tested executable SHA-256 |
|---|---|
| Windows x64 fixed | ac5cbccf54142b8995e9d4e8307aa8e74db5fb03cda09b0c0b687537ea1e501f |
| Windows baseline | fb117b3b476c804299d9d56d5495d4da42920494ac719fcfa30f10456084ef10 |
| WSL Linux x64 fixed | 360922491a7b05291be114bd01cbbc5abf066e0e3ebf911b54b6ee694d89ef85 |
| Linux prior exact dev6 generated adapter | 3d53b96fe366a10960c9ab3b56ebfdf99b3c142591778bbfaf2317ea253f21a3 |

All three changed-path probes passed both OSes. Existing focused Windows Go setup/ownership/discovery tests TestAgentSetup, TestUnifiedSetupConfigSafety, TestCopilotOldConfigUpgrade, TestOpenCodeOldConfigUpgrade, TestGuidedHostDiscoveryAndCustomHomes passed (7.146s). Linux crossbuilt ELF actually ran on native WSL; no macOS or ARM claim. Root owns integration, normal install and real installed receipts.
