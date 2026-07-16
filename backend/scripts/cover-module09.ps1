# Cobertura modulo 09 (routeexecution): unit application + domain; integracao por camada >= 80%.
$ErrorActionPreference = "Stop"
Set-Location $PSScriptRoot\..
. (Join-Path $PSScriptRoot "_cover-common.ps1")

$mod = "github.com/FlavioVilaca/tracking/internal/routeexecution"
$t = [System.IO.Path]::GetTempPath()
$minPct = 80.0
$coverPkgs = "$mod/application,$mod/domain,$mod/handler,$mod/infrastructure"

Write-Host ""
Write-Host "=== Unit - application ===" -ForegroundColor Cyan
$p0 = Join-Path $t "m09-unit-app.out"
go test -count=1 ./internal/routeexecution/application "-coverprofile=$p0" "-coverpkg=$mod/application"
Assert-MinPackageCoverage "M09 unit application" $p0 "$mod/application/" $minPct | Out-Null

Write-Host ""
Write-Host "=== Unit - domain ===" -ForegroundColor Cyan
$p1 = Join-Path $t "m09-domain.out"
go test -count=1 ./internal/routeexecution/domain "-coverprofile=$p1" "-coverpkg=$mod/domain"
Assert-MinPackageCoverage "M09 unit domain" $p1 "$mod/domain/" $minPct | Out-Null

Write-Host ""
Write-Host "=== Consolidado - internal/routeexecution/... (-tags=integration, WSL on Windows) ===" -ForegroundColor Green
$p2 = Join-Path $t "m09-all.out"
Invoke-IntegrationGoTest @(
    "test", "-count=1", "-tags=integration", "./internal/routeexecution/...",
    "-coverprofile=$p2", "-coverpkg=$coverPkgs"
)

Write-CoverTotal "M09 consolidated (informative)" $p2 | Out-Null
Assert-MinPackageCoverage "M09 handler" $p2 "$mod/handler/" $minPct | Out-Null
Assert-MinPackageCoverage "M09 infrastructure" $p2 "$mod/infrastructure/" $minPct | Out-Null

Write-Host ""
Write-Host "M09 coverage OK (application, domain, handler, infrastructure >= $minPct%)." -ForegroundColor Green
