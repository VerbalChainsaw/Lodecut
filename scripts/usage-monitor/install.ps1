#requires -Version 7.2
[CmdletBinding()]
param(
    [string]$CodexHome = $(if ($env:CODEX_HOME) { $env:CODEX_HOME } else { Join-Path $HOME '.codex' }),
    [string]$ReportDir,
    [string]$MirrorDir,
    [ValidateRange(5,120)][int]$IntervalMinutes = 15,
    [switch]$SkipStart,
    [switch]$Uninstall
)
$ErrorActionPreference = 'Stop'
$taskName = 'Lodecut Usage Monitor'
$profilePath = [IO.Path]::GetFullPath($CodexHome)
$statePath = Join-Path $profilePath 'lodecut-output-state/usage-monitor'
$runtimePath = Join-Path $statePath 'bin'
$entryPath = Join-Path $runtimePath 'collect.py'
# The monitor of RTK-Codex, as this was called until version 1.3.0.
$oldTask = Get-ScheduledTask -TaskName 'RTK-Codex Usage Monitor' -ErrorAction SilentlyContinue
if ($oldTask -and "$(@($oldTask.Actions)[0].Arguments)" -notlike "*$(Join-Path $profilePath 'rtk-output-state')*") { $oldTask = $null }
if ($oldTask -and !$Uninstall) {
    $oldArguments = "$(@($oldTask.Actions)[0].Arguments)"
    if (!$MirrorDir -and $oldArguments -match '--mirror-dir "([^"]+)"') { $MirrorDir = $Matches[1] }
    if (!$ReportDir -and $oldArguments -match '--report-dir "([^"]+)"' -and $Matches[1] -notlike '*rtk-output-state*') { $ReportDir = $Matches[1] }
}
$existing = Get-ScheduledTask -TaskName $taskName -ErrorAction SilentlyContinue
if ($existing) {
    $actions = @($existing.Actions)
    if ($actions.Count -ne 1 -or $actions[0].Arguments -notlike "*$entryPath*") {
        throw "A task with the same name points elsewhere. Preserve it and resolve the conflict."
    }
}
if ($Uninstall) {
    if ($existing) {
        if ($existing.State -eq 'Running') { Stop-ScheduledTask -TaskName $taskName }
        Unregister-ScheduledTask -TaskName $taskName -Confirm:$false
    }
    Write-Output "Usage monitor scheduling removed. Derived measurements remain in $statePath"
    return
}
if (!(Test-Path -LiteralPath (Join-Path $profilePath 'sessions') -PathType Container)) {
    throw 'Codex home has no session directory.'
}
$python = (Get-Command python.exe -CommandType Application | Select-Object -First 1).Source
& $python -c 'import tiktoken;tiktoken.get_encoding("o200k_base")'
if ($LASTEXITCODE -ne 0) { throw 'The monitor requires Python with a locally available tiktoken tokenizer.' }
$pythonw = Join-Path (Split-Path $python) 'pythonw.exe'
if (!(Test-Path -LiteralPath $pythonw -PathType Leaf)) { throw 'pythonw.exe is required for the background scheduled task.' }
if (!$ReportDir) { $ReportDir = Join-Path $statePath 'reports' }
$reportPath = [IO.Path]::GetFullPath($ReportDir)
if ($MirrorDir) { $MirrorDir = [IO.Path]::GetFullPath($MirrorDir) }
$paths = @($profilePath,$statePath,$entryPath,$reportPath)
if ($MirrorDir) { $paths += $MirrorDir }
foreach ($p in $paths) { if ($p.Contains('"')) { throw 'A path contains an unsupported quote.' } }

[void](New-Item -ItemType Directory -Force $runtimePath,$reportPath)
if ($MirrorDir) { [void](New-Item -ItemType Directory -Force $MirrorDir) }
# Update only the observer's own scripts, never the Codex hook or adapter.
foreach ($name in 'collect.py','scan.py','report.py','hook_observations.py') {
    $src = Join-Path $PSScriptRoot $name
    $dest = Join-Path $runtimePath $name
    $tmp = "$dest.new-$([guid]::NewGuid().ToString('N'))"
    Copy-Item -LiteralPath $src -Destination $tmp
    [IO.File]::Move($tmp,$dest,$true)
    if ((Get-FileHash -LiteralPath $src).Hash -ne (Get-FileHash -LiteralPath $dest).Hash) {
        throw "Observer copy failed: $name"
    }
}

$argument = '"' + $entryPath + '" --codex-home "' + $profilePath + '" --state-dir "' + $statePath + '" --report-dir "' + $reportPath + '" --history-days 7 --initial-hours 24 --max-mib 192'
if ($MirrorDir) { $argument += ' --mirror-dir "' + $MirrorDir + '"' }
$action = New-ScheduledTaskAction -Execute $pythonw -Argument $argument -WorkingDirectory $runtimePath
$trigger = New-ScheduledTaskTrigger -Once -At (Get-Date).AddMinutes(2) -RepetitionInterval (New-TimeSpan -Minutes $IntervalMinutes)
$principal = New-ScheduledTaskPrincipal -UserId ([Security.Principal.WindowsIdentity]::GetCurrent().Name) -LogonType Interactive -RunLevel Limited
$settings = New-ScheduledTaskSettingsSet -Hidden -StartWhenAvailable -MultipleInstances IgnoreNew -ExecutionTimeLimit (New-TimeSpan -Minutes 12) -Priority 7 -AllowStartIfOnBatteries -DontStopIfGoingOnBatteries
Register-ScheduledTask -TaskName $taskName -Action $action -Trigger $trigger -Principal $principal -Settings $settings -Description 'Incremental Lodecut and Codex usage metrics derived from local transcripts, without model calls or hook changes.' -Force | Out-Null
$installed = Get-ScheduledTask -TaskName $taskName
if ($installed.Actions[0].Execute -ne $pythonw -or $installed.Actions[0].Arguments -ne $argument) { throw 'Scheduled action readback failed.' }
if ($installed.Triggers[0].Repetition.Interval -ne "PT$($IntervalMinutes)M") { throw 'Scheduled interval readback failed.' }
if ($oldTask) { Unregister-ScheduledTask -TaskName 'RTK-Codex Usage Monitor' -Confirm:$false }
if (!$SkipStart) { Start-ScheduledTask -TaskName $taskName }
Write-Output "Installed Lodecut usage monitor, every $IntervalMinutes minutes while the user is signed in."
Write-Output "Reports: $reportPath"
