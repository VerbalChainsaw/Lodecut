#requires -Version 7.0
[CmdletBinding()]
param(
    [string]$CodexHome = $(if ($env:CODEX_HOME) { $env:CODEX_HOME } else { Join-Path $HOME '.codex' }),
    [switch]$Uninstall,
    [switch]$AdoptExisting
)
Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'
if (!$IsWindows) { throw 'This package requires Windows PowerShell 7.' }
if ($Uninstall -and $AdoptExisting) { throw 'Use -AdoptExisting only when installing.' }

$destinationRoot = [IO.Path]::GetFullPath($CodexHome)
$skillsRoot = Join-Path $destinationRoot 'skills'
$target = Join-Path $skillsRoot 'rtk-output'
$hookPath = Join-Path $destinationRoot 'hooks.json'
$manifestPath = Join-Path $target '.rtk-install.json'
$source = Join-Path (Split-Path $PSScriptRoot -Parent) 'src'
$payload = @('pre.cjs','auto.ps1','rtk.cjs','SKILL.md','pipeline.toml','rtk.exe','LICENSE','LICENSE-ENGINE')

function Read-JsonObject([string]$Path) {
    $value = Get-Content -LiteralPath $Path -Raw | ConvertFrom-Json -AsHashtable -Depth 100
    if ($value -isnot [System.Collections.IDictionary]) { throw "Expected a JSON object in $Path" }
    return $value
}
function Assert-RegularPath([string]$Path, [bool]$Directory) {
    if (!(Test-Path -LiteralPath $Path)) { return }
    $item = Get-Item -LiteralPath $Path -Force
    if (($item.Attributes -band [IO.FileAttributes]::ReparsePoint) -or $item.PSIsContainer -ne $Directory) {
        throw "Unexpected file type or link at $Path"
    }
}
function Get-Sha256([string]$Path) {
    (Get-FileHash -LiteralPath $Path -Algorithm SHA256).Hash
}

# Match only a simple existing node invocation of this exact script.
$scriptPath = (Join-Path $target 'pre.cjs').Replace('\','/')
if ($scriptPath -match '[%!"$`]') {
    throw 'CodexHome contains a character that may be expanded by the Codex hook shell.'
}
$quotedPath = [regex]::Escape($scriptPath)
$pathPattern = "(?:'$($quotedPath.Replace("'", "''"))'|""$quotedPath""|$quotedPath)"
$nodePattern = '(?:"[^"]*node(?:\.exe)?"|''[^'']*node(?:\.exe)?''|[^\s''"]*node(?:\.exe)?)'
$commandPattern = "^\s*(?:&\s+)?$nodePattern\s+$pathPattern\s*$"

foreach ($dir in @($destinationRoot,$skillsRoot,$target)) { Assert-RegularPath $dir $true }
foreach ($file in @($hookPath,$manifestPath) + @($payload.ForEach({ Join-Path $target $_ }))) {
    Assert-RegularPath $file $false
}

