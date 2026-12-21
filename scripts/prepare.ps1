#requires -Version 7.2
$ErrorActionPreference='Stop'
$root=Split-Path $PSScriptRoot
$src=Join-Path $root src
'screenshots','reports','logs','exports','builds' | ForEach-Object {
  [void](New-Item -ItemType Directory -Force "$root/outputs/$_")
}
$work=New-Item -ItemType Directory "$root/outputs/builds/$([guid]::NewGuid())"
try {
  $archive=Join-Path $work engine.tgz
  Invoke-WebRequest 'https://registry.npmjs.org/dsh-rtk-workbench-win32-x64/-/dsh-rtk-workbench-win32-x64-1.3.2.tgz' -OutFile $archive -TimeoutSec 90
  $actual=[Convert]::ToBase64String([Convert]::FromHexString((Get-FileHash $archive -Algorithm SHA512).Hash))
  if($actual -cne 'Bm1wyohpREdrp5dyz71wvAt1+mLS+yEHGs9dMyWoAcTIR3QyAQgJWkqytm6pFNecqPQiA/QeE+ikVIDYW+aHiQ=='){throw 'Unexpected engine archive'}
  tar.exe -xf $archive -C $work package/bin/rtk.exe package/LICENSE package/LICENSE-ENGINE
  if($LASTEXITCODE -or (Get-FileHash "$work/package/bin/rtk.exe").Hash -ne 'FCEB3207AC8C09F1A460D20FC3D8A1D80A6A5CF2C9D5C8B57ABAFF3D96435938'){throw 'Unexpected executable'}
  Copy-Item "$work/package/LICENSE","$work/package/LICENSE-ENGINE","$work/package/bin/rtk.exe" $src -Force
  & "$src/rtk.exe" --version
  if($LASTEXITCODE){throw 'Engine self-check failed'}
} finally {
  if($work.Parent.FullName -eq (Resolve-Path "$root/outputs/builds").Path) {Remove-Item -LiteralPath $work.FullName -Recurse -Force}
}
