#requires -Version 7.2
param([Parameter(Mandatory)][string]$Zip)
$ErrorActionPreference='Stop'
$zipPath=(Resolve-Path -LiteralPath $Zip).Path
$work=Join-Path ([IO.Path]::GetTempPath()) "Lodecut core smoke $([guid]::NewGuid().ToString('N'))"
[void][IO.Directory]::CreateDirectory($work)
$prior=$env:LODECUT_STATE_DIR
$env:LODECUT_STATE_DIR=Join-Path $work state
function Check($b,$m){if(!$b){throw $m}}
function Count-RepresentedRecords([string]$view,[string]$record){
  $lines=$view -split '\r?\n'
  $count=0
  for($i=0;$i -lt $lines.Count;$i++){
    if($lines[$i] -ne $record){continue}
    if($i+1 -lt $lines.Count -and $lines[$i+1] -match '^\[x(\d+)\]$'){$count += [int]$Matches[1]}
    else{$count++}
  }
  return $count
}
try {
  $unpack=Join-Path $work extracted
  $profile=Join-Path $work 'new home'
  [IO.Compression.ZipFile]::ExtractToDirectory($zipPath,$unpack)
  Check (!(Test-Path "$unpack/src/rtk.exe")) 'Core shipped an upstream executable'
  & "$unpack/scripts/install.ps1" -CodexHome $profile
  $adapter="$profile/skills/lodecut-output/lodecut.exe"
  Check ((& $adapter version) -eq ("Lodecut " + (Get-Content -Raw "$unpack/src/version.txt").Trim())) 'Unexpected installed adapter'
  $hook=(Get-Content "$profile/hooks.json" -Raw | ConvertFrom-Json).hooks.PreToolUse[0].hooks[0].command
  function Resolve-Command([string]$line){
    $evt=@{hook_event_name='PreToolUse';tool_name='Bash';tool_input=@{command=$line}}|ConvertTo-Json -Compress
    $s=$evt|& pwsh -NonInteractive -NoProfile -Command $hook
    if($s){return ($s|ConvertFrom-Json).hookSpecificOutput.updatedInput.command}
  }
  Check ((Resolve-Command 'git status') -like '*auto.ps1* -Structured Git *git status*') 'Core native Git missing'
  Check (!(Resolve-Command 'node --test ok.cjs # raw')) 'Raw bypass was rewritten'
  Push-Location $work
  try {
    'for(let i=0;i<250;i++)console.log("repeated build record"); console.log("last-visible");' |Set-Content ok.cjs -Encoding utf8NoBOM
    'for(let i=0;i<250;i++)console.log("repeated build record"); console.error("src/queue.ts:19: UNIQUE_FAILURE");process.exitCode=7;' |Set-Content fail.cjs -Encoding utf8NoBOM
    $ok=Resolve-Command "node --test ok.cjs 2>&1 | Tee-Object -FilePath original.txt"
    Check ($ok -like '*auto.ps1*') 'Clean profile did not install a functioning rewrite'
    $o=(& pwsh -NoProfile -NonInteractive -Command $ok) -join [Environment]::NewLine
    Check ($LASTEXITCODE -eq 0 -and $o -match '\[x\d+\]' -and (Count-RepresentedRecords $o 'repeated build record') -eq 250 -and $o -match 'last-visible') 'Actual successful producer did not compact'
    $id=[regex]::Match($o,'recall ([a-f0-9]{12,32}) --full').Groups[1].Value
    Check ($id.Length -ge 12 -and $id.Length -le 32) 'Missing recovery handle'
    # Read the native stdout as bytes. The host PowerShell code page may decode
    # the Node reporter's UTF-8 checkmark incorrectly even for identical files.
    $start=[Diagnostics.ProcessStartInfo]::new($adapter);$start.UseShellExecute=$false
    $start.RedirectStandardOutput=$true;$start.CreateNoWindow=$true
    foreach($arg in @('recall',$id,'--full')){[void]$start.ArgumentList.Add($arg)}
    $proc=[Diagnostics.Process]::Start($start);$ms=[IO.MemoryStream]::new()
    try {
      $proc.StandardOutput.BaseStream.CopyTo($ms);$proc.WaitForExit()
      $bytes=$ms.ToArray();$original=[IO.File]::ReadAllBytes((Resolve-Path original.txt).Path)
      Check ($proc.ExitCode -eq 0 -and [Linq.Enumerable]::SequenceEqual[byte]($bytes,$original) -and ([regex]::Matches([Text.Encoding]::UTF8.GetString($bytes),'repeated build record')).Count -eq 250) 'Original producer bytes not restored'
    } finally {$ms.Dispose();$proc.Dispose()}
    $bad=Resolve-Command 'node --test fail.cjs'
    $failure=(& pwsh -NonInteractive -NoProfile -Command $bad) -join [Environment]::NewLine
    Check ($LASTEXITCODE -eq 1 -and $failure -match 'src/queue.ts:19: UNIQUE_FAILURE' -and $failure -match '\[x\d+\]' -and (Count-RepresentedRecords $failure 'repeated build record') -eq 250 -and $failure -match 'recall [a-f0-9]{12,32} --full') 'Failure changed or hid records'
    & $adapter run node -e 'process.exit(7)'
    Check ($LASTEXITCODE -eq 7) 'Direct native producer status not forwarded'
    $manifest=Get-Content "$profile/skills/lodecut-output/.lodecut-install.json" -Raw | ConvertFrom-Json -AsHashtable
    Check (!$manifest.files.Contains('rtk.exe')) 'Unexpected engine ownership'
    & "$unpack/scripts/install.ps1" -CodexHome $profile -Uninstall
    Check (!(Test-Path $adapter)) 'Uninstall did not remove managed executable'
    'PASS clean extracted Core -> disposable profile -> emitted hook -> real Node via PowerShell -> success and recall, repetitive failure fidelity, bypass, native Git and uninstall.'
  } finally {Pop-Location}
} finally {
  $env:LODECUT_STATE_DIR=$prior
  $resolved=[IO.Path]::GetFullPath($work)
  if([IO.Path]::GetDirectoryName($resolved) -eq [IO.Path]::TrimEndingDirectorySeparator([IO.Path]::GetTempPath()) -and [IO.Path]::GetFileName($resolved) -match '^Lodecut core smoke [0-9a-f]{32}$'){Remove-Item -LiteralPath $resolved -Recurse -Force}
}
# Successful checks include an expected native exit 7. Do not leak that child
# status to PowerShell callers after the full smoke has passed.
exit 0
