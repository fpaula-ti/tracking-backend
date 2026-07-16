# Cobertura modulo 14 (simulation): unit domain; integracao por camada >= 80%.
$ErrorActionPreference = "Stop"
Set-Location $PSScriptRoot\..
. (Join-Path $PSScriptRoot "_cover-common.ps1")

$mod = "github.com/FlavioVilaca/tracking/internal/simulation"
$t = [System.IO.Path]::GetTempPath()
$minPct = 80.0
$coverPkgs = "$mod/application,$mod/domain,$mod/handler,$mod/infrastructure"

Write-Host ""
Write-Host "=== Unit - application (informative; gate on consolidated) ===" -ForegroundColor Cyan
$p0 = Join-Path $t "m14-unit-app.out"
go test -count=1 ./internal/simulation/application "-coverprofile=$p0" "-coverpkg=$mod/application"
Write-CoverTotal "M14 unit application (informative)" $p0 | Out-Null

Write-Host ""
Write-Host "=== Unit - domain ===" -ForegroundColor Cyan
$p1 = Join-Path $t "m14-domain.out"
go test -count=1 ./internal/simulation/domain "-coverprofile=$p1" "-coverpkg=$mod/domain"
Assert-MinPackageCoverage "M14 unit domain" $p1 "$mod/domain/" $minPct | Out-Null

Write-Host ""
Write-Host "=== Unit - infrastructure (helpers without postgres) ===" -ForegroundColor Cyan
$pInfUnit = Join-Path $t "m14-inf-unit.out"
go test -count=1 ./internal/simulation/infrastructure "-coverprofile=$pInfUnit" "-coverpkg=$mod/infrastructure"
Write-CoverTotal "M14 unit infrastructure (informative)" $pInfUnit | Out-Null

Write-Host ""
Write-Host "=== Consolidado - internal/simulation/... (-tags=integration, WSL on Windows) ===" -ForegroundColor Green
$p2 = Join-Path $t "m14-all.out"
Invoke-IntegrationGoTest @(
    "test", "-count=1", "-tags=integration", "./internal/simulation/...",
    "-coverprofile=$p2", "-coverpkg=$coverPkgs"
)

Write-CoverTotal "M14 consolidated (informative)" $p2 | Out-Null
Assert-MinPackageCoverage "M14 application (consolidated)" $p2 "$mod/application/" $minPct | Out-Null
Assert-MinPackageCoverage "M14 handler" $p2 "$mod/handler/" $minPct | Out-Null
Assert-MinPackageCoverage "M14 infrastructure" $p2 "$mod/infrastructure/" $minPct | Out-Null

Write-Host ""
Write-Host "M14 coverage OK (domain, application, handler, infrastructure >= $minPct%)." -ForegroundColor Green
