#requires -Version 7.2
# The Windows check of installing, upgrading and uninstalling, and of the views that Windows test 4 checked.
# First:  .\scripts\build.ps1 ; go test -c -trimpath -ldflags="-s -w" -o src\lodecut.test.exe .\src
# Then:   pwsh -NoProfile -ExecutionPolicy Bypass -File .\tests\windows-check.ps1
# It works in a new scratch folder under outputs\windows-check, and does not touch the real Codex or Claude Code.
# -Rtk FOLDER names RTK-Codex 1.3.0, for the check that this program takes over from it.
# -Core ZIP is the Core package to publish. -Old FILE is the lodecut.exe of 1.6.0, for the check of the upgrade.
# Results: outputs\windows-check\results.txt and .json.
param([string]$Rtk, [string]$Core, [string]$Old)
Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'
$dry = $env:LODECUT_KIT_DRYRUN -eq '1'
if (!$IsWindows -and !$dry) { throw 'Run this on Windows.' }
$kit = Split-Path $PSScriptRoot
$place = Join-Path $kit 'outputs/windows-check'
$exe = Join-Path $kit 'src/lodecut.exe'
$scratch = Join-Path $place "scratch-$([guid]::NewGuid().ToString('N'))"
[void][IO.Directory]::CreateDirectory($scratch)
# Only for this process and what it starts.
$env:LODECUT_STATE_DIR = Join-Path $scratch 'state'
$env:CODEX_HOME = Join-Path $scratch 'codex home'
$env:CLAUDE_CONFIG_DIR = Join-Path $scratch 'claude-home'
Remove-Item Env:CLAUDE_PROJECT_DIR, Env:CLAUDE_CODE_POWERSHELL_RESPECT_EXECUTION_POLICY -ErrorAction SilentlyContinue
# A changed Python file must not run from an old cache.
$env:PYTHONDONTWRITEBYTECODE = '1'
foreach ($name in 'LODECUT_DISABLE','LODECUT_RECALL_DISABLE','LODECUT_RERUN_DISABLE','NODE_TEST_CONTEXT','FORCE_COLOR','CI') { Remove-Item "Env:$name" -ErrorAction SilentlyContinue }
$utf8 = [Text.UTF8Encoding]::new($false)
$results = [Collections.Generic.List[object]]::new()
function Note([string]$Area, [string]$Name, [string]$State, [string]$Info = '') {
    $results.Add([ordered]@{ area = $Area; check = $Name; result = $State; info = $Info.Substring(0, [Math]::Min(1500, $Info.Length)) })
    Write-Host ("{0,-5} {1}: {2}" -f $State, $Area, $Name)
}
function Check([string]$Area, [string]$Name, [bool]$Passed, [string]$Info = '') { Note $Area $Name $(if ($Passed) { 'ok' } else { 'FAIL' }) $(if ($Passed) { '' } else { $Info }) }
function Area([string]$Area, [scriptblock]$Body) { try { & $Body } catch { Note $Area 'stopped early' 'FAIL' "$($_.Exception.Message) $($_.ScriptStackTrace)" } }
# Start a program, keep its exact bytes, and stop it after a time limit.
function Start-It([string]$File, [string[]]$Arguments, [string]$Folder = $scratch, [string]$In = '', [int]$Limit = 120000, [string]$Line = '') {
    $info = [Diagnostics.ProcessStartInfo]::new($File)
    if ($Line) { $info.Arguments = $Line } else { foreach ($argument in $Arguments) { $info.ArgumentList.Add($argument) } }
    $info.WorkingDirectory = $Folder; $info.UseShellExecute = $false; $info.CreateNoWindow = $true
    $info.RedirectStandardInput = $true; $info.RedirectStandardOutput = $true; $info.RedirectStandardError = $true
    $watch = [Diagnostics.Stopwatch]::StartNew()
    $process = [Diagnostics.Process]::Start($info)
    $out = [IO.MemoryStream]::new(); $err = [IO.MemoryStream]::new()
    $copyOut = $process.StandardOutput.BaseStream.CopyToAsync($out); $copyErr = $process.StandardError.BaseStream.CopyToAsync($err)
    $bytes = $utf8.GetBytes($In); $process.StandardInput.BaseStream.Write($bytes, 0, $bytes.Length); $process.StandardInput.Close()
    $ended = $process.WaitForExit($Limit)
    if (!$ended) { $process.Kill($true); $process.WaitForExit() }
    [void][Threading.Tasks.Task]::WaitAll(@($copyOut, $copyErr), 8000)
    [pscustomobject]@{ Code = $process.ExitCode; Ended = $ended; Out = $utf8.GetString($out.ToArray()); Err = $utf8.GetString($err.ToArray()); Seconds = $watch.Elapsed.TotalSeconds }
}
$pwsh = (Get-Process -Id $PID).Path
if ($dry) { $pwsh = '/usr/local/bin/pwsh' }
$session = '01a299c7-8680-7a33-ac40-8363ddae9b7e'
function Get-Rewrite([string]$Command, [string]$Hook = $exe) {
    $sent = @{ hook_event_name = 'PreToolUse'; tool_name = 'Bash'; session_id = $session; cwd = $scratch; tool_use_id = "call_$([guid]::NewGuid().ToString('N'))"; tool_input = @{ command = $Command } } | ConvertTo-Json -Compress
    $reply = (Start-It $Hook @() $scratch $sent 10000).Out
    if ($reply) { ($reply | ConvertFrom-Json).hookSpecificOutput.updatedInput.command }
}
function Invoke-AsCodex([string]$Command, [string]$Folder) {
    $rewritten = Get-Rewrite $Command
    if (!$rewritten) { throw "Not rewritten: $Command" }
    Start-It $pwsh @('-NoProfile', '-NonInteractive', '-Command', $rewritten) $Folder
}
function Get-Recalled([string]$Text) {
    $ids = [regex]::Matches($Text, 'recall ([0-9a-f]{12,32}) --full')
    if ($ids.Count) { (Start-It $exe @('recall', $ids[$ids.Count - 1].Groups[1].Value, '--full')).Out }
}
function Find-Tool([string]$Name) { (Get-Command $Name -CommandType Application, ExternalScript -ErrorAction SilentlyContinue | Select-Object -First 1) }

