# Cobertura nucleo A M08 (geometria): calculate_geometry + routing engines >= 80%.
$ErrorActionPreference = "Stop"
Set-Location $PSScriptRoot\..
. (Join-Path $PSScriptRoot "_cover-common.ps1")

$modApp = "github.com/FlavioVilaca/tracking/internal/route/application"
$modDomain = "github.com/FlavioVilaca/tracking/internal/route/domain"
$modInfra = "github.com/FlavioVilaca/tracking/internal/route/infrastructure"
$t = [System.IO.Path]::GetTempPath()
$minPct = 80.0

Write-Host ""
Write-Host "=== Unit - application (calculate_geometry + helpers) ===" -ForegroundColor Cyan
$p0 = Join-Path $t "m08-geo-app.out"
go test -count=1 ./internal/route/application "-coverprofile=$p0" "-coverpkg=$modApp" `
  -run "TestCalculateGeometry|TestAssignPassengers|TestGenerateRoutes"
Write-CoverTotal "M08 geometry application (informative)" $p0 | Out-Null

Write-Host ""
Write-Host "=== Unit - domain haversine ===" -ForegroundColor Cyan
$p1 = Join-Path $t "m08-geo-domain.out"
go test -count=1 ./internal/route/domain "-coverprofile=$p1" "-coverpkg=$modDomain" -run "TestHaversine"
Write-CoverTotal "M08 geometry domain (informative)" $p1 | Out-Null

Write-Host ""
Write-Host "=== Unit - routing infrastructure ===" -ForegroundColor Cyan
$p2 = Join-Path $t "m08-geo-infra.out"
go test -count=1 ./internal/route/infrastructure/... `
  "-coverprofile=$p2" `
  "-coverpkg=$modInfra" `
  -run "TestFallback|TestHaversineRouting|TestOSRMRouting|TestRoutingContract"
Write-CoverTotal "M08 geometry infra (informative)" $p2 | Out-Null

function Assert-MinFileCoverage {
    param([string]$Label, [string]$CoverFile, [string]$FileSuffix, [double]$MinPct)
    $lines = go tool cover -func="$CoverFile" | Where-Object { $_ -match [regex]::Escape($FileSuffix) }
    foreach ($line in $lines) {
        if ($line -match '(\d+\.\d+)%$') {
            $pct = [double]$matches[1]
            $color = if ($pct -lt $MinPct) { "Red" } else { "Green" }
            Write-Host "$Label ($FileSuffix): $pct%" -ForegroundColor $color
            if ($pct -lt $MinPct) { throw "Coverage for $Label is $pct% (minimum $MinPct%)" }
            return
        }
    }
    throw "Could not parse coverage for $FileSuffix"
}

Assert-MinFileCoverage "routing_fallback" $p2 "routing_fallback.go" $minPct | Out-Null
Assert-MinFileCoverage "routing_haversine" $p2 "routing_haversine.go" $minPct | Out-Null
Assert-MinFileCoverage "routing_osrm" $p2 "routing_osrm.go" $minPct | Out-Null
Assert-MinFileCoverage "haversine" $p1 "haversine.go" $minPct | Out-Null
Assert-MinFileCoverage "calculate_geometry" $p0 "calculate_geometry.go" $minPct | Out-Null

Write-Host ""
Write-Host "M08 geometry coverage OK." -ForegroundColor Green
