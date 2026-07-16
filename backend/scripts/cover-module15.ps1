# Cobertura modulo 15 (recommendation): unit domain; integracao por camada >= 80%.
$ErrorActionPreference = "Stop"
Set-Location $PSScriptRoot\..
. (Join-Path $PSScriptRoot "_cover-common.ps1")

$mod = "github.com/FlavioVilaca/tracking/internal/recommendation"
$t = [System.IO.Path]::GetTempPath()
$minPct = 80.0
$coverPkgs = "$mod/application,$mod/domain,$mod/handler,$mod/infrastructure"

Write-Host ""
Write-Host "=== Unit - application (informative; gate on consolidated) ===" -ForegroundColor Cyan
$p0 = Join-Path $t "m15-unit-app.out"
go test -count=1 ./internal/recommendation/application "-coverprofile=$p0" "-coverpkg=$mod/application"
Write-CoverTotal "M15 unit application (informative)" $p0 | Out-Null

Write-Host ""
Write-Host "=== Unit - domain ===" -ForegroundColor Cyan
$p1 = Join-Path $t "m15-domain.out"
go test -count=1 ./internal/recommendation/domain "-coverprofile=$p1" "-coverpkg=$mod/domain"
Assert-MinPackageCoverage "M15 unit domain" $p1 "$mod/domain/" $minPct | Out-Null

Write-Host ""
Write-Host "=== Unit - infrastructure (helpers without postgres) ===" -ForegroundColor Cyan
$pInfUnit = Join-Path $t "m15-inf-unit.out"
go test -count=1 ./internal/recommendation/infrastructure "-coverprofile=$pInfUnit" "-coverpkg=$mod/infrastructure"
Write-CoverTotal "M15 unit infrastructure (informative)" $pInfUnit | Out-Null

Write-Host ""
Write-Host "=== Consolidado - internal/recommendation/... (-tags=integration, WSL on Windows) ===" -ForegroundColor Green
$p2 = Join-Path $t "m15-all.out"
Invoke-IntegrationGoTest @(
    "test", "-count=1", "-tags=integration", "./internal/recommendation/...",
    "-coverprofile=$p2", "-coverpkg=$coverPkgs"
)

Write-CoverTotal "M15 consolidated (informative)" $p2 | Out-Null
Assert-MinPackageCoverage "M15 application (consolidated)" $p2 "$mod/application/" $minPct | Out-Null
Assert-MinPackageCoverage "M15 handler" $p2 "$mod/handler/" $minPct | Out-Null
Assert-MinPackageCoverage "M15 infrastructure" $p2 "$mod/infrastructure/" $minPct | Out-Null

Write-Host ""
Write-Host "M15 coverage OK (domain, application, handler, infrastructure >= $minPct%)." -ForegroundColor Green