$tools = foreach ($name in 'node', 'npm', 'rg', 'git', 'go', 'python', 'cargo', 'dotnet', 'pytest') { if (Find-Tool $name) { $name } }
Note 'setup' "Windows $([Environment]::OSVersion.Version), PowerShell $($PSVersionTable.PSVersion), found: $($tools -join ', ')" 'info'
Note 'setup' (Start-It $exe @('version')).Out.Trim() 'info' (Get-FileHash $exe).Hash


Area 'built-in tests' {
    $env:LODECUT_TEST_PROGRAM = $exe
    $names = 'Setup|Claude|Agent|Install|Uninstall|AfterRTK|OldNames|FinalPathShares|HostDiscovery|PassiveHost|OwnCommand|CodexClipped|OpenCodePersisted|DSH|HookDiagnostics|HookObservation|Drain|HelperSurvives|PortableSavings'
    $run = Start-It (Join-Path $kit 'src/lodecut.test.exe') @('-test.v', '-test.run', $names) (Join-Path $kit 'src') '' 180000
    $passed = [regex]::Matches($run.Out, '(?m)^--- PASS').Count
    # Everything a failed test printed, up to the next test.
    $failed = @([regex]::Matches($run.Out, '(?ms)^--- FAIL: .*?(?=^(?:=== RUN|--- |FAIL|PASS))') | ForEach-Object { $_.Value }) -join "`n"
    Check 'built-in tests' "the tests of the changed parts, $passed passed" ($run.Code -eq 0 -and $passed -ge 30) "exit $($run.Code)`n$failed$($run.Err)"
}
Area 'stopped commands' {
    $node = Find-Tool node
    if (!$node) { Note 'stopped commands' 'needs node' 'skip'; return }
    [IO.File]::WriteAllText("$scratch/hang.cjs", "for(let i=0;i<50;i++)console.log('PASS case-'+i);console.log('RUNNING deadlock.test');setTimeout(()=>{},60000);")
    $run = Start-It $exe @('terminal', 'Store', '--', $node.Path, "$scratch/hang.cjs") $scratch '' 6000
    $out = $run.Out.Replace("`r", '')
    # Passing cases that count up are shown as a range, and the newest one by its name.
    $all = $out -match '(?m)^PASS case-0$' -and $out -match '(?m)case-\{1\.\.48\}$' -and $out -match '(?m)case-49$'
    Check 'stopped commands' 'a hung command has shown everything it printed' (!$run.Ended -and $all -and $out.TrimEnd().EndsWith('RUNNING deadlock.test')) $run.Out
}
# A copy of the installed program that is at work, as after a test that left a server running.
function Start-Busy([string]$Program) {
    $info = [Diagnostics.ProcessStartInfo]::new($Program); $info.ArgumentList.Add('drain')
    $info.UseShellExecute = $false; $info.CreateNoWindow = $true; $info.RedirectStandardInput = $true
    $busy = [Diagnostics.Process]::Start($info); Start-Sleep -Milliseconds 700; $busy
}
function Stop-Busy($Busy) { $Busy.StandardInput.Close(); if (!$Busy.WaitForExit(5000)) { $Busy.Kill() } }
# The same program with one byte more stands for a newer version.
$newer = Join-Path $scratch 'newer'
foreach ($part in 'src', 'scripts') {
    [void][IO.Directory]::CreateDirectory((Join-Path $newer $part))
    foreach ($file in [IO.Directory]::GetFiles((Join-Path $kit $part))) { if ($file -notlike '*.go' -and $file -notlike '*lodecut.test.exe') { [IO.File]::Copy($file, (Join-Path $newer $part ([IO.Path]::GetFileName($file)))) } }
}
$newExe = Join-Path $newer 'src/lodecut.exe'
$stream = [IO.File]::Open($newExe, 'Append'); $stream.WriteByte(0); $stream.Dispose()
$newHash = (Get-FileHash $newExe).Hash

