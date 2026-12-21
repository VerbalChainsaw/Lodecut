# Index

[Quick start](../README.md) · [Plan](../PLAN.MD) · [Progress](../PROGRESS.MD) · [v1.2 research and release evidence](RELEASE-1.2.0.md) · [Commands](FEATURES.md) · [Defects](DEFECTS.md) · [Handoff](HANDOFFS.md) · [Decisions](DECISIONS.md) · [Runbook](RUNBOOK.md) · [Third-party terms](../THIRD_PARTY.md)

Historical reports are [1.2.0-rc.1](RELEASE-CANDIDATE.md) and the [v1.1 architecture and benchmarks](DESIGN.md). The canonical benchmark scripts are under [scripts/workload-audit](../scripts/workload-audit/audit.py) and [paired replay](../scripts/replay-tool-output.py).

Current Core release: [1.2.1-rc.3](https://github.com/VerbalChainsaw/RTK-Codex/releases/tag/v1.2.1-rc.3). See [measured savings for long investigations](LONG-INVESTIGATIONS.md).

RC2 verification baseline: [1.2.1-rc.2 stderr, paging and snapshot verification](TERMINAL-SAVINGS-RC2.md), [portable measured receipt](evidence/rc2-savings.json).

[RC2 live deployment and continuous monitoring](RC2-LIVE-MONITOR.md).

Prior [1.2.1-rc.1 structured terminal recovery](TERMINAL-EVIDENCE-RC.md) and [portable gold receipt](evidence/terminal-gold.json).

## Local usage accounting

[Usage monitor and accounting contract](../scripts/usage-monitor/README.md). The Director requested real day-to-day net savings tracking. The local user task runs every 15 minutes and writes the current rolling and RC2 deployment-cohort report under the ignored canonical outputs/reports/usage directory. The observer operates independently of the installed adapter.
