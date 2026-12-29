# Lodecut

**Candidate 1.6.4-dev.1:** [installable preview and practical query-first usage](docs/RELEASE-1.6.4-dev.1.md). Stable 1.6.3 remains the public release.

**Cut the noise. Keep the evidence.**

Lodecut is a local terminal-output adapter for coding agents. It reduces repetitive command output, preserves meaningful results, and gives the agent a way to retrieve the original eligible output when it needs more detail. The command still runs every time.

[Download Lodecut Core 1.6.3](https://github.com/VerbalChainsaw/Lodecut/releases/tag/v1.6.3) · [Product page](https://verbalchainsaw.github.io/VerbalChainsaw/lodecut/) · [Installation](docs/INSTALLATION.md) · [Command reference](docs/FEATURES.md) · [Evidence and limits](docs/EVIDENCE.md)

## What’s new in 1.6.1

The [1.6.1 release](docs/RELEASE-1.6.1.md) fixes fresh Claude Code installs, which in 1.6.0 could make an already allowed test command be refused, and adds a savings line in the client (`lodecut display on`), a live savings window for Windows, host discovery and an opt-in adapter for DeepSeek Harness. Linked Claude profile folders and empty settings files work. Gemini CLI is now observed only. The macOS and Linux arm64 downloads passed [install, output and recall checks on GitHub's hosted machines](https://github.com/VerbalChainsaw/Lodecut/actions/runs/51750210920), without a live Claude Code or Codex session. Use an independent native profile and state directory per OS, including WSL. [Previous 1.6.0 downloads](https://github.com/VerbalChainsaw/Lodecut/releases/tag/v1.6.0) remain available.

From the extracted package, `lodecut setup` previews detected apps and changes, `lodecut setup install` applies those changes, and `lodecut setup remove` removes owned integrations. On Windows run `.\src\lodecut.exe` from the complete package; native Linux/macOS use `./lodecut`. Run `doctor` for diagnostics, `savings` for local adapter-byte estimates and `savings --project` for the current project. Use `recall --all --about "WORDS"` to find likely matching facts across retained current-project outputs.

[Setup and host boundaries](docs/INSTALLATION.md#unified-setup) · [Native app coverage](docs/evidence/everywhere-apps.md) · [Local metrics](docs/evidence/portable-metrics.md)

## Who needs it?

- **Developers debugging a difficult problem:** repeated builds and test runs keep the important changes, distinct diagnostics, counts and exit status in view.
- **Agent-assisted exploratory coding:** long logs, broad searches and repeated investigations leave more room in the agent's context for the actual problem.
- **Researchers and data-heavy workflows:** recover an exact line, field or stored original without rerunning an expensive command just to inspect its earlier output.

Lodecut is particularly useful when you do not know which detail will matter until after a command runs. If you already know the exact field or line you need, a direct query or saved output file can be cheaper.

## What it does

| Workflow | Lodecut behavior |
| --- | --- |
| First long run | Groups eligible repeated results while keeping their distinct values. |
| Repeated test, build or lint | Runs the original command, presents changes and meaningful diagnostics, and keeps the exit status. |
| Broad search or structured result | Shows an eligible reversible view; use explicit markers when needed. |
| Missing detail | Uses the printed `recall` reference to read the stored original, without another producer run. |
| Unprofitable, unsupported or machine-directed output | Leaves it raw. |

Lodecut processes terminal text locally. Core needs no extra AI model, service, daemon or upstream RTK executable. It works independently of Lodestar, which stores project context rather than compressing terminal output.

## Install

Windows x64: download the Core ZIP and SHA-256 from the [1.6.3 release](https://github.com/VerbalChainsaw/Lodecut/releases/tag/v1.6.3), compare the hash, extract the entire package, and use PowerShell 7.2 or newer for Codex.

```powershell
.\src\lodecut.exe setup
.\src\lodecut.exe setup install codex
.\src\lodecut.exe doctor
```

Review the three Lodecut hooks in Codex and open a new session. For Claude Code, install its separate adapter:

```powershell
.\src\lodecut.exe claude install
```

[Setup, upgrade from RTK-Codex, uninstall and additional agents](docs/INSTALLATION.md). Existing legacy marker names and variables remain compatible, but new configuration uses `LODECUT_` and `# lodecut-*`.

Native Linux x64 / WSL, native Linux arm64, and macOS x64/arm64: verify and extract the correct tar.gz to a native local directory, then run:

```bash
./lodecut setup
./lodecut setup install codex
./lodecut doctor
```

Install only the agent you use. Review its hooks and start a fresh session. Use a separate Linux profile, never the Windows profile.

## Use it naturally

For any shell-capable client, without an automatic adapter:

```text
lodecut run -- npm test
lodecut run --raw -- your-program --machine-readable
lodecut setup hosts --json
lodecut doctor --host claude
```

The first command may fold eligible completed stdout with exact recall; stderr and exit status are retained. Use raw mode where an exact human or machine stream is needed, for private inputs, redirected binary data, or interactive programs. A standalone command is not an automatic hook or a claim about a provider's billing.


Run ordinary supported commands (`npm test`, `go test ./...`, `rg -n`, `git log -20`). Lodecut handles eligible results without changing the command's intent. Optional explicit views include `# lodecut-evidence`, `# lodecut-pages`, `# lodecut-stderr` and `# lodecut-repeat`.

Copy the actual executable path and recall ID from the returned view. For the default Codex profile:

```powershell
$lodecut = "$HOME/.codex/skills/lodecut-output/lodecut.exe"
& $lodecut recall ID --grep 'error|warning' --context 2
& $lodecut recall ID --from 10 --lines 20
& $lodecut recall ID --full
& $lodecut recall --all --grep 'error'
```

`recall --all` searches retained outputs for the current working folder. Use `# raw` to bypass Lodecut for private data or output consumed by another program. This avoids Lodecut's retained copy; it does not prevent the calling agent from seeing terminal output. Secret recognition is best-effort, not a privacy guarantee.

## Where it works

Codex on Windows (PowerShell) and native Linux (Bash) and Claude Code on Windows and Linux have distinct adapters. Linux rewrites a narrower literal shell grammar; unsupported forms stay raw. Qwen Code, GitHub Copilot CLI, OpenCode, Pi and OMP offer optional result hooks, with different host capabilities. Gemini CLI is observed only. See [exact host coverage](docs/FEATURES.md#agents). Core does not claim support for every agent, tool, operating system or command.

## Understand the savings

Lodecut reduces eligible output text, not every context token or your invoice. In a recorded 376-run workload of tests, builds and lint commands (Claude Code Git Bash form on Linux), the historical Core 1.4.0 producer reports 112,341 output tokens instead of 267,095 (57.9%). The original Linux replay executable is unavailable; an independent reconstruction of the overlay yields 113,567 (57.48%) and zero recall mismatches. This is not reproducible from the unmodified public 1.4.0 Linux source alone. The subsequent prerelease Everywhere Linux ELF independently measured 113,128 output tokens (57.65%) and zero recall mismatches on the same recovered corpus. That measurement predates final 1.6.0 packaging; retrieval cost still matters. [Scope and methodology](docs/EVIDENCE.md) and [full research and comparison](docs/RESEARCH.md). This is not a Windows replay measurement or a prediction for an entire coding session. Small, diverse outputs may see no benefit.

[All user documentation](docs/INDEX.md) · [Configuration and retention](docs/RUNBOOK.md) · [Optional local usage monitor](https://github.com/VerbalChainsaw/Lodecut/tree/main/scripts/usage-monitor) · [MIT license](LICENSE) · [Third-party terms and license scope](THIRD_PARTY.md)
