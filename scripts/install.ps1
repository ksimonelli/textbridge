# Installs textbridge into %LOCALAPPDATA%\textbridge and adds it to the user PATH.
$ErrorActionPreference = "Stop"
$repo = if ($env:TEXTBRIDGE_REPO) { $env:TEXTBRIDGE_REPO } else { "ksimonelli/textbridge" }
$dir = Join-Path $env:LOCALAPPDATA "textbridge"
New-Item -ItemType Directory -Force -Path $dir | Out-Null
$exe = Join-Path $dir "textbridge.exe"
$root = Split-Path -Parent $PSScriptRoot

if ((Get-Command go -ErrorAction SilentlyContinue) -and (Test-Path (Join-Path $root "go.mod"))) {
    Write-Host "Building from source"
    Push-Location $root
    $env:CGO_ENABLED = "0"
    go build -trimpath -o $exe ./cmd/textbridge
    Pop-Location
} else {
    $url = "https://github.com/$repo/releases/latest/download/textbridge-windows-amd64.exe"
    Write-Host "Downloading $url"
    Invoke-WebRequest -Uri $url -OutFile $exe
}

$userPath = [Environment]::GetEnvironmentVariable("Path", "User")
if (-not ($userPath -split ";" | Where-Object { $_ -eq $dir })) {
    [Environment]::SetEnvironmentVariable("Path", "$userPath;$dir", "User")
    Write-Host "Added $dir to your PATH (open a new terminal to use it)."
}
Write-Host "Installed: $exe ($(& $exe version))"
