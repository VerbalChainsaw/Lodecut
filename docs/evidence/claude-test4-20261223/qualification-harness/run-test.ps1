#requires -Version 7.2
# RTK-Codex Windows test 4. Run:  pwsh -File .\run-test.ps1
# Everything happens in a new scratch folder next to this file. It does not read or change your real
# Codex or Claude Code setup, installs nothing, uses no account and needs no network.
# Results: results.txt and results.json next to this file.
Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'
$dry = $env:RTK_KIT_DRYRUN -eq '1'
if (!$IsWindows -and !$dry) { throw 'Run this on Windows.' }
$kit = $PSScriptRoot
$exe = Join-Path $kit 'src/rtk-codex.exe'
$scratch = Join-Path $kit "scratch-$([guid]::NewGuid().ToString('N'))"
[void][IO.Directory]::CreateDirectory($scratch)
# Only for this process and what it starts.
$ownCodexHome = $env:CODEX_HOME
$env:CODEX_RTK_STATE_DIR = Join-Path $scratch 'state'
$env:CODEX_HOME = Join-Path $scratch 'codex home'
$env:CLAUDE_CONFIG_DIR = Join-Path $scratch 'claude-home'
Remove-Item Env:CLAUDE_PROJECT_DIR, Env:CLAUDE_CODE_POWERSHELL_RESPECT_EXECUTION_POLICY -ErrorAction SilentlyContinue
# A changed Python file must not run from an old cache.
$env:PYTHONDONTWRITEBYTECODE = '1'
foreach ($name in 'CODEX_RTK_DISABLE','CODEX_RTK_RECALL_DISABLE','CODEX_RTK_RERUN_DISABLE','NODE_TEST_CONTEXT','FORCE_COLOR','CI') { Remove-Item "Env:$name" -ErrorAction SilentlyContinue }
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
    $testExe = Join-Path $kit 'src/rtk.test.exe'
    $env:RTK_TEST_PROGRAM = $exe
    # These three need the optional legacy engine, which this kit leaves out.
    $run = Start-It $testExe @('-test.v', '-test.skip', '^(TestRecallIsolationAndRecovery|TestRecallRetentionProtectsFreshAndEvictsOld|TestRecallConcurrentAndCleanup)$') (Join-Path $kit 'src') '' 300000
    $failed = @([regex]::Matches($run.Out, '(?m)^--- FAIL: .*$') | ForEach-Object { $_.Value }) -join '; '
    Check 'built-in tests' "the program's own tests, $([regex]::Matches($run.Out, '(?m)^--- PASS').Count) passed" ($run.Code -eq 0) "$failed`n$($run.Out.Substring([Math]::Max(0, $run.Out.Length - 1200)))"
}
Area 'hook tests' {
    if ((Find-Tool node) -and (Find-Tool rg)) {
        $run = Start-It (Find-Tool node).Path @('--test', '--test-reporter=tap', (Join-Path $kit 'tests/adapter.test.cjs')) (Join-Path $kit 'tests') '' 240000
        foreach ($line in [regex]::Matches($run.Out, '(?m)^(not ok|ok) \d+ - (.*?)\r?$')) { Check 'hook tests' $line.Groups[2].Value ($line.Groups[1].Value -eq 'ok') ([regex]::Match($run.Out, "(?s)not ok \d+ - $([regex]::Escape($line.Groups[2].Value)).{0,900}").Value) }
    } else { Note 'hook tests' 'need node and rg' 'skip' }
}

