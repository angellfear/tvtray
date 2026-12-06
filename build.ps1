# Builds build\TvTray.exe (single file, GUI subsystem, with icon).
# Pure Go (Gio UI): no gcc, no CGO, no WebView2 — just Go 1.26+.
# Linux: sh build.sh  (runtime deps in the script header).
param([string]$Version = "0.0.0-dev")
$ErrorActionPreference = "Stop"
Set-Location $PSScriptRoot
New-Item -ItemType Directory -Force build | Out-Null

$env:CGO_ENABLED = "0"
go run ./tools/genicon build/icon.png
# No --manifest: Go's runtime embeds its own and the linker refuses two.
go run github.com/tc-hib/go-winres@v0.3.3 simply `
    --arch amd64 --icon build/icon.png --manifest none `
    --product-name TvTray --file-description "TvTray - Samsung TV control" `
    --file-version ($Version -replace '-.*', '') --product-version $Version
if ($LASTEXITCODE) { exit $LASTEXITCODE }

go build -trimpath -ldflags "-s -w -H windowsgui -X main.version=$Version" -o build/TvTray.exe .
if ($LASTEXITCODE) { exit $LASTEXITCODE }
Get-Item build/TvTray.exe | ForEach-Object { "{0}  {1:N1} MB" -f $_.FullName, ($_.Length / 1MB) }
