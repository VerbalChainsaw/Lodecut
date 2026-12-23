# Installation and upgrade: RTK-Codex 1.3.0 candidate

The published Core is still 1.2.1. Any 1.3.0 trial ZIP is for disposable
verification until the final source, binary and checksums are qualified.

## Select the correct package

RTK-Codex Core is a Windows x64 Go executable and installer. Normal use needs
PowerShell 7.2+ for the Codex adapter, the relevant host agent, and no separate
Go, Node or legacy RTK installation. Building from source needs Go 1.26.12+;
the fixture suite needs its respective development tools. Verify the exact
archive against the SHA-256 sidecar and extract the whole ZIP into a durable
folder. Do not mix files between versions. Only the separate Full build carries
the upstream legacy engine; see [third-party terms](../THIRD_PARTY.md).

```powershell
Get-FileHash -LiteralPath .\RTK-Codex-v1.3.0-core-win-x64.zip -Algorithm SHA256
Expand-Archive -LiteralPath .\RTK-Codex-v1.3.0-core-win-x64.zip -DestinationPath .\rtk-1.3.0
Set-Location .\rtk-1.3.0
.\src\rtk-codex.exe version
```

## Codex (CLI and Desktop on the same profile)

For an approved ordinary install from the verified extracted ZIP:

```powershell
.\scripts\install.ps1
```

Use `-CodexHome <absolute profile>` to select a different profile, or set
CODEX_HOME. The installer writes its owned skill and hook; confirm the exact
hook in the actual Codex profile, review/trust it using the host controls
(Codex CLI `/hooks`), then start a fresh session. A successful file installation
does not establish native hook execution until a fresh supported command runs.
Check `git status` and a small recognized test, then a long test/repeated run,
failing test, and the stated recall command. Only the intended profile changes.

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
3. Move the installed file out of `skills/rtk-output`. The installer skips a
   missing file, writes the new one and records it.
4. Run the normal installer. Do not edit `.rtk-install.json`, and do not use
   `-AdoptExisting`: it has no effect when there is a record.

To uninstall the selected Codex adapter using the matching installer:

```powershell
.\scripts\install.ps1 -Uninstall
```

Unrelated hooks and retained output remain intact. To prove the package with
no changes to normal settings, supply a disposable `-CodexHome` instead.

## Claude Code

```powershell
.\src\rtk-codex.exe claude install
.\src\rtk-codex.exe claude uninstall
```

The separate Claude adapter selects CLAUDE_CONFIG_DIR, or the user's
`~/.claude` directory; it does not install the Codex hook. It registers its own
hooks, program and view script. Where rules permit, a plain test/build command
keeps its original text and its output passes through the view. Keep the host
permission rules in force. Review the added hooks in Claude Code and start a
fresh session. On Windows PowerShell the configured folder should not contain
spaces; use Git Bash or raw output for unsupported paths. The uninstall
retains stored output. See [the adapter's existing behavior and limits](FEATURES.md#claude-code).

## Additional agents

```powershell
.\src\rtk-codex.exe agent install gemini
.\src\rtk-codex.exe agent uninstall gemini
```

Replace `gemini` with `qwen`, `copilot` or `opencode` for the selected agent.
The installer owns only RTK's integration. Host installation, enabling and
supported result replacement are still separate concerns. The post-command
mechanism does not rewrite the producer; Qwen cannot replace a failing result.
Check exact host capability and version before enabling any integration.
Cursor/Grok Build are not an independent supported rewriting route.

## Use, recall and privacy

Run normal shell commands such as `npm test` or `go test ./...`. A compact
view has a recovery command. Copy its actual path and ID, or query:

```powershell
$rtk = "$HOME/.codex/skills/rtk-output/rtk-codex.exe"
& $rtk recall ID --grep 'error|warning' --context 2
& $rtk recall ID --full
& $rtk recall --all --grep 'error'
```

`recall --all` searches the current project folder's retained outputs.
`recall-everywhere` has an explicitly broader scope; use it only as needed.
The exact full recovery is of the original stream stored by RTK. It is not
a substitute for re-running a command when the environment has changed.
For secrets or output consumed by a program, append `# raw` to bypass supported
automatic processing. Detection of credential shapes is not universal.
Retained output survives uninstall unless you deliberately remove it; see
[retention controls and recovery](RUNBOOK.md).

The optional local usage monitor is a separate explicit installation. No
background monitor is required to use RTK.
