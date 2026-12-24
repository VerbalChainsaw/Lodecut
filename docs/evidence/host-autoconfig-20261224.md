# Host discovery and native qualification, 2026-12-24

Director requested guided native configuration for major CLI harnesses. Isolated owner branch fix/host-autoconfig-20261224 began at 7ad37982c99bc1241d97d5c12a0abe15650964cd. No changes to the active profiles, publication, provider billing, or remote CI. This receipt supersedes the Gemini replacement claim in the historical [Everywhere host matrix](everywhere-apps.md).

## Decisions and actual defects

1. Native executable discovery and explicit profile selection are distinct. Existing profile-only discovery treated a stale or unselected profile as a detected active host and allowed accidental WSL installation for an inherited Windows executable. The new read-only setup hosts reports native PATH, profile presence and unsupported limits separately. Unnamed install chooses only native CLI paths; named profile-only Desktop/custom installation remains possible but is not proof of a loaded session. Known foreign paths are refused for explicit install. An empty automatic install fails; a selected unsupported host or same-file profile overlap fails before any host is changed. Keep existing native trust, backup and installer contracts.
2. Gemini CLI 0.65.0 has no successful AfterTool result replacement. Actual installed HookRunner/createHookOutput and executeToolWithHooks turn a deny into execution_failed. With the same completed real PowerShell producer (11,982 UTF-8 bytes, exit zero), baseline Lodecut generated 8,271 bytes and a blocking deny; successor returned no hook replacement, retained all 11,982 bytes, and native getBlockingError was false. Successor recorded one raw and zero changed results. Background, clipped or ambiguous previews are incomplete, not measured full originals. Auto install is observe-only, never reports compression or changes native status. Gemini's documented GEMINI_CLI_HOME/.gemini setting was ignored by baseline; real custom profile native load/removal now succeeds without writing default profile.
3. Pi 1.10.0 supports native tool_result text replacement with original tool status and exact retained payload. Baseline setup ignored PI_CODING_AGENT_DIR; custom directory now selected, leaving the independent OMP default untouched. Actual installed native DefaultResourceLoader and Bash tool executed fixture: original 11,950 bytes to 8,012 bytes on Win (32.95% reduction), 7,979 WSL (33.23%); actual emitted recall command recovered exact original, both exit zero. Normal setup/remove used custom profile only. Raw extension events can represent clipped/error/structured/unknown provenance; do not count them as complete comparable streams.

Options considered: (a) treat profile presence as proof and install all, which risks the wrong user's or foreign profile; (b) native CLI path plus explicit custom profile and existing preflight, adopted; (c) launch every host to detect support, rejected because this may initiate sign-in, provider calls or a new active session. Gemini: deny replacement, precommand rewrite, or native observe-only; only observe-only preserves native behavior without new execution/permission semantics. DSH: upstream RTK binary override, a separate opt-in native content-only plugin, or explicit local CLI. Override incompatible; no automatic DSH replacement is claimed in this lane.

## Current actual local inventory

| Host | Windows | WSL native |
|---|---|---|
| Claude | CLI 2.1.357 (prior native local mock result and Desktop 2.1.355 are reusable) | Not on PATH |
| Codex | CLI 0.179.0 (existing native hooks and release qualification) | CLI 0.175; prior actual native receipt |
| Gemini | 0.65.0 actual HookRunner + producer observe-only qualified | Inherited Windows shim ignored |
| Pi | 1.10.0 native custom loader/real producer, exact recovery | 1.10.0 native custom loader/real producer, exact recovery |
| Copilot | Native CLI 1.0.100; contract fixtures pass; isolated loopback BYOK fixture timed out after 45 seconds, no fresh native hook/session qualification | Not on PATH |
| OpenCode | Configuration profile exists; no native CLI on PATH; contract fixture only | Not on PATH |
| Qwen, OMP | Neither native CLI/profile discovered; contract/fixture only | Not on PATH |
| DSH | 0.3.0-rc.4; existing native upstream RTK Workbench package 1.3.2 present (not evidence enabled/loaded) | Windows shim ignored |
| Hermes | 1.0.0+1179; no automatic Lodecut path qualified | Not on PATH |

DSH is DeepSeek Harness, not a model or standalone inference endpoint. Installed Workbench's rtkPath interface calls upstream rewrite, pipeline, methods, trust and hook claude operations unavailable in Core. DSH SDK actual native tools/post-execute supports content-only replacement while preserving canonical execution value, and native PowerShell/Bash schema identifies exitCode, stream truncation and spill paths. A separate explicit native plugin must qualify the final tools/result output and exact recovery, conflict/no-double-compression, raw/failed/clipped and programmatic consumer controls before shipping. Do not overwrite Workbench or claim standalone DeepSeek provider integration. Hermes replay of 104 actual valid JSONL terminal results showed 77,638 -> 78,282 proxy tokens; all three exact retained views expanded from intentional evidence supplement, so generic auto filtering is not suitable.

## Primary contracts and native proof

- Installed Gemini CLI bundle native HookRunner, AfterToolHookOutput.getBlockingError, executeToolWithHooks; native gemini-cli custom home utility and docs shipped with the package.
- Pi installed SDK DefaultResourceLoader and Bash execution, package's native PI_CODING_AGENT_DIR resolver and extension events; actual load, successful text replacement, exact retained result, remove workflow on Windows/WSL.
- [Copilot CLI hooks](https://docs.github.com/en/copilot/how-tos/copilot-cli/customize-copilot/use-hooks): current native binary detected, no fresh model-path assertion.
- [OpenCode plugin docs](https://opencode.ai/docs/plugins/): only source contract/fixture on this machine.
- Installed DSH SDK dsh-tools README / contracts / events and dsh-tool-pwsh render/index source. Existing dsh-rtk-workbench docs/reference.en.md documents upstream executable expectations. Read-only package metadata only; not an instruction to alter the profile.
- Reproduction scripts are local ignored outputs/reports/gemini-native.mjs, gemini-proof.py, pi-native.mjs, pi-proof.py, copilot-native.py, wsl-hosts.txt in this exact worktree. The generated data is a synthetic long terminal fixture and independent actual local shell producer, no user session transcript or provider request. Remaining native host coverage is explicitly unknown rather than claimed.

Resume by integrating this branch with the owner's independent lifecycle/metrics work. Keep this receipt and existing [dev3 regression](dev3-full-regression.md) and [installer rollback](installer-rollback-20261224.md) evidence. Use the normal packaged or native setup entrypoint only after the integration owner qualifies it; inspect setup hosts, then preview named intended hosts and review host trust before fresh sessions. No change to active profiles in this lane. Use Lodestar's project handoff when accessible, and project-local AGENTS/INDEX plus director-engineering-cycle, codeplan2, Center Audit and Ladder Audit for the next native boundary qualification; no service dependency introduced.

Final targeted Windows package tests passed in 10.250s; WSL executed the rebuilt native Linux test binary and all eight selected named tests passed. These are targeted host/configuration and adapter-boundary checks; not a new complete release suite.
