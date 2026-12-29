#requires -Version 7.2
param([switch]$IncludeEngine,[Parameter(Mandatory)][ValidatePattern("^[a-fA-F0-9]{64}$")][string]$ExpectedBinarySha256,[string]$OutputDir)
$ErrorActionPreference='Stop'
. "$PSScriptRoot/windows-architecture.ps1"
$root=Split-Path $PSScriptRoot
$version=(Get-Content -Raw "$root/src/version.txt").Trim()
if ($version -notmatch '^\d+\.\d+\.\d+(?:-dev\.\d+)?$') {throw 'Invalid source version.'}
$arch=Get-LodecutWindowsArchitecture
if ((Get-LodecutPEArchitecture "$root/src/lodecut.exe") -ne $arch) { throw 'Package executable architecture does not match this native Windows host.' }
if ($IncludeEngine -and $arch -ne 'amd64') { throw 'Full edition and its pinned legacy engine require Windows x64; package Core on ARM64.' }
$assetArch=if ($arch -eq 'amd64') {'x64'} else {'arm64'}
$out=if($OutputDir){[IO.Path]::GetFullPath($OutputDir,(Get-Location).ProviderPath)}else{Join-Path $root outputs/builds}
[void](New-Item -ItemType Directory -Force $out)
$edition = if ($IncludeEngine) {'full'} else {'core'}
$zip=Join-Path $out "Lodecut-v$version-$edition-win-$assetArch.zip"
if ($IncludeEngine) {
    # Locally-built Full follows the source tree so new native and accounting
    # modules are never omitted. Public downloads use the independent Core.
    $names=@(& git -C $root ls-files -- .gitattributes .gitignore AGENTS.md LICENSE README.md PLAN.MD PROGRESS.MD THIRD_PARTY.md go.mod assets docs notices scripts src tests)
    if($LASTEXITCODE -ne 0 -or !($names -contains 'src/search.go')){throw 'Package Full from the verified source checkout.'}
    $names=@($names | Where-Object {$_ -notin @('src/lodecut.exe','src/rtk.exe','src/LICENSE','src/LICENSE-ENGINE')}) + @('src/lodecut.exe','src/rtk.exe','src/LICENSE','src/LICENSE-ENGINE')
} else {
    $names = @('LICENSE','README.md','THIRD_PARTY.md','docs/INDEX.md','docs/RUNBOOK.md','docs/FEATURES.md',
        'docs/RELEASE-1.6.3.md','docs/RELEASE-1.6.3-dev.5.md','docs/evidence/retrieval-curve-dev5.md','docs/evidence/native-model-comparison-20261227.md','docs/evidence/root-repair-20261227.md','docs/RELEASE-1.6.3-dev.4.md','docs/evidence/standalone-targets-dev4.md','docs/evidence/native-candidate-platforms-dev4.md','docs/evidence/native-paired-deepseek-20261227.md','docs/RELEASE-1.6.3-dev.3.md','docs/evidence/storage-compound-dev3.md','docs/RELEASE-1.6.3-dev.2.md','docs/evidence/focus-accuracy-dev2.md','docs/RELEASE-1.6.3-dev.1.md','docs/ROADMAP-SUPERIORITY-20261227.md','docs/evidence/vision-retrieval-dev1.md','docs/RELEASE-1.6.2.md','docs/RELEASE-1.6.1.md','docs/RELEASE-1.6.0.md','docs/COMPLETION-20261227.md','docs/INSTALLATION.md','docs/EVIDENCE.md','docs/RESEARCH.md','docs/DECISIONS-EVERYWHERE.md','docs/evidence/everywhere-apps.md','docs/evidence/portable-metrics.md','docs/evidence/everywhere-final-hardening.md',
        'notices/GO-LICENSE','notices/GO-PATENTS','scripts/install.ps1','scripts/install-cli.ps1','scripts/windows-architecture.ps1','skills/lodecut-vision/SKILL.md','skills/lodecut-focus/SKILL.md','src/SKILL.md','src/version.txt','src/lodecut.exe',
        'src/pre.cjs','src/lodecut.cjs','src/pipeline.toml','src/auto.ps1','src/view.ps1','src/opencode.js',
        'scripts/usage-monitor/README.md','scripts/workload-audit/search-activation.py',
        'scripts/usage-monitor/install.ps1','scripts/usage-monitor/collect.py','scripts/usage-monitor/scan.py',
        'scripts/usage-monitor/live-savings.ps1','scripts/usage-monitor/report.py','scripts/usage-monitor/hook_observations.py')
}

if (!$IncludeEngine -and $names -notcontains "docs/RELEASE-$version.md") { $names += "docs/RELEASE-$version.md" }
if ($IncludeEngine -and (Get-FileHash "$root/src/rtk.exe").Hash -ne 'FCEB3207AC8C09F1A460D20FC3D8A1D80A6A5CF2C9D5C8B57ABAFF3D96435938') { throw 'Run prepare.ps1 for the pinned engine.' }
foreach ($name in $names) { if (!(Test-Path -LiteralPath "$root/$name" -PathType Leaf)) {throw "Missing $name"} }
if ((& "$root/src/lodecut.exe" version) -ne ("Lodecut $version")) {throw 'Run build.ps1 before packaging'}
if ((Get-FileHash -LiteralPath "$root/src/lodecut.exe").Hash -ne $ExpectedBinarySha256) { throw 'Release executable does not match the qualified digest.' }
$staged = "$zip.new-$([guid]::NewGuid().ToString('N'))"
try {
    $archive=[IO.Compression.ZipFile]::Open($staged,'Create')
    try {
        foreach ($name in $names) {
            [void][IO.Compression.ZipFileExtensions]::CreateEntryFromFile($archive,"$root/$name",$name)
        }
    } finally { $archive.Dispose() }
    $verify=[IO.Compression.ZipFile]::OpenRead($staged)
    try {
        $entry=$verify.GetEntry('src/lodecut.exe')
        if (!$entry) { throw 'Packaged executable missing.' }
        $stream=$entry.Open()
        try { $actual=[Convert]::ToHexString([Security.Cryptography.SHA256]::HashData($stream)) }
        finally { $stream.Dispose() }
        if ($actual -ne $ExpectedBinarySha256) { throw 'Packaged executable digest mismatch.' }
    } finally { $verify.Dispose() }
    [IO.File]::Move($staged,$zip,$true)
    $hash=(Get-FileHash -LiteralPath $zip).Hash.ToLowerInvariant()
    "$hash  $(Split-Path $zip -Leaf)" | Set-Content "$zip.sha256" -Encoding ascii
    Get-Content "$zip.sha256"
} finally { if ([IO.File]::Exists($staged)) { [IO.File]::Delete($staged) } }
