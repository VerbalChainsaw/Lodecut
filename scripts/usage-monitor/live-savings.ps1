[CmdletBinding()]
param(
    [string]$Binary = "$HOME\.claude\lodecut-output\lodecut.exe",
    [ValidateRange(2,60)][int]$RefreshSeconds = 5,
    [switch]$Snapshot,
    [string]$VerifyImage
)
$ErrorActionPreference = 'Stop'
if (-not (Test-Path -LiteralPath $Binary -PathType Leaf)) {
    if ($PSBoundParameters.ContainsKey('Binary')) { throw 'Explicit Lodecut -Binary target not found. Select an installed executable.' }
    $Binary = "$HOME\.codex\skills\lodecut-output\lodecut.exe"
}
if (-not (Test-Path -LiteralPath $Binary -PathType Leaf)) { throw 'Lodecut executable not found. Install Lodecut or supply -Binary.' }
$Binary = (Resolve-Path -LiteralPath $Binary).Path

function Read-Savings {
    $start = New-Object System.Diagnostics.ProcessStartInfo
    $start.FileName = $Binary
    $start.Arguments = 'savings'
    $start.UseShellExecute = $false
    $start.CreateNoWindow = $true
    $start.RedirectStandardOutput = $true
    $start.RedirectStandardError = $true
    $proc = New-Object System.Diagnostics.Process
    $proc.StartInfo = $start
    try {
        if (-not $proc.Start()) { throw 'Could not start installed Lodecut.' }
        $stdout = $proc.StandardOutput.ReadToEndAsync()
        $stderr = $proc.StandardError.ReadToEndAsync()
        if (-not $proc.WaitForExit(4000)) { $proc.Kill(); throw 'Lodecut savings timed out.' }
        if ($proc.ExitCode -ne 0) { throw "Lodecut savings exited $($proc.ExitCode)." }
        $lines = $stdout.Result -split '\r?\n'
        $rows = @()
        $total = $null
        $coverage = $null
        foreach ($line in $lines) {
            if ($line -match '^Sources: (\d+) bounded receipt files; (\d+) rejected/inaccessible; (\d+) near daily cap\.') {
                $coverage = [pscustomobject]@{ Files=[int]$Matches[1]; Rejected=[int]$Matches[2]; NearCap=[int]$Matches[3] }
            }
            if ($line -match '^(\S+)\s+(\S+)\s+(\d+)/(\d+)/(\d+)\s+(\d+)\s+(\d+)\s+(\d+)\s+(\d+)\s+(\d+)\s+(-?\d+)\s+(-?\d+(?:\.\d+)?)$') {
                $x = [pscustomobject]@{
                    App=$Matches[1]; Project=$Matches[2]; Changed=[long]$Matches[3]; Raw=[long]$Matches[4]; Unknown=[long]$Matches[5]
                    Failures=[long]$Matches[6]; Recalls=[long]$Matches[7]; Original=[long]$Matches[8]; View=[long]$Matches[9]
                    RecallBytes=[long]$Matches[10]; Net=[long]$Matches[11]; EstTokens=[double]::Parse($Matches[12],[Globalization.CultureInfo]::InvariantCulture)
                }
                if ($x.Original-$x.View-$x.RecallBytes -ne $x.Net) { throw 'Inconsistent Lodecut savings row.' }
                if ($x.App -eq 'TOTAL') { $total = $x } else { $rows += $x }
            }
        }
        if ($null -eq $total -or $null -eq $coverage) { throw 'Unrecognized savings output; check Lodecut version.' }
        foreach ($field in 'Changed','Raw','Unknown','Failures','Recalls','Original','View','RecallBytes','Net') {
            $sum = [long](($rows | Measure-Object -Property $field -Sum).Sum)
            if ($sum -ne $total.$field) { throw "Incomplete savings report ($field)." }
        }
        [pscustomobject]@{At=(Get-Date).ToString('o'); Window='last 30 UTC days'; Coverage=$coverage; Rows=$rows; Total=$total}
    } finally { $proc.Dispose() }
}
function Format-Bytes([long]$n) {
    $sign = if ($n -lt 0) {'-'} else {''}
    $m = [math]::Abs([double]$n)
    if ($m -ge 1GB) { return "$sign$('{0:N2}' -f ($m/1GB)) GiB" }
    if ($m -ge 1MB) { return "$sign$('{0:N2}' -f ($m/1MB)) MiB" }
    if ($m -ge 1KB) { return "$sign$('{0:N1}' -f ($m/1KB)) KiB" }
    return "$sign$('{0:N0}' -f $m) B"
}
function Get-AppRows($data) {
    foreach ($g in ($data.Rows | Group-Object App | Sort-Object Name)) {
        $o=[ordered]@{App=$g.Name}
        foreach ($f in 'Changed','Raw','Unknown','Original','View','RecallBytes','Net','Failures') {
            $o[$f]=[long](($g.Group | Measure-Object -Property $f -Sum).Sum)
        }
        [pscustomobject]@{
            App=$o.App; Changed=$o.Changed; Raw=$o.Raw; Unknown=$o.Unknown; Original=(Format-Bytes $o.Original)
            View=(Format-Bytes $o.View); Recall=(Format-Bytes $o.RecallBytes); Saved=(Format-Bytes $o.Net)
            Percent=$(if($o.Original -gt 0){'{0:N1}%' -f (100*$o.Net/$o.Original)}else{'n/a'})
            Failures=$o.Failures
        }
    }
}
if ($Snapshot) { Read-Savings | ConvertTo-Json -Depth 6; return }
Add-Type -AssemblyName PresentationFramework,PresentationCore,WindowsBase
[xml]$xaml=@"
<Window xmlns="http://schemas.microsoft.com/winfx/2006/xaml/presentation" xmlns:x="http://schemas.microsoft.com/winfx/2006/xaml"
  Title="Lodecut | Live Savings" Width="1050" Height="620" MinWidth="940" MinHeight="510" Background="#101722" Foreground="#E5EEF6" WindowStartupLocation="CenterScreen" FontFamily="Segoe UI">
  <Window.Resources>
    <Style TargetType="TextBlock"><Setter Property="Foreground" Value="#E5EEF6"/></Style>
    <Style TargetType="Border" x:Key="Card"><Setter Property="Background" Value="#1A2737"/><Setter Property="CornerRadius" Value="10"/><Setter Property="Padding" Value="16"/><Setter Property="Margin" Value="0,4,9,4"/></Style>
  </Window.Resources>
  <Grid Margin="24" Background="#101722">
    <Grid.RowDefinitions><RowDefinition Height="Auto"/><RowDefinition Height="Auto"/><RowDefinition Height="Auto"/><RowDefinition Height="*"/><RowDefinition Height="Auto"/></Grid.RowDefinitions>
    <StackPanel Grid.Row="0">
      <TextBlock Foreground="#67E7C2" FontWeight="SemiBold" FontSize="13" Text="  LODECUT   /   LOCAL TELEMETRY"/>
      <TextBlock FontSize="32" FontWeight="SemiBold" Text="Live savings"/>
      <TextBlock Margin="0,4,0,12" Foreground="#A4B7CB" Text="Rolling 30 UTC days | Measured terminal output only | No model requests"/>
    </StackPanel>
    <UniformGrid Grid.Row="1" Columns="4">
      <Border Style="{StaticResource Card}"><StackPanel><TextBlock Foreground="#A4B7CB" Text="NET SAVED"/><TextBlock Name="Net" FontSize="27" Foreground="#67E7C2" FontWeight="Bold" Text="--"/><TextBlock Name="Rate" Foreground="#A4B7CB" Text="--"/></StackPanel></Border>
      <Border Style="{StaticResource Card}"><StackPanel><TextBlock Foreground="#A4B7CB" Text="EST. TOKENS AVOIDED"/><TextBlock Name="Tokens" FontSize="27" FontWeight="Bold" Text="--"/><TextBlock Foreground="#A4B7CB" Text="bytes / 4, not billing"/></StackPanel></Border>
      <Border Style="{StaticResource Card}"><StackPanel><TextBlock Foreground="#A4B7CB" Text="CHANGED RESULTS"/><TextBlock Name="Changed" FontSize="27" FontWeight="Bold" Text="--"/><TextBlock Name="Measured" Foreground="#A4B7CB" Text="--"/></StackPanel></Border>
      <Border Style="{StaticResource Card}"><StackPanel><TextBlock Foreground="#A4B7CB" Text="UNMEASURED"/><TextBlock Name="Unknown" FontSize="27" FontWeight="Bold" Foreground="#F0C67F" Text="--"/><TextBlock Foreground="#A4B7CB" Text="not counted as saved"/></StackPanel></Border>
    </UniformGrid>
    <Grid Grid.Row="2" Margin="0,14,0,8"><Grid.ColumnDefinitions><ColumnDefinition Width="*"/><ColumnDefinition Width="Auto"/></Grid.ColumnDefinitions><TextBlock FontSize="18" FontWeight="SemiBold" Text="By AI client"/><Button Grid.Column="1" Name="Refresh" Padding="12,5" Content="Refresh now"/></Grid>
    <DataGrid Grid.Row="3" Name="Apps" AutoGenerateColumns="False" IsReadOnly="True" CanUserAddRows="False" GridLinesVisibility="Horizontal" HeadersVisibility="Column" Background="#1A2737" Foreground="#E5EEF6" RowBackground="#1A2737" AlternatingRowBackground="#233347" HorizontalGridLinesBrush="#30445D" BorderBrush="#30445D" RowHeight="35" FontSize="13" ColumnHeaderHeight="33" SelectionMode="Single">
      <DataGrid.ColumnHeaderStyle><Style TargetType="DataGridColumnHeader"><Setter Property="Background" Value="#253950"/><Setter Property="Foreground" Value="#E5EEF6"/><Setter Property="Padding" Value="7,4"/></Style></DataGrid.ColumnHeaderStyle><DataGrid.Columns>
        <DataGridTextColumn Header="Client" Binding="{Binding App}" Width="100"/><DataGridTextColumn Header="Changed" Binding="{Binding Changed}" Width="75"/>
        <DataGridTextColumn Header="Raw" Binding="{Binding Raw}" Width="60"/><DataGridTextColumn Header="Unknown" Binding="{Binding Unknown}" Width="75"/>
        <DataGridTextColumn Header="Original" Binding="{Binding Original}" Width="100"/><DataGridTextColumn Header="Shown" Binding="{Binding View}" Width="100"/>
        <DataGridTextColumn Header="Recovery" Binding="{Binding Recall}" Width="90"/><DataGridTextColumn Header="Net saved" Binding="{Binding Saved}" Width="100"/>
        <DataGridTextColumn Header="Net %" Binding="{Binding Percent}" Width="75"/><DataGridTextColumn Header="Failures" Binding="{Binding Failures}" Width="65"/>
      </DataGrid.Columns>
    </DataGrid>
    <StackPanel Grid.Row="4" Margin="0,10,0,0">
      <TextBlock Name="Details" Foreground="#A4B7CB" TextWrapping="Wrap"/>
      <TextBlock Name="Status" Margin="0,5,0,0" Foreground="#67E7C2" TextWrapping="Wrap"/>
      <TextBlock Foreground="#A4B7CB" Margin="0,4,0,0" TextWrapping="Wrap" Text="Net = original - shown - retrieval overhead. Changed includes reductions and expansions; raw means unchanged. Unknown and clipped records may hide work; this is not a quota or billing meter."/>
    </StackPanel>
  </Grid>
