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
$lockKey = [Convert]::ToHexString([Security.Cryptography.SHA256]::HashData([Text.Encoding]::UTF8.GetBytes($destinationRoot.TrimEnd([char]92).ToUpperInvariant())))
$installerLock = [Threading.Mutex]::new($false,"Local\RTK-Codex-Install-$lockKey")
$locked = $false
try {
    try { $locked = $installerLock.WaitOne(10000) }
    catch [Threading.AbandonedMutexException] { $locked = $true }
    if (!$locked) { throw 'Another RTK installation is active for this profile. Retry.' }

$manifestPath = Join-Path $target '.rtk-install.json'
$source = Join-Path (Split-Path $PSScriptRoot -Parent) 'src'
$coreFiles = @('pre.cjs','auto.ps1','rtk.cjs','SKILL.md','pipeline.toml','rtk-codex.exe')
$engineFiles = @('rtk.exe','LICENSE','LICENSE-ENGINE')
$knownFiles = $coreFiles + $engineFiles
$hasEngine = Test-Path -LiteralPath (Join-Path $source 'rtk.exe') -PathType Leaf
$payload = if ($hasEngine) { $knownFiles } else { $coreFiles }
if (!$Uninstall -and $hasEngine -and (Get-FileHash -LiteralPath (Join-Path $source 'rtk.exe')).Hash -ne 'FCEB3207AC8C09F1A460D20FC3D8A1D80A6A5CF2C9D5C8B57ABAFF3D96435938') { throw 'Unexpected optional upstream executable; run prepare.ps1 for the pinned engine.' }

function Read-JsonObject([string]$Path) {
    $value = Get-Content -LiteralPath $Path -Raw | ConvertFrom-Json -AsHashtable -Depth 100
    if ($value -isnot [System.Collections.IDictionary]) { throw "Expected a JSON object in $Path" }
    return $value
}
# hooks.json belongs to the user and to other tools. ConvertFrom-Json changes
# dates and large numbers in it, so read and write every value as it stands.
$plainText = [Text.Json.JsonSerializerOptions]::new()
$plainText.Encoder = [Text.Encodings.Web.JavaScriptEncoder]::UnsafeRelaxedJsonEscaping
function ConvertFrom-ExactJson([Text.Json.JsonElement]$Element) {
    switch ([string]$Element.ValueKind) {
        'Object' {
            $object = [System.Collections.Specialized.OrderedDictionary]::new([StringComparer]::Ordinal)
            foreach ($property in $Element.EnumerateObject()) {
                if ($object.Contains($property.Name)) { throw "hooks.json has the name '$($property.Name)' twice." }
                $object.Add($property.Name, (ConvertFrom-ExactJson $property.Value))
            }
            return $object
        }
        'Array' { return ,[object[]]@(foreach ($item in $Element.EnumerateArray()) { ,(ConvertFrom-ExactJson $item) }) }
        'String' { return $Element.GetString() }
        'True' { return $true }
        'False' { return $false }
        'Null' { return $null }
    }
    return $Element # a number, as written
}
function ConvertTo-ExactJson($Value, [string]$Indent = '') {
    $inner = "$Indent  "
    if ($null -eq $Value) { return 'null' }
    if ($Value -is [Text.Json.JsonElement]) { return $Value.GetRawText() }
    if ($Value -is [bool]) { return $(if ($Value) { 'true' } else { 'false' }) }
    if ($Value -is [int]) { return [string]$Value }
    if ($Value -is [System.Collections.IDictionary]) {
        if ($Value.get_Count() -eq 0) { return '{}' }
        $parts = foreach ($name in $Value.get_Keys()) { "$inner$([Text.Json.JsonSerializer]::Serialize([string]$name, [string], $plainText)): $(ConvertTo-ExactJson $Value[[string]$name] $inner)" }
        return "{`n$($parts -join ",`n")`n$Indent}"
    }
    if ($Value -is [array]) {
        if ($Value.Length -eq 0) { return '[]' }
        $parts = foreach ($item in $Value) { "$inner$(ConvertTo-ExactJson $item $inner)" }
        return "[`n$($parts -join ",`n")`n$Indent]"
    }
    return [Text.Json.JsonSerializer]::Serialize([string]$Value, [string], $plainText)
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