Area 'Claude adapter' {
    [void][IO.Directory]::CreateDirectory($env:CLAUDE_CONFIG_DIR)
    $settings = Join-Path $env:CLAUDE_CONFIG_DIR 'settings.json'
    $folder = Join-Path $env:CLAUDE_CONFIG_DIR 'lodecut-output'; $installed = Join-Path $folder 'lodecut.exe'
    $before = '{"permissions":{"deny":["PowerShell(npm test *)"]},"hooks":{"Stop":[]}}'
    $same = { ([IO.File]::ReadAllText($settings) | ConvertFrom-Json | ConvertTo-Json -Compress -Depth 9) -eq ($before | ConvertFrom-Json | ConvertTo-Json -Compress -Depth 9) }
    [IO.File]::WriteAllText($settings, $before)
    $run = Start-It $exe @('claude', 'install')
    Check 'Claude adapter' 'install' ($run.Code -eq 0 -and (Test-Path $installed)) "exit $($run.Code) $($run.Out) $($run.Err)"
    $run = Start-It $exe @('claude', 'uninstall')
    Check 'Claude adapter' 'uninstall restores the settings' ($run.Code -eq 0 -and (& $same) -and !(Test-Path $folder)) "exit $($run.Code) $($run.Out) $($run.Err)`n$([IO.File]::ReadAllText($settings))"
    [void](Start-It $exe @('claude', 'install'))
    $busy = Start-Busy $installed
    try {
        $run = Start-It $newExe @('claude', 'install')
        Check 'Claude adapter' 'a newer version installs while the old one still runs' ($run.Code -eq 0 -and !$busy.HasExited -and (Get-FileHash $installed).Hash -eq $newHash) "exit $($run.Code) $($run.Out) $($run.Err)"
        $second = Start-Busy $installed
        $run = Start-It $newExe @('claude', 'uninstall')
        Check 'Claude adapter' 'uninstall works while the program still runs, and restores the settings' ($run.Code -eq 0 -and !$second.HasExited -and (& $same) -and !(Test-Path $folder)) "exit $($run.Code) $($run.Out) $($run.Err)`n$([IO.File]::ReadAllText($settings))"
    } finally { Stop-Busy $busy; if (Get-Variable second -ErrorAction Ignore) { Stop-Busy $second } }
    [void](Start-It $exe @('claude', 'install')); [void](Start-It $exe @('claude', 'uninstall'))
    $left = @([IO.Directory]::GetFiles([IO.Path]::GetTempPath(), 'lodecut-old-*.exe'))
    Check 'Claude adapter' 'the next installation clears the old copies away' (!$left.Count) ($left -join "`n")
}
Area 'From 1.6.0' {
    # A fresh 1.6.0 added no rules, and Claude Code then refused a command that the user had allowed.
    if (!$Old) { Check 'From 1.6.0' 'needs -Old FILE, the lodecut.exe of 1.6.0' $false; return }
    Check 'From 1.6.0' 'the old program is 1.6.0' ((Start-It $Old @('version')).Out.Trim() -eq 'Lodecut 1.6.0') $Old
    $kept = $env:CLAUDE_CONFIG_DIR; $env:CLAUDE_CONFIG_DIR = Join-Path $scratch 'claude-from-160'
    try {
        [void][IO.Directory]::CreateDirectory($env:CLAUDE_CONFIG_DIR)
        $settings = Join-Path $env:CLAUDE_CONFIG_DIR 'settings.json'
        [IO.File]::WriteAllText($settings, '{"permissions":{"allow":["Bash(npm test)"]}}')
        [void](Start-It $Old @('claude', 'install'))
        $allowed = { @(([IO.File]::ReadAllText($settings) | ConvertFrom-Json).permissions.allow) }
        $first = @(& $allowed)
        $run = Start-It $exe @('claude', 'install')
        $second = @(& $allowed)
        Check 'From 1.6.0' 'the upgrade adds the missing rules' ($run.Code -eq 0 -and $first.Count -eq 1 -and $second[0] -eq 'Bash(npm test)' -and $second -contains 'Bash(set -o pipefail)' -and @($second -like '*claude-view *').Count -eq 1 -and @($second -like 'Bash(*recall *').Count -eq 1) "$($run.Out) $($run.Err)`n$($second -join "`n")"
        $run = Start-It $exe @('claude', 'uninstall')
        Check 'From 1.6.0' 'uninstall takes out only those rules' ($run.Code -eq 0 -and ((& $allowed) -join '|') -eq 'Bash(npm test)') "$($run.Out) $($run.Err)`n$([IO.File]::ReadAllText($settings))"
    } finally { $env:CLAUDE_CONFIG_DIR = $kept }
}
Area 'Core package' {
    if (!$Core) { Check 'Core package' 'needs -Core ZIP, the package to publish' $false; return }
    $sum = ([IO.File]::ReadAllText("$Core.sha256") -split ' ')[0]
    Check 'Core package' 'the ZIP matches its SHA-256 file' ((Get-FileHash $Core).Hash -eq $sum) $sum
    $inside = Join-Path $scratch 'core'; [IO.Compression.ZipFile]::ExtractToDirectory($Core, $inside)
    Check 'Core package' 'it holds the program that is checked here' ((Get-FileHash (Join-Path $inside 'src/lodecut.exe')).Hash -eq (Get-FileHash $exe).Hash)
    if ($dry) { Note 'Core package' 'the rest not on Linux' 'skip'; return }
    $run = Start-It $pwsh @('-NoProfile', '-ExecutionPolicy', 'Bypass', '-File', (Join-Path $kit 'scripts/smoke-core.ps1'), '-Zip', $Core) $scratch '' 180000
    Check 'Core package' 'installs, shortens, recalls and uninstalls from the ZIP' ($run.Code -eq 0 -and $run.Out -match '(?m)^PASS ') "exit $($run.Code) $($run.Out) $($run.Err)"
    # The live window in Windows PowerShell, as its guide starts it, but without opening a window.
    $run = Start-It 'powershell.exe' @('-NoProfile', '-ExecutionPolicy', 'Bypass', '-File', (Join-Path $inside 'scripts/usage-monitor/live-savings.ps1'), '-Binary', $exe, '-Snapshot') $scratch '' 30000
    Check 'Core package' 'the live savings window can read the savings' ($run.Code -eq 0 -and $null -ne ($run.Out | ConvertFrom-Json).Total) "exit $($run.Code) $($run.Out) $($run.Err)"
}
Area 'Codex installer' {
    if ($dry) { Note 'Codex installer' 'not on Linux' 'skip'; return }
    [void][IO.Directory]::CreateDirectory($env:CODEX_HOME)
    $hooks = Join-Path $env:CODEX_HOME 'hooks.json'
    $other = '{"hooks":{"PreToolUse":[{"matcher":"^Other$","hooks":[{"type":"command","command":"echo unrelated"}]}]}}'
    [IO.File]::WriteAllText($hooks, $other)
    & (Join-Path $kit 'scripts/install.ps1') -CodexHome $env:CODEX_HOME | Out-Null
    $installed = Join-Path $env:CODEX_HOME 'skills/lodecut-output/lodecut.exe'
    $sent = @{ hook_event_name = 'PreToolUse'; tool_name = 'Bash'; session_id = $session; tool_input = @{ command = 'npm test' } } | ConvertTo-Json -Compress
    $busy = Start-Busy $installed
    try {
        $problem = try { & (Join-Path $newer 'scripts/install.ps1') -CodexHome $env:CODEX_HOME | Out-Null; '' } catch { "$_" }
        Check 'Codex installer' 'a newer version installs while the old one still runs' (!$problem -and !$busy.HasExited -and (Get-FileHash $installed).Hash -eq $newHash) $problem
        $command = (Get-Content $hooks -Raw | ConvertFrom-Json).hooks.PreToolUse[1].hooks[0].command
        # Codex starts a hook as cmd /C "COMMAND", without escaping quotes inside.
        foreach ($shell in 'pwsh', 'cmd') {
            $reply = if ($shell -eq 'cmd') { Start-It 'cmd.exe' @() $scratch $sent 15000 "/C `"$command`"" } else { Start-It $pwsh @('-NoProfile', '-Command', $command) $scratch $sent 15000 }
            Check 'Codex installer' "the installed hook answers under $shell" ($reply.Out -match 'Rerun') "$command $($reply.Out) $($reply.Err)"
        }
        $second = Start-Busy $installed
        $problem = try { & (Join-Path $newer 'scripts/install.ps1') -CodexHome $env:CODEX_HOME -Uninstall | Out-Null; '' } catch { "$_" }
        $now = [IO.File]::ReadAllText($hooks) -replace '\n *', '' -replace '": ', '":'
        Check 'Codex installer' 'uninstall works while the program still runs, and leaves the other hook' (!$problem -and !$second.HasExited -and $now.Trim() -ceq $other -and !(Test-Path $installed)) "$problem`n$now"
    } finally { Stop-Busy $busy; if (Get-Variable second -ErrorAction Ignore) { Stop-Busy $second } }
    foreach ($old in [IO.Directory]::GetFiles([IO.Path]::GetTempPath(), 'lodecut-old-*.exe')) { try { [IO.File]::Delete($old) } catch {} }
}
# The installers take over from RTK-Codex 1.3.0, as this was called before. $Rtk is its unpacked package or source with the program.
Area 'From RTK-Codex' {
    if ($dry) { Note 'From RTK-Codex' 'not on Linux' 'skip'; return }
    if (!$Rtk) { $Rtk = Get-Item (Join-Path $HOME 'Development/RTK-Codex-1.3.0-source-*/*/rtk-codex'), (Join-Path $HOME 'RTK-Codex-1.3.0') -ErrorAction SilentlyContinue | Where-Object { Test-Path (Join-Path $_ 'src/rtk-codex.exe') } | Select-Object -First 1 -ExpandProperty FullName }
    if (!$Rtk) { Check 'From RTK-Codex' 'needs -Rtk FOLDER with RTK-Codex 1.3.0' $false; return }
    $state = $env:LODECUT_STATE_DIR; Remove-Item Env:LODECUT_STATE_DIR
    try {
        $oldExe = Join-Path $Rtk 'src/rtk-codex.exe'
        Check 'From RTK-Codex' 'the old program is 1.3.0' ((Start-It $oldExe @('version')).Out.Trim() -eq 'RTK-Codex 1.3.0') $oldExe
        # Codex
        $env:CODEX_HOME = Join-Path $scratch 'codex-from-old'; [void][IO.Directory]::CreateDirectory($env:CODEX_HOME)
        $hooks = Join-Path $env:CODEX_HOME 'hooks.json'
        [IO.File]::WriteAllText($hooks, '{"hooks":{"PreToolUse":[{"matcher":"^Other$","hooks":[{"type":"command","command":"echo unrelated"}]}]}}')
        & (Join-Path $Rtk 'scripts/install.ps1') -CodexHome $env:CODEX_HOME | Out-Null
        $oldFolder = Join-Path $env:CODEX_HOME 'skills/rtk-output'
        $text = "kept by the old program`n" * 300
        $view = (Start-It (Join-Path $oldFolder 'rtk-codex.exe') @('filter', '--automatic') $scratch $text).Out
        $id = [regex]::Match($view, 'recall ([0-9a-f]{12,32}) --full').Groups[1].Value
        $busy = Start-Busy (Join-Path $oldFolder 'rtk-codex.exe')
        try { $problem = try { & (Join-Path $kit 'scripts/install.ps1') -CodexHome $env:CODEX_HOME 3>&1 | Out-String } catch { "THROWN $_" } } finally { Stop-Busy $busy }
        $now = [IO.File]::ReadAllText($hooks); $installed = Join-Path $env:CODEX_HOME 'skills/lodecut-output/lodecut.exe'
        Check 'From RTK-Codex' 'Codex: only the new hooks, the other hook stays, the old folder is gone' ($now -notlike '*rtk-*' -and [regex]::Matches($now, 'lodecut\.exe').Count -eq 3 -and $now -like '*echo unrelated*' -and !(Test-Path $oldFolder)) "$problem`n$now"
        Check 'From RTK-Codex' 'Codex: an output kept by the old program can be recalled' ($id -and (Start-It $installed @('recall', $id, '--full')).Out.Replace("`r", '') -eq $text) "$id $problem"
        $edited = Join-Path $scratch 'codex-edited'
        & (Join-Path $Rtk 'scripts/install.ps1') -CodexHome $edited | Out-Null
        [IO.File]::AppendAllText((Join-Path $edited 'skills/rtk-output/SKILL.md'), 'mine')
        $problem = try { & (Join-Path $kit 'scripts/install.ps1') -CodexHome $edited | Out-Null; '' } catch { "$_" }
        Check 'From RTK-Codex' 'Codex: an edited SKILL.md stops the installation and nothing changes' ($problem -like '*has changed*' -and (Test-Path (Join-Path $edited 'skills/rtk-output/rtk-codex.exe')) -and !(Test-Path (Join-Path $edited 'skills/lodecut-output/lodecut.exe'))) $problem
        # Claude Code
        $env:CLAUDE_CONFIG_DIR = Join-Path $scratch 'claude-from-old'; [void][IO.Directory]::CreateDirectory($env:CLAUDE_CONFIG_DIR)
        $settings = Join-Path $env:CLAUDE_CONFIG_DIR 'settings.json'
        [IO.File]::WriteAllText($settings, '{"permissions":{"allow":["Bash(git status)"]},"model":"opus"}')
        [void](Start-It $oldExe @('claude', 'install'))
        $oldFolder = Join-Path $env:CLAUDE_CONFIG_DIR 'rtk-output'
        $id = [regex]::Match((Start-It (Join-Path $oldFolder 'rtk-codex.exe') @('filter', '--automatic') $scratch $text).Out, 'recall ([0-9a-f]{12,32}) --full').Groups[1].Value
        $busy = Start-Busy (Join-Path $oldFolder 'rtk-codex.exe')
        try { $run = Start-It $exe @('claude', 'install') } finally { Stop-Busy $busy }
        $now = [IO.File]::ReadAllText($settings); $installed = Join-Path $env:CLAUDE_CONFIG_DIR 'lodecut-output/lodecut.exe'
        Check 'From RTK-Codex' 'Claude Code: only the new hooks and rules, the other settings stay, the old folder is gone' ($run.Code -eq 0 -and $now -notlike '*rtk-*' -and [regex]::Matches($now, '"claude-hook"').Count -eq 4 -and $now -like '*Bash(git status)*' -and $now -like '*opus*' -and !(Test-Path $oldFolder)) "$($run.Out) $($run.Err)`n$now"
        Check 'From RTK-Codex' 'Claude Code: an output kept by the old program can be recalled' ($id -and (Start-It $installed @('recall', $id, '--full')).Out.Replace("`r", '') -eq $text) "$id $($run.Out)"
    } finally { $env:LODECUT_STATE_DIR = $state }
}
$failedCount = @($results | Where-Object { $_.result -eq 'FAIL' }).Count
$okCount = @($results | Where-Object { $_.result -eq 'ok' }).Count
$summary = "$okCount passed, $failedCount failed"
[IO.File]::WriteAllText((Join-Path $place 'results.json'), (ConvertTo-Json @{ summary = $summary; results = $results } -Depth 5))
$text = @($summary, '') + ($results | ForEach-Object { "$($_.result.PadRight(5)) $($_.area): $($_.check)" + $(if ($_.result -eq 'FAIL') { "`n      " + $_.info.Replace("`n", "`n      ") }) })
[IO.File]::WriteAllLines((Join-Path $place 'results.txt'), [string[]]$text)
# Remove only the scratch folder that this run made.
if ([IO.Path]::GetFileName($scratch) -match '^scratch-[0-9a-f]{32}$') {
    # A process that a test left running can hold a file for a few seconds.
    [Environment]::CurrentDirectory = $place
    foreach ($try in 1..20) {
        try { [IO.Directory]::Delete($scratch, $true); break } catch { if ($try -eq 20) { Write-Host "Scratch folder left behind: $scratch" } else { Start-Sleep -Seconds 1 } }
    }
}
Write-Host "`n$summary. Details: $(Join-Path $place 'results.txt')"
exit $(if ($failedCount) { 1 } else { 0 })
