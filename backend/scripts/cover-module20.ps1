# Cobertura modulo 20 (auditoria): unit domain + application; consolidado integracao com gates >= 80%.
$ErrorActionPreference = "Stop"
Set-Location $PSScriptRoot\..
. (Join-Path $PSScriptRoot "_cover-common.ps1")

$mod = "github.com/FlavioVilaca/tracking/internal/audit"
$t = [System.IO.Path]::GetTempPath()
$minPct = 80.0
$coverPkgs = "$mod/application,$mod/domain,$mod/handler,$mod/infrastructure"

Write-Host ""
Write-Host "=== Unit - application (informative; gate on consolidated) ===" -ForegroundColor Cyan
$p0 = Join-Path $t "audit-unit-app.out"
go test -count=1 ./internal/audit/application "-coverprofile=$p0" "-coverpkg=$mod/application"
Write-CoverTotal "M20 unit application (informative)" $p0 | Out-Null

Write-Host ""
Write-Host "=== Unit - domain ===" -ForegroundColor Cyan
$p1 = Join-Path $t "audit-domain.out"
go test -count=1 ./internal/audit/domain "-coverprofile=$p1" "-coverpkg=$mod/domain"
Write-CoverTotal "M20 unit domain (informative)" $p1 | Out-Null

Write-Host ""
Write-Host "=== Unit - handler (HTTP without postgres) ===" -ForegroundColor Cyan
$pHandlerUnit = Join-Path $t "audit-handler-unit.out"
go test -count=1 ./internal/audit/handler "-coverprofile=$pHandlerUnit" "-coverpkg=$mod/handler"
Write-CoverTotal "M20 unit handler (informative)" $pHandlerUnit | Out-Null

Write-Host ""
Write-Host "=== Consolidado - internal/audit/... (-tags=integration, WSL on Windows) ===" -ForegroundColor Green
$p2 = Join-Path $t "audit-all.out"
Invoke-IntegrationGoTest @(
    "test", "-count=1", "-tags=integration", "./internal/audit/...",
    "-coverprofile=$p2", "-coverpkg=$coverPkgs"
)

Write-CoverTotal "M20 consolidated (informative)" $p2 | Out-Null
Assert-MinPackageCoverage "M20 application (consolidated)" $p2 "$mod/application/" $minPct | Out-Null
Assert-MinPackageCoverage "M20 handler" $p2 "$mod/handler/" $minPct | Out-Null
Assert-MinPackageCoverage "M20 infrastructure" $p2 "$mod/infrastructure/" $minPct | Out-Null

Write-Host ""
Write-Host "M20 coverage OK (application, handler, infrastructure >= $minPct%)." -ForegroundColor Green
