param([Parameter(Mandatory)][scriptblock]$Command, [Parameter(Mandatory)][string]$Node)
$rtkResult = @{Code=1}
$OutputEncoding = [Text.UTF8Encoding]::new($false)
$global:LASTEXITCODE = 0
& {
    try { & $Command 2>&1 }
    catch { $rtkResult.Code = 1; $_.ToString() }
} | & $Node "$PSScriptRoot\rtk.cjs" filter
if ($LASTEXITCODE -ne 0 -and $rtkResult.Code -eq 0) { $rtkResult.Code=$LASTEXITCODE }
exit $rtkResult.Code
