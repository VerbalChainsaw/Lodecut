#requires -Version 7.2
param([Parameter(Mandatory)][string]$CandidateZip,[Parameter(Mandatory)][string]$StableZip,[Parameter(Mandatory)][string]$Report)
$ErrorActionPreference='Stop'
$root=Join-Path ([IO.Path]::GetTempPath()) ('lodecut-rc-install-'+[guid]::NewGuid().ToString('N'))
[void][IO.Directory]::CreateDirectory($root)
$oldPath=$env:Path;$oldCode=$env:CODEX_HOME;$oldState=$env:LODECUT_STATE_DIR;$oldUserPath=[Environment]::GetEnvironmentVariable('Path','User')
$checks=[Collections.Generic.List[string]]::new()
function Check($b,$m){if(!$b){throw $m};$checks.Add($m)}
function Unpack($zip,$dest){
    $p=(Resolve-Path -LiteralPath $zip).Path
    $expected=((Get-Content -LiteralPath "$p.sha256" -Raw).Trim() -split '\s+')[0]
    Check ((Get-FileHash -LiteralPath $p).Hash.ToLowerInvariant() -eq $expected) "archive verified: $(Split-Path $p -Leaf)"
    [IO.Compression.ZipFile]::ExtractToDirectory($p,$dest)
}
function CallSetup($exe,$action){
    $result=& $exe setup $action codex 2>&1
    if($LASTEXITCODE -ne 0){throw "installed CLI setup $action failed: $result"}
}
try {
    $new=Join-Path $root candidate;$old=Join-Path $root stable
    Unpack $CandidateZip $new; Unpack $StableZip $old
    $cs=(Get-FileHash "$new/src/lodecut.exe").Hash;$ss=(Get-FileHash "$old/src/lodecut.exe").Hash
    $installer="$new/scripts/install-cli.ps1"
    $fresh=Join-Path $root fresh
    $receipt=& $installer -PackageRoot $new -TargetRoot $fresh -NoUserPath -ExpectedBinarySha256 $cs
    $exe="$fresh/src/lodecut.exe"
    Check ($receipt.version -eq 'Lodecut 1.6.4-dev.1' -and (Get-FileHash $exe).Hash -eq $cs) 'fresh canonical-style install exact candidate'
    $manifest=Get-Content "$fresh/.lodecut-cli-install.json" -Raw | ConvertFrom-Json -AsHashtable
    foreach($script in @('install.ps1','windows-architecture.ps1')){
      Check ($manifest.files["scripts/$script"] -eq (Get-FileHash "$fresh/scripts/$script").Hash.ToLowerInvariant() -and (Get-FileHash "$new/scripts/$script").Hash -eq (Get-FileHash "$fresh/scripts/$script").Hash) "owned setup helper $script"
    }
    $env:CODEX_HOME=Join-Path $root profile;$env:LODECUT_STATE_DIR=Join-Path $root state
    [void][IO.Directory]::CreateDirectory($env:CODEX_HOME)
    $env:Path="$fresh/src;$oldPath"
    $preview=& $exe setup plan install codex 2>&1
    Check ($LASTEXITCODE -eq 0 -and !(Test-Path "$env:CODEX_HOME/hooks.json")) 'installed CLI plans Codex without writing hooks'
    CallSetup $exe install
    $hookbin="$env:CODEX_HOME/skills/lodecut-output/lodecut.exe"
    Check ((Get-FileHash $hookbin).Hash -eq $cs -and (Get-FileHash "$env:CODEX_HOME/skills/lodecut-output/SKILL.md").Hash -eq (Get-FileHash "$new/src/SKILL.md").Hash -and (Get-Content "$env:CODEX_HOME/skills/lodecut-output/SKILL.md" -Raw).Contains('--catalog')) 'installed native hook and new query guidance match candidate'
    $doctor=& $exe doctor --host codex 2>&1
    Check ($LASTEXITCODE -eq 0) 'installed Codex doctor passes'
    $again=& $installer -PackageRoot $new -TargetRoot $fresh -NoUserPath -ExpectedBinarySha256 $cs
    Check ($again.changed.Count -eq 0) 'same install idempotent'
    $jsonFile=Join-Path $root 'data.ndjson';$witness=Join-Path $root 'once.dat';$prog=Join-Path $root 'producer.cjs'
    $rows=0..399 | ForEach-Object { @{id=("record-"+$_);status='ok';detail=('x'*80);n=$_}|ConvertTo-Json -Compress }
    [IO.File]::WriteAllText($jsonFile,($rows -join "`n")+"`n",[Text.UTF8Encoding]::new($false))
    [IO.File]::WriteAllText($prog,"const fs=require('fs');fs.appendFileSync(process.argv[3],'x');process.stdout.write(fs.readFileSync(process.argv[2]));",[Text.UTF8Encoding]::new($false))
    $spec='[["select","id",["record-192","absent","record-7"],["status","n"]]]'
    $result=& $exe run --query $spec -- node $prog $jsonFile $witness
    $queryCode=$LASTEXITCODE
    $body=(($result|Select-Object -First 1)|ConvertFrom-Json -AsHashtable -NoEnumerate)
    Check ($queryCode -eq 0 -and $body[0].matches_by_selector[0][0][1][1] -eq 192 -and $body[0].matches_by_selector[1].Count -eq 0 -and $body[0].matches_by_selector[2][0][1][1] -eq 7 -and [IO.File]::ReadAllText($witness) -eq 'x') 'actual installed CLI one-shot select exact absent and producer executes once'
    $hash=(Get-FileHash $jsonFile).Hash.Substring(0,32).ToLowerInvariant()
    $start=[Diagnostics.ProcessStartInfo]::new($exe);$start.UseShellExecute=$false;$start.RedirectStandardOutput=$true;$start.CreateNoWindow=$true
    foreach($v in @('recall',$hash,'--full')){[void]$start.ArgumentList.Add($v)}
    $proc=[Diagnostics.Process]::Start($start);$ms=[IO.MemoryStream]::new()
    try{$proc.StandardOutput.BaseStream.CopyTo($ms);$proc.WaitForExit();Check ($proc.ExitCode -eq 0 -and [Linq.Enumerable]::SequenceEqual[byte]($ms.ToArray(),[IO.File]::ReadAllBytes($jsonFile))) 'actual installed CLI exact snapshot recovery'}finally{$ms.Dispose();$proc.Dispose()}
    CallSetup $exe remove
    Check (!(Test-Path $hookbin)) 'actual installed CLI removes only disposable managed hook'
    # Reproduce real prior canonical installation: old CLI ownership manifest
    # had only src payloads, plus the exact separately copied legacy script.
    $target=Join-Path $root upgraded
    & "$old/scripts/install-cli.ps1" -PackageRoot $old -TargetRoot $target -NoUserPath -ExpectedBinarySha256 $ss | Out-Null
    [void][IO.Directory]::CreateDirectory("$target/scripts")
    # Read the exact public historical blob, not the user's actual install.
    $env:LODECUT_FIXTURE_SCRIPT="$target/scripts/install.ps1"
    @"
import hashlib,os,subprocess,pathlib
b=subprocess.check_output(['git','show','3ba396821c8250596adc2bbbeead1af98b540d21:scripts/install.ps1'])
pin='42bb687789fa666aa548ee436b4f05ab3e73ff20483bdd1224c6a1c206330129'
v=next(x for x in (b,b.replace(b'\n',b'\r\n')) if hashlib.sha256(x).hexdigest()==pin)
pathlib.Path(os.environ['LODECUT_FIXTURE_SCRIPT']).write_bytes(v)
"@ | python -B -
    if($LASTEXITCODE -ne 0){throw 'legacy fixture not recovered'}
    Remove-Item Env:LODECUT_FIXTURE_SCRIPT
    $up=& $installer -PackageRoot $new -TargetRoot $target -NoUserPath -ExpectedBinarySha256 $cs
    Check ($up.version -eq 'Lodecut 1.6.4-dev.1' -and (Get-FileHash "$target/scripts/install.ps1").Hash -eq (Get-FileHash "$new/scripts/install.ps1").Hash) 'exact known pre-manifest script migrated on existing CLI upgrade'
    $env:Path="$target/src;$oldPath"
    CallSetup "$target/src/lodecut.exe" install
    $down=& $installer -PackageRoot $old -TargetRoot $target -NoUserPath -ExpectedBinarySha256 $ss
    Check ($down.version -eq 'Lodecut 1.6.3' -and (Get-FileHash "$target/src/lodecut.exe").Hash -eq $ss) 'same installer rolls back to authentic previous package'
    CallSetup "$target/src/lodecut.exe" install
    Check ((Get-FileHash $hookbin).Hash -eq $ss) 'normal host setup rolls back actual hook bytes'
    CallSetup "$target/src/lodecut.exe" remove
    # User-owned change must fail closed before replacing any of the payloads.
    $script="$target/scripts/install.ps1";[IO.File]::AppendAllText($script,"`n# fixture user edit")
    $edited=(Get-FileHash $script).Hash;$before=(Get-FileHash "$target/src/lodecut.exe").Hash;$beforeManifest=(Get-FileHash "$target/.lodecut-cli-install.json").Hash
    $refused=$false
    try{& $installer -PackageRoot $new -TargetRoot $target -NoUserPath -ExpectedBinarySha256 $cs|Out-Null}catch{$refused=$_.Exception.Message -like '*Unexpected existing CLI file scripts/install.ps1*'}
    Check ($refused -and (Get-FileHash $script).Hash -eq $edited -and (Get-FileHash "$target/src/lodecut.exe").Hash -eq $before -and (Get-FileHash "$target/.lodecut-cli-install.json").Hash -eq $beforeManifest) 'edited installer preserved, no partial upgrade'
    Check ([Environment]::GetEnvironmentVariable('Path','User') -ceq $oldUserPath) 'real user PATH unchanged'
    [pscustomobject]@{version='1.6.4-dev.1';candidateSha256=$cs;rollbackSha256=$ss;checks=$checks}|ConvertTo-Json -Depth 5|Set-Content -LiteralPath $Report -Encoding utf8NoBOM
    Write-Output "PASS $($checks.Count) canonical package checks"
}finally {
    $env:Path=$oldPath;$env:CODEX_HOME=$oldCode;$env:LODECUT_STATE_DIR=$oldState
    if(Test-Path Env:LODECUT_FIXTURE_SCRIPT){Remove-Item Env:LODECUT_FIXTURE_SCRIPT}
    $resolved=(Resolve-Path -LiteralPath $root).Path
    if([IO.Path]::GetDirectoryName($resolved) -eq [IO.Path]::TrimEndingDirectorySeparator([IO.Path]::GetTempPath()) -and [IO.Path]::GetFileName($resolved) -match '^lodecut-rc-install-[0-9a-f]{32}$'){Remove-Item -LiteralPath $resolved -Recurse -Force}
}
