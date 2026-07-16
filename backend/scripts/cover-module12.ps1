# Cobertura modulo 12 (cost): unit application + domain; integracao por camada >= 80%.
$ErrorActionPreference = "Stop"
Set-Location $PSScriptRoot\..
. (Join-Path $PSScriptRoot "_cover-common.ps1")

$mod = "github.com/FlavioVilaca/tracking/internal/cost"
$t = [System.IO.Path]::GetTempPath()
$minPct = 80.0
$coverPkgs = "$mod/application,$mod/domain,$mod/handler,$mod/infrastructure"

Write-Host ""
Write-Host "=== Unit - application ===" -ForegroundColor Cyan
$p0 = Join-Path $t "m12-unit-app.out"
go test -count=1 ./internal/cost/application "-coverprofile=$p0" "-coverpkg=$mod/application"
Assert-MinPackageCoverage "M12 unit application" $p0 "$mod/application/" $minPct | Out-Null

Write-Host ""
Write-Host "=== Unit - domain ===" -ForegroundColor Cyan
$p1 = Join-Path $t "m12-domain.out"
go test -count=1 ./internal/cost/domain "-coverprofile=$p1" "-coverpkg=$mod/domain"
Assert-MinPackageCoverage "M12 unit domain" $p1 "$mod/domain/" $minPct | Out-Null

Write-Host ""
Write-Host "=== Consolidado - internal/cost/... (-tags=integration, WSL on Windows) ===" -ForegroundColor Green
$p2 = Join-Path $t "m12-all.out"
Invoke-IntegrationGoTest @(
    "test", "-count=1", "-tags=integration", "./internal/cost/...",
    "-coverprofile=$p2", "-coverpkg=$coverPkgs"
)

Write-CoverTotal "M12 consolidated (informative)" $p2 | Out-Null
Assert-MinPackageCoverage "M12 handler" $p2 "$mod/handler/" $minPct | Out-Null
Assert-MinPackageCoverage "M12 infrastructure" $p2 "$mod/infrastructure/" $minPct | Out-Null

Write-Host ""
Write-Host "M12 coverage OK (application, domain, handler, infrastructure >= $minPct%)." -ForegroundColor Green
