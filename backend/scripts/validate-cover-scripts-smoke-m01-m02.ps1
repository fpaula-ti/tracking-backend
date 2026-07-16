# Smoke test for cover-module01 and cover-module02 only (foundation modules).
# Requires Docker (Testcontainers). Usage:
#   powershell -NoProfile -File .\backend\scripts\validate-cover-scripts-smoke-m01-m02.ps1
$ErrorActionPreference = "Stop"
$scriptsDir = $PSScriptRoot

$targets = @(
    @{ Script = "cover-module01.ps1"; Module = "M01" },
    @{ Script = "cover-module02.ps1"; Module = "M02" }
)

$consolidatedPattern = '(?i)consolidated total:\s+[0-9]+(\.[0-9]+)?%'
$openProfilePattern = 'cover:\s+open\s+\$p'
$results = @()

foreach ($t in $targets) {
    $scriptPath = Join-Path $scriptsDir $t.Script
    Write-Host ""
    Write-Host "=== Smoke: $($t.Script) ===" -ForegroundColor Cyan
    $output = & powershell -NoProfile -File $scriptPath 2>&1 | Out-String
    $exit = $LASTEXITCODE
    $ok = $true
    $reason = ""

    if ($exit -ne 0) {
        $ok = $false
        $reason = "exit code $exit"
    }
    if ($output -match $openProfilePattern) {
        $ok = $false
        $reason = "cover: open `$p* error"
    }
    if ($output -notmatch $consolidatedPattern) {
        $ok = $false
        if ($reason) { $reason += "; " }
        $reason += "missing consolidated total line"
    }

    if ($output -match '(?i)(M\d+\s+consolidated total:\s+[0-9]+(\.[0-9]+)?%)') {
        $pctLine = $matches[1]
        Write-Host $pctLine -ForegroundColor $(if ($ok) { "Green" } else { "Red" })
    }

    if (-not $ok) {
        Write-Host "FAIL $($t.Script): $reason" -ForegroundColor Red
        if ($output.Length -gt 0) {
            Write-Host ($output -split "`n" | Select-Object -Last 15 | Out-String)
        }
    } else {
        Write-Host "PASS $($t.Script)" -ForegroundColor Green
    }

    $results += [pscustomobject]@{
        Module = $t.Module
        Script = $t.Script
        OK     = $ok
        Reason = $reason
    }
}

Write-Host ""
$passed = ($results | Where-Object { $_.OK }).Count
$total = $results.Count
Write-Host "Summary: $passed/$total scripts passed" -ForegroundColor $(if ($passed -eq $total) { "Green" } else { "Red" })

if ($passed -ne $total) {
    $results | Where-Object { -not $_.OK } | Format-Table -AutoSize | Out-String | Write-Host
    exit 1
}

Write-Host "M01/M02 cover-module scripts report consolidated total." -ForegroundColor Green
