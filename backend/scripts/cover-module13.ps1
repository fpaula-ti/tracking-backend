# Cobertura modulo 13 (financial): unit application + domain; integracao por camada >= 80%.
$ErrorActionPreference = "Stop"
Set-Location $PSScriptRoot\..
. (Join-Path $PSScriptRoot "_cover-common.ps1")

$mod = "github.com/FlavioVilaca/tracking/internal/financial"
$t = [System.IO.Path]::GetTempPath()
$minPct = 80.0
$coverPkgs = "$mod/application,$mod/domain,$mod/handler,$mod/infrastructure,$mod/infrastructure/postgres"

Write-Host ""
Write-Host "=== Unit - application (informative; gate on consolidated) ===" -ForegroundColor Cyan
$p0 = Join-Path $t "m13-unit-app.out"
go test -count=1 ./internal/financial/application "-coverprofile=$p0" "-coverpkg=$mod/application"
Write-CoverTotal "M13 unit application (informative)" $p0 | Out-Null

Write-Host ""
Write-Host "=== Unit - domain ===" -ForegroundColor Cyan
$p1 = Join-Path $t "m13-domain.out"
go test -count=1 ./internal/financial/domain "-coverprofile=$p1" "-coverpkg=$mod/domain"
Assert-MinPackageCoverage "M13 unit domain" $p1 "$mod/domain/" $minPct | Out-Null

Write-Host ""
Write-Host "=== Consolidado - internal/financial/... (-tags=integration, WSL on Windows) ===" -ForegroundColor Green
$p2 = Join-Path $t "m13-all.out"
Invoke-IntegrationGoTest @(
    "test", "-count=1", "-tags=integration", "./internal/financial/...",
    "-coverprofile=$p2", "-coverpkg=$coverPkgs"
)

Write-CoverTotal "M13 consolidated (informative)" $p2 | Out-Null
Assert-MinPackageCoverage "M13 application (consolidated)" $p2 "$mod/application/" $minPct | Out-Null
Assert-MinPackageCoverage "M13 handler" $p2 "$mod/handler/" $minPct | Out-Null
Assert-MinPackageCoverage "M13 infrastructure" $p2 "$mod/infrastructure/" $minPct | Out-Null

Write-Host ""
Write-Host "M13 coverage OK (application, domain, handler, infrastructure >= $minPct%)." -ForegroundColor Green
