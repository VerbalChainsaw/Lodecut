#requires -Version 7.2
$ErrorActionPreference='Stop'
$root=Split-Path $PSScriptRoot
$out=Join-Path $root outputs/builds
[void](New-Item -ItemType Directory -Force $out)
$zip=Join-Path $out RTK-Codex-v1.1.0-win-x64.zip
$names=@('README.md','PLAN.MD','PROGRESS.MD','docs/INDEX.md','docs/evidence/benchmark.jsonl','docs/DEFECTS.md','docs/DECISIONS.md','docs/HANDOFFS.md','scripts/prepare.ps1','scripts/package.ps1','scripts/build.ps1','scripts/benchmark.py','go.mod','src/main.go','src/rewrite.go','src/recall.go','src/filter.go','src/recall_test.go','src/filter_test.go','THIRD_PARTY.md','docs/DESIGN.md','docs/RUNBOOK.md','docs/FEATURES.md','scripts/install.ps1','tests/failure.fixture.cjs','tests/install.ps1','tests/adapter.test.cjs','src/SKILL.md','src/rtk-codex.exe','src/pre.cjs','src/rtk.cjs','src/pipeline.toml','src/auto.ps1','src/rtk.exe','src/LICENSE','src/LICENSE-ENGINE')
if ((Get-FileHash "$root/src/rtk.exe").Hash -ne 'FCEB3207AC8C09F1A460D20FC3D8A1D80A6A5CF2C9D5C8B57ABAFF3D96435938') { throw 'Run prepare.ps1 for the pinned engine.' }
foreach ($name in $names) { if (!(Test-Path -LiteralPath "$root/$name" -PathType Leaf)) {throw "Missing $name"} }
if ((& "$root/src/rtk-codex.exe" version) -ne 'RTK-Codex 1.1.0') {throw 'Run build.ps1 before packaging'}
$archive=[IO.Compression.ZipFile]::Open($zip,'Create')
try {
    foreach ($name in $names) {
        [void][IO.Compression.ZipFileExtensions]::CreateEntryFromFile($archive,"$root/$name",$name)
    }
} finally { $archive.Dispose() }
$hash=(Get-FileHash $zip).Hash.ToLowerInvariant()
"$hash  $(Split-Path $zip -Leaf)" | Set-Content "$zip.sha256" -Encoding ascii
Get-Content "$zip.sha256"
