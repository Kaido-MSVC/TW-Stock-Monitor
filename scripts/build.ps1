$ErrorActionPreference = 'Stop'
Set-Location (Split-Path -Parent $PSScriptRoot)
function Assert-Native {
    if ($LASTEXITCODE -ne 0) { throw "Command failed with exit code $LASTEXITCODE" }
}
pnpm install --frozen-lockfile
Assert-Native
pnpm build
Assert-Native
$env:GOOS = 'windows'
$env:GOARCH = 'amd64'
$env:CGO_ENABLED = '0'
New-Item -ItemType Directory -Path build -Force | Out-Null
windres --input release/version.rc --output backend/twstockmonitor_windows_amd64.syso --output-format coff --target pe-x86-64
Assert-Native
go -C backend build -trimpath -buildvcs=false -ldflags '-s -w' -o ../build/TWStockMonitor.exe .
Assert-Native
