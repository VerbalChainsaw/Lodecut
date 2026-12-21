# Operations

## Requirements and install

Use Windows x64, PowerShell 7.2+, Node 22+ on PATH, and Codex with hooks enabled. The installer needs a shell-compatible absolute path to node.exe. A normal Program Files install with Windows short filenames works. If unavailable, choose a space-free Node installation. Paths containing unsupported shell expansions are rejected. The target defaults to CODEX_HOME or the current user’s .codex directory.

Run scripts/install.ps1 from the extracted ZIP. The installer preserves other hooks and never edits config.toml. Review the specific pre.cjs command via /hooks or Settings → Hooks, then start a new session. If the app shows Modified, check the displayed command and the target Codex home. Use the fresh-session probe in the [README](../README.md). A discovered hook alone is insufficient evidence.

## Upgrade and recovery

Rerun the installer for upgrades. Only use -AdoptExisting to take ownership of a known, matching pre-manifest prototype after reviewing local files. Managed files with unexpected changes are refused. Preserve edits and reconcile them before retrying. Install and uninstall use atomic file replacement and best-effort rollback on caught failures. A power loss can leave a mixed install. If interrupted, disable the hook and compare the manifest with the extracted release before repairing. Never delete the whole hooks file.

Append # raw to bypass one PowerShell command. To suspend the integration, disable its hook in Codex or set CODEX_RTK_DISABLE=1 before launching Codex. Run scripts/install.ps1 -Uninstall to remove managed files. Existing recall data is preserved. If the hook is disabled, the optional manual wrapper still works until uninstalled.

## Source verification and packaging

~~~powershell
./scripts/prepare.ps1
node --test tests/adapter.test.cjs
./tests/install.ps1
./scripts/package.ps1
~~~

The failure.fixture.cjs file is intentionally failing. Run the named suite to avoid treating the fixture as an acceptance failure. Verify the SHA-256 file against the ZIP, extract into a clean directory and test with an isolated -CodexHome. Keep the default profile separate from all clean-install experiments. Publish from the reviewed main commit with the matching tag, archive and checksum. Download both from the release, compare hashes and test the extracted installer.
