# Index

[Public Core 1.2.1 release page](https://verbalchainsaw.github.io/VerbalChainsaw/rtk/), [user documentation](https://verbalchainsaw.github.io/VerbalChainsaw/rtk/guide.html), [release and fidelity evidence](https://verbalchainsaw.github.io/VerbalChainsaw/rtk/evidence.html), and [normalized research brief](https://verbalchainsaw.github.io/VerbalChainsaw/rtk/research.html). The website complements this versioned source documentation; the released ZIP and runtime are unchanged.

[Quick start](../README.md) · [Plan](../PLAN.MD) · [Progress](../PROGRESS.MD) · [v1.2 research and release evidence](RELEASE-1.2.0.md) · [Commands](FEATURES.md) · [Defects](DEFECTS.md) · [Handoff](HANDOFFS.md) · [Decisions](DECISIONS.md) · [Runbook](RUNBOOK.md) · [Third-party terms](../THIRD_PARTY.md)

**1.4.0, the first version called Lodecut**: [release notes](RELEASE-1.4.0.md) and [installation/upgrade](INSTALLATION.md). Documents about earlier versions keep the name RTK-Codex.

**1.3.0**: [release notes](RELEASE-1.3.0.md), [installation/upgrade](INSTALLATION-1.3.0.md), and [changes since 1.2.1](CHANGES-SINCE-1.2.1.md). 

Historical reports are [1.2.0-rc.1](RELEASE-CANDIDATE.md) and the [v1.1 architecture and benchmarks](DESIGN.md). The canonical benchmark scripts are under [scripts/workload-audit](../scripts/workload-audit/audit.py) and [paired replay](../scripts/replay-tool-output.py).

Previous Core release: [1.2.1](https://github.com/VerbalChainsaw/RTK-Codex/releases/tag/v1.2.1). See [qualification, search and coverage architecture](TERMINAL-1.2.1.md), [portable receipt](evidence/v121-validation.json) and [measured savings for long investigations](LONG-INVESTIGATIONS.md). The RC3 qualification is [retained here](evidence/rc3-public-qualification.json).

RC2 verification baseline: [1.2.1-rc.2 stderr, paging and snapshot verification](TERMINAL-SAVINGS-RC2.md), [portable measured receipt](evidence/rc2-savings.json).

[RC2 live deployment and continuous monitoring](RC2-LIVE-MONITOR.md).

Prior [1.2.1-rc.1 structured terminal recovery](TERMINAL-EVIDENCE-RC.md) and [portable gold receipt](evidence/terminal-gold.json).

## Local usage accounting

[Usage monitor and accounting contract](../scripts/usage-monitor/README.md). The local user task runs every 15 minutes and writes the current rolling and deployment-cohort report under the ignored outputs/reports/usage directory. Native decision receipts distinguish bypasses from measurable stream transformations; the observer reconciles them separately from model-visible token comparisons.

[Windows replay and check scripts used for 1.3.0](evidence/claude-test4-20261223/qualification-harness/).

[Industry comparison and matched investigation benchmark direction (2026-12-23)](evidence/industry-comparison-20261223.md).