# A small made-up project per tool: pass, pass, one bug, same bug, fixed.
$projects = @{}
if (Find-Tool node) {
    $folder = Join-Path $scratch 'js'; [void][IO.Directory]::CreateDirectory($folder)
    [IO.File]::WriteAllText("$folder/package.json", '{"name":"shop","version":"1.0.0","scripts":{"test":"node --test shop.test.cjs"}}')
    $cases = (0..39 | ForEach-Object { "test('case $_ of the shop, ünïcode',()=>assert.equal($(if ($_ -eq 7) { 'total(2,3)' } else { '5' }),5));" }) -join "`n"
    [IO.File]::WriteAllText("$folder/shop.test.cjs", "const {test}=require('node:test');const assert=require('node:assert/strict');const {total}=require('./calc.cjs');`n$cases`n")
    $projects['node --test shop.test.cjs'] = @{ Folder = $folder; File = "$folder/calc.cjs"; Good = 'exports.total=(a,b)=>a+b;'; Bad = 'exports.total=(a,b)=>a-b;'; Sign = '-1 !== 5|actual: -1|-1' }
    if (Find-Tool npm) { $projects['npm test'] = $projects['node --test shop.test.cjs'] }
}
if (Find-Tool python) {
    $folder = Join-Path $scratch 'py'; [void][IO.Directory]::CreateDirectory($folder)
    $cases = (0..39 | ForEach-Object { "    def test_case_$_(self): self.assertEqual($(if ($_ -eq 7) { 'total(2,3)' } else { '5' }), 5)" }) -join "`n"
    [IO.File]::WriteAllText("$folder/test_shop.py", "import unittest`nfrom calc import total`nclass ShopTest(unittest.TestCase):`n$cases`n")
    $python = @{ Folder = $folder; File = "$folder/calc.py"; Good = "def total(a, b): return a + b`n"; Bad = "def total(a, b): return a - b`n"; Sign = '-1 != 5' }
    $projects['python -B -m unittest -v test_shop'] = $python
    if (Find-Tool pytest) { $projects['python -m pytest -v'] = $python }
}
if (Find-Tool go) {
    $folder = Join-Path $scratch 'go'; [void][IO.Directory]::CreateDirectory($folder)
    [IO.File]::WriteAllText("$folder/go.mod", "module shop`n`ngo 1.21`n")
    $cases = (0..39 | ForEach-Object { "func TestCase$_(t *testing.T) { if got := $(if ($_ -eq 7) { 'total(2, 3)' } else { '5' }); got != 5 { t.Errorf(`"got %d, want 5`", got) } }" }) -join "`n"
    [IO.File]::WriteAllText("$folder/shop_test.go", "package shop`n`nimport `"testing`"`n`n$cases`n")
    $projects['go test -v ./...'] = @{ Folder = $folder; File = "$folder/calc.go"; Good = "package shop`n`nfunc total(a, b int) int { return a + b }`n"; Bad = "package shop`n`nfunc total(a, b int) int { return a - b }`n"; Sign = 'got -1, want 5' }
}
Area 'real commands through the Codex hook' {
    foreach ($command in $projects.Keys) {
        $project = $projects[$command]; $sizes = @(); $area = 'Codex form'
        foreach ($step in @('pass', 'Good'), @('pass again', 'Good'), @('one bug', 'Bad'), @('same bug', 'Bad'), @('fixed', 'Good')) {
            [IO.File]::WriteAllText($project.File, $project[$step[1]])
            $raw = Start-It $pwsh @('-NoProfile', '-NonInteractive', '-Command', "$command; exit `$LASTEXITCODE") $project.Folder
            $view = Invoke-AsCodex $command $project.Folder
            $sizes += "$($step[0]) $($raw.Out.Length + $raw.Err.Length) to $($view.Out.Length + $view.Err.Length)"
            $right = $view.Code -eq $raw.Code -and ($step[1] -eq 'Good') -eq ($view.Code -eq 0)
            if ($step[1] -eq 'Bad') { $right = $right -and $view.Out -match $project.Sign }
            if ($step[0] -ne 'pass') { $right = $right -and $view.Out -match 'unchanged lines' -and (Get-Recalled $view.Out).Length -gt $view.Out.Length }
            Check $area "$command, $($step[0])" $right "exit $($raw.Code) and $($view.Code)`n$($view.Out)`n$($view.Err)"
        }
        Note $area "$command, characters: $($sizes -join ', ')" 'info'
    }
}
Area 'single tests' {
    if ($projects.Contains('node --test shop.test.cjs')) {
        $folder = $projects['node --test shop.test.cjs'].Folder
        foreach ($command in "node --test --test-name-pattern 'case 7 of' shop.test.cjs", 'npm test -- shop.test.cjs', 'npm test 2>&1') {
            if ($command -like 'npm*' -and !(Find-Tool npm)) { continue }
            $view = Invoke-AsCodex $command $folder
            Check 'single tests' $command ($view.Code -eq 0 -and $view.Out -match 'case 7 of the shop|pass 40') "exit $($view.Code) $($view.Out) $($view.Err)"
        }
    }
}
Area 'stopped and unusual commands' {
    if (Find-Tool node) {
        $node = (Find-Tool node).Path
        [IO.File]::WriteAllText("$scratch/hang.cjs", "for(let i=0;i<50;i++)console.log('PASS case-'+i);console.log('RUNNING deadlock.test');setTimeout(()=>{},60000);")
        $run = Start-It $exe @('terminal', 'Store', '--', $node, "$scratch/hang.cjs") $scratch '' 5000
        # A valid compact range is equivalent to its literal cases. Check every
        # value exactly once and in order, and keep the final running marker.
        $cases = [Collections.Generic.List[int]]::new()
        foreach ($match in [regex]::Matches($run.Out, 'case-(?:\{(\d+)\.\.(\d+)\}|(\d+))')) {
            if ($match.Groups[1].Success) {
                $first = [int]$match.Groups[1].Value; $last = [int]$match.Groups[2].Value
                if ($first -lt 0 -or $last -gt 49 -or $last -lt $first) { $cases.Add(-1) }
                else { foreach ($n in $first..$last) { $cases.Add($n) } }
            } else { $cases.Add([int]$match.Groups[3].Value) }
        }
        $allCases = ($cases -join ',') -eq ((0..49) -join ',')
        Check 'stopped commands' 'a hung command has shown every case 0-49 and final running marker' (!$run.Ended -and $allCases -and $run.Out.TrimEnd().EndsWith('RUNNING deadlock.test')) $run.Out
        [IO.File]::WriteAllText("$scratch/order.cjs", "const fs=require('fs');for(let i=0;i<40;i++){fs.writeSync(1,'suite '+i+'\n');fs.writeSync(2,'suite '+i+': FAILED\n');}process.exitCode=3;")
        $run = Start-It $exe @('terminal', 'Store', '--', $node, "$scratch/order.cjs")
        $want = (0..39 | ForEach-Object { "suite $_`nsuite $($_): FAILED`n" }) -join ''
        Check 'stopped commands' 'errors stay in order, exit 3 is kept' ($run.Out -eq $want -and $run.Code -eq 3) "$($run.Code) $($run.Out)"
        [IO.File]::WriteAllText("$scratch/child.cjs", "require('child_process').spawn(process.execPath,['-e','setTimeout(()=>{},9000)'],{stdio:'inherit',detached:true}).unref();console.log('done');")
        $run = Start-It $exe @('terminal', 'Store', '--', $node, "$scratch/child.cjs")
        Check 'stopped commands' "a process left running does not hold the command ($([Math]::Round($run.Seconds,1)) s)" ($run.Seconds -lt 7 -and $run.Out -match 'done') $run.Out
        [IO.File]::WriteAllText("$scratch/helper.cjs", "require('child_process').spawn(process.execPath,['-e','setTimeout(()=>{console.log(1)},4500);setTimeout(()=>{console.log(2)},5000);setTimeout(()=>{require(\'fs\').writeFileSync(\'helper-alive\',\'\')},5500)'],{stdio:'inherit',detached:true}).unref();console.log('done');process.exitCode=3;")
        $run = Start-It $exe @('rerun', 'helper', '--', $node, "$scratch/helper.cjs")
        Start-Sleep -Seconds 6
        Check 'stopped commands' 'a process left running goes on, and exit 3 is kept' ($run.Code -eq 3 -and $run.Out -match 'still running' -and (Test-Path "$scratch/helper-alive")) "$($run.Code) $($run.Out)"
        [IO.File]::WriteAllText("$scratch/many.cjs", "for(let i=0;i<300;i++)console.log('PASS case '+i+' ('+(process.pid%900+1)+' ms)');console.log('Tests: 300 passed, 300 total');")
        [void](Start-It $exe @('rerun', 'par', '--', $node, "$scratch/many.cjs"))
        $answers = 1..16 | ForEach-Object -ThrottleLimit 8 -Parallel { Set-Location -LiteralPath $using:scratch; & $using:exe rerun par -- $using:node "$using:scratch/many.cjs" 2>&1 | Out-String }
        $short = @($answers | Where-Object { $_.Length -lt 900 -and $_ -match '300 passed' }).Count
        $recalled = @($answers | Where-Object { $id = [regex]::Match($_, 'recall ([0-9a-f]{12})').Groups[1].Value; $id -and ((& $exe recall $id --full) -join "`n") -match 'PASS case 299' }).Count
        Check 'parallel runs' '16 runs at once, all short and recallable' ($short -eq 16 -and $recalled -eq 16) "$short short, $recalled recalled. Longest: $($answers | Sort-Object Length -Descending | Select-Object -First 1)"
    }
}
Area 'Codex installer' {
    $install = Join-Path $kit 'scripts/install.ps1'
    if ($dry) { Note 'Codex installer' 'not on Linux' 'skip'; return }
    [void][IO.Directory]::CreateDirectory($env:CODEX_HOME)
    $hooks = Join-Path $env:CODEX_HOME 'hooks.json'
    [IO.File]::WriteAllText($hooks, '{"hooks":{"PreToolUse":[{"matcher":"^Other$","hooks":[{"type":"command","command":"echo unrelated"}]}]}}')
    & $install -CodexHome $env:CODEX_HOME | Out-Null
    $command = (Get-Content $hooks -Raw | ConvertFrom-Json).hooks.PreToolUse[1].hooks[0].command
    $sent = @{ hook_event_name = 'PreToolUse'; tool_name = 'Bash'; session_id = $session; tool_input = @{ command = 'npm test' } } | ConvertTo-Json -Compress
    # Codex starts a hook as cmd /C "COMMAND", without escaping quotes inside.
    foreach ($shell in 'pwsh', 'cmd') {
        $reply = if ($shell -eq 'cmd') { Start-It 'cmd.exe' @() $scratch $sent 15000 "/C `"$command`"" } else { Start-It $pwsh @('-NoProfile', '-Command', $command) $scratch $sent 15000 }
        Check 'Codex installer' "the installed hook answers under $shell" ($reply.Out -match 'Rerun') "$command`
$($reply.Out) $($reply.Err)"
    }
    # The kept outputs of this session are named after Codex compacted it.
    $start = @((Get-Content $hooks -Raw | ConvertFrom-Json).hooks.SessionStart)[0]
    $compact = @{ hook_event_name = 'SessionStart'; source = 'compact'; session_id = $session; cwd = $scratch } | ConvertTo-Json -Compress
    $env:CODEX_RTK_STATE_DIR = Join-Path $scratch 'state'
    $reply = Start-It 'cmd.exe' @() $scratch $compact 15000 "/C `"$($start.hooks[0].command)`""
    $told = if ($reply.Out) { ($reply.Out | ConvertFrom-Json).hookSpecificOutput.additionalContext } else { '' }
    Check 'Codex installer' 'after a compaction Codex is told which outputs still exist' ($start.matcher -eq 'compact' -and $told -match '(?m)^- [0-9a-f]{12}  ' -and $told -match 'recall ID --grep') "$($reply.Out) $($reply.Err)"
    Note 'Codex installer' "the reminder: $told" 'info'
    & $install -CodexHome $env:CODEX_HOME -Uninstall | Out-Null
    # Values of other tools stay as written, and a file with comments is refused.
    $exactHome = Join-Path $scratch 'exact home'
    [void][IO.Directory]::CreateDirectory($exactHome)
    $exactHooks = Join-Path $exactHome 'hooks.json'
    $exact = '{"hooks":{"Stop":[{"hooks":[{"type":"command","command":"a && b <c>","added":"2024-03-05T10:00:00+02:00","id":12345678901234567890,"n":1.50}]}]}}'
    [IO.File]::WriteAllText($exactHooks, $exact)
    & $install -CodexHome $exactHome | Out-Null
    & $install -CodexHome $exactHome -Uninstall | Out-Null
    $same = [IO.File]::ReadAllText($exactHooks) -replace '\n *', '' -replace '": ', '":'
    Check 'Codex installer' 'values of other tools stay exactly as written' ($same -ceq $exact) $same
    $commented = "{ // mine`n""hooks"":{}}"
    [IO.File]::WriteAllText($exactHooks, $commented)
    $refused = try { & $install -CodexHome $exactHome | Out-Null; $false } catch { $true }
    Check 'Codex installer' 'a file with comments is refused and left alone' ($refused -and [IO.File]::ReadAllText($exactHooks) -ceq $commented) ([IO.File]::ReadAllText($exactHooks))
    $left = Get-Content $hooks -Raw
    Check 'Codex installer' 'uninstall leaves the other hook alone' ($left -match 'echo unrelated' -and $left -notmatch 'rtk') $left
}
Area 'Claude Code adapter' {
    [void][IO.Directory]::CreateDirectory($env:CLAUDE_CONFIG_DIR)
    $settings = Join-Path $env:CLAUDE_CONFIG_DIR 'settings.json'
    $before = '{"permissions":{"deny":["PowerShell(npm test *)"]},"hooks":{"Stop":[]}}'
    [IO.File]::WriteAllText($settings, $before)
    $run = Start-It $exe @('claude', 'install')
    $config = Get-Content $settings -Raw | ConvertFrom-Json
    $entry = $config.hooks.PostToolUse[0]
    $installed = $entry.hooks[0].command
    $hookCount = [regex]::Matches((Get-Content $settings -Raw), 'claude-hook').Count
    Check 'Claude adapter' 'install adds the hooks, the program and its script' ($run.Code -eq 0 -and $entry.matcher -eq 'Bash|PowerShell' -and @($config.hooks.PreToolUse).Count -eq 1 -and $config.hooks.SessionStart[0].matcher -eq 'compact' -and (Test-Path $installed) -and (Test-Path (Join-Path (Split-Path $installed) 'view.ps1'))) "$($run.Out) $($run.Err)"
    $lines = { param($ms) ((0..59 | ForEach-Object { "PASS src/module-$_.test.js ($($ms + $_) ms)" }) + 'Tests: 480 passed, 480 total') -join "`n" }
    $bash = @("$env:ProgramFiles/Git/bin/bash.exe", "$env:LOCALAPPDATA/Programs/Git/bin/bash.exe", '/bin/bash') | Where-Object { $_ -and (Test-Path $_) } | Select-Object -First 1
    foreach ($tool in 'PowerShell', 'Bash') {
        $answers = foreach ($ms in 3, 9) {
            $sent = @{ session_id = $session; cwd = $scratch; hook_event_name = 'PostToolUse'; tool_name = $tool; tool_input = @{ command = 'npm test' }; tool_response = @{ stdout = (& $lines $ms); stderr = ''; interrupted = $false; isImage = $false } } | ConvertTo-Json -Compress -Depth 5
            (Start-It $installed @('claude-hook') $scratch $sent 15000).Out
        }
        $view = ($answers[1] | ConvertFrom-Json).hookSpecificOutput.updatedToolOutput.stdout
        Check 'Claude adapter' "$tool, second run is short" ($view -match 'unchanged lines' -and $view -match '480 passed') "$view"
        $recall = [regex]::Match($view, '\[full output: (.*)\]').Groups[1].Value
        $shell = if ($tool -eq 'Bash') { $bash } else { $pwsh }
        if (!$shell) { Note 'Claude adapter' 'Git Bash not found' 'skip'; continue }
        $arguments = if ($tool -eq 'Bash') { @('-c', $recall) } else { @('-NoProfile', '-Command', $recall) }
        $full = (Start-It $shell $arguments).Out
        Check 'Claude adapter' "$tool, the printed recall command works as written" ($full.Replace("`r", '').TrimEnd() -eq (& $lines 9)) "$recall`n$full"
    }
    function Send-Claude([hashtable]$Event) {
        $sent = @{ session_id = $session; cwd = $scratch; permission_mode = 'auto'; tool_use_id = "toolu_$([guid]::NewGuid().ToString('N'))" } + $Event | ConvertTo-Json -Compress -Depth 5
        $reply = (Start-It $installed @('claude-hook') $scratch $sent 15000).Out
        if ($reply) { ($reply | ConvertFrom-Json).hookSpecificOutput }
    }
    function Get-Piped([string]$Tool, [string]$Command, [string]$Folder, [string]$Mode = 'auto') {
        $sent = @{ session_id = $session; cwd = $Folder; permission_mode = $Mode; tool_use_id = "toolu_$([guid]::NewGuid().ToString('N'))"; hook_event_name = 'PreToolUse'; tool_name = $Tool; tool_input = @{ command = $Command; description = 'x' } } | ConvertTo-Json -Compress
        $reply = (Start-It $installed @('claude-hook') $scratch $sent 15000).Out
        if ($reply) { ($reply | ConvertFrom-Json).hookSpecificOutput.updatedInput.command }
    }
    # The denied command must reach Claude Code exactly as it is.
    Check 'Claude pipe' 'a command with a deny rule is left alone' ($null -eq (Get-Piped 'PowerShell' 'npm test' $scratch)) 'piped'
    [IO.File]::WriteAllText($settings, '{}')
    $plain = $installed.Replace('\', '/') -match '^[A-Za-z0-9_./:-]+$'
    $realHome = [Environment]::GetFolderPath('UserProfile').Replace('\', '/') -match '^[A-Za-z0-9_./:-]+$'
    Note 'Claude pipe' "PowerShell can use the pipe in your own user folder: $realHome" 'info'
    foreach ($tool in 'PowerShell', 'Bash') {
        if ($tool -eq 'Bash' -and !$bash) { Note 'Claude pipe' 'Git Bash not found' 'skip'; continue }
        if ($tool -eq 'PowerShell' -and !$plain) { Note 'Claude pipe' "PowerShell needs a folder without spaces: $kit" 'skip'; continue }
        if ($tool -eq 'PowerShell') { Check 'Claude pipe' 'PowerShell is left alone where rules decide' ($null -eq (Get-Piped $tool 'npm test' $scratch 'default')) 'piped' }
        $start = { param([string]$Line, [string]$Folder, [int]$Limit = 120000) if ($tool -eq 'Bash') { Start-It $bash @('-c', $Line) $Folder '' $Limit } else { Start-It $pwsh @('-NoProfile', '-NonInteractive', '-ExecutionPolicy', 'Bypass', '-Command', "`$LASTEXITCODE = 0; $Line; exit `$LASTEXITCODE") $Folder '' $Limit } }
        foreach ($command in $projects.Keys) {
            $project = $projects[$command]; $sizes = @()
            foreach ($step in @('pass', 'Good'), @('pass again', 'Good'), @('one bug', 'Bad'), @('same bug', 'Bad'), @('fixed', 'Good')) {
                [IO.File]::WriteAllText($project.File, $project[$step[1]])
                $raw = & $start $command $project.Folder
                $line = Get-Piped $tool $command $project.Folder
                if (!$line) { Check 'Claude pipe' "$tool, $command gets the pipe" $false 'not piped'; break }
                $view = & $start $line $project.Folder
                $sizes += "$($step[0]) $($raw.Out.Length + $raw.Err.Length) to $($view.Out.Length + $view.Err.Length)"
                $after = if ($view.Code) { @{ hook_event_name = 'PostToolUseFailure'; tool_name = $tool; tool_input = @{ command = $line }; error = "Exit code $($view.Code)`n$($view.Out)" } } else { @{ hook_event_name = 'PostToolUse'; tool_name = $tool; tool_input = @{ command = $line }; tool_response = @{ stdout = $view.Out; stderr = ''; interrupted = $false; isImage = $false } } }
                $twice = Send-Claude $after
                $right = $view.Code -eq $raw.Code -and ($step[1] -eq 'Good') -eq ($view.Code -eq 0) -and $view.Out -notmatch 'RTK status' -and !$twice
                if ($step[1] -eq 'Bad') { $right = $right -and $view.Out -match $project.Sign }
                if ($step[0] -ne 'pass') {
                    $full = Get-Recalled $view.Out
                    $right = $right -and $view.Out -match 'unchanged lines' -and $full.Length -gt $view.Out.Length
                    if ($command -match 'node|npm') { $right = $right -and $full -match 'ünïcode' }
                }
                Check 'Claude pipe' "$tool, $command, $($step[0])" $right "$line`nexit $($raw.Code) and $($view.Code)`n$($view.Out)`n$($view.Err)"
            }
            Note 'Claude pipe' "$tool, $command, characters: $($sizes -join ', ')" 'info'
        }
        if ($projects.Contains('node --test shop.test.cjs')) {
            # Stopped by a time limit: what was printed must be there.
            [IO.File]::WriteAllText("$scratch/stuck.test.cjs", "for(let i=0;i<50;i++)console.log('PASS case-'+i);console.log('RUNNING deadlock');setTimeout(()=>{},60000);")
            $line = Get-Piped $tool 'node --test stuck.test.cjs' $scratch
            $raw = & $start 'node --test stuck.test.cjs' $scratch 8000
            $view = & $start $line $scratch 8000
            Check 'Claude pipe' "$tool, a stopped command shows what it printed" (!$view.Ended -and ($view.Out -match 'deadlock') -eq ($raw.Out -match 'deadlock')) "$($raw.Out.Length) characters without, with: $($view.Out)"
            # A server that "npm test" leaves running.
            if (Find-Tool npm) {
                $folder = Join-Path $scratch "server-$tool"; [void][IO.Directory]::CreateDirectory($folder)
                [IO.File]::WriteAllText("$folder/package.json", '{"name":"server","version":"1.0.0","scripts":{"test":"node server.cjs"}}')
                [IO.File]::WriteAllText("$folder/server.cjs", "require('child_process').spawn(process.execPath,['-e','setTimeout(()=>{},20000)'],{stdio:'inherit',detached:true}).unref();console.log('done');")
                $raw = & $start 'npm test' $folder 40000
                $view = & $start (Get-Piped $tool 'npm test' $folder) $folder 40000
                $again = Get-Piped $tool 'npm test' $folder
                $times = "$([Math]::Round($raw.Seconds,1)) s without, $([Math]::Round($view.Seconds,1)) s with, piped again: $([bool]$again)"
                if ($tool -eq 'Bash') { Check 'Claude pipe' 'Bash, a test that leaves a server running ends with the command' ($view.Seconds -lt 15 -and $view.Out -match 'the command has ended') "$times`n$($view.Out)" }
                else { Check 'Claude pipe' 'PowerShell, a server left running is noticed and the command is not piped again' ($view.Out -match 'the command has ended' -and !$again) "$times`n$($view.Out)" }
                Note 'Claude pipe' "$tool, tests that leave a server running: $times" 'info'
            }
            # Silent for a while, but still at work: no such notice.
            [IO.File]::WriteAllText("$scratch/slow.test.cjs", "console.log('Tests: 1 passed, 1 total');setTimeout(()=>console.log('second part'),9000);")
            $view = & $start (Get-Piped $tool 'node --test slow.test.cjs' $scratch) $scratch 40000
            Check 'Claude pipe' "$tool, a slow test is not taken for one that ended" ($view.Out -match 'second part' -and $view.Out -notmatch 'the command has ended') "$($view.Seconds) s`n$($view.Out)"
        }
    }
    $told = (Send-Claude @{ hook_event_name = 'SessionStart'; source = 'compact' }).additionalContext
    Check 'Claude pipe' 'after a compaction Claude is told which outputs still exist' ($told -match '(?m)^- [0-9a-f]{12}  ' -and $told -match 'recall ID --grep') "$told"
    $found = Start-It $installed @('recall', '--all', '--grep', 'case.?7|case_7|TestCase7')
    Check 'search' 'one search over all kept outputs finds the failing case' ($found.Code -eq 0 -and $found.Out -match '(?m)^\[[0-9a-f]{12}  .*matching lines' -and $found.Out -match '(?m)^\d+: ') "$($found.Out) $($found.Err)"
    Note 'search' $found.Out 'info'
    $run = Start-It $exe @('claude', 'uninstall')
    [IO.File]::WriteAllText($settings, $before)
    $repeatInstall = Start-It $exe @('claude', 'install')
    $run = Start-It $exe @('claude', 'uninstall')
    $after = (Get-Content $settings -Raw | ConvertFrom-Json | ConvertTo-Json -Compress -Depth 9)
    # Two installations at the same time.
    $broken = 0
    foreach ($round in 1..3) {
        $both = 1..2 | ForEach-Object { Start-Process -FilePath $exe -ArgumentList 'claude', 'install' -PassThru -WindowStyle Hidden }
        $both | ForEach-Object { $_.WaitForExit() }
        $text = Get-Content $settings -Raw
        if (!(Test-Path $installed) -or ([regex]::Matches($text, 'claude-hook')).Count -ne $hookCount) { $broken++ }
        [void](Start-It $exe @('claude', 'uninstall'))
    }
    Check 'Claude adapter' 'two installations at once leave one complete installation' ($broken -eq 0) "$broken of 3 broken`n$text"
    Check 'Claude adapter' 'uninstall restores the settings' ($repeatInstall.Code -eq 0 -and $run.Code -eq 0 -and $after -eq ($before | ConvertFrom-Json | ConvertTo-Json -Compress -Depth 9)) "install=$($repeatInstall.Code) $($repeatInstall.Err);`n uninstall=$($run.Code) $($run.Err);`n settings=$after"
}
Area 'Any command' {
    $log = "$scratch/app.log"
    $rows = foreach ($i in 0..299) { if ($i -eq 170) { '2026-12-23T04:02:50 ERROR checkout failed: provider timeout after 3000ms order=88213' } else { '2026-12-23T04:{0:00}:{1:00} INFO GET /cart 200 {2}ms req={3:x8}' -f [Math]::Floor($i / 60), ($i % 60), (7 + $i % 50), (2882400000 + $i * 7919) } }
    [IO.File]::WriteAllText($log, ($rows -join "`r`n") + "`r`n")
    $people = foreach ($i in 1..80) { [ordered]@{ id = $i; name = "Person $i"; plan = 'free'; note = if ($i -eq 41) { 'a | b' } else { "$i" } } }
    [IO.File]::WriteAllText("$scratch/people.json", ($people | ConvertTo-Json))
    $printed = @{}
    foreach ($file in 'app.log', 'people.json') { $printed[$file] = (Start-It $pwsh @('-NoProfile', '-Command', "Get-Content $file")).Out }
    function Send-Claude2([string]$File) {
        $sent = @{ session_id = "any-$session"; cwd = $scratch; hook_event_name = 'PostToolUse'; permission_mode = 'auto'; tool_name = 'PowerShell'; tool_use_id = "t_$([guid]::NewGuid().ToString('N'))"; tool_input = @{ command = "Get-Content $File" }; tool_response = @{ stdout = $printed[$File]; stderr = ''; interrupted = $false; isImage = $false } } | ConvertTo-Json -Compress -Depth 5
        $reply = (Start-It $exe @('claude-hook') $scratch $sent 15000).Out
        if ($reply) { ($reply | ConvertFrom-Json).hookSpecificOutput.updatedToolOutput.stdout }
    }
    $view = Send-Claude2 'app.log'
    Check 'Any command' 'a log shows its patterns and the one error' ($view -match '(?m)^299x, lines 1 to 300: ' -and $view -match '(?m)^171: .*order=88213' -and $view.Length * 8 -lt $printed['app.log'].Length) "$view"
    $line = [regex]::Match($view, '\[full output: (.*)\]').Groups[1].Value
    $full = (Start-It $pwsh @('-NoProfile', '-Command', $line)).Out
    Check 'Any command' 'the printed recall command gives the log back' ($full.Replace("`r", '').TrimEnd() -eq $printed['app.log'].Replace("`r", '').TrimEnd()) "$line`n$($full.Length) of $($printed['app.log'].Length)"
    $near = (Start-It $pwsh @('-NoProfile', '-Command', $line.Replace('--full', "--about 'why did the checkout fail'"))).Out
    Check 'Any command' 'recall --about finds the line by meaning words' ($near -match '171: .*order=88213') "$near"
    $view = Send-Claude2 'app.log'
    Check 'Any command' 'the same result again is one note' ($view -match 'the same 300 lines as this command printed' -and $view.Length -lt 400) "$view"
    $view = Send-Claude2 'people.json'
    Check 'Any command' 'JSON becomes a table with every value' ($view -match 'in every row: plan: free' -and $view -match '(?m)^ 41 \| Person 41 \| "a \| b"\r?$' -and $view -match '(?m)^ 80 \| Person 80 \| "80"\r?$') "$view"
    # Codex: a hook after the command, also when Codex cut the result.
    foreach ($case in 'whole', 'cut') {
        $text = $printed['app.log'].Replace("`r", '')
        if ($case -eq 'cut') { $text = "Warning: truncated output (original token count: 9999)`nTotal output lines: 300`n`n" + $text.Substring(0, 3000) + '...100 tokens truncated...' + $text.Substring($text.Length - 3000) }
        $sent = @{ session_id = "codex-$case-$session"; turn_id = 't'; cwd = $scratch; hook_event_name = 'PostToolUse'; tool_name = 'Bash'; tool_use_id = 'c'; tool_input = @{ command = 'Get-Content app.log' }; tool_response = $text } | ConvertTo-Json -Compress -Depth 5
        $run = Start-It $exe @() $scratch $sent 15000
        $reply = if ($run.Out) { $run.Out | ConvertFrom-Json }
        Check 'Any command' "Codex, a $case result" ($reply.decision -eq 'block' -and $reply.reason -match '(?m)^171: .*order=88213') "$($run.Out) $($run.Err)"
    }
    $sent = @{ session_id = "none-$session"; cwd = $scratch; hook_event_name = 'PostToolUse'; tool_name = 'Bash'; tool_input = @{ command = 'gci env:' }; tool_response = ((1..60 | ForEach-Object { "NAME_$_                 value$_" }) -join "`n") + "`nDB_PASSWORD             hunter2" } | ConvertTo-Json -Compress -Depth 5
    $run = Start-It $exe @() $scratch $sent 15000
    Check 'Any command' 'variables are neither changed nor stored' ($run.Code -eq 0 -and !$run.Out) $run.Out
}
Area 'Other apps' {
    # A made-up user folder, with a space and a letter that is not in English.
    $user = Join-Path $scratch 'Zoë Test'
    $realUser = $env:USERPROFILE; $realPosix = $env:HOME; $realConfig = $env:XDG_CONFIG_HOME; $realCopilot = $env:COPILOT_HOME; $state = $env:CODEX_RTK_STATE_DIR
    try {
        $env:USERPROFILE = $user; $env:HOME = $user; $env:XDG_CONFIG_HOME = $null; $env:COPILOT_HOME = $null
        $before = '{"theme":"mine","hooks":{"AfterTool":[{"matcher":"x","hooks":[{"type":"command","command":"other"}]}]}}'
        $places = [ordered]@{ gemini = '.gemini/settings.json'; qwen = '.qwen/settings.json'; copilot = '.copilot/hooks/rtk-codex.json'; opencode = '.config/opencode/plugins/rtk-codex.js' }
        foreach ($app in $places.Keys) {
            $file = Join-Path $user $places[$app]
            $missing = Start-It $exe @('agent', 'install', $app)
            [void][IO.Directory]::CreateDirectory((Join-Path $user ($(if ($app -eq 'opencode') { '.config/opencode' } else { ".$app" }))))
            if ($app -in 'gemini', 'qwen') { [IO.File]::WriteAllText($file, $before) }
            $first = Start-It $exe @('agent', 'install', $app)
            $text = [IO.File]::ReadAllText($file)
            $second = Start-It $exe @('agent', 'install', $app)
            Check 'Other apps' "$app, install, and again without a change" ($missing.Code -eq 1 -and $first.Code -eq 0 -and $second.Code -eq 0 -and $text -match 'agent-hook' -and [IO.File]::ReadAllText($file) -eq $text) "$($missing.Err)$($first.Err)$($second.Err)`n$text"
        }
        $program = Join-Path $user '.rtk-codex/rtk-codex.exe'
        $log = [IO.File]::ReadAllText("$scratch/app.log").Replace("`r", '')
        $command = (Get-Content (Join-Path $user '.gemini/settings.json') -Raw | ConvertFrom-Json).hooks.AfterTool[1].hooks[0].command
        $sent = @{ session_id = 'g'; cwd = $scratch; hook_event_name = 'AfterTool'; tool_name = 'run_shell_command'; tool_input = @{ command = 'Get-Content app.log' }; tool_response = @{ llmContent = "<untrusted_context>`nOutput: ${log}Exit Code: 3`nProcess Group PGID: 7`n</untrusted_context>" } } | ConvertTo-Json -Compress -Depth 5
        $run = Start-It $pwsh @('-NoProfile', '-NonInteractive', '-Command', $command) $scratch $sent 20000
        $reply = if ($run.Out) { $run.Out | ConvertFrom-Json }
        Check 'Other apps' 'gemini, the hook command works as written' ($reply.decision -eq 'deny' -and $reply.reason -match 'order=88213' -and $reply.reason -match "`nExit Code: 3`n") "$command`n$($run.Out) $($run.Err)"
        $recall = [regex]::Match("$($reply.reason)", '\[full output: (.*)\]').Groups[1].Value
        $full = (Start-It $pwsh @('-NoProfile', '-Command', $recall)).Out
        Check 'Other apps' 'gemini, the recall command works as written' ($full.Replace("`r", '').TrimEnd() -eq $log.TrimEnd()) $recall
        $sent = @{ sessionId = 'c'; cwd = $scratch; toolName = 'powershell'; toolArgs = @{ command = 'Get-Content app.log' }; toolResult = @{ resultType = 'success'; textResultForLlm = "$log<shellId: 0 completed with exit code 3>" } } | ConvertTo-Json -Compress -Depth 5
        $run = Start-It $program @('agent-hook', 'copilot') $scratch $sent 20000
        Check 'Other apps' 'copilot, a shorter result with its exit code' ($run.Out -match 'modifiedResult' -and $run.Out -match 'order=88213' -and $run.Out -match 'completed with exit code 3') "$($run.Out) $($run.Err)"
        $sent = @{ event = 'after'; session = 'o'; folder = $scratch; command = 'type app.log'; output = $log; exit = 0 } | ConvertTo-Json -Compress -Depth 5
        $run = Start-It $program @('agent-hook', 'opencode') $scratch $sent 20000
        $recall = if ($run.Out) { [regex]::Match(($run.Out | ConvertFrom-Json).output, '\[full output: (.*)\]').Groups[1].Value }
        Check 'Other apps' 'opencode, a shorter result' ($run.Out -match 'order=88213') "$($run.Out) $($run.Err)"
        if ($IsWindows -and $recall) {
            [IO.File]::WriteAllText("$scratch/recall.cmd", "@chcp 65001 >nul`r`n@$recall`r`n")
            $full = (Start-It $env:ComSpec @('/d', '/c', "$scratch\recall.cmd".Replace('/', '\'))).Out
            Check 'Other apps' 'opencode, the recall command works in cmd' ($full.Replace("`r", '').TrimEnd() -eq $log.TrimEnd()) "$recall`n$($full.Length)"
        }
        foreach ($app in $places.Keys) {
            $run = Start-It $exe @('agent', 'uninstall', $app)
            $file = Join-Path $user $places[$app]
            $clean = if ($app -in 'gemini', 'qwen') { ([IO.File]::ReadAllText($file) | ConvertFrom-Json | ConvertTo-Json -Compress -Depth 9) -eq ($before | ConvertFrom-Json | ConvertTo-Json -Compress -Depth 9) } else { !(Test-Path $file) }
            Check 'Other apps' "$app, uninstall leaves nothing of ours" ($run.Code -eq 0 -and $clean) "$($run.Out)$($run.Err)"
        }
        Check 'Other apps' 'the program goes with its last app' (!(Test-Path $program)) $program
    } finally { $env:USERPROFILE = $realUser; $env:HOME = $realPosix; $env:XDG_CONFIG_HOME = $realConfig; $env:COPILOT_HOME = $realCopilot; $env:CODEX_RTK_STATE_DIR = $state }
}
Area 'live Codex' {
    # The installed Codex with a stand-in for the model on this PC, in the scratch way of the earlier live check.
    $node = Find-Tool node
    $codex = @(foreach ($name in 'codex.exe', 'codex.cmd') { Get-Command $name -CommandType Application -ErrorAction SilentlyContinue }) | Select-Object -First 1
    if (!$node -or !$codex) { Note 'live Codex' 'needs node and codex' 'skip'; return }
    $saved = @{}; foreach ($name in 'CODEX_RTK_STATE_DIR', 'CODEX_HOME', 'CLAUDE_CONFIG_DIR') { $saved[$name] = [Environment]::GetEnvironmentVariable($name); [Environment]::SetEnvironmentVariable($name, $null) }
    $env:CODEX_HOME = $ownCodexHome
    try { $run = Start-It $node.Path @((Join-Path $kit 'live-check.cjs'), $codex.Path) $kit '' 900000 }
    finally { foreach ($name in $saved.Keys) { [Environment]::SetEnvironmentVariable($name, $saved[$name]) } }
    $lines = [regex]::Matches($run.Out, '(?m)^(PASS|FAIL)  (.*?)\r?$')
    foreach ($line in $lines) { Check 'live Codex' $line.Groups[2].Value ($line.Groups[1].Value -eq 'PASS') ([regex]::Match($run.Out, "(?s)$([regex]::Escape($line.Value)).{0,900}").Value) }
    if (!$lines.Count) { Check 'live Codex' 'the check ran' $false "$($run.Out) $($run.Err)" }
}
$failedCount = @($results | Where-Object { $_.result -eq 'FAIL' }).Count
$okCount = @($results | Where-Object { $_.result -eq 'ok' }).Count
$summary = "$okCount passed, $failedCount failed"
[IO.File]::WriteAllText((Join-Path $kit 'results.json'), (ConvertTo-Json @{ summary = $summary; results = $results } -Depth 5))
$text = @($summary, '') + ($results | ForEach-Object { "$($_.result.PadRight(5)) $($_.area): $($_.check)" + $(if ($_.result -eq 'FAIL') { "`n      " + $_.info.Replace("`n", "`n      ") }) })
[IO.File]::WriteAllLines((Join-Path $kit 'results.txt'), [string[]]$text)
# Remove only the scratch folder that this run made.
if ([IO.Path]::GetFileName($scratch) -match '^scratch-[0-9a-f]{32}$') {
    # A process that a test left running can hold a file for a few seconds.
    [Environment]::CurrentDirectory = $kit
    foreach ($try in 1..20) {
        try { [IO.Directory]::Delete($scratch, $true); break } catch { if ($try -eq 20) { Write-Host "Scratch folder left behind: $scratch" } else { Start-Sleep -Seconds 1 } }
    }
}
Write-Host "`n$summary. Details: $(Join-Path $kit 'results.txt')"
exit $(if ($failedCount) { 1 } else { 0 })
