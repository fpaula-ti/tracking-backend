# Functional smoke: run fixed cover-module scripts and assert consolidated total is reported.
# Requires Docker (Testcontainers). Usage:
#   powershell -NoProfile -File .\backend\scripts\validate-cover-scripts-smoke.ps1
$ErrorActionPreference = "Stop"
$scriptsDir = $PSScriptRoot

$targets = @(
    @{ Script = "cover-module09.ps1"; Module = "M09" },
    @{ Script = "cover-module10.ps1"; Module = "M10" },
    @{ Script = "cover-module11.ps1"; Module = "M11" },
    @{ Script = "cover-module12.ps1"; Module = "M12" },
    @{ Script = "cover-module13.ps1"; Module = "M13" },
    @{ Script = "cover-module20.ps1"; Module = "M20" }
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

Write-Host "All cover-module scripts report consolidated total." -ForegroundColor Green
