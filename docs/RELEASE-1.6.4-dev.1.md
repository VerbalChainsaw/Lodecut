# Lodecut 1.6.4-dev.1 installable preview

This candidate packages the Dec 28 research into one usable CLI and native integration upgrade. Stable 1.6.3 is the rollback baseline. No paid inference, daemon, auto-profile rewrite or universal provider-savings claim.

## What is useful now

- Query-first for known evidence: keep tiny tasks direct; ask native filters for the narrow data you need. When a costly command must complete once and its output will be needed later, use `run --query` with exact projection/aggregation in that same command.
- Late unknown facts: `run --catalog`, then one `recall HASH --lookup` per real question. Preserve exact full original; no producer replay. Compact `select` operation groups many IDs and requested fields once. Exact absent, duplicate and missing-vs-null semantics.
- Text/log investigations: compact `--pick`, match counts, exact context/recall. Selective structured preview tolerates later large rows safely; oversized/exhaustive/unsafe output stays raw.
- Optional **DeepSeek Harness observation-only** overlay measures actual finalized read/grep/glob text bytes without altering Workbench, adding tools or sending data to a provider. Use `lodecut setup dsh prepare DIRECTORY` to emit the observation patch; select `lodecut-dsh-observe.patch.yml` through the documented native harness startup. Do not enable competing compression overlays. This is not full model input accounting.
- Updated native Windows and Unix Codex installed skills explain actual selection and recovery; [Focus guide](../skills/lodecut-focus/SKILL.md) includes exact JSON examples. No additional startup AI call.

Benchmarks: [Phase 14](https://github.com/VerbalChainsaw/Lodecut/blob/5f780ef99150acafd8059fa6d280c04297739aae/docs/evidence/research-economy-phase14-20261228.md) long evidence 32,422 → 20,628 estimated proxy tokens; optimized stock 20,471. [Native DSH observation/targeting](https://github.com/VerbalChainsaw/Lodecut/blob/aa07cdd0b99c716389bb0921125f2efb6ca8c0f1/docs/evidence/research-economy-phase13-20261228.md): same real SDK/Workbench exact facts, broad 51,390 → targeted 411 visible bytes, same scope skip count. Not authenticated model usage or billing. Direct optimized stock still wins some tasks.

## Install and use

**Windows x64**: verify ZIP against SHA-256 sidecar; extract into a new folder. Open PowerShell 7 there:

```powershell
$sha = (Get-FileHash .\src\lodecut.exe -Algorithm SHA256).Hash
.\scripts\install-cli.ps1 -PackageRoot (Get-Location).Path -ExpectedBinarySha256 $sha
lodecut version
lodecut setup plan install codex claude pi
lodecut setup install codex claude pi
lodecut doctor
```

Choose only the hosts you actually use. The CLI installer now owns both Windows Codex setup scripts as well as the executable and its assets, so setup works from the actual installed CLI. It preserves existing ownership manifest and unrelated PATH; host setup preserves settings, validates changes and keeps one displaced configuration. If only trying the candidate without touching working profiles, run extracted `src/lodecut.exe` directly, or use the same installer `-TargetRoot EXPLICIT_CANDIDATE_DIRECTORY -NoUserPath`. Fresh host sessions/trust still apply. For Windows Codex standalone installed skill/hook, the package includes scripts/install.ps1; native setup can invoke the supported route. See [installation](INSTALLATION.md).

**Linux x64 / WSL**: verify with sha256sum -c, extract into a new folder, run ./lodecut version and ./lodecut setup; select native hosts. Keep Windows and Linux profiles/stores independent. For side-by-side trials use the exact extracted executable with the desired local state. Roll back by reinstalling the checksum-verified previous 1.6.3 package with this candidate's canonical CLI installer (pass the extracted 1.6.3 folder as PackageRoot) and the previous host installer. This does not delete retained evidence. Do not launch a competing hook or replace a working live session mid-task.

Quick example (a previously captured human JSON/NDJSON producer with keys id/status/path):

```text
lodecut run --catalog -- EXECUTABLE ARG...
lodecut recall HASH --lookup '[["select","id",["a","b"],["status","path"]]]'
```

Substitute actual command, hash and selectors; each query is a single JSON argument. See the Focus guide for syntax, fallback and exact tuple interpretation. `lodecut savings --opportunities` exposes measured opportunities. Do not equate byte estimates with provider billed tokens.

The candidate is for supported host paths verified in its delivery receipt; native Mac/ARM execution and fresh authenticated model comparison are not claimed. Public stable tag/active profiles do not change merely by packaging a preview.
