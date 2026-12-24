#requires -Version 7.2
param([string]$ExpectedVersion = "1.6.1-dev.9")
$ErrorActionPreference='Stop'
Push-Location (Split-Path $PSScriptRoot)
try {
    if (!$IsWindows -or (go env GOARCH) -ne 'amd64' -or (go env GOOS) -ne 'windows') {throw 'Build for Windows x64 with Go 1.26.12 or newer.'}
    go build -trimpath -buildvcs=false -ldflags="-s -w" -o src/lodecut.exe ./src
    if ($LASTEXITCODE -ne 0) {throw 'Native build failed'}
    if ((& ./src/lodecut.exe version) -cne "Lodecut $ExpectedVersion") {throw 'Unexpected adapter version'}
} finally {Pop-Location}
