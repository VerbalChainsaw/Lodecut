param([scriptblock]$Command)
$state = @{Code=1}
$OutputEncoding=[Text.UTF8Encoding]::new($false)
$global:LASTEXITCODE=0
& {
    & $Command 2>&1
    $ok=$?
    $state.Code=$LASTEXITCODE
    if (!$ok -and $state.Code -eq 0) { $state.Code=1 }
} | & 'C:\Program Files\nodejs\node.exe' "$PSScriptRoot\rtk.cjs" filter
if ($LASTEXITCODE -ne 0 -and $state.Code -eq 0) { $state.Code=$LASTEXITCODE }
exit $state.Code
