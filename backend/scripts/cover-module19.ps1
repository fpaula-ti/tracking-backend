# Cobertura modulo 19 (dashboard): unit domain; integracao por camada >= 80%.
$ErrorActionPreference = "Stop"
Set-Location $PSScriptRoot\..
. (Join-Path $PSScriptRoot "_cover-common.ps1")

$mod = "github.com/FlavioVilaca/tracking/internal/dashboard"
$t = [System.IO.Path]::GetTempPath()
$minPct = 80.0
$coverPkgs = "$mod/application,$mod/domain,$mod/handler,$mod/infrastructure"

Write-Host ""
Write-Host "=== Unit - application (informative; gate on consolidated) ===" -ForegroundColor Cyan
$p0 = Join-Path $t "m19-unit-app.out"
go test -count=1 ./internal/dashboard/application "-coverprofile=$p0" "-coverpkg=$mod/application"
Write-CoverTotal "M19 unit application (informative)" $p0 | Out-Null

Write-Host ""
Write-Host "=== Unit - domain ===" -ForegroundColor Cyan
$p1 = Join-Path $t "m19-domain.out"
go test -count=1 ./internal/dashboard/domain "-coverprofile=$p1" "-coverpkg=$mod/domain"
Assert-MinPackageCoverage "M19 unit domain" $p1 "$mod/domain/" $minPct | Out-Null

Write-Host ""
Write-Host "=== Unit - handler (informative) ===" -ForegroundColor Cyan
$pHUnit = Join-Path $t "m19-handler-unit.out"
go test -count=1 ./internal/dashboard/handler "-coverprofile=$pHUnit" "-coverpkg=$mod/handler"
Write-CoverTotal "M19 unit handler (informative)" $pHUnit | Out-Null

Write-Host ""
Write-Host "=== Consolidado - internal/dashboard/... (-tags=integration, WSL on Windows) ===" -ForegroundColor Green
$p2 = Join-Path $t "m19-all.out"
Invoke-IntegrationGoTest @(
    "test", "-count=1", "-tags=integration", "./internal/dashboard/...",
    "-coverprofile=$p2", "-coverpkg=$coverPkgs"
)

Write-CoverTotal "M19 consolidated (informative)" $p2 | Out-Null
Assert-MinPackageCoverage "M19 application (consolidated)" $p2 "$mod/application/" $minPct | Out-Null
Assert-MinPackageCoverage "M19 handler" $p2 "$mod/handler/" $minPct | Out-Null
Assert-MinPackageCoverage "M19 infrastructure" $p2 "$mod/infrastructure/" $minPct | Out-Null

Write-Host ""
Write-Host "M19 coverage OK (domain, application, handler, infrastructure >= $minPct%)." -ForegroundColor Green