$originalHooks = if (Test-Path -LiteralPath $hookPath) { ,[IO.File]::ReadAllBytes($hookPath) } else { $null }
$originalHookHash = if ($null -ne $originalHooks) { Get-Sha256 $hookPath } else { $null }
$hookConfig = if ($null -ne $originalHooks) { Read-JsonObject $hookPath } else { [ordered]@{hooks=[ordered]@{}} }
if (!$hookConfig.Contains('hooks')) { $hookConfig.hooks = [ordered]@{} }
if ($hookConfig.hooks -isnot [System.Collections.IDictionary]) { throw 'hooks.json has an invalid hooks object.' }
if (!$hookConfig.hooks.Contains('PreToolUse')) { $groups = @() }
else {
    if ($hookConfig.hooks.PreToolUse -isnot [array]) { throw 'PreToolUse must be an array.' }
    $groups = @($hookConfig.hooks.PreToolUse)
}
$rtkHooks = @()
for ($groupIndex=0; $groupIndex -lt $groups.Count; $groupIndex++) {
    $group = $groups[$groupIndex]
    if ($group -isnot [System.Collections.IDictionary] -or $group.hooks -isnot [array]) {
        throw 'Unexpected PreToolUse group in hooks.json.'
    }
    for ($hookIndex=0; $hookIndex -lt $group.hooks.Count; $hookIndex++) {
        $entry = $group.hooks[$hookIndex]
        if ($entry -isnot [System.Collections.IDictionary]) { throw 'Expected hook object.' }
        $normalized = ([string]$entry['command']).Replace('\','/')
        if ($normalized -notlike '*rtk-output/pre.cjs*') { continue }
        if ($entry['type'] -ne 'command' -or $group['matcher'] -cne '^Bash$' -or $normalized -notmatch $commandPattern) {
            throw 'Conflicting RTK hook. Review the existing definition before installation.'
        }
        $rtkHooks += @{ Group=$groupIndex; Hook=$hookIndex }
    }
}
if ($rtkHooks.Count -gt 1) { throw 'Multiple RTK hooks found. Resolve duplicate entries before installation.' }

# Installed-file hashes establish ownership for subsequent upgrades and uninstall.
$manifest = if (Test-Path -LiteralPath $manifestPath) { Read-JsonObject $manifestPath } else { $null }
$ownedFiles = [ordered]@{}
if ($null -ne $manifest) {
    if ($manifest['version'] -ne 1 -or $manifest['files'] -isnot [System.Collections.IDictionary]) {
        throw 'Unknown RTK installation manifest.'
    }
    foreach ($name in $manifest.files.Keys) {
        if ($name -cnotin $payload -or $manifest.files[$name] -notmatch '^[0-9a-fA-F]{64}$') {
            throw "Invalid RTK installation manifest entry $name"
        }
        $ownedFiles[$name] = $manifest.files[$name]
    }
}
elseif ($AdoptExisting) {
    if ($rtkHooks.Count -ne 1) { throw 'Adoption requires the existing matching RTK hook.' }
    foreach ($name in $payload) {
        $file = Join-Path $target $name
        if (Test-Path -LiteralPath $file) { $ownedFiles[$name] = Get-Sha256 $file }
    }
}

foreach ($name in $payload) {
    $file = Join-Path $target $name
    if (!(Test-Path -LiteralPath $file)) { continue }
    if (!$ownedFiles.Contains($name)) { throw "Existing unmanaged file $file. Use -AdoptExisting only for an installation you own." }
    if ((Get-Sha256 $file) -ne $ownedFiles[$name]) { throw "Installed file has changed. Preserve your changes before replacing $file" }
}

$hookChanged = $false
if ($Uninstall) {
    if ($null -eq $manifest) {
        if ($rtkHooks.Count -eq 0) { Write-Output 'RTK-Codex is not installed.'; return }
        throw 'No installation manifest. Adopt the existing RTK installation before uninstalling.'
    }
    if ($rtkHooks.Count -eq 1) {
        $index = $rtkHooks[0].Group
        $groups[$index].hooks = @(
            for ($i=0; $i -lt $groups[$index].hooks.Count; $i++) {
                if ($i -ne $rtkHooks[0].Hook) { $groups[$index].hooks[$i] }
            }
        )
        if ($groups[$index].hooks.Count -eq 0) {
            $groups = @(for ($i=0; $i -lt $groups.Count; $i++) { if ($i -ne $index) { $groups[$i] } })
        }
        if ($groups.Count -eq 0) { $hookConfig.hooks.Remove('PreToolUse') }
        else { $hookConfig.hooks.PreToolUse = $groups }
        $hookChanged = $true
    }
}
else {
    if ([Runtime.InteropServices.RuntimeInformation]::OSArchitecture -ne 'X64') { throw 'This package includes the Windows x64 RTK engine.' }
    $node = (Get-Command node.exe -CommandType Application | Select-Object -First 1).Source
    & $node -e "if(typeof require('node:buffer').isUtf8!=='function')process.exit(1)"
    if ($LASTEXITCODE -ne 0) { throw 'A supported Node.js version with Buffer.isUtf8 is required.' }
    foreach ($name in $payload) {
        if (!(Test-Path -LiteralPath (Join-Path $source $name) -PathType Leaf)) {
            throw "Release payload is incomplete. Missing $name in $source"
        }
    }
    if ($rtkHooks.Count -eq 0) {
        # Codex runs Windows hook commands with COMSPEC. An unquoted executable
        # and double-quoted argument also work when the hook shell is PowerShell.
        if (!('RtkInstallNative' -as [type])) {
            Add-Type -TypeDefinition @"
using System;
using System.Text;
using System.Runtime.InteropServices;
public static class RtkInstallNative {
    [DllImport("kernel32.dll", CharSet=CharSet.Unicode)]
    public static extern uint GetShortPathName(string path, StringBuilder buffer, uint size);
}
"@
        }
        $buffer = [Text.StringBuilder]::new(32768)
        $length = [RtkInstallNative]::GetShortPathName($node,$buffer,[uint32]$buffer.Capacity)
        $nodeCommand = $node.Replace('\','/')
        if ($length -gt 0 -and $length -lt $buffer.Capacity) {
            $nodeCommand = $buffer.ToString().Replace('\','/')
        }
        if ($nodeCommand -notmatch '^[A-Za-z0-9_./:~\-]+$') {
            throw 'Node.js has no shell-compatible absolute path. Use a space-free Node.js installation on PATH, or enable short filenames for its volume, then retry.'
        }
        $command = "$nodeCommand ""$scriptPath"""
        $groups += [ordered]@{ matcher='^Bash$'; hooks=@([ordered]@{type='command';command=$command;timeout=3}) }
        $hookConfig.hooks.PreToolUse = $groups
        $hookChanged = $true
    }
}

# Write into temporary files next to their destinations, then atomically publish each.
# Commit hooks last so a new hook cannot start before its runtime is present.
$utf8 = [Text.UTF8Encoding]::new($false)
$rollback = [ordered]@{}
$changedPaths = [System.Collections.Generic.List[string]]::new()
$tempFiles = [System.Collections.Generic.List[string]]::new()
function Save-Original([string]$Path) {
    if (!$rollback.Contains($Path)) {
        $rollback[$Path] = if (Test-Path -LiteralPath $Path) { ,[IO.File]::ReadAllBytes($Path) } else { $null }
    }
}
function Write-Atomic([string]$Path,[byte[]]$Bytes) {
    $temporary = "$Path.new-$([guid]::NewGuid().ToString('N'))"
    $tempFiles.Add($temporary)
    [IO.File]::WriteAllBytes($temporary,$Bytes)
    [IO.File]::Move($temporary,$Path,$true)
}
function Assert-HooksUnchanged {
    if ($null -eq $originalHookHash) {
        if (Test-Path -LiteralPath $hookPath) { throw 'hooks.json changed during installation. Retry.' }
    } elseif (!(Test-Path -LiteralPath $hookPath) -or (Get-Sha256 $hookPath) -ne $originalHookHash) {
        throw 'hooks.json changed during installation. Retry.'
    }
}

try {
    if (!$Uninstall) {
        [IO.Directory]::CreateDirectory($target) | Out-Null
        $newFiles = [ordered]@{}
        foreach ($name in $payload) {
            $file = Join-Path $target $name
            $inputFile = Join-Path $source $name
            $newFiles[$name] = Get-Sha256 $inputFile
            if ((Test-Path -LiteralPath $file) -and (Get-Sha256 $file) -eq $newFiles[$name]) { continue }
            Save-Original $file
            Write-Atomic $file ([IO.File]::ReadAllBytes($inputFile))
            $changedPaths.Add($file)
        }
        Save-Original $manifestPath
        Write-Atomic $manifestPath ($utf8.GetBytes(([ordered]@{version=1;files=$newFiles} | ConvertTo-Json -Depth 10)))
        $changedPaths.Add($manifestPath)
    }
    if ($hookChanged) {
        Assert-HooksUnchanged
        Save-Original $hookPath
        Write-Atomic $hookPath ($utf8.GetBytes(($hookConfig | ConvertTo-Json -Depth 100)))
        $changedPaths.Add($hookPath)
    }
    if ($Uninstall) {
        foreach ($name in $ownedFiles.Keys) {
            $file = Join-Path $target $name
            if (Test-Path -LiteralPath $file) {
                Save-Original $file
                [IO.File]::Delete($file)
                $changedPaths.Add($file)
            }
        }
        Save-Original $manifestPath
        [IO.File]::Delete($manifestPath)
    }
} catch {
    $failure = $_
    $paths = $changedPaths.ToArray()
    [array]::Reverse($paths)
    foreach ($file in $paths) {
        try {
            if ($null -eq $rollback[$file]) { [IO.File]::Delete($file) }
            else { Write-Atomic $file $rollback[$file] }
        } catch { Write-Warning "Could not restore $file. $($_.Exception.Message)" }
    }
    throw $failure
} finally {
    foreach ($file in $tempFiles) {
        if ([IO.File]::Exists($file)) { [IO.File]::Delete($file) }
    }
}
if ($Uninstall) {
    if ((Test-Path -LiteralPath $target) -and @(Get-ChildItem -LiteralPath $target -Force).Count -eq 0) {
        [IO.Directory]::Delete($target)
    }
    Write-Output 'RTK-Codex removed. Other hook configuration and recall data were preserved.'
} else {
    Write-Output "RTK-Codex installed in $target"
    if ($hookChanged) { Write-Output 'Review and trust the RTK PreToolUse hook in Codex Settings > Hooks, then start a fresh session.' }
    else { Write-Output 'Existing RTK hook definition preserved. Check its trust status in Codex Settings > Hooks.' }
}
