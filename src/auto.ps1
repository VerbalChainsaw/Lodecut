param([Parameter(Mandatory)][scriptblock]$Command, [ValidateSet("Store","View","Stderr","Pages","Repeat","Rerun","Search","Git")][string]$Structured, [string]$SnapshotSession, [string]$ReceiptId)
$lodecutResult = @{Code=1}
$OutputEncoding = [Text.UTF8Encoding]::new($false)
$global:LASTEXITCODE = 0
if ($Structured) {
    # rewrite.go has already accepted one bare invocation containing only
    # literal arguments. Resolve the user's actual command, not a PATH guess.
    $elements = $Command.Ast.EndBlock.Statements[0].PipelineElements[0].CommandElements
    $resolved = Get-Command -Name $elements[0].Value -ErrorAction SilentlyContinue | Select-Object -First 1
    $exe = $null
    $prefix = @()
    if ($resolved.CommandType -eq 'Application' -and $resolved.Path -like '*.exe') {
        $exe = $resolved.Path
    } elseif ($resolved.CommandType -eq 'ExternalScript' -and $resolved.Name -in @('npm.ps1','npx.ps1','pnpm.ps1','yarn.ps1','tsc.ps1','eslint.ps1','jest.ps1','vitest.ps1','mocha.ps1','playwright.ps1','pyright.ps1') -and
              (Test-Path -LiteralPath (Join-Path (Split-Path $resolved.Path) 'node_modules'))) {
        # npm's generated CLI shim needs PowerShell. Run its actual file, not
        # npm.cmd or an assumed node entry point. Unknown scripts use the original.
        $exe = Join-Path $PSHOME 'pwsh.exe'
        $prefix = @('-NoLogo','-NonInteractive','-NoProfile','-File',$resolved.Path)
    } elseif ($resolved.CommandType -eq 'Application' -and $resolved.Path -match '\.(cmd|bat)$' -and
              !($elements | Select-Object -Skip 1 | Where-Object { $_.Extent.Text -notmatch '^[A-Za-z0-9_./\\:=-]+$' })) {
        # Maven, Gradle and others. cmd.exe reads special characters in an
        # argument a second time, so accept plain words only.
        $exe = $resolved.Path
    }
    if ($exe) {
        $nativeArgs = @(foreach ($arg in ($elements | Select-Object -Skip 1)) {
            if ($arg -is [Management.Automation.Language.StringConstantExpressionAst]) {$arg.Value} else {$arg.Extent.Text}
        })
        $receiptArgs = @()
        if ($ReceiptId -match '^[a-f0-9]{32}$') { $receiptArgs = @('--receipt',$ReceiptId) }
        if ($Structured -eq 'Git') {
            & "$PSScriptRoot/lodecut.exe" git-resolved $exe -- @nativeArgs
        } elseif ($Structured -eq 'Repeat') {
            & "$PSScriptRoot/lodecut.exe" snapshot $SnapshotSession @receiptArgs -- $exe @prefix @nativeArgs
        } elseif ($Structured -eq 'Rerun') {
            & "$PSScriptRoot/lodecut.exe" rerun $SnapshotSession @receiptArgs -- $exe @prefix @nativeArgs
        } else {
            & "$PSScriptRoot/lodecut.exe" terminal $Structured @receiptArgs -- $exe @prefix @nativeArgs
        }
        exit $LASTEXITCODE
    }
    # Preserve in-session aliases, functions and unrecognized wrappers.
    & $Command
    exit $lodecutResult.Code
}
& {
    try { & $Command 2>&1 }
    catch { $lodecutResult.Code = 1; $_.ToString() }
} | & "$PSScriptRoot/lodecut.exe" filter --automatic
if ($LASTEXITCODE -ne 0 -and $lodecutResult.Code -eq 0) { $lodecutResult.Code=$LASTEXITCODE }
exit $lodecutResult.Code
