#requires -Version 7.2
param([switch]$IncludeEngine,[Parameter(Mandatory)][ValidatePattern("^[a-fA-F0-9]{64}$")][string]$ExpectedBinarySha256)
$ErrorActionPreference='Stop'
$root=Split-Path $PSScriptRoot
$out=Join-Path $root outputs/builds
[void](New-Item -ItemType Directory -Force $out)
$edition = if ($IncludeEngine) {'full'} else {'core'}
$zip=Join-Path $out "RTK-Codex-v1.2.1-rc.3-$edition-win-x64.zip"
$names=@('README.md','PLAN.MD','PROGRESS.MD','docs/HANDOFFS.md','docs/RELEASE-CANDIDATE.md','docs/RELEASE-1.2.0.md','docs/evidence/v12-benchmark-summary.json','docs/evidence/v12-workload.csv','docs/evidence/v12-live.json','docs/evidence/v12-routine-recall.json','docs/evidence/v12-startup.jsonl','scripts/workload-audit/audit.py','scripts/workload-audit/fixtures.py','scripts/workload-audit/README.md','docs/evidence/rc1-replay.json','docs/evidence/rc1-distribution.json','src/views_test.go','scripts/smoke-core.ps1','notices/GO-LICENSE','notices/GO-PATENTS','docs/INDEX.md','docs/evidence/benchmark.jsonl','docs/DEFECTS.md','docs/DECISIONS.md','scripts/prepare.ps1','scripts/package.ps1','scripts/build.ps1','scripts/benchmark.py','scripts/replay-tool-output.py','scripts/create-demo-corpus.py','go.mod','src/main.go','src/terminal_evidence.go','docs/TERMINAL-EVIDENCE-RC.md','docs/evidence/terminal-gold.json','scripts/workload-audit/terminal-controls.py','scripts/workload-audit/terminal-evidence.py','src/template.go','src/template_test.go','src/supplement.go','src/git.go','src/git_test.go','src/rewrite.go','src/recall.go','src/filter.go','src/fold.go','src/table.go','src/recall_test.go','src/filter_test.go','THIRD_PARTY.md','docs/DESIGN.md','docs/RUNBOOK.md','docs/FEATURES.md','scripts/install.ps1','tests/failure.fixture.cjs','tests/install.ps1','tests/adapter.test.cjs','src/SKILL.md','src/rtk-codex.exe','src/pre.cjs','src/rtk.cjs','src/pipeline.toml','src/auto.ps1')
if ($IncludeEngine) {
    $names += 'src/rtk.exe','src/LICENSE','src/LICENSE-ENGINE'
} else {
    $names = @('README.md','THIRD_PARTY.md','docs/RUNBOOK.md','docs/FEATURES.md',
        'docs/LONG-INVESTIGATIONS.md','docs/TERMINAL-SAVINGS-RC2.md','docs/TERMINAL-EVIDENCE-RC.md',
        'docs/evidence/rc2-local-deployment.json','docs/evidence/rc2-savings.json','docs/evidence/terminal-gold.json','notices/GO-LICENSE','notices/GO-PATENTS',
        'scripts/install.ps1','src/SKILL.md','src/rtk-codex.exe','src/pre.cjs',
        'src/rtk.cjs','src/pipeline.toml','src/auto.ps1')
}

if ($IncludeEngine -and (Get-FileHash "$root/src/rtk.exe").Hash -ne 'FCEB3207AC8C09F1A460D20FC3D8A1D80A6A5CF2C9D5C8B57ABAFF3D96435938') { throw 'Run prepare.ps1 for the pinned engine.' }
foreach ($name in $names) { if (!(Test-Path -LiteralPath "$root/$name" -PathType Leaf)) {throw "Missing $name"} }
if ((& "$root/src/rtk-codex.exe" version) -ne 'RTK-Codex 1.2.1-rc.3') {throw 'Run build.ps1 before packaging'}
if ((Get-FileHash -LiteralPath "$root/src/rtk-codex.exe").Hash -ne $ExpectedBinarySha256) { throw 'Release executable does not match the qualified digest.' }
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
        $entry=$verify.GetEntry('src/rtk-codex.exe')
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
