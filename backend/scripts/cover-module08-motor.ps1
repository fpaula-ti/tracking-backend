# Cobertura nucleo B M08 (planejamento): planning + motor infra >= 80%.
$ErrorActionPreference = "Stop"
Set-Location $PSScriptRoot\..
. (Join-Path $PSScriptRoot "_cover-common.ps1")

$modPlanning = "github.com/FlavioVilaca/tracking/internal/route/domain/planning"
$modInfra = "github.com/FlavioVilaca/tracking/internal/route/infrastructure"
$t = [System.IO.Path]::GetTempPath()
$minPct = 80.0

Write-Host ""
Write-Host "=== Unit - domain/planning ===" -ForegroundColor Cyan
$p0 = Join-Path $t "m08-motor-planning.out"
go test -count=1 ./internal/route/domain/planning/... "-coverprofile=$p0" "-coverpkg=$modPlanning"
Assert-MinPackageCoverage "M08 motor planning" $p0 "$modPlanning/" $minPct | Out-Null

Write-Host ""
Write-Host "=== Unit - motor infrastructure (engine + OSRM table) ===" -ForegroundColor Cyan
$p1 = Join-Path $t "m08-motor-infra.out"
go test -count=1 ./internal/route/infrastructure/... `
  "-coverprofile=$p1" `
  "-coverpkg=$modInfra" `
  -run "TestRouteMotor|TestOSRMTable"
Write-CoverTotal "M08 motor infra (informative)" $p1 | Out-Null

function Assert-MinFileCoverage {
    param([string]$Label, [string]$CoverFile, [string]$FileSuffix, [double]$MinPct)
    $lines = go tool cover -func="$CoverFile" | Where-Object { $_ -match [regex]::Escape($FileSuffix) }
    if (-not $lines) { throw "No coverage lines for $FileSuffix" }
    foreach ($line in $lines) {
        if ($line -match '(\d+\.\d+)%$') {
            $pct = [double]$matches[1]
            $color = if ($pct -lt $MinPct) { "Red" } else { "Green" }
            Write-Host "$Label ($FileSuffix): $pct%" -ForegroundColor $color
            if ($pct -lt $MinPct) {
                throw "Coverage for $Label is $pct% (minimum $MinPct%)"
            }
            return
        }
    }
    throw "Could not parse coverage for $FileSuffix"
}

Assert-MinFileCoverage "route_motor_engine" $p1 "route_motor_engine.go" $minPct | Out-Null
Assert-MinFileCoverage "osrm_table" $p1 "osrm_table.go" $minPct | Out-Null

Write-Host ""
Write-Host "M08 motor coverage OK (planning + motor infra files >= $minPct%)." -ForegroundColor Green
