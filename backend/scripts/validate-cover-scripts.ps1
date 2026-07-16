# Static validation for cover-module*.ps1 (no Docker required).
# Usage: powershell -NoProfile -File .\backend\scripts\validate-cover-scripts.ps1
$ErrorActionPreference = "Stop"
$scriptsDir = $PSScriptRoot

# 1) Dot-source _cover-common.ps1 without error
. (Join-Path $scriptsDir "_cover-common.ps1")
if (-not (Get-Command Write-CoverTotal -ErrorAction SilentlyContinue)) {
    throw "_cover-common.ps1: Write-CoverTotal not defined"
}

# 2) Anti-pattern: go tool cover -func=$pN without quotes
$coverScripts = Get-ChildItem -Path $scriptsDir -Filter "cover-module*.ps1" -File
$badPattern = 'go tool cover -func=\$p\d+(\s|\|)'
$violations = @()
foreach ($file in $coverScripts) {
    $content = Get-Content -LiteralPath $file.FullName -Raw
    if ($content -match $badPattern) {
        $violations += $file.Name
    }
}
if ($violations.Count -gt 0) {
    throw "Unquoted -func=`$pN in: $($violations -join ', ')"
}

# 3) Refactored scripts must use Write-CoverTotal
$requiredHelper = @(
    "cover-module01.ps1",
    "cover-module02.ps1",
    "cover-module03.ps1",
    "cover-module05.ps1",
    "cover-module06.ps1",
    "cover-module07.ps1",
    "cover-module08.ps1",
    "cover-module08-geometry.ps1",
    "cover-module08-motor.ps1",
    "cover-module09.ps1",
    "cover-module10.ps1",
    "cover-module11.ps1",
    "cover-module12.ps1",
    "cover-module13.ps1",
    "cover-module14.ps1",
    "cover-module15.ps1",
    "cover-module19.ps1",
    "cover-module20.ps1"
)
foreach ($name in $requiredHelper) {
    $path = Join-Path $scriptsDir $name
    if (-not (Test-Path $path)) { throw "Missing $name" }
    $content = Get-Content -LiteralPath $path -Raw
    if ($content -notmatch "Write-CoverTotal") {
        throw "$name must call Write-CoverTotal"
    }
    if ($content -notmatch '_cover-common\.ps1') {
        throw "$name must dot-source _cover-common.ps1"
    }
}

Write-Host "validate-cover-scripts: OK" -ForegroundColor Green
