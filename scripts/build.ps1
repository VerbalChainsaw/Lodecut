#requires -Version 7.2
$ErrorActionPreference='Stop'
Push-Location (Split-Path $PSScriptRoot)
try {
    if (!$IsWindows -or (go env GOARCH) -ne 'amd64' -or (go env GOOS) -ne 'windows') {throw 'Build for Windows x64 with Go 1.26.12 or newer.'}
    go build -trimpath -buildvcs=false -ldflags="-s -w" -o src/lodecut.exe ./src
    if ($LASTEXITCODE -ne 0) {throw 'Native build failed'}
    if ((& ./src/lodecut.exe version) -ne 'Lodecut 1.5.0') {throw 'Unexpected adapter version'}
} finally {Pop-Location}
