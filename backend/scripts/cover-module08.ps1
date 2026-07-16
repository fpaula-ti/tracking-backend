# Cobertura modulo 08 (routes): unit application + domain; integracao por camada >= 80%.
$ErrorActionPreference = "Stop"
Set-Location $PSScriptRoot\..
. (Join-Path $PSScriptRoot "_cover-common.ps1")

$mod = "github.com/FlavioVilaca/tracking/internal/route"
$t = [System.IO.Path]::GetTempPath()
$minPct = 80.0
$coverPkgs = "$mod/application,$mod/domain,$mod/handler,$mod/infrastructure"

Write-Host ""
Write-Host "=== Unit - application ===" -ForegroundColor Cyan
$p0 = Join-Path $t "m08-unit-app.out"
go test -count=1 ./internal/route/application "-coverprofile=$p0" "-coverpkg=$mod/application"
Assert-MinPackageCoverage "M08 unit application" $p0 "$mod/application/" $minPct | Out-Null

Write-Host ""
Write-Host "=== Unit - domain ===" -ForegroundColor Cyan
$p1 = Join-Path $t "m08-domain.out"
go test -count=1 ./internal/route/domain "-coverprofile=$p1" "-coverpkg=$mod/domain"
Assert-MinPackageCoverage "M08 unit domain" $p1 "$mod/domain/" $minPct | Out-Null

Write-Host ""
Write-Host "=== Consolidado - internal/route/... (-tags=integration, WSL on Windows) ===" -ForegroundColor Green
$p2 = Join-Path $t "m08-all.out"
Invoke-IntegrationGoTest @(
    "test", "-count=1", "-tags=integration", "./internal/route/...",
    "-coverprofile=$p2", "-coverpkg=$coverPkgs"
)

Write-CoverTotal "M08 consolidated (informative)" $p2 | Out-Null
Assert-MinPackageCoverage "M08 handler" $p2 "$mod/handler/" $minPct | Out-Null

Write-Host ""
Write-Host "=== Integration - CRUD infrastructure (per file) ===" -ForegroundColor Cyan
$infraCrudFiles = @(
    "repository.go",
    "route_generation_store.go",
    "contract_motor_reader.go",
    "route_motor_reader.go",
    "route_execution_reader.go"
)
foreach ($f in $infraCrudFiles) {
    Assert-MinFileBlockCoverage "M08 infra" $p2 $f $minPct | Out-Null
}

Write-Host ""
Write-Host "M08 coverage OK (application, domain, handler, CRUD infrastructure >= $minPct%)." -ForegroundColor Green
Write-Host "Motor/routing infra: also run cover-module08-motor.ps1 and cover-module08-geometry.ps1." -ForegroundColor DarkGray