# Match a prior installation of the exact legacy script or native executable.
$scriptPath = (Join-Path $target 'pre.cjs').Replace('\','/')
$nativePath = (Join-Path $target 'rtk-codex.exe').Replace('\','/')
if ($scriptPath -match '[%!"$`\p{Cc}\u2018-\u201F]') {
    throw 'CodexHome contains a character that may be expanded by the Codex hook shell.'
}
$quotedPath = [regex]::Escape($scriptPath)
$pathPattern = "(?:'$($quotedPath.Replace("'", "''"))'|""$quotedPath""|$quotedPath)"
$nodePattern = '(?:"[^"]*node(?:\.exe)?"|''[^'']*node(?:\.exe)?''|[^\s''"]*node(?:\.exe)?)'
$legacyPattern = "^\s*(?:&\s+)?$nodePattern\s+$pathPattern\s*$"

# A direct path avoids an extra process on ordinary installs. A quoted
# executable alone is a string expression under PowerShell. The cmd fallback
# supports spaced paths under both Codex's cmd shell and PowerShell.
if ($nativePath -match '^[A-Za-z0-9_./:~\-]+$') {
    $nativeCommand = $nativePath
} else {
    $cmdPath = Join-Path ([Environment]::SystemDirectory) 'cmd.exe'
    if ($cmdPath -notmatch '^[A-Za-z0-9_.\\:~\-]+$') { throw 'Windows cmd.exe has no shell-compatible absolute path.' }
    $nativeCommand = "$cmdPath /d /c ""$nativePath"""
}

foreach ($dir in @($destinationRoot,$skillsRoot,$target)) { Assert-RegularPath $dir $true }
foreach ($file in @($hookPath,$manifestPath) + @($knownFiles.ForEach({ Join-Path $target $_ }))) {
    Assert-RegularPath $file $false
}

$originalHooks = if (Test-Path -LiteralPath $hookPath) { ,[IO.File]::ReadAllBytes($hookPath) } else { $null }
$originalHookHash = if ($null -ne $originalHooks) { [Convert]::ToHexString([Security.Cryptography.SHA256]::HashData([byte[]]$originalHooks)) } else { $null }
$hookConfig = if ($null -ne $originalHooks) {
    $document = try {
        [Text.Json.JsonDocument]::Parse([Text.Encoding]::UTF8.GetString([byte[]]$originalHooks).TrimStart([char]0xFEFF))
    } catch { throw "hooks.json cannot be edited safely. It has comments or is not valid JSON: $($_.Exception.InnerException.Message)" }
    ConvertFrom-ExactJson $document.RootElement
} else { [ordered]@{hooks=[ordered]@{}} }
if ($hookConfig -isnot [System.Collections.IDictionary]) { throw 'Expected an object in hooks.json.' }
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
        if ($normalized -notlike '*rtk-output/pre.cjs*' -and $normalized -notlike '*rtk-output/rtk-codex.exe*') { continue }
        $legacy = $normalized -match $legacyPattern
        $native = $normalized -eq $nativeCommand.Replace('\','/')
        if ($entry['type'] -ne 'command' -or $group['matcher'] -cne '^Bash$' -or (!$legacy -and !$native) -or
            $entry.Contains('commandWindows') -or $entry.Contains('command_windows')) {
            throw 'Conflicting RTK hook. Review the existing definition before installation.'
        }
        $rtkHooks += @{ Group=$groupIndex; Hook=$hookIndex; Legacy=$legacy }
    }
}
if ($rtkHooks.Count -gt 1) { throw 'Multiple RTK hooks found. Resolve duplicate entries before installation.' }

