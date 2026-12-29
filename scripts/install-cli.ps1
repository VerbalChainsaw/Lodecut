#requires -Version 7.2
[CmdletBinding()]
param(
    [Parameter(Mandatory)][string]$PackageRoot,
    [Parameter(Mandatory)][ValidatePattern('^[a-fA-F0-9]{64}$')][string]$ExpectedBinarySha256,
    [string]$TargetRoot = (Join-Path $env:LOCALAPPDATA 'Programs/Lodecut'),
    [switch]$NoUserPath,
    [string]$ExpectedLegacyBinarySha256
)
$ErrorActionPreference='Stop'
$package=[IO.Path]::GetFullPath($PackageRoot)
$target=[IO.Path]::GetFullPath($TargetRoot)
$source=Join-Path $package 'src'
$dest=Join-Path $target 'src'
if ($source -eq $dest) { throw 'Choose an extracted versioned package, not the current CLI directory.' }
if (!$NoUserPath -and $target -ne [IO.Path]::GetFullPath((Join-Path $env:LOCALAPPDATA 'Programs/Lodecut'))) {
    throw 'Use the canonical per-user CLI directory or -NoUserPath for a disposable qualification.'
}
function Assert-Plain([string]$p) {
    if (Test-Path -LiteralPath $p) {
        $x=Get-Item -LiteralPath $p -Force
        if ($x.Attributes -band [IO.FileAttributes]::ReparsePoint) { throw "Linked path refused: $p" }
    }
}
$packageScripts=Join-Path $package 'scripts'
$targetScripts=Join-Path $target 'scripts'
foreach($p in @($package,$source,$packageScripts,$target,$dest,$targetScripts)){Assert-Plain $p}
# Keep legacy manifest names for src assets. Own the exact Windows Codex
# installer too: setup resolves it next to src, even after a canonical install.
function PayloadPath([string]$root,[string]$name) {
    if ($name -in @('scripts/install.ps1','scripts/windows-architecture.ps1')) { return (Join-Path $root $name) }
    return (Join-Path (Join-Path $root 'src') $name)
}
$names=@('lodecut.exe','auto.ps1','lodecut.cjs','pre.cjs','pipeline.toml','SKILL.md','view.ps1','opencode.js','scripts/install.ps1','scripts/windows-architecture.ps1')
$payload=@{}
$hashes=@{}
foreach($n in $names){
    $p=PayloadPath $package $n
    Assert-Plain $p
    if (!(Test-Path -LiteralPath $p -PathType Leaf)) {throw "Incomplete extracted package: $n"}
    $payload[$n]=[IO.File]::ReadAllBytes($p)
    $hashes[$n]=[Convert]::ToHexString([Security.Cryptography.SHA256]::HashData($payload[$n])).ToLowerInvariant()
}
if ($hashes['lodecut.exe'] -ne $ExpectedBinarySha256.ToLowerInvariant()) {throw 'Wrong package binary digest.'}
$manifest=Join-Path $target '.lodecut-cli-install.json'
Assert-Plain $manifest
$prior=$null
if(Test-Path -LiteralPath $manifest){
    $prior=Get-Content -LiteralPath $manifest -Raw | ConvertFrom-Json -AsHashtable
    if($prior.version -ne 1 -or !$prior.files){throw 'Invalid CLI ownership manifest.'}
}
# The pre-manifest canonical installer was copied from the verified 1.6.1
# integration (3ba3968). Admit this exact predecessor only, never another
# unowned script merely because its name matches.
$legacyInstallerSha256='42bb687789fa666aa548ee436b4f05ab3e73ff20483bdd1224c6a1c206330129'
$before=@{}
foreach($n in $names){
    $p=PayloadPath $target $n
    Assert-Plain $p
    if(Test-Path -LiteralPath $p){
        if(!(Test-Path -LiteralPath $p -PathType Leaf)){throw "Not a regular payload file: $n"}
        $before[$n]=[IO.File]::ReadAllBytes($p)
        $h=[Convert]::ToHexString([Security.Cryptography.SHA256]::HashData($before[$n])).ToLowerInvariant()
        if($h -ne $hashes[$n] -and
            (!$prior -or !$prior.files.Contains($n) -or $h -ne $prior.files[$n]) -and
            !($n -eq 'lodecut.exe' -and $ExpectedLegacyBinarySha256 -and $h -eq $ExpectedLegacyBinarySha256.ToLowerInvariant()) -and
            !($n -eq 'scripts/install.ps1' -and $h -eq $legacyInstallerSha256 -and (!$prior -or !$prior.files.Contains($n)))){
            throw "Unexpected existing CLI file $n; preserve it and reconcile ownership."
        }
    }else{$before[$n]=$null}
}
$beforeManifest=if(Test-Path -LiteralPath $manifest){[IO.File]::ReadAllBytes($manifest)}else{$null}
$oldPath=[Environment]::GetEnvironmentVariable('Path','User')
$oldProcessPath=$env:Path
function CanonicalPath([string]$value){
    $parts=[Collections.Generic.List[string]]::new()
    $placed=$false
    $programs=[regex]::Escape([IO.Path]::GetFullPath((Join-Path $env:LOCALAPPDATA 'Programs')))
    # Reconcile only exact owned Lodecut program-directory entries, not projects
    # or unrelated PATH values. Keep their position relative to other tools.
    foreach($entry in $(if($value){$value -split ';'}else{@()})){
        $check=$entry.Trim().Trim('"').TrimEnd('\','/').Replace('/','\')
        if($check -match "^$programs\\Lodecut(?:-[0-9][A-Za-z0-9.-]*)?\\src$"){
            if(!$placed){$parts.Add($dest);$placed=$true}
        }else{$parts.Add($entry)}
    }
    if(!$placed){$parts.Add($dest)}
    return $parts -join ';'
}
function AtomicBytes([string]$p,[byte[]]$bytes){
    $staged=Join-Path (Split-Path $p) ('.lodecut-stage-'+[guid]::NewGuid().ToString('N'))
    try{
        [IO.File]::WriteAllBytes($staged,$bytes)
        [IO.File]::Move($staged,$p,$true)
    }finally{
        if([IO.File]::Exists($staged)){[IO.File]::Delete($staged)}
    }
}
$changed=[Collections.Generic.List[string]]::new()
$manifestChanged=$false
$pathChanged=$false
try{
    foreach($dir in @($target,$dest,$targetScripts)){Assert-Plain $dir}
    [void](New-Item -ItemType Directory -Force -Path $dest,$targetScripts)
    foreach($n in $names){
        $p=PayloadPath $target $n
        Assert-Plain (Split-Path $p)
        Assert-Plain $p
        if ($null -eq $before[$n]) {
            if (Test-Path -LiteralPath $p) {throw "Payload appeared before write: $n"}
        } elseif (!(Test-Path -LiteralPath $p -PathType Leaf) -or (Get-FileHash -LiteralPath $p).Hash.ToLowerInvariant() -ne [Convert]::ToHexString([Security.Cryptography.SHA256]::HashData($before[$n])).ToLowerInvariant()) {
            throw "Payload changed before write: $n"
        }
        if(!(Test-Path -LiteralPath $p) -or (Get-FileHash -LiteralPath $p).Hash.ToLowerInvariant() -ne $hashes[$n]){
            AtomicBytes $p $payload[$n]
            $changed.Add($n)
        }
    }
    $record=@{version=1;files=$hashes;binary_sha256=$hashes['lodecut.exe']}
    $sameManifest=$prior -and $prior.binary_sha256 -eq $hashes['lodecut.exe'] -and $prior.files.Count -eq $hashes.Count
    if($sameManifest){foreach($n in $names){if($prior.files[$n] -ne $hashes[$n]){$sameManifest=$false;break}}}
    if(!$sameManifest){
        AtomicBytes $manifest ([Text.UTF8Encoding]::new($false).GetBytes(($record|ConvertTo-Json -Depth 4)))
        $manifestChanged=$true
    }
    foreach($n in $names){
        if((Get-FileHash -LiteralPath (PayloadPath $target $n)).Hash.ToLowerInvariant() -ne $hashes[$n]){throw "CLI readback mismatch: $n"}
    }
    if(!$NoUserPath){
        if([Environment]::GetEnvironmentVariable('Path','User') -cne $oldPath){throw 'User PATH changed during repair; retry after reconciliation.'}
        $newPath=CanonicalPath $oldPath
        [Environment]::SetEnvironmentVariable('Path',$newPath,'User')
        $pathChanged=$true
        $env:Path=CanonicalPath $oldProcessPath
        if([Environment]::GetEnvironmentVariable('Path','User') -cne $newPath){throw 'User PATH readback mismatch.'}
        $resolved=(Get-Command lodecut -CommandType Application -ErrorAction Stop).Source
        if([IO.Path]::GetFullPath($resolved) -ne (Join-Path $dest 'lodecut.exe')){throw 'A different executable still precedes the canonical CLI; inspect PATH.'}
    }
    $version=& (Join-Path $dest 'lodecut.exe') version
    if($LASTEXITCODE -ne 0){throw 'Canonical executable version check failed.'}
    [pscustomobject]@{version=$version;sha256=$hashes['lodecut.exe'];changed=@($changed);canonical=$dest;userPathReconciled=(!$NoUserPath)}
}catch{
    $err=$_
    if($pathChanged){[Environment]::SetEnvironmentVariable('Path',$oldPath,'User');$env:Path=$oldProcessPath}
    foreach($n in $changed){
        $p=PayloadPath $target $n
        if($null -eq $before[$n]){[IO.File]::Delete($p)}else{AtomicBytes $p $before[$n]}
    }
    if($manifestChanged){if($null -eq $beforeManifest){[IO.File]::Delete($manifest)}else{AtomicBytes $manifest $beforeManifest}}
    throw $err
}
