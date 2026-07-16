# Cobertura modulo 16 (dataimport): unit domain/application; integracao handler >= 80%.
$ErrorActionPreference = "Stop"
Set-Location $PSScriptRoot\..
. (Join-Path $PSScriptRoot "_cover-common.ps1")

$mod = "github.com/FlavioVilaca/tracking/internal/dataimport"
$t = [System.IO.Path]::GetTempPath()
$minPct = 80.0
$coverPkgs = "$mod/application,$mod/domain,$mod/handler,$mod/infrastructure"

Write-Host ""
Write-Host "=== Unit - application (informative; gate on consolidated) ===" -ForegroundColor Cyan
$p0 = Join-Path $t "m16-unit-app.out"
go test -count=1 ./internal/dataimport/application "-coverprofile=$p0" "-coverpkg=$mod/application"
Write-CoverTotal "M16 unit application (informative)" $p0 | Out-Null

Write-Host ""
Write-Host "=== Unit - domain ===" -ForegroundColor Cyan
$p1 = Join-Path $t "m16-domain.out"
go test -count=1 ./internal/dataimport/domain "-coverprofile=$p1" "-coverpkg=$mod/domain"
Write-CoverTotal "M16 unit domain (informative)" $p1 | Out-Null

Write-Host ""
Write-Host "=== Consolidado - internal/dataimport/... (-tags=integration, WSL on Windows) ===" -ForegroundColor Green
$p2 = Join-Path $t "m16-all.out"
Invoke-IntegrationGoTest @(
    "test", "-count=1", "-tags=integration", "./internal/dataimport/...",
    "-coverprofile=$p2", "-coverpkg=$coverPkgs"
)

Write-CoverTotal "M16 consolidated (informative)" $p2 | Out-Null
Assert-MinPackageCoverage "M16 application (consolidated)" $p2 "$mod/application/" $minPct | Out-Null
Assert-MinPackageCoverage "M16 handler" $p2 "$mod/handler/" $minPct | Out-Null
Assert-MinPackageCoverage "M16 infrastructure" $p2 "$mod/infrastructure/" $minPct | Out-Null

Write-Host ""
Write-Host "M16 coverage OK (application, handler, infrastructure >= $minPct%)." -ForegroundColor Green
