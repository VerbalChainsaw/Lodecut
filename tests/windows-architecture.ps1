#requires -Version 7.2
param([Parameter(Mandatory)][string]$Zip)
$ErrorActionPreference='Stop'
. "$PSScriptRoot/../scripts/windows-architecture.ps1"
$native=Get-LodecutWindowsArchitecture
$other=if($native -eq 'arm64'){'amd64'}else{'arm64'}
$label=if($native -eq 'amd64'){'x64'}else{'arm64'}
$archive=(Resolve-Path -LiteralPath $Zip).Path
if ((Split-Path $archive -Leaf) -notlike "*-core-win-$label.zip") {throw 'Incorrect archive architecture label.'}
$expected=((Get-Content "$archive.sha256" -Raw).Trim() -split '\s+')[0]
if((Get-FileHash $archive).Hash -ne $expected){throw 'Wrong archive digest.'}
$scratch=Join-Path ([IO.Path]::GetTempPath()) "lodecut-arch-$([guid]::NewGuid().ToString('N'))"
[void][IO.Directory]::CreateDirectory($scratch)
try {
    $package=Join-Path $scratch package
    Expand-Archive -LiteralPath $archive -DestinationPath $package
    $binary=Join-Path $package 'src/lodecut.exe'
    if ((Get-LodecutPEArchitecture $binary) -ne $native){throw 'Archive PE is not native.'}
    $profile=Join-Path $scratch profile
    $install=Join-Path $package 'scripts/install.ps1'
    & $install -CodexHome $profile -Plan | Out-Null
    if(Test-Path $profile){throw 'Plan changed profile.'}
    $original=[IO.File]::ReadAllBytes($binary)
    [byte[]]$bytes=$original.Clone()
    $offset=[BitConverter]::ToInt32($bytes,60)+4
    $foreign=[BitConverter]::GetBytes([uint16]$(if($other -eq 'arm64'){0xaa64}else{0x8664}))
    [Array]::Copy($foreign,0,$bytes,$offset,2)
    [IO.File]::WriteAllBytes($binary,$bytes)
    $rejected=$false
    try { & $install -CodexHome $profile -Plan | Out-Null } catch {
        if($_.Exception.Message -notlike '*not native*'){throw}
        $rejected=$true
    }
    if(!$rejected -or (Test-Path $profile)){throw 'Foreign PE was accepted or changed profile.'}
    [IO.File]::WriteAllBytes($binary,[byte[]](0,1,2,3))
    $rejected=$false
    try { & $install -CodexHome $profile -Plan | Out-Null } catch {
        if($_.Exception.Message -notlike '*Not a PE executable*'){throw}
        $rejected=$true
    }
    if(!$rejected -or (Test-Path $profile)){throw 'Malformed PE was accepted or changed profile.'}
    [IO.File]::WriteAllBytes($binary,$original)
    [void][IO.Directory]::CreateDirectory($profile)
    $hooks=Join-Path $profile 'hooks.json'
    '{"version":5,"hooks":{"PreToolUse":[{"matcher":"^Other$","hooks":[{"type":"command","command":"echo unrelated"}]}]}}' | Set-Content -LiteralPath $hooks
    & $install -CodexHome $profile | Out-Null
    $installed=Join-Path $profile 'skills/lodecut-output/lodecut.exe'
    if ((Get-FileHash $installed).Hash -ne (Get-FileHash $binary).Hash) { throw 'Installed PE digest differs.' }
    $first=(Get-FileHash $hooks).Hash
    & $install -CodexHome $profile | Out-Null
    if ((Get-FileHash $hooks).Hash -ne $first) { throw 'Idempotent install changed hooks.' }
    & $install -CodexHome $profile -Uninstall | Out-Null
    $config=Get-Content $hooks -Raw | ConvertFrom-Json
    if ((Test-Path $installed) -or $config.version -ne 5 -or $config.hooks.PreToolUse.Count -ne 1 -or $config.hooks.PreToolUse[0].hooks[0].command -ne 'echo unrelated') { throw 'Removal changed unrelated hook or retained program.' }
    "PASS native $native Core label, archive digest, real PE, plan, exact managed binary, idempotent install and unrelated hook removal; foreign $other and malformed PE rejected before changes."
} finally {
    $resolved=[IO.Path]::GetFullPath($scratch)
    if([IO.Path]::GetDirectoryName($resolved) -eq [IO.Path]::TrimEndingDirectorySeparator([IO.Path]::GetTempPath()) -and [IO.Path]::GetFileName($resolved) -match '^lodecut-arch-[0-9a-f]{32}$'){
        Remove-Item -LiteralPath $resolved -Recurse -Force
    }
}
