param([Parameter(Mandatory)][scriptblock]$Command)
$rtkResult = @{Code=1}
$OutputEncoding = [Text.UTF8Encoding]::new($false)
$global:LASTEXITCODE = 0
& {
    try { & $Command 2>&1 }
    catch { $rtkResult.Code = 1; $_.ToString() }
} | & "$PSScriptRoot\rtk-codex.exe" filter --automatic
if ($LASTEXITCODE -ne 0 -and $rtkResult.Code -eq 0) { $rtkResult.Code=$LASTEXITCODE }
exit $rtkResult.Code
