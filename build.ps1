# Builds JobTracker.exe: a windowless desktop app (no console window).
#   .\build.ps1            -> dist\JobTracker.exe
#   .\build.ps1 -Console   -> dist\JobTracker.exe that also shows its log in a console
param([switch]$Console)

$ErrorActionPreference = 'Stop'
Set-Location $PSScriptRoot

$ldflags = '-s -w'
if (-not $Console) { $ldflags += ' -H=windowsgui' }

New-Item -ItemType Directory -Force dist | Out-Null
go build -trimpath -ldflags $ldflags -o dist\JobTracker.exe .
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

$size = [math]::Round((Get-Item dist\JobTracker.exe).Length / 1MB, 1)
Write-Host "Built dist\JobTracker.exe ($size MB)"
