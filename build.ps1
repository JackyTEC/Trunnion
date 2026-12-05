# Rebuilds dist\Trunnion.exe (needs Go 1.22+, https://go.dev/dl) and dist\Trunnion.html.
# Run from the repo folder:  powershell -ExecutionPolicy Bypass -File build.ps1
$ErrorActionPreference = "Stop"
Set-Location $PSScriptRoot

$env:GOOS = "windows"; $env:GOARCH = "amd64"; $env:CGO_ENABLED = "0"
go build -trimpath -ldflags "-H windowsgui -s -w" -o dist\Trunnion.exe .
Write-Host "dist\Trunnion.exe built"

# single-file browser version: three.js from the CDN, icon inlined
$html = Get-Content app\index.html -Raw -Encoding UTF8
$cdn = '<script type="importmap">{"imports":{"three":"https://cdn.jsdelivr.net/npm/three@0.170.0/build/three.module.min.js","three/addons/":"https://cdn.jsdelivr.net/npm/three@0.170.0/examples/jsm/"}}</script>'
$html = [regex]::Replace($html, '(?s)<!--IMPORTMAP-->.*?<!--/IMPORTMAP-->', $cdn)
$icon = [Convert]::ToBase64String([IO.File]::ReadAllBytes("$PSScriptRoot\app\icon.png"))
$html = $html.Replace('<link rel="icon" href="icon.png">', "<link rel=""icon"" href=""data:image/png;base64,$icon"">")
[IO.File]::WriteAllText("$PSScriptRoot\dist\Trunnion.html", $html, (New-Object Text.UTF8Encoding $false))
Write-Host "dist\Trunnion.html built"
