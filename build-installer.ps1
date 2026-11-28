# Builds the Windows installer: dist\JobTracker-Setup-<version>.exe
#   .\build-installer.ps1                   -> version 0.0.0-dev
#   .\build-installer.ps1 -Version v1.2.0
# Needs Inno Setup 6:  winget install JRSoftware.InnoSetup
param([string]$Version = 'v0.0.0-dev')

$ErrorActionPreference = 'Stop'
Set-Location $PSScriptRoot

# Find the Inno Setup compiler.
$iscc = (Get-Command ISCC.exe -ErrorAction SilentlyContinue).Source
if (-not $iscc) {
    $iscc = @(
        "${env:ProgramFiles(x86)}\Inno Setup 6\ISCC.exe",
        "$env:ProgramFiles\Inno Setup 6\ISCC.exe",
        "$env:LOCALAPPDATA\Programs\Inno Setup 6\ISCC.exe"
    ) | Where-Object { Test-Path $_ } | Select-Object -First 1
}
if (-not $iscc) {
    Write-Error "Inno Setup 6 not found. Install it with:  winget install JRSoftware.InnoSetup"
}

# v1.2.0-beta.1 -> AppVersion 1.2.0-beta.1, NumericVersion 1.2.0
$appVersion = $Version -replace '^v', ''
$numeric = ($appVersion -split '-')[0]
if ($numeric -notmatch '^\d+(\.\d+){0,3}$') { $numeric = '0.0.0' }

& "$PSScriptRoot\build.ps1" -Version $Version
if ($LASTEXITCODE) { exit $LASTEXITCODE }

go run ./tools/mkicon dist/JobTracker.ico
if ($LASTEXITCODE) { exit $LASTEXITCODE }

& $iscc /Q "/DAppVersion=$appVersion" "/DNumericVersion=$numeric" installer\JobTracker.iss
if ($LASTEXITCODE) { exit $LASTEXITCODE }

$setup = "dist\JobTracker-Setup-v$appVersion.exe"
$size = [math]::Round((Get-Item $setup).Length / 1MB, 1)
Write-Host "Built $setup ($size MB)"
