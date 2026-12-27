#requires -Version 7.2
param([string]$ExpectedVersion = ((Get-Content -Raw (Join-Path (Split-Path $PSScriptRoot) "src/version.txt")).Trim()))
$ErrorActionPreference='Stop'
. "$PSScriptRoot/windows-architecture.ps1"
Push-Location (Split-Path $PSScriptRoot)
try {
    if (!$IsWindows) { throw 'Build on native Windows.' }
    $arch = Get-LodecutWindowsArchitecture
    if ((go env GOHOSTARCH) -ne $arch -or (go env GOARCH) -ne $arch -or (go env GOOS) -ne 'windows') { throw "Build with native Windows $arch Go 1.26.12 or newer." }
    go build -trimpath -buildvcs=false -ldflags="-s -w" -o src/lodecut.exe ./src
    if ($LASTEXITCODE -ne 0) {throw 'Native build failed'}
    if ((Get-LodecutPEArchitecture './src/lodecut.exe') -ne $arch) { throw 'Built executable architecture mismatch.' }
    if ((& ./src/lodecut.exe version) -cne "Lodecut $ExpectedVersion") {throw 'Unexpected adapter version'}
} finally {Pop-Location}