</Window>
"@
$reader=New-Object System.Xml.XmlNodeReader $xaml
$window=[Windows.Markup.XamlReader]::Load($reader)
$ui=@{}
foreach($n in 'Net','Rate','Tokens','Changed','Measured','Unknown','Apps','Details','Status','Refresh') { $ui[$n]=$window.FindName($n) }
function Update-Display {
    try {
        $d=Read-Savings
        $t=$d.Total
        $ui.Net.Text=if($t.Changed+$t.Raw -eq 0){'No data'}else{Format-Bytes $t.Net}
        $ui.Net.Foreground=if($t.Net -lt 0){[Windows.Media.Brushes]::Salmon}else{[Windows.Media.Brushes]::Aquamarine}
        $ui.Rate.Text=if($t.Original -gt 0){'{0:N1}% of measured bytes' -f (100*$t.Net/$t.Original)}else{'No measured original bytes'}
        $ui.Tokens.Text=if($t.Changed+$t.Raw -eq 0){'--'}else{'{0:N0}' -f $t.EstTokens}
        $ui.Changed.Text='{0:N0}' -f $t.Changed
        $ui.Measured.Text="{0:N0} unchanged results" -f $t.Raw
        $ui.Unknown.Text='{0:N0}' -f $t.Unknown
        $ui.Apps.ItemsSource=@(Get-AppRows $d)
        $claude=@($d.Rows | Where-Object App -eq 'claude')
        $cc=if($claude.Count -gt 0 -and (($claude | Measure-Object Changed -Sum).Sum -eq 0)){' Claude: no changed outputs in measured receipts.'}else{''}
        $ui.Details.Text="Receipt files: $($d.Coverage.Files)  |  Rejected/inaccessible: $($d.Coverage.Rejected)  |  Near daily cap: $($d.Coverage.NearCap)  |  Retrieval calls: $($t.Recalls).$cc"
        $ui.Status.Text="Last refreshed $(Get-Date -Format 'HH:mm:ss') | Refresh every $RefreshSeconds seconds while open"
        $ui.Status.Foreground=[Windows.Media.Brushes]::Aquamarine
        return $true
    } catch {
        $ui.Status.Text="STALE / unavailable: $($_.Exception.Message)"
        $ui.Status.Foreground=[Windows.Media.Brushes]::Salmon
        return $false
    }
}
$initial=Update-Display
$timer=New-Object Windows.Threading.DispatcherTimer
$timer.Interval=[TimeSpan]::FromSeconds($RefreshSeconds)
$timer.Add_Tick({[void](Update-Display)})
$ui.Refresh.Add_Click({[void](Update-Display)})
$window.Add_Closed({$timer.Stop()})
if ($VerifyImage) {
    if (-not $initial) { throw $ui.Status.Text }
    $priorStatus=$ui.Status.Text
    $frame=New-Object Windows.Threading.DispatcherFrame
    $guard=New-Object Windows.Threading.DispatcherTimer
    $guard.Interval=[TimeSpan]::FromSeconds($RefreshSeconds+1)
    $guard.Add_Tick({$guard.Stop(); $frame.Continue=$false})
    $timer.Start()
    $guard.Start()
    [Windows.Threading.Dispatcher]::PushFrame($frame)
    $timer.Stop()
    if ($ui.Status.Text -eq $priorStatus -or $ui.Status.Text -like 'STALE*') { throw 'Live refresh did not complete.' }
    $window.Content.Measure([Windows.Size]::new(1030,580))
    $window.Content.Arrange([Windows.Rect]::new(0,0,1030,580))
    $window.Content.UpdateLayout()
    $bmp=[Windows.Media.Imaging.RenderTargetBitmap]::new(1030,580,96,96,[Windows.Media.PixelFormats]::Pbgra32)
    $bmp.Render($window.Content)
    $encoder=New-Object Windows.Media.Imaging.PngBitmapEncoder
    $encoder.Frames.Add([Windows.Media.Imaging.BitmapFrame]::Create($bmp))
    $stream=[IO.File]::Open($VerifyImage,[IO.FileMode]::Create)
    try{$encoder.Save($stream)}finally{$stream.Dispose()}
    [pscustomobject]@{Net=$ui.Net.Text; Tokens=$ui.Tokens.Text; Changed=$ui.Changed.Text; Unknown=$ui.Unknown.Text; Rows=$ui.Apps.Items.Count; Status=$ui.Status.Text} | ConvertTo-Json
    return
}
$timer.Start()
[void]$window.ShowDialog()
