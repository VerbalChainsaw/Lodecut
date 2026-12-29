#requires -Version 7.0
$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest
$installer = Join-Path (Split-Path $PSScriptRoot -Parent) 'scripts/install.ps1'
$source = Join-Path (Split-Path $PSScriptRoot -Parent) 'src'
$root = Join-Path ([IO.Path]::GetTempPath()) "Lodecut Codex test $([guid]::NewGuid().ToString('N'))"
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
function Invoke-CodexCmd([string]$Command,[string]$InputJson) {
    # Match Codex's Windows command runner, which supplies raw outer quotes
    # around the command passed to cmd.exe /C.
    $start = [Diagnostics.ProcessStartInfo]::new(
        (Join-Path ([Environment]::SystemDirectory) 'cmd.exe'),
        ('/d /c "' + $Command + '"'))
    $start.UseShellExecute = $false
    $start.CreateNoWindow = $true
    $start.RedirectStandardInput = $true
    $start.RedirectStandardOutput = $true
    $start.RedirectStandardError = $true
    $process = [Diagnostics.Process]::Start($start)
    try {
        $process.StandardInput.WriteLine($InputJson)
        $process.StandardInput.Close()
        $stdout = $process.StandardOutput.ReadToEndAsync()
        $stderr = $process.StandardError.ReadToEndAsync()
        Assert-True ($process.WaitForExit(5000)) 'Hook finishes in the shell.'
        Assert-True ($process.ExitCode -eq 0) "Hook shell exit: $($stderr.GetAwaiter().GetResult())"
        $stdout.GetAwaiter().GetResult()
    } finally {
        if (!$process.HasExited) { $process.Kill($true) }
        $process.Dispose()
    }
}
$hookEventJson = '{"hook_event_name":"PreToolUse","tool_name":"Bash","tool_input":{"command":"git status"}}'
function Check-NativeHook([string]$Command) {
    Assert-True ($Command -like '*lodecut-hook.exe*' -and $Command -notlike '*pre.cjs*') 'Hook uses the native executable.'
    $output = $hookEventJson | & pwsh -NoProfile -Command $Command
    Assert-True (($output | ConvertFrom-Json).hookSpecificOutput.updatedInput.command -match 'auto\.ps1.*-Structured Git.*git status') 'Native hook produces Git rewrite.'
    $cmdOutput = Invoke-CodexCmd $Command $hookEventJson
    Assert-True (($cmdOutput | ConvertFrom-Json).hookSpecificOutput.updatedInput.command -match 'auto\.ps1.*-Structured Git.*git status') 'Native hook produces Git rewrite under Codex cmd.exe.'
}
try {
    $testHome = Join-Path $root 'normal home'
    [IO.Directory]::CreateDirectory($testHome) | Out-Null
    $hooks = Join-Path $testHome 'hooks.json'
    $config = Join-Path $testHome 'config.toml'
    Set-Content -LiteralPath $config -Value 'unrelated = true'
    $configHash = (Get-FileHash -LiteralPath $config).Hash
    Set-Content -LiteralPath $hooks -Value '{"version":5,"hooks":{"PreToolUse":[{"matcher":"^Other$","hooks":[{"type":"command","command":"echo unrelated"}]}],"SessionStart":[{"hooks":[{"type":"command","command":"echo startup"}]}]}}'
    $previousPath = $env:PATH
    try {
        $env:PATH = [Environment]::SystemDirectory
        & $installer -CodexHome $testHome
    } finally { $env:PATH = $previousPath }
    Check-UnrelatedHook $hooks
    Assert-True ((Get-FileHash -LiteralPath $config).Hash -eq $configHash) 'Config and trust left alone.'
    $installed = Join-Path $testHome 'skills/lodecut-output'
    $manifest = Get-Json (Join-Path $installed '.lodecut-install.json')
    foreach ($name in $manifest.files.Keys) {
        Assert-True ((Get-FileHash -LiteralPath (Join-Path $installed $name)).Hash -eq $manifest.files[$name]) "Payload verified: $name"
    }
    # Preserve the CLI and validate that the sidecar changes only the PE subsystem.
    $consoleBytes = [IO.File]::ReadAllBytes((Join-Path $installed 'lodecut.exe'))
    $guiBytes = [IO.File]::ReadAllBytes((Join-Path $installed 'lodecut-hook.exe'))
    $offset = [BitConverter]::ToInt32($consoleBytes,60)+24+68
    Assert-True ([BitConverter]::ToUInt16($consoleBytes,$offset) -eq 3 -and [BitConverter]::ToUInt16($guiBytes,$offset) -eq 2) 'Separate console and windowless subsystems.'
    $consoleBytes[$offset] = 2
    Assert-True ([Convert]::ToHexString([Security.Cryptography.SHA256]::HashData($consoleBytes)) -eq [Convert]::ToHexString([Security.Cryptography.SHA256]::HashData($guiBytes))) 'Only subsystem differs.'
    $hookHash = (Get-FileHash -LiteralPath $hooks).Hash
    $installedHook = (Get-Json $hooks).hooks.PreToolUse[1].hooks[0].command
    Check-NativeHook $installedHook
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
    Assert-True ((Get-Json $hooks).hooks.PreToolUse.Count -eq 1) 'Own Lodecut hook removed.'
    Assert-True (Test-Path -LiteralPath (Join-Path $installed 'custom.txt')) 'User file preserved on uninstall.'
    Assert-True (!(Test-Path -LiteralPath (Join-Path $installed 'pre.cjs'))) 'Managed payload removed.'
    Assert-True (!(Test-Path -LiteralPath (Join-Path $installed 'lodecut.exe'))) 'Native executable removed.'
    Assert-True (!(Test-Path -LiteralPath (Join-Path $installed 'lodecut-hook.exe'))) 'Windowless hook removed.'
    Assert-True ((Get-FileHash -LiteralPath $config).Hash -eq $configHash) 'Uninstall preserves trust configuration.'
    & $installer -CodexHome $testHome -Uninstall

    # Adopt the pre-existing prototype hook and migrate it in place.
    $legacyHome = Join-Path $root 'legacy'
    $legacy = Join-Path $legacyHome 'skills/lodecut-output'
    [IO.Directory]::CreateDirectory($legacy) | Out-Null
    $legacyHookPath = Join-Path $legacyHome 'hooks.json'
    $legacyCommand = 'C:/PROGRA~1/nodejs/node.exe "' + (Join-Path $legacy 'pre.cjs').Replace('\','/') + '"'
    $legacyConfig = @{hooks=@{PreToolUse=@(@{matcher='^Bash$';hooks=@(@{ type='command'; command=$legacyCommand;timeout=3 })})}}
    $legacyConfig | ConvertTo-Json -Depth 10 | Set-Content -LiteralPath $legacyHookPath
    Set-Content -LiteralPath (Join-Path $legacy 'pre.cjs') -Value '// prior prototype'
    $legacyHash = (Get-FileHash -LiteralPath $legacyHookPath).Hash
    Expect-Failure { & $installer -CodexHome $legacyHome } 'Conflicting unmanaged file rejected.'
    & $installer -CodexHome $legacyHome -AdoptExisting
    Assert-True ((Get-FileHash -LiteralPath $legacyHookPath).Hash -ne $legacyHash) 'Adoption migrates prior hook to the native executable.'
    Check-NativeHook (Get-Json $legacyHookPath).hooks.PreToolUse[0].hooks[0].command
    & $installer -CodexHome $legacyHome -Uninstall
    Assert-True (!(Test-Path -LiteralPath $legacy)) 'Clean adopted directory removed.'

    # Simulate the v1.0.0 managed file set and hook within a list of other hooks.
    $managedHome = Join-Path $root 'managed v1'
    $managed = Join-Path $managedHome 'skills/lodecut-output'
    [IO.Directory]::CreateDirectory($managed) | Out-Null
    $managedHookPath = Join-Path $managedHome 'hooks.json'
    $managedManifestPath = Join-Path $managed '.lodecut-install.json'
    $managedCommand = 'C:/PROGRA~1/nodejs/node.exe "' + (Join-Path $managed 'pre.cjs').Replace('\','/') + '"'
    $managedConfig = @{version=5; hooks=@{PreToolUse=@(
        @{matcher='^Other$';hooks=@(@{type='command';command='echo unrelated'})},
        @{matcher='^Bash$';hooks=@(
            @{type='command';command='echo before'},
            @{type='command';command=$managedCommand;timeout=4},
            @{type='command';command='echo after'}
        )});SessionStart=@(@{hooks=@(@{type='command';command='echo startup'})})}}
    $managedConfig | ConvertTo-Json -Depth 10 | Set-Content -LiteralPath $managedHookPath
    $managedTrust = Join-Path $managedHome 'config.toml'
    Set-Content -LiteralPath $managedTrust -Value 'unrelated = true'
    $managedTrustHash = (Get-FileHash -LiteralPath $managedTrust).Hash
    $oldFiles = [ordered]@{}
    foreach ($name in @('pre.cjs','auto.ps1','lodecut.cjs','SKILL.md','pipeline.toml','rtk.exe','LICENSE','LICENSE-ENGINE')) {
        $oldFile = Join-Path $managed $name
        Copy-Item -LiteralPath (Join-Path $source $name) -Destination $oldFile
        if ($name -eq 'pre.cjs') { Set-Content -LiteralPath $oldFile -Value '// original Node hook' }
        $oldFiles[$name] = (Get-FileHash -LiteralPath $oldFile).Hash
    }
    @{version=1;files=$oldFiles} | ConvertTo-Json -Depth 10 | Set-Content -LiteralPath $managedManifestPath
    $oldManifestHash = (Get-FileHash -LiteralPath $managedManifestPath).Hash
    $oldHookHash = (Get-FileHash -LiteralPath $managedHookPath).Hash
    $lockedLegacyHook = [IO.File]::Open($managedHookPath,[IO.FileMode]::Open,[IO.FileAccess]::Read,[IO.FileShare]::Read)
    try { Expect-Failure { & $installer -CodexHome $managedHome } 'Locked legacy config causes upgrade rollback.' }
    finally { $lockedLegacyHook.Dispose() }
    Assert-True ((Get-FileHash -LiteralPath $managedHookPath).Hash -eq $oldHookHash) 'Upgrade rollback preserved old hook.'
    Assert-True ((Get-FileHash -LiteralPath $managedManifestPath).Hash -eq $oldManifestHash) 'Upgrade rollback preserved old manifest.'
    Assert-True (!(Test-Path -LiteralPath (Join-Path $managed 'lodecut.exe'))) 'Upgrade rollback removed new executable.'
    foreach ($name in $oldFiles.Keys) {
        Assert-True ((Get-FileHash -LiteralPath (Join-Path $managed $name)).Hash -eq $oldFiles[$name]) "Upgrade rollback preserved $name."
    }
    & $installer -CodexHome $managedHome
    Check-UnrelatedHook $managedHookPath
    $migrated = (Get-Json $managedHookPath).hooks.PreToolUse[1].hooks
    Assert-True ($migrated.Count -eq 3 -and $migrated[0].command -eq 'echo before' -and $migrated[2].command -eq 'echo after') 'Migration preserves same-group hook ordering.'
    Assert-True ($migrated[1].timeout -eq 4) 'Migration preserves timeout.'
    Assert-True ((Get-FileHash -LiteralPath $managedTrust).Hash -eq $managedTrustHash) 'Migration preserves trust config.'
    Check-NativeHook $migrated[1].command
    & $installer -CodexHome $managedHome -Uninstall
    $remaining = (Get-Json $managedHookPath).hooks.PreToolUse[1].hooks
    Assert-True ($remaining.Count -eq 2 -and $remaining[0].command -eq 'echo before' -and $remaining[1].command -eq 'echo after') 'Uninstall removed only the migrated hook.'
    Assert-True (!(Test-Path -LiteralPath $managed)) 'Migrated files removed.'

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
    $lockedSkill = Join-Path $lockedHome 'skills/lodecut-output'
    Assert-True (@(Get-ChildItem -LiteralPath $lockedSkill -Force).Count -eq 0) 'Rollback removed installed payload and manifest.'
    & $installer -CodexHome $lockedHome
    $installedHash = (Get-FileHash -LiteralPath $lockedHooks).Hash
    $lockTarget = Join-Path $lockedSkill 'rtk.exe'
    $lockedEngine = [IO.File]::Open($lockTarget,[IO.FileMode]::Open,[IO.FileAccess]::Read,[IO.FileShare]::Read)
    try { Expect-Failure { & $installer -CodexHome $lockedHome -Uninstall } 'Locked engine deletion fails.' }
    finally { $lockedEngine.Dispose() }
    Assert-True ((Get-FileHash -LiteralPath $lockedHooks).Hash -eq $installedHash) 'Uninstall rollback restored hooks.'
    $restored = Get-Json (Join-Path $lockedSkill '.lodecut-install.json')
    foreach ($name in $restored.files.Keys) {
        Assert-True ((Get-FileHash -LiteralPath (Join-Path $lockedSkill $name)).Hash -eq $restored.files[$name]) "Uninstall restored $name."
    }
    # An external editor can race even the last hash check before Replace.
    # Drive that exact handoff with a disposable debugger action; the real
    # filesystem Replace, locked deletion, rollback and retry still run.
    $newerHooks = '{"hooks":{"Stop":[{"hooks":[{"type":"command","command":"echo external"}]}]}}'
    function Test-AtomicHookRace([string]$Path,[string]$ReplaceLine,[scriptblock]$Run) {
        $hits = @(Select-String -LiteralPath $installer -SimpleMatch $ReplaceLine)
        Assert-True ($hits.Count -eq 1) 'One exact atomic replacement boundary.'
        $line = [int]$hits[0].LineNumber
        $global:LodecutTestRacePath = $Path
        $global:LodecutTestRaceText = $newerHooks
        $global:LodecutTestRaceHit = $false
        $point = Set-PSBreakpoint -Script $installer -Line $line -Action {
            if (!$global:LodecutTestRaceHit) {
                [IO.File]::WriteAllText($global:LodecutTestRacePath,$global:LodecutTestRaceText)
                $global:LodecutTestRaceHit = $true
            }
        }
        try {
            Expect-Failure $Run 'Racing external hook edit refuses transaction.'
            Assert-True $global:LodecutTestRaceHit 'External editor ran at the atomic replacement boundary.'
            Assert-True (([IO.File]::ReadAllText($Path)) -ceq $newerHooks) 'Concurrent active hook edit remains byte-exact.'
        } finally {
            Remove-PSBreakpoint -Breakpoint $point
            Remove-Variable LodecutTestRacePath,LodecutTestRaceText,LodecutTestRaceHit -Scope Global
        }
    }
    $lockedScript = [IO.File]::Open((Join-Path $lockedSkill 'auto.ps1'),[IO.FileMode]::Open,[IO.FileAccess]::Read,[IO.FileShare]::Read)
    try { Test-AtomicHookRace $lockedHooks '[IO.File]::Replace($restore,$hookPath,$rollbackDisplaced)' { & $installer -CodexHome $lockedHome -Uninstall } }
    finally { $lockedScript.Dispose() }
    Assert-True ((Get-FileHash -LiteralPath (Join-Path $lockedHome '.lodecut-backups/hooks.json')).Hash -eq $installedHash) 'Original hook backup remains exact after concurrent rollback.'
    $restored = Get-Json (Join-Path $lockedSkill '.lodecut-install.json')
    foreach ($name in $restored.files.Keys) {
        Assert-True ((Get-FileHash -LiteralPath (Join-Path $lockedSkill $name)).Hash -eq $restored.files[$name]) "Concurrent rollback restored $name."
    }
    & $installer -CodexHome $lockedHome -Uninstall
    Assert-True (([IO.File]::ReadAllText($lockedHooks)) -ceq $newerHooks) 'Unlocked retry preserves the external edit.'
    $raceHome = Join-Path $root 'install race'
    [IO.Directory]::CreateDirectory($raceHome) | Out-Null
    $raceHooks = Join-Path $raceHome 'hooks.json'
    [IO.File]::WriteAllText($raceHooks,'{"hooks":{}}')
    Test-AtomicHookRace $raceHooks '[IO.File]::Replace($temporary,$hookPath,$displaced)' { & $installer -CodexHome $raceHome }
    $raceSkill = Join-Path $raceHome 'skills/lodecut-output'
    Assert-True (@(Get-ChildItem -LiteralPath $raceSkill -Force).Count -eq 0) 'Racing install leaves no partial runtime.'
    # Values of other tools stay as written, and a file with comments is refused.
    $exactHome = Join-Path $root 'exact home'
    [IO.Directory]::CreateDirectory($exactHome) | Out-Null
    $exactHooks = Join-Path $exactHome 'hooks.json'
    $exact = '{"hooks":{"Stop":[{"hooks":[{"type":"command","command":"a && b <c>","added":"2024-03-05T10:00:00+02:00","id":12345678901234567890,"n":1.50}]}]}}'
    [IO.File]::WriteAllText($exactHooks, $exact)
    & $installer -CodexHome $exactHome
    & $installer -CodexHome $exactHome -Uninstall
    Assert-True (([IO.File]::ReadAllText($exactHooks) -replace '\n *', '' -replace '": ', '":') -ceq $exact) 'Values of other tools stay as written.'
    [IO.File]::WriteAllText($exactHooks, '{ // mine' + "`n" + '"hooks":{}}')
    $commented = (Get-FileHash -LiteralPath $exactHooks).Hash
    Expect-Failure { & $installer -CodexHome $exactHome } 'A file with comments is refused.'
    Assert-True ((Get-FileHash -LiteralPath $exactHooks).Hash -eq $commented -and !(Test-Path -LiteralPath (Join-Path $exactHome 'skills/lodecut-output/lodecut.exe'))) 'Refusal changes nothing.'
    Expect-Failure { & $installer -CodexHome (Join-Path $root 'percent%home') } 'Unsafe shell expansion path rejected.'
    # Upgrade a real prior console-hook configuration. All three events move
    # once, and a second install is byte-stable; no trust settings are edited.
    $priorHome = Join-Path $root 'prior console'
    & $installer -CodexHome $priorHome
    $priorHooks = Join-Path $priorHome 'hooks.json'
    $priorFolder = Join-Path $priorHome 'skills/lodecut-output'
    $priorManifest = Join-Path $priorFolder '.lodecut-install.json'
    $priorJson = Get-Json $priorManifest
    $priorJson.files.Remove('lodecut-hook.exe')
    [IO.File]::WriteAllText($priorManifest,($priorJson | ConvertTo-Json -Depth 10))
    # Keep the exact locally derived sidecar; simulate the previous emergency repair.
    [IO.File]::WriteAllText($priorHooks,([IO.File]::ReadAllText($priorHooks).Replace('lodecut-hook.exe','lodecut.exe')))
    & $installer -CodexHome $priorHome
    $newConfig = Get-Json $priorHooks
    foreach ($event in 'PreToolUse','PostToolUse','SessionStart') {
        Assert-True ($newConfig.hooks[$event].Count -eq 1 -and $newConfig.hooks[$event][0].hooks.Count -eq 1 -and $newConfig.hooks[$event][0].hooks[0].command -like '*lodecut-hook.exe*') "Migrated $event once."
    }
    Assert-True ((Get-Json $priorManifest).files.Contains('lodecut-hook.exe')) 'Exact derivative recorded.'
    $newHash = (Get-FileHash -LiteralPath $priorHooks).Hash
    & $installer -CodexHome $priorHome
    Assert-True ((Get-FileHash -LiteralPath $priorHooks).Hash -eq $newHash) 'Migrated hook configuration idempotent.'
    & $installer -CodexHome $priorHome -Uninstall
    Write-Output 'PASS installer: native hook in Codex cmd and PowerShell, Node-free clean install, path validation, locked-file install/upgrade/uninstall rollback, concurrent external hook edits, managed v1 migration, idempotency, conflict checks, legacy adoption, unrelated hook/config preservation, malformed configuration.'
} finally {
    $resolvedRoot = (Resolve-Path -LiteralPath $root).Path
    $tempParent = [IO.Path]::GetFullPath([IO.Path]::GetTempPath()).TrimEnd('\')
    if ((Split-Path -Parent $resolvedRoot) -eq $tempParent -and (Split-Path -Leaf $resolvedRoot) -like 'Lodecut Codex test *') {
        Remove-Item -LiteralPath $resolvedRoot -Recurse -Force
    } else { throw "Refusing to remove unexpected test path $resolvedRoot" }
}
