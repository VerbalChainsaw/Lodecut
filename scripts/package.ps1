#requires -Version 7.2
param([switch]$IncludeEngine,[string]$OutputDir)
$ErrorActionPreference='Stop'
$root=[IO.Path]::GetFullPath((Split-Path $PSScriptRoot -Parent))
$out=if($OutputDir){[IO.Path]::GetFullPath($OutputDir)}else{Join-Path $root 'outputs/builds'}
[void](New-Item -ItemType Directory -Force -Path $out)
$edition=if($IncludeEngine){'full'}else{'core'}
$zip=Join-Path $out "RTK-Codex-v1.2.1-$edition-win-x64.zip"
if ((Test-Path -LiteralPath $zip) -or (Test-Path -LiteralPath "$zip.sha256")) {throw 'Choose a fresh release output directory.'}

# A release includes every tracked authored source file in the supported
# project directories, including new decoder/monitor modules and tests.
# Never glob ignored output, private session data or local helper binaries.
$sourceList=$null
$git=Get-Command git -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1
if($git){
    $gitRoot=(& $git.Source -C $root rev-parse --show-toplevel 2>$null)
    if($LASTEXITCODE -eq 0 -and [IO.Path]::GetFullPath($gitRoot) -eq $root){
        $sourceList=@(& $git.Source -C $root ls-files -- .gitattributes .gitignore AGENTS.md README.md PLAN.MD PROGRESS.MD THIRD_PARTY.md go.mod assets docs notices scripts src tests)
        if($LASTEXITCODE -ne 0){throw 'Unable to enumerate tracked release sources.'}
    }
}
if(!$sourceList){
    $manifest=Join-Path $root 'scripts/package-files.json'
    if(!(Test-Path -LiteralPath $manifest -PathType Leaf)){throw 'Package from the source checkout or a previous source-inclusive package.'}
    $sourceList=@((Get-Content -LiteralPath $manifest -Raw | ConvertFrom-Json).source_files)
}
$reserved=@('src/rtk-codex.exe','src/rtk.exe','src/LICENSE','src/LICENSE-ENGINE','scripts/package-files.json')
$sourceList=@($sourceList | Where-Object {$_ -notin $reserved} | Sort-Object -Unique)
foreach($required in 'go.mod','README.md','src/main.go','src/terminal_evidence.go','src/stderr_evidence.go','src/pages.go','src/snapshot.go','src/search.go','src/hook_observation.go','scripts/usage-monitor/hook_observations.py','scripts/install.ps1'){
    if($required -notin $sourceList){throw "Missing required release source: $required"}
}
$names=@($sourceList)+@('src/rtk-codex.exe')
if ($IncludeEngine){$names += 'src/rtk.exe','src/LICENSE','src/LICENSE-ENGINE'}
if ($IncludeEngine -and (Get-FileHash -LiteralPath "$root/src/rtk.exe").Hash -ne 'FCEB3207AC8C09F1A460D20FC3D8A1D80A6A5CF2C9D5C8B57ABAFF3D96435938') {throw 'Run prepare.ps1 for the pinned engine.'}
foreach ($name in $names) {
    if($name -notmatch '^[A-Za-z0-9_.-]+(?:/[A-Za-z0-9_. -]+)*$' -or ($name -split '/') -contains '..'){throw "Invalid package member: $name"}
    $path=Join-Path $root $name
    $item=Get-Item -LiteralPath $path
    if($item.PSIsContainer -or $item.Attributes -band [IO.FileAttributes]::ReparsePoint){throw "Invalid package file: $name"}
}
if ((& "$root/src/rtk-codex.exe" version) -ne 'RTK-Codex 1.2.1') {throw 'Run build.ps1 before packaging'}
$archive=[IO.Compression.ZipFile]::Open($zip,'Create')
try {
    foreach ($name in $names) {
        [void][IO.Compression.ZipFileExtensions]::CreateEntryFromFile($archive,(Join-Path $root $name),$name)
    }
    # A source-only checkout is not required when rebuilding from the zip.
    $entry=$archive.CreateEntry('scripts/package-files.json')
    $writer=[IO.StreamWriter]::new($entry.Open(),[Text.UTF8Encoding]::new($false))
    try {$writer.Write((@{source_files=$sourceList}|ConvertTo-Json -Depth 4))} finally {$writer.Dispose()}
} finally {$archive.Dispose()}
$hash=(Get-FileHash -LiteralPath $zip).Hash.ToLowerInvariant()
"$hash  $(Split-Path $zip -Leaf)" | Set-Content -LiteralPath "$zip.sha256" -Encoding ascii
Get-Content -LiteralPath "$zip.sha256"
