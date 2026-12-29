# Lodecut documentation

Current Core: [1.6.3 platform downloads and SHA-256](https://github.com/VerbalChainsaw/Lodecut/releases/tag/v1.6.3); [1.6.2 archive](https://github.com/VerbalChainsaw/Lodecut/releases/tag/v1.6.2); [1.6.1 archive](https://github.com/VerbalChainsaw/Lodecut/releases/tag/v1.6.1); [1.6.0 archive](https://github.com/VerbalChainsaw/Lodecut/releases/tag/v1.6.0).

[Product and use cases](https://verbalchainsaw.github.io/VerbalChainsaw/lodecut/) · [Quick guide](https://verbalchainsaw.github.io/VerbalChainsaw/lodecut/guide.html) · [Evidence and limits](https://verbalchainsaw.github.io/VerbalChainsaw/lodecut/evidence.html)

## Start here

- [1.6.3 release notes](RELEASE-1.6.3.md)
- [1.6.2 historical release notes and standalone CLI](RELEASE-1.6.2.md)

- [Install, upgrade and uninstall](INSTALLATION.md) — Codex, Claude Code and optional hosts.
- [Command reference and host limits](FEATURES.md) — automatic behavior, explicit views, repeated runs and recovery.
- [Focus routing](../skills/lodecut-focus/SKILL.md) and [Codex output guidance](../src/SKILL.md) for Engineering Agent Repairs, 29 December 2026, priority 3. Direct filtering takes precedence for known fields. On Windows with stable 1.6.3, public `git log -100 --oneline v1.6.3` returned 7,364 bytes. Three subject matches with one neighboring line on each side cost 662 bytes via `rg -C1` and 1,037 via focus plus recall. All nine lines and the full recovered output matched. Use focus when retaining a public snapshot justifies the extra context.
- [Configuration, local storage and privacy](RUNBOOK.md) — operation, retention and troubleshooting.
- [Evidence and boundaries](EVIDENCE.md) — scoped observed output reduction and what it does not measure.
- [Full research, verification and competitive comparison](RESEARCH.md)
- [Windows installer atomic rollback and concurrent edit evidence](https://github.com/VerbalChainsaw/Lodecut/blob/v1.6.1/docs/evidence/installer-rollback-20261224.md)
- [Dev.3 full regression qualification](https://github.com/VerbalChainsaw/Lodecut/blob/v1.6.1/docs/evidence/dev3-full-regression.md)
- [Center Audit: Claude exact recovery, preview and metrics](https://github.com/VerbalChainsaw/Lodecut/blob/v1.6.1/docs/evidence/center-audit-20261224.md)
- [Claude compound terminal result gap and matched replay](https://github.com/VerbalChainsaw/Lodecut/blob/v1.6.1/docs/evidence/claude-compound-results.md)
- [Live savings display (Windows)](https://github.com/VerbalChainsaw/Lodecut/blob/v1.6.1/scripts/usage-monitor/README.md#live-savings-display-windows) - on-demand local view of native receipt accounting.
- [Optional Windows usage monitor](https://github.com/VerbalChainsaw/Lodecut/tree/main/scripts/usage-monitor) — independent local accounting; no requirement to install it.
- [Third-party terms](../THIRD_PARTY.md) — what Core contains and the distinct Full engine terms.

## Lodecut 1.6.1

- [1.6.1 release notes and package guide](RELEASE-1.6.1.md)

## Lodecut 1.6.0

- [1.6.0 release notes and package guide](RELEASE-1.6.0.md)
- [CodePlan2 / reverse decision on native state](DECISIONS-EVERYWHERE.md)
- [Native agent compatibility matrix](evidence/everywhere-apps.md)
- [Portable diagnostics, logging and savings](evidence/portable-metrics.md)
- [Final candidate hardening receipt (historical evidence)](evidence/everywhere-final-hardening.md)

## Qualified 1.6.0 implementation

- [Windows/Linux reliability and paired exact search evidence](https://github.com/VerbalChainsaw/Lodecut/blob/v1.6.0/docs/evidence/successor-20261223.md)

## Maintainer and historical reference

[Development and distribution](https://github.com/VerbalChainsaw/Lodecut/blob/main/docs/DEVELOPMENT.md) · [Project architecture](https://github.com/VerbalChainsaw/Lodecut/blob/main/docs/DESIGN.md) · [Plan](https://github.com/VerbalChainsaw/Lodecut/blob/main/PLAN.MD) · [Progress](https://github.com/VerbalChainsaw/Lodecut/blob/main/PROGRESS.MD) · [Defects](https://github.com/VerbalChainsaw/Lodecut/blob/main/docs/DEFECTS.md) · [Decisions](https://github.com/VerbalChainsaw/Lodecut/blob/main/docs/DECISIONS.md) · [Handoffs](https://github.com/VerbalChainsaw/Lodecut/blob/main/docs/HANDOFFS.md) · [Release and research archive](https://github.com/VerbalChainsaw/Lodecut/blob/main/docs/HISTORY.md)

- [Cross-harness lifecycle and savings qualification](https://github.com/VerbalChainsaw/Lodecut/blob/v1.6.1/docs/evidence/cross-harness-lifecycle-20261224.md)

- [Latest native host discovery and observed compatibility](https://github.com/VerbalChainsaw/Lodecut/blob/v1.6.1/docs/evidence/host-autoconfig-20261224.md)

- [Native DeepSeek Harness explicit opt-in, loader and exact recall](https://github.com/VerbalChainsaw/Lodecut/blob/v1.6.1/docs/evidence/dsh-opt-in-20261224.md)

- [Native Pi user-only last-result footer](https://github.com/VerbalChainsaw/Lodecut/blob/v1.6.1/docs/evidence/pi-native-footer-20261224.md)

- [Pi final-recipient chain and signed accounting](https://github.com/VerbalChainsaw/Lodecut/blob/v1.6.1/docs/evidence/pi-final-recipient-20261224.md)

- [Data crosswalk: producer, final recipient, recovery and accounting](https://github.com/VerbalChainsaw/Lodecut/blob/v1.6.1/docs/evidence/data-crosswalk-20261224.md)

- [Auto-config, ownership and failure/logging Ponytail audit](https://github.com/VerbalChainsaw/Lodecut/blob/v1.6.1/docs/evidence/autoconfig-hardening-20261224.md)

- [Dev.8 native DSH compound inspection](https://github.com/VerbalChainsaw/Lodecut/blob/v1.6.1/docs/evidence/dev8-dsh-compound.md)

- [Current completion plan](COMPLETION-20261227.md) — universal CLI, native host boundaries, installation and delivery.

- [1.6.2 standalone and setup evidence](https://github.com/VerbalChainsaw/Lodecut/blob/v1.6.2/docs/evidence/standalone-1.6.2.md)

- [1.6.2 distribution and local installation receipt](https://github.com/VerbalChainsaw/Lodecut/blob/main/docs/evidence/1.6.2-delivery.md)

- [Development roadmap: measurable superiority and visual efficiency](ROADMAP-SUPERIORITY-20261227.md)

- [Dev.2 focus and matched local model accuracy](evidence/focus-accuracy-dev2.md)

- [1.6.3-dev.3 candidate notes](RELEASE-1.6.3-dev.3.md) and [storage/compound qualification](evidence/storage-compound-dev3.md).

- [1.6.3-dev.4 candidate notes](RELEASE-1.6.3-dev.4.md), [real-world search/history and DeepSeek evidence](evidence/standalone-targets-dev4.md).

- [Frozen actual corpus and native usage audit](evidence/frozen-native-benchmark.md).

- [Actual file-first image transport proof](evidence/file-first-vision-host.md).

- [Dev.4 native candidate platforms and Windows ARM64 Core](evidence/native-candidate-platforms-dev4.md).

- [Repeated native DeepSeek accuracy/usage and independent Lodestar holdout](evidence/native-paired-deepseek-20261227.md).
- [Dev.5 selective preview notes](RELEASE-1.6.3-dev.5.md), [third-corpus retrieval curve and native request overhead](evidence/retrieval-curve-dev5.md).
- [Matched native Sol, Terra, Luna and DeepSeek Flash model comparison](evidence/native-model-comparison-20261227.md).

- [Root CLI identity and native DSH/focus accuracy repair](evidence/root-repair-20261227.md).

- [1.6.3 actual public and local delivery receipt](evidence/1.6.3-delivery.md).

- [End-to-end token economy research program](research/END-TO-END-TOKEN-ECONOMY.md) (five lanes, exact native and optimized stock controls, SDK proof).

- [Source reconciliation, legacy RTK-Codex and candidate Main](evidence/source-reconciliation-20261229.md).
