$ErrorActionPreference = 'Stop'
Set-Location (Split-Path -Parent $PSScriptRoot)
$exe = 'build/TWStockMonitor.exe'
$version = (Get-Item -LiteralPath $exe).VersionInfo.ProductVersion
if ($version -ne '1.1.0') { throw 'Unexpected EXE version.' }
$destination = "dist/v$version"
$zip = Join-Path $destination "TW-Stock-Monitor-$version-x64-Portable.zip"
$looseExe = Join-Path $destination 'TWStockMonitor.exe'
$files = @($exe, 'README.md', 'README.en.md', 'CHANGELOG.md', 'WebUI.png', 'LICENSE', 'THIRD_PARTY_NOTICES.txt', 'DATA_LICENSE.txt', 'licenses')
New-Item -ItemType Directory -Path $destination -Force | Out-Null
Compress-Archive -LiteralPath $files -DestinationPath $zip -CompressionLevel Optimal -Force
Copy-Item -LiteralPath $exe -Destination $looseExe
$hashes = Get-FileHash -Algorithm SHA256 -LiteralPath $zip, $looseExe | ForEach-Object {
    "$($_.Hash.ToLowerInvariant())  $([IO.Path]::GetFileName($_.Path))"
}
Set-Content -LiteralPath (Join-Path $destination 'SHA256SUMS.txt') -Value $hashes -Encoding ASCII
Get-Item -LiteralPath $zip, $looseExe
