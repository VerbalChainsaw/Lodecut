# RTK-Codex adds "2>&1 | view.ps1 KEY RUN" after a test or build command that
# Claude Code runs in PowerShell. The command itself stays as Claude wrote it,
# so permission rules still see it. This script hands the output on line by
# line and ends with the command's own exit status.
param([string]$Key, [string]$Run)
begin {
    # The view writes straight to this shell's output. Through a PowerShell
    # pipeline its text would wait for the next line of the command, and a
    # command that hangs would show nothing.
    $view = $null
    try {
        $start = [Diagnostics.ProcessStartInfo]::new()
        $start.FileName = "$PSScriptRoot/rtk-codex.exe"
        $start.Arguments = "claude-view $Key $Run --status-follows"
        $start.UseShellExecute = $false
        $start.RedirectStandardInput = $true
        $start.WorkingDirectory = (Get-Location -PSProvider FileSystem).ProviderPath
        $view = [Diagnostics.Process]::Start($start)
        $pipe = $view.StandardInput.BaseStream
    } catch { $view = $null }
    # Encode the text the way it was decoded, which restores the original bytes.
    $encoding = [Console]::OutputEncoding
}
process {
    $line = if ($_ -is [Management.Automation.ErrorRecord]) { $_.Exception.Message } else { [string]$_ }
    if ($view) {
        $bytes = $encoding.GetBytes("$line`n")
        $pipe.Write($bytes, 0, $bytes.Length)
        $pipe.Flush()
    } else { $line }
}
end {
    $status = $global:LASTEXITCODE
    if ($null -eq $status) { $status = 0 }
    if ($view) {
        $bytes = $encoding.GetBytes("[RTK status $Run $status]`n")
        $pipe.Write($bytes, 0, $bytes.Length)
        $view.StandardInput.Close()
        $view.WaitForExit()
    }
    exit $status
}
