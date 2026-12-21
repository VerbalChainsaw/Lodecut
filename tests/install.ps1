#requires -Version 7.0
$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest
$installer = Join-Path (Split-Path $PSScriptRoot -Parent) 'scripts/install.ps1'
$source = Join-Path (Split-Path $PSScriptRoot -Parent) 'src'
$root = Join-Path ([IO.Path]::GetTempPath()) "RTK Codex test $([guid]::NewGuid().ToString('N'))"
[IO.Directory]::CreateDirectory($root) | Out-Null
function Assert-True($Condition,[string]$Message) {
    if (!$Condition) { throw "Assertion failed. $Message" }
}
function Expect-Failure([scriptblock]$Test,[string]$Message) {
    $failed = $false
    try { & $Test | Out-Null } catch { $failed = $true }
    Assert-True $failed $Message
}
function Get-Json([string]$File) { Get-Content -LiteralPath $File -Raw | ConvertFrom-Json -AsHashtable }
function Check-UnrelatedHook([string]$File) {
    $config = Get-Json $File
    Assert-True ($config.hooks.PreToolUse[0].hooks[0].command -eq 'echo unrelated') 'Unrelated PreToolUse preserved.'
    Assert-True ($config.hooks.SessionStart[0].hooks[0].command -eq 'echo startup') 'Unrelated event preserved.'
    Assert-True ($config.version -eq 5) 'Unrelated top-level value preserved.'
}
try {
    $testHome = Join-Path $root 'normal home'
    [IO.Directory]::CreateDirectory($testHome) | Out-Null
    $hooks = Join-Path $testHome 'hooks.json'
    $config = Join-Path $testHome 'config.toml'
    Set-Content -LiteralPath $config -Value 'unrelated = true'
    $configHash = (Get-FileHash -LiteralPath $config).Hash
    Set-Content -LiteralPath $hooks -Value '{"version":5,"hooks":{"PreToolUse":[{"matcher":"^Other$","hooks":[{"type":"command","command":"echo unrelated"}]}],"SessionStart":[{"hooks":[{"type":"command","command":"echo startup"}]}]}}'
    & $installer -CodexHome $testHome
    Check-UnrelatedHook $hooks
    Assert-True ((Get-FileHash -LiteralPath $config).Hash -eq $configHash) 'Config and trust left alone.'
    $installed = Join-Path $testHome 'skills/rtk-output'
    $manifest = Get-Json (Join-Path $installed '.rtk-install.json')
    foreach ($name in $manifest.files.Keys) {
        Assert-True ((Get-FileHash -LiteralPath (Join-Path $installed $name)).Hash -eq $manifest.files[$name]) "Payload verified: $name"
    }
    $hookHash = (Get-FileHash -LiteralPath $hooks).Hash
    $installedHook = (Get-Json $hooks).hooks.PreToolUse[1].hooks[0].command
    $output = '{"hook_event_name":"PreToolUse","tool_name":"Bash","tool_input":{"command":"git status"}}' |
        & pwsh -NoProfile -Command $installedHook
    Assert-True (($output | ConvertFrom-Json).hookSpecificOutput.updatedInput.command -like '*rtk.exe*') 'Installed hook produces Git rewrite.'
    $cmdOutput = '{"hook_event_name":"PreToolUse","tool_name":"Bash","tool_input":{"command":"git status"}}' |
        & cmd.exe /d /s /c $installedHook
    Assert-True (($cmdOutput | ConvertFrom-Json).hookSpecificOutput.updatedInput.command -like '*rtk.exe*') 'Installed hook produces Git rewrite under cmd.exe.'
    & $installer -CodexHome $testHome
    Assert-True ((Get-FileHash -LiteralPath $hooks).Hash -eq $hookHash) 'Reinstall keeps exact hook bytes.'
    Set-Content -LiteralPath (Join-Path $installed 'custom.txt') -Value 'user file'
    # An edited owned file must cause upgrade and uninstall to fail without changes.
    Add-Content -LiteralPath (Join-Path $installed 'SKILL.md') -Value 'local editing'
    Expect-Failure { & $installer -CodexHome $testHome } 'Edited owned payload rejected.'
    Expect-Failure { & $installer -CodexHome $testHome -Uninstall } 'Edited owned payload preserved.'
    Assert-True ((Get-FileHash -LiteralPath $hooks).Hash -eq $hookHash) 'Failed operations leave hooks untouched.'
    Copy-Item -LiteralPath (Join-Path $source 'SKILL.md') -Destination (Join-Path $installed 'SKILL.md')
    & $installer -CodexHome $testHome -Uninstall
    Check-UnrelatedHook $hooks
    Assert-True ((Get-Json $hooks).hooks.PreToolUse.Count -eq 1) 'Own RTK hook removed.'
    Assert-True (Test-Path -LiteralPath (Join-Path $installed 'custom.txt')) 'User file preserved on uninstall.'
    Assert-True (!(Test-Path -LiteralPath (Join-Path $installed 'pre.cjs'))) 'Managed payload removed.'
    Assert-True ((Get-FileHash -LiteralPath $config).Hash -eq $configHash) 'Uninstall preserves trust configuration.'
    & $installer -CodexHome $testHome -Uninstall

    # Adopt exactly the pre-existing prototype hook. Do not rewrite its bytes.
    $legacyHome = Join-Path $root 'legacy'
    $legacy = Join-Path $legacyHome 'skills/rtk-output'
    [IO.Directory]::CreateDirectory($legacy) | Out-Null
    $legacyHookPath = Join-Path $legacyHome 'hooks.json'
    $legacyCommand = ($installedHook -split ' ',2)[0] + ' "' + (Join-Path $legacy 'pre.cjs').Replace('\','/') + '"'
    $legacyConfig = @{hooks=@{PreToolUse=@(@{matcher='^Bash$';hooks=@(@{ type='command'; command=$legacyCommand;timeout=3 })})}}
    $legacyConfig | ConvertTo-Json -Depth 10 | Set-Content -LiteralPath $legacyHookPath
    Set-Content -LiteralPath (Join-Path $legacy 'pre.cjs') -Value '// prior prototype'
    $legacyHash = (Get-FileHash -LiteralPath $legacyHookPath).Hash
    Expect-Failure { & $installer -CodexHome $legacyHome } 'Conflicting unmanaged file rejected.'
    & $installer -CodexHome $legacyHome -AdoptExisting
    Assert-True ((Get-FileHash -LiteralPath $legacyHookPath).Hash -eq $legacyHash) 'Adoption preserves prior hook verbatim.'
    & $installer -CodexHome $legacyHome -Uninstall
    Assert-True (!(Test-Path -LiteralPath $legacy)) 'Clean adopted directory removed.'

    $badHome = Join-Path $root 'malformed'
    [IO.Directory]::CreateDirectory($badHome) | Out-Null
    $badHooks = Join-Path $badHome 'hooks.json'
    Set-Content -LiteralPath $badHooks -Value '{malformed'
    $badHash = (Get-FileHash -LiteralPath $badHooks).Hash
    Expect-Failure { & $installer -CodexHome $badHome } 'Malformed existing hook config rejected.'
    Assert-True ((Get-FileHash -LiteralPath $badHooks).Hash -eq $badHash) 'Malformed user file not rewritten.'
    Assert-True (!(Test-Path -LiteralPath (Join-Path $badHome 'skills'))) 'No partial install.'
    # A locked configuration forces the commit to fail after staging the runtime.
    # Rollback must remove the installed files and leave the original hooks intact.
    $lockedHome = Join-Path $root 'locked'
    [IO.Directory]::CreateDirectory($lockedHome) | Out-Null
    $lockedHooks = Join-Path $lockedHome 'hooks.json'
    Set-Content -LiteralPath $lockedHooks -Value '{"hooks":{}}'
    $lockedHash = (Get-FileHash -LiteralPath $lockedHooks).Hash
    $locked = [IO.File]::Open($lockedHooks,[IO.FileMode]::Open,[IO.FileAccess]::Read,[IO.FileShare]::Read)
    try { Expect-Failure { & $installer -CodexHome $lockedHome } 'Locked hook config commit fails.' }
    finally { $locked.Dispose() }
    Assert-True ((Get-FileHash -LiteralPath $lockedHooks).Hash -eq $lockedHash) 'Rollback preserved hook file.'
    $lockedSkill = Join-Path $lockedHome 'skills/rtk-output'
    Assert-True (@(Get-ChildItem -LiteralPath $lockedSkill -Force).Count -eq 0) 'Rollback removed installed payload and manifest.'
    & $installer -CodexHome $lockedHome
    $installedHash = (Get-FileHash -LiteralPath $lockedHooks).Hash
    $lockTarget = Join-Path $lockedSkill 'rtk.exe'
    $lockedEngine = [IO.File]::Open($lockTarget,[IO.FileMode]::Open,[IO.FileAccess]::Read,[IO.FileShare]::Read)
    try { Expect-Failure { & $installer -CodexHome $lockedHome -Uninstall } 'Locked engine deletion fails.' }
    finally { $lockedEngine.Dispose() }
    Assert-True ((Get-FileHash -LiteralPath $lockedHooks).Hash -eq $installedHash) 'Uninstall rollback restored hooks.'
    $restored = Get-Json (Join-Path $lockedSkill '.rtk-install.json')
    foreach ($name in $restored.files.Keys) {
        Assert-True ((Get-FileHash -LiteralPath (Join-Path $lockedSkill $name)).Hash -eq $restored.files[$name]) "Uninstall restored $name."
    }
    & $installer -CodexHome $lockedHome -Uninstall
    Expect-Failure { & $installer -CodexHome (Join-Path $root 'percent%home') } 'Unsafe shell expansion path rejected.'
    Write-Output 'PASS installer: cmd and PowerShell execution, path validation, locked-file rollback, clean install, hook invocation, idempotency, upgrade and uninstall conflict checks, legacy adoption, unrelated hook/config preservation, malformed configuration.'
} finally {
    $resolvedRoot = (Resolve-Path -LiteralPath $root).Path
    $tempParent = [IO.Path]::GetFullPath([IO.Path]::GetTempPath()).TrimEnd('\')
    if ((Split-Path -Parent $resolvedRoot) -eq $tempParent -and (Split-Path -Leaf $resolvedRoot) -like 'RTK Codex test *') {
        Remove-Item -LiteralPath $resolvedRoot -Recurse -Force
    } else { throw "Refusing to remove unexpected test path $resolvedRoot" }
}
