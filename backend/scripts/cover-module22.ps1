# Cobertura modulo 22 (ocorrencias): unit domain; consolidado integracao com gates >= 80%.
$ErrorActionPreference = "Stop"
Set-Location $PSScriptRoot\..
. (Join-Path $PSScriptRoot "_cover-common.ps1")

$mod = "github.com/FlavioVilaca/tracking/internal/occurrence"
$t = [System.IO.Path]::GetTempPath()
$minPct = 80.0
$coverPkgs = "$mod/application,$mod/domain,$mod/handler,$mod/infrastructure"

Write-Host ""
Write-Host "=== Unit - application (informative; gate on consolidated) ===" -ForegroundColor Cyan
$p0 = Join-Path $t "m22-unit-app.out"
go test -count=1 ./internal/occurrence/application "-coverprofile=$p0" "-coverpkg=$mod/application"
Write-CoverTotal "M22 unit application (informative)" $p0 | Out-Null

Write-Host ""
Write-Host "=== Unit - domain ===" -ForegroundColor Cyan
$p1 = Join-Path $t "m22-domain.out"
go test -count=1 ./internal/occurrence/domain "-coverprofile=$p1" "-coverpkg=$mod/domain"
Assert-MinPackageCoverage "M22 unit domain" $p1 "$mod/domain/" $minPct | Out-Null

Write-Host ""
Write-Host "=== Unit - handler (HTTP without postgres) ===" -ForegroundColor Cyan
$pHandlerUnit = Join-Path $t "m22-handler-unit.out"
go test -count=1 ./internal/occurrence/handler "-coverprofile=$pHandlerUnit" "-coverpkg=$mod/handler"
Write-CoverTotal "M22 unit handler (informative)" $pHandlerUnit | Out-Null

Write-Host ""
Write-Host "=== Consolidado - internal/occurrence/... (-tags=integration, WSL on Windows) ===" -ForegroundColor Green
$p2 = Join-Path $t "m22-all.out"
Invoke-IntegrationGoTest @(
    "test", "-count=1", "-tags=integration", "./internal/occurrence/...",
    "-coverprofile=$p2", "-coverpkg=$coverPkgs"
)

Write-CoverTotal "M22 consolidated (informative)" $p2 | Out-Null
Assert-MinPackageCoverage "M22 application (consolidated)" $p2 "$mod/application/" $minPct | Out-Null
Assert-MinPackageCoverage "M22 handler" $p2 "$mod/handler/" $minPct | Out-Null
Assert-MinPackageCoverage "M22 infrastructure" $p2 "$mod/infrastructure/" $minPct | Out-Null

Write-Host ""
Write-Host "M22 coverage OK (domain, application, handler, infrastructure >= $minPct%)." -ForegroundColor Green