# Two more hooks: one shortens results of commands that were not wrapped, one
# names the kept outputs after Codex compacted a conversation.
$addedHooks = @(
    @{ Event='PostToolUse'; Matcher='^Bash$'; Timeout=10 },
    @{ Event='SessionStart'; Matcher='compact'; Timeout=5 }
)
foreach ($added in $addedHooks) {
    $hookEvent = $added.Event
    $added.Present = 0
    $added.Groups = @()
    if ($hookConfig.hooks.Contains($hookEvent)) {
        if ($hookConfig.hooks[$hookEvent] -isnot [array]) { throw "$hookEvent must be an array." }
        $added.Groups = @($hookConfig.hooks[$hookEvent])
    }
    $added.Others = @(foreach ($group in $added.Groups) {
        if ($group -isnot [System.Collections.IDictionary] -or $group.hooks -isnot [array]) { throw "Unexpected $hookEvent group in hooks.json." }
        $others = @($group.hooks | Where-Object { ([string]$_['command']).Replace('\','/') -ne $nativeCommand.Replace('\','/') })
        $added.Present += $group.hooks.Count - $others.Count
        if ($others.Count -eq $group.hooks.Count) { $group }
        elseif ($others.Count -gt 0) { $copy = [ordered]@{}; foreach ($key in $group.Keys) { $copy[$key] = $group[$key] }; $copy.hooks = $others; $copy }
    })
}

# Installed-file hashes establish ownership for subsequent upgrades and uninstall.
$manifest = if (Test-Path -LiteralPath $manifestPath) { Read-JsonObject $manifestPath } else { $null }
$ownedFiles = [ordered]@{}
if ($null -ne $manifest) {
    if ($manifest['version'] -ne 1 -or $manifest['files'] -isnot [System.Collections.IDictionary]) {
        throw 'Unknown RTK installation manifest.'
    }
    foreach ($name in $manifest.files.Keys) {
        if ($name -cnotin $knownFiles -or $manifest.files[$name] -notmatch '^[0-9a-fA-F]{64}$') {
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

foreach ($name in $knownFiles) {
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
    foreach ($added in $addedHooks) {
        if ($added.Present -eq 0) { continue }
        if ($added.Others.Count -eq 0) { $hookConfig.hooks.Remove($added.Event) }
        else { $hookConfig.hooks[$added.Event] = $added.Others }
        $hookChanged = $true
    }
}
else {
    if ([Runtime.InteropServices.RuntimeInformation]::OSArchitecture -ne 'X64') { throw 'This adapter requires Windows x64.' }
    foreach ($name in $payload) {
        if (!(Test-Path -LiteralPath (Join-Path $source $name) -PathType Leaf)) {
            throw "Release payload is incomplete. Missing $name in $source"
        }
    }
    if ($rtkHooks.Count -eq 0) {
        $groups += [ordered]@{ matcher='^Bash$'; hooks=@([ordered]@{type='command';command=$nativeCommand;timeout=3}) }
        $hookConfig.hooks.PreToolUse = $groups
        $hookChanged = $true
    } elseif ($rtkHooks[0].Legacy) {
        # Preserve the other hook fields and its exact position in the list.
        # Codex requires trust review for the changed executable command.
        $groups[$rtkHooks[0].Group].hooks[$rtkHooks[0].Hook].command = $nativeCommand
        $hookChanged = $true
    }
    foreach ($added in $addedHooks) {
        if ($added.Present -gt 0) { continue }
        $hookConfig.hooks[$added.Event] = @($added.Groups + [ordered]@{ matcher=$added.Matcher; hooks=@([ordered]@{type='command';command=$nativeCommand;timeout=$added.Timeout}) })
        $hookChanged = $true
    }
}

# Write into temporary files next to their destinations, then atomically publish each.
# Commit hooks last so a new hook cannot start before its runtime is present.
$utf8 = [Text.UTF8Encoding]::new($false)
$rollback = [ordered]@{}
$written = @{}
$hookWriteMayHaveCommitted = $false
$changedPaths = [System.Collections.Generic.List[string]]::new()
$tempFiles = [System.Collections.Generic.List[string]]::new()
function Save-Original([string]$Path) {
    if (!$rollback.Contains($Path)) {
        $rollback[$Path] = if (Test-Path -LiteralPath $Path) { ,[IO.File]::ReadAllBytes($Path) } else { $null }
    }
}
# Windows neither deletes nor overwrites a program that runs, but it renames
# one. A later installation deletes it from the folder for temporary files.
function Move-RunningProgram([string]$Path) {
    if (![IO.File]::Exists($Path) -or [IO.Path]::GetExtension($Path) -ne '.exe') { return $false }
    $name = "rtk-codex-old-$([guid]::NewGuid().ToString('N')).exe"
    foreach ($folder in [IO.Path]::GetTempPath(), $target) {
        try {
            # Not File.Move to another drive: that copies and then cannot delete.
            if ([IO.Path]::GetPathRoot($folder) -ne [IO.Path]::GetPathRoot($Path)) { continue }
            [IO.File]::Move($Path, [IO.Path]::Combine($folder, $name)); return $true
        } catch {}
    }
    return $false
}
function Remove-Installed([string]$Path) {
    try { [IO.File]::Delete($Path) } catch { if (!(Move-RunningProgram $Path)) { throw } }
}
foreach ($folder in [IO.Path]::GetTempPath(), $target) {
    if (![IO.Directory]::Exists($folder)) { continue }
    foreach ($old in [IO.Directory]::GetFiles($folder, 'rtk-codex-old-*.exe')) { try { [IO.File]::Delete($old) } catch {} }
}
function Write-Atomic([string]$Path,[byte[]]$Bytes) {
    $temporary = "$Path.new-$([guid]::NewGuid().ToString('N'))"
    $tempFiles.Add($temporary)
    [IO.File]::WriteAllBytes($temporary,$Bytes)
    try { [IO.File]::Move($temporary,$Path,$true) }
    catch { if (!(Move-RunningProgram $Path)) { throw }; [IO.File]::Move($temporary,$Path,$true) }
    $written[$Path] = [Convert]::ToHexString([Security.Cryptography.SHA256]::HashData($Bytes))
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
        # A Core upgrade preserves an existing managed engine (and its notices)
        # for legacy recalls. Never adopt an unmanaged optional binary.
        if (!$hasEngine){foreach ($name in $engineFiles){if($ownedFiles.Contains($name) -and (Test-Path -LiteralPath (Join-Path $target $name))){$newFiles[$name]=$ownedFiles[$name]}}}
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
    if ($Uninstall) {
        foreach ($name in $ownedFiles.Keys) {
            $file = Join-Path $target $name
            if (Test-Path -LiteralPath $file) {
                Save-Original $file
                Remove-Installed $file
                $written[$file] = $null
                $changedPaths.Add($file)
            }
        }
        Save-Original $manifestPath
        [IO.File]::Delete($manifestPath)
        $written[$manifestPath] = $null
        $changedPaths.Add($manifestPath)
    }
    if ($hookChanged) {
        $temporary = "$hookPath.new-$([guid]::NewGuid().ToString('N'))"
        $tempFiles.Add($temporary)
        $replacement = $utf8.GetBytes(((ConvertTo-ExactJson $hookConfig) + "`n"))
        [IO.File]::WriteAllBytes($temporary,$replacement)
        Assert-HooksUnchanged
        $hookWriteMayHaveCommitted = $true
        if ($null -eq $originalHookHash) {
            # Do not overwrite a file created by another editor in the meantime.
            [IO.File]::Move($temporary,$hookPath,$false)
        } else {
            # Keep exactly the bytes actually displaced by the atomic update.
            $displaced = "$hookPath.rtk-displaced-$([guid]::NewGuid().ToString('N'))"
            [IO.File]::Replace($temporary,$hookPath,$displaced)
            if ((Get-Sha256 $displaced) -ne $originalHookHash) {
                $ours = [Convert]::ToHexString([Security.Cryptography.SHA256]::HashData($replacement))
                if ((Test-Path -LiteralPath $hookPath) -and (Get-Sha256 $hookPath) -eq $ours) {
                    [IO.File]::Replace($displaced,$hookPath,$null)
                    $hookWriteMayHaveCommitted = $false
                }
                throw "hooks.json changed during installation. A displaced edit is preserved at $displaced if not already restored."
            }
            $tempFiles.Add($displaced)
        }
    }
} catch {
    $failure = $_
    if (!$Uninstall -and $hookWriteMayHaveCommitted) {
        # Distinguish a refused replacement (for example a locked file) from
        # verification failing after settings may already have been replaced.
        $oldHookConfirmed = $false
        try { Assert-HooksUnchanged; $oldHookConfirmed = $true } catch {}
        if (!$oldHookConfirmed) {
            throw "Could not verify the hook update; kept the installed RTK runtime intact for recovery. $($failure.Exception.Message)"
        }
    }
    $paths = $changedPaths.ToArray()
    [array]::Reverse($paths)
    foreach ($file in $paths) {
        try {
            $present = Test-Path -LiteralPath $file
            if (($null -eq $written[$file] -and $present) -or
                ($null -ne $written[$file] -and (!$present -or (Get-Sha256 $file) -ne $written[$file]))) {
                Write-Warning "Kept a newer edit to $file during rollback."
                continue
            }
            if ($null -eq $rollback[$file]) { Remove-Installed $file }
            else { Write-Atomic $file $rollback[$file] }
        } catch { Write-Warning "Could not restore $file. $($_.Exception.Message)" }
    }
    throw $failure
} finally {
    foreach ($file in $tempFiles) {
        try { if ([IO.File]::Exists($file)) { [IO.File]::Delete($file) } } catch { Write-Warning "Could not remove staging file $file." }
    }
}
if ($Uninstall) {
    if ((Test-Path -LiteralPath $target) -and @(Get-ChildItem -LiteralPath $target -Force).Count -eq 0) {
        [IO.Directory]::Delete($target)
    }
    Write-Output 'RTK-Codex removed. Other hook configuration and recall data were preserved.'
} else {
    Write-Output "RTK-Codex installed in $target"
    if ($hookChanged) { Write-Output 'Review and trust the RTK hooks (PreToolUse, PostToolUse and SessionStart) in Codex Settings > Hooks, then start a fresh session.' }
    else { Write-Output 'Existing RTK hook definition preserved. Check its trust status in Codex Settings > Hooks.' }
}

} finally {
    if ($locked) { $installerLock.ReleaseMutex() }
    $installerLock.Dispose()
}
