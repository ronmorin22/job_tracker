# Builds JobTracker.exe: a windowless desktop app (no console window).
#   .\build.ps1                    -> dist\JobTracker.exe (version "dev")
#   .\build.ps1 -Version v1.2.0    -> stamps the version into the exe
#   .\build.ps1 -Console           -> also shows its log in a console window
param(
    [string]$Version = 'dev',
    [switch]$Console
)

$ErrorActionPreference = 'Stop'
Set-Location $PSScriptRoot

$ldflags = "-s -w -X main.version=$Version"
if (-not $Console) { $ldflags += ' -H=windowsgui' }

New-Item -ItemType Directory -Force dist | Out-Null
$env:GOOS = 'windows'
$env:GOARCH = 'amd64'
go build -trimpath -ldflags $ldflags -o dist\JobTracker.exe .
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

$size = [math]::Round((Get-Item dist\JobTracker.exe).Length / 1MB, 1)
Write-Host "Built dist\JobTracker.exe $Version ($size MB)"
