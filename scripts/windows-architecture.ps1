# Windows Core's build, archive label and managed installer share this contract.
function Get-LodecutWindowsArchitecture {
    switch ([string][Runtime.InteropServices.RuntimeInformation]::OSArchitecture) {
        'X64'   { 'amd64' }
        'Arm64' { 'arm64' }
        default { throw 'Lodecut Core requires native Windows x64 or ARM64.' }
    }
}

# PE machine is the real executable identity; a filename or an emulated
# process reporting a version cannot establish that the payload is native.
function Get-LodecutPEArchitecture([string]$Path) {
    $stream = [IO.File]::OpenRead((Resolve-Path -LiteralPath $Path).Path)
    $reader = [IO.BinaryReader]::new($stream)
    try {
        if ($stream.Length -lt 64 -or $reader.ReadUInt16() -ne 0x5a4d) { throw "Not a PE executable: $Path" }
        $stream.Position = 60
        $offset = $reader.ReadInt32()
        if ($offset -lt 64 -or $offset -gt ($stream.Length - 6)) { throw "Invalid PE header: $Path" }
        $stream.Position = $offset
        if ($reader.ReadUInt32() -ne 0x4550) { throw "Invalid PE signature: $Path" }
        switch ($reader.ReadUInt16()) {
            0x8664 { 'amd64' }
            0xaa64 { 'arm64' }
            default { throw "Unsupported PE machine: $Path" }
        }
    } finally { $reader.Dispose() }
}
