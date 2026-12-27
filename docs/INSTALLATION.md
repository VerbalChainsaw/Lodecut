# Installation and upgrade

## Unified setup

Start with the unified setup host discovery and preview. It reads local profiles and executable discovery without writing or invoking a model. In a complete extracted Windows Core package use `.\src\lodecut.exe`; on native Linux/macOS use `./lodecut`. Windows x64 and native WSL Linux x64 have current standalone proof; the 1.6.1 Linux arm64 and macOS x64/arm64 downloads passed [checks on GitHub's hosted machines](https://github.com/VerbalChainsaw/Lodecut/actions/runs/51750210920), without a live Claude Code or Codex session. See [current release notes](RELEASE-1.6.2.md).

```text
lodecut setup hosts
lodecut setup
lodecut setup plan remove
lodecut setup install codex claude
lodecut setup remove codex claude
lodecut doctor
lodecut savings
lodecut savings --project
```

Omit host names to install only hosts with a native executable on PATH, or select individual hosts explicitly. Profile presence alone is not proof of a working CLI or hook. An explicitly named profile-only Desktop/custom host can be configured without claiming a loaded session; a known foreign Windows CLI inherited in WSL must be replaced on PATH by the native executable. If you explicitly request installation for an undetected or unsupported host, setup returns a failure before applying selected changes. No host selected for installation also returns failure. Optional names: gemini (observe-only), qwen, copilot (also modern VS Code Copilot shared harness), opencode, pi, omp. Gemini respects GEMINI_CLI_HOME/.gemini, Pi respects PI_CODING_AGENT_DIR. DSH/DeepSeek requires a separate explicit native startup overlay (below); Hermes has no qualified automatic adapter. See the [current host verification](https://github.com/VerbalChainsaw/Lodecut/blob/v1.6.1/docs/evidence/host-autoconfig-20261224.md). Setup validates all selected configurations before applying, preserves other configuration and permission rules, and keeps one exact displaced config copy under each profile's .lodecut-backups. If a file cannot be parsed, the preview/apply refuses the affected action before changing it. The operation applies per host, not as one cross-app transaction. If another app changes its configuration between preflight and commit, retry with the preserved configuration. A repeated install does not rewrite a byte-identical configuration. Host hook trust remains a native host decision.

Use independent native Linux/WSL and Windows agent profiles; the project itself may be on a mounted drive. Never share config/state on Windows-mounted or network filesystems. Lodecut refuses those storage locations to avoid incompatible cross-OS locking. Uninstall keeps eligible evidence.

The Claude profile folder itself may be a symbolic link or a Windows junction to a local folder; hooks and rules keep the path you use. Links below it, and links to a network folder, are refused.

Windows needs PowerShell 7.2+ and the complete package; a binary copied out of that package is not a substitute for the existing PowerShell installer. Pi and OMP support successful complete native shell output via local extension; Kiro/ZCode do not have safe automatic post-result replacement within this design. [Exact host limits and primary references](evidence/everywhere-apps.md).

## Select the correct package

The [1.6.1 release](https://github.com/VerbalChainsaw/Lodecut/releases/tag/v1.6.2) contains Windows x64, Linux x64 and arm64, and macOS x64 and arm64 packages. Always choose the matching platform and architecture; verify each SHA-256 sidecar. The Windows package contains a Go executable and PowerShell installer. Normal use needs
PowerShell 7.2+ for the Codex adapter, the relevant host agent, and no separate
Go, Node or legacy RTK installation. Verify the exact
archive against the SHA-256 sidecar and extract the whole ZIP into a durable
folder. Do not mix files between versions. Only the separate Full build carries
the upstream legacy engine; see [third-party terms](../THIRD_PARTY.md).

```powershell
Get-FileHash -LiteralPath .\Lodecut-v1.6.2-core-win-x64.zip -Algorithm SHA256
Expand-Archive -LiteralPath .\Lodecut-v1.6.2-core-win-x64.zip -DestinationPath .\lodecut-1.6.2
Set-Location .\lodecut-1.6.2
.\src\lodecut.exe version
```

### Windows canonical command (avoid stale inherited PATH)

After verifying and extracting a Windows release, use its included CLI installer once. It updates a single stable program location and normalizes only owned Lodecut entries in User PATH; host-specific setup remains separate. Run this from the extracted package (requires PowerShell 7.2):

~~~powershell
$sha=(Get-FileHash .\src\lodecut.exe -Algorithm SHA256).Hash
.\scripts\install-cli.ps1 -PackageRoot (Get-Location).Path -ExpectedBinarySha256 $sha
lodecut version
lodecut doctor
~~~

Verify the archive first; hashing an unverified download alone proves nothing. For the one-time adoption of a legacy Lodecut program directory, inspect its actual previous binary and other files, then supply its exact accepted SHA-256 with -ExpectedLegacyBinarySha256. Following upgrades verify the ownership receipt automatically. The canonical program folder is not a versioned extraction, so long-lived shells that already resolve that location no longer retain a stale executable across upgrades. Old processes that inherited other versioned entries may need a fresh shell; do not restart a user agent automatically. This operation preserves optional RTK executable, all state, and unrelated PATH entries, and rolls back owned changes on failure. An unfiltered doctor reports any mismatch between PATH and verified managed host bytes. A native WSL login shell uses its own Linux executable; a non-login Windows-to-WSL command must explicitly use the native user bin path or start a login shell.

## Native Linux, including WSL, and macOS

Download the archive and matching SHA-256 sidecar from the [1.6.1 release](https://github.com/VerbalChainsaw/Lodecut/releases/tag/v1.6.2). For Linux x64, run:

```bash
sha256sum -c Lodecut-v1.6.2-core-linux-x64.tar.gz.sha256
tar -xzf Lodecut-v1.6.2-core-linux-x64.tar.gz
./lodecut version
./lodecut setup
./lodecut setup install codex
./lodecut doctor
```

On Linux arm64 substitute the linux-arm64 archive name. On macOS substitute macos-x64 or macos-arm64 and verify with shasum -a 256 -c; the previous 1.6.1 macOS builds passed [checks on GitHub's hosted Macs](https://github.com/VerbalChainsaw/Lodecut/actions/runs/51750210920), without a live Claude Code or Codex session. Use setup install claude instead for Claude Code, or list both hosts if you use both. Run only the installer for the host you use. Codex uses CODEX_HOME or ~/.codex; Claude Code uses CLAUDE_CONFIG_DIR or ~/.claude. Use a native Linux profile, including in WSL, not a shared Windows profile. Review hooks in the host and open a fresh session. Re-run the installer for upgrades; use ./lodecut codex uninstall or ./lodecut claude uninstall to remove the corresponding integration. Retained evidence and unrelated hooks remain. The Linux Codex wrapper accepts supported simple literal commands; quotes, shell expansions, compound commands and pipes remain host-controlled. Pi now has a qualified native WSL extension/producer check; other optional Linux hosts are not qualified as live-host support. The Windows usage monitor is not included in the Linux package.

For a pre-publication 1.6.1 candidate, upgrade using the checksum-verified public archive once available; the same version string may refer to distinct candidate bytes. Do not transplant just an executable from a different package. To roll back use the retained prior archive and its normal host-specific removal/install instructions. Earlier working data remains; do not delete recall state merely because a package is replaced.

## From RTK-Codex (Windows)

For an existing RTK-Codex 1.3.0 installation, run the Lodecut installer directly; do not uninstall the existing adapter first. For each app the installer

- points the hooks to Lodecut, and removes the allow rules of RTK-Codex in Claude Code. The two are never active together.
- deletes the files that RTK-Codex installed. In Codex an edited one stops the installation before anything changes, see
  [an edited SKILL.md](#an-edited-skillmd). The other installers preserve edited files; customized dedicated RTK Copilot/OpenCode files must be moved outside host discovery and their desired settings reapplied manually.
- moves the kept outputs along, so `recall ID` still opens them. The recall commands printed in older conversations name
  a program that is gone: use the ID with the new one.
- leaves every other hook and setting as it is.

Then trust the three hooks once in Codex, because their command is new, and start new sessions. Commands that end in
`# rtk-evidence`, `# rtk-stderr`, `# rtk-pages` or `# rtk-repeat` still work, and so do variables that start with
`CODEX_RTK_`. An installed usage monitor needs `scripts/usage-monitor/install.ps1` once more; its measurements stay.

## Windows Codex (CLI and Desktop on the same profile)

From the extracted, checksum-verified ZIP:

```powershell
.\scripts\install.ps1
```

Use `-CodexHome <absolute profile>` to select a different profile, or set
CODEX_HOME. The installer writes its owned skill and hook; confirm the exact
hook in the actual Codex profile, review/trust it using the host controls
(Codex CLI `/hooks`), then start a fresh session. The hook takes effect in a fresh session after the host enables it. A supported command can display a Lodecut view and its recall reference; raw output is normal for unsupported or unprofitable results. Only the intended profile changes.

For upgrades, re-run the installer from the new verified ZIP. It preserves
unrelated hooks and checks current owned-file hashes. If it says a managed
file such as SKILL.md changed, compare the file to its installed receipt and
preserve the local changes; deliberately reconcile the edited asset instead
of overwriting it or deleting the install receipt. `-AdoptExisting` is only
for known owner-managed prior prototype installations, not a blanket override
for a changed tracked asset. An upgrade or
uninstall also works while the installed program still runs: the old program is
moved to the folder for temporary files, and the next installation deletes it.

### An edited SKILL.md

The installer records the SHA-256 of every file it owns and refuses to replace
a file that changed. To keep the edit and upgrade:

1. Bring the edit into `src/SKILL.md` of the new package.
2. Copy the installed file to a dated file outside the Codex profile, and check
   that the copy has the same SHA-256.
3. Move the installed file out of `skills/lodecut-output`, or out of
   `skills/rtk-output` when you come from RTK-Codex. The installer skips a
   missing file, writes the new one and records it.
4. Run the normal installer. Do not edit `.lodecut-install.json`, and do not use
   `-AdoptExisting`: it has no effect when there is a record.

To uninstall the selected Codex adapter using the matching installer:

```powershell
.\scripts\install.ps1 -Uninstall
```

Unrelated hooks and retained output remain intact.

## Windows Claude Code

```powershell
.\src\lodecut.exe claude install
.\src\lodecut.exe claude uninstall
```

The separate Claude adapter selects CLAUDE_CONFIG_DIR, or the user's
`~/.claude` directory; it does not install the Codex hook. It registers its own
hooks, program and view script. Where rules permit, a plain test/build command
keeps its original text and its output passes through the view. Keep the host
permission rules in force. Review the added hooks in Claude Code and start a
fresh session. On Windows PowerShell the configured folder should not contain
spaces; use Git Bash or raw output for unsupported paths. The uninstall
retains stored output. See [the adapter's existing behavior and limits](FEATURES.md#claude-code).

## Additional agents (Windows)

```powershell
.\src\lodecut.exe agent install gemini
.\src\lodecut.exe agent uninstall gemini
```

Replace `gemini` with `qwen`, `copilot` or `opencode` for the selected agent.
The installer owns only Lodecut's integration. Host installation, enabling and
supported result replacement are still separate concerns. The post-command
mechanism does not rewrite the producer; Gemini is observe-only because its native deny hook turns a successful result into failure. Qwen cannot replace a failing result.
Check exact host capability and version before enabling any integration.
Cursor/Grok Build are not an independent supported rewriting route.

## DeepSeek Harness (native explicit opt-in)

Use the actual DSH CLI (not a bare DeepSeek provider API). On a native machine with DSH 0.3.0-rc.4 and a durable Lodecut package, prepare the overlay:

~~~text
lodecut setup dsh prepare ABSOLUTE_OUTPUT_DIRECTORY
dsh --profile PROFILE --patch ABSOLUTE_OUTPUT_DIRECTORY/lodecut-dsh.patch.yml --dump-config
dsh --profile PROFILE --patch ABSOLUTE_OUTPUT_DIRECTORY/lodecut-dsh.patch.yml
lodecut savings --app dsh
~~~

Select your actual DSH profile. Use the generated patch only at startup; no profile file, gateway, credentials, or running session is altered by preparation. Disable the existing native RTK Workbench using the host's own controls before choosing Lodecut; the Lodecut plugin remains idle if it detects an enabled Workbench in the native loader graph. Do not layer them or replace the Workbench executable with Lodecut Core. Omitting the patch on the next normal start unloads Lodecut and leaves retained evidence intact. Moving/upgrading the executable requires preparing a new dedicated overlay directory; the tool refuses to overwrite edited overlay files.

The plugin only changes model-facing text of complete successful foreground local Bash/PowerShell results. Canonical structured execution value, producer, permissions, exit status, nested/programmatic calls, failures, clipped output, stderr, unknown and unprofitable outputs remain under the host's control. Actual Windows native loader and producer passed exact recovery, conflict and negative checks; native Linux DSH was not installed for an equivalent host execution check. [Exact DSH qualification](https://github.com/VerbalChainsaw/Lodecut/blob/v1.6.1/docs/evidence/dsh-opt-in-20261224.md).

## Use, recall and privacy

Run normal shell commands such as `npm test` or `go test ./...`. A compact
view has a recovery command. Copy its actual path and ID, or query:

```powershell
$lodecut = "$HOME/.codex/skills/lodecut-output/lodecut.exe"
& $lodecut recall ID --grep 'error|warning' --context 2
& $lodecut recall ID --full
& $lodecut recall --all --grep 'error'
```

`recall --all` searches the current project folder's retained outputs.
`recall-everywhere` has an explicitly broader scope; use it only as needed.
The exact full recovery is of the original stream stored by Lodecut. It is not
a substitute for re-running a command when the environment has changed.
For sensitive or machine-consumed output, append `# raw` to bypass Lodecut processing and its retained copy. The calling agent can still see terminal text. Detection of credential shapes is not universal.
Retained output survives uninstall unless you deliberately remove it; see
[retention controls and recovery](RUNBOOK.md).

The optional local usage monitor is a separate explicit installation. No
background monitor is required to use Lodecut.


## Standalone CLI (every shell-capable client)

No host registration is required to use Lodecut explicitly. Verify and extract the complete release for your platform. On Windows keep the package in a durable user-owned directory; add its `src` folder to your user PATH (not a system directory or admin elevation). Open a fresh terminal and run `Get-Command lodecut` and `lodecut version`. Preserve the complete package since its native Windows Codex installer uses the adjacent scripts.

On Linux/macOS put the executable in a native local user bin directory already on PATH, e.g. `~/.local/bin/lodecut`; inspect any existing file before replacing it, and retain the previous verified archive for rollback. Verify `command -v lodecut` and `lodecut version`. For native hooks run `lodecut setup hosts`, preview the named active host, install with the normal setup command, then `lodecut doctor --host HOST`. No hook trust is bypassed and no other profile is auto-enabled.

```sh
lodecut run -- npm test
lodecut run --raw -- your-program --json
lodecut setup hosts --json
lodecut doctor --host codex
```

The explicit route does not change agent configuration. `--raw` directly inherits streams without retention or accounting; uninstall the standalone copy from the user bin directory only if it is the file you installed. Existing managed host adapters use `setup remove HOST` and leave retained output intact. Gemini's native hook is observe-only; Hermes, Cursor, Grok Build, Kiro, ZCode and any shell-capable harness lacking a safe native replacement route can use this standalone CLI instead. DeepSeek Harness has its distinct explicit overlay; don't stack it with RTK Workbench.
