$ErrorActionPreference = 'Stop'
Set-Location (Split-Path -Parent $PSScriptRoot)
$destination = 'dist/v0.1.0'
$zip = Join-Path $destination 'TW-Stock-Monitor-0.1.0-x64-Portable.zip'
$version = (Get-Item -LiteralPath 'build/TWStockMonitor.exe').VersionInfo
if ($version.ProductVersion -ne '0.1.0') { throw 'Unexpected EXE version.' }
$files = @('build/TWStockMonitor.exe', 'README.md', 'README.en.md', 'WebUI.png', 'LICENSE', 'THIRD_PARTY_NOTICES.txt', 'DATA_LICENSE.txt', 'licenses')
New-Item -ItemType Directory -Path $destination -Force | Out-Null
Compress-Archive -LiteralPath $files -DestinationPath $zip -CompressionLevel Optimal -Force
$hash = (Get-FileHash -Algorithm SHA256 -LiteralPath $zip).Hash.ToLowerInvariant()
Set-Content -LiteralPath (Join-Path $destination 'SHA256SUMS.txt') -Value "$hash  $([IO.Path]::GetFileName($zip))" -Encoding ASCII
Get-Item -LiteralPath $zip

