# Cobertura modulo 11 (telemetry): unit application + integracao por camada >= 80%.
$ErrorActionPreference = "Stop"
Set-Location $PSScriptRoot\..
. (Join-Path $PSScriptRoot "_cover-common.ps1")

$mod = "github.com/FlavioVilaca/tracking/internal/telemetry"
$t = [System.IO.Path]::GetTempPath()
$minPct = 80.0
$coverPkgs = "$mod/application,$mod/domain,$mod/handler,$mod/infrastructure"

Write-Host ""
Write-Host "=== Unit - application ===" -ForegroundColor Cyan
$p0 = Join-Path $t "m11-unit-app.out"
go test -count=1 ./internal/telemetry/application "-coverprofile=$p0" "-coverpkg=$mod/application"
Assert-MinPackageCoverage "M11 unit application" $p0 "$mod/application/" $minPct | Out-Null

Write-Host ""
Write-Host "=== Unit - domain (types only; gate informativo) ===" -ForegroundColor DarkCyan
$p1 = Join-Path $t "m11-domain.out"
go test -count=1 ./internal/telemetry/domain "-coverprofile=$p1" "-coverpkg=$mod/domain"
Write-CoverTotal "M11 unit domain (N/A gate - ports and errors_test only)" $p1 | Out-Null

Write-Host ""
Write-Host "=== Consolidado - internal/telemetry/... (-tags=integration, WSL on Windows) ===" -ForegroundColor Green
$p2 = Join-Path $t "m11-all.out"
Invoke-IntegrationGoTest @(
    "test", "-count=1", "-tags=integration", "./internal/telemetry/...",
    "-coverprofile=$p2", "-coverpkg=$coverPkgs"
)

Write-CoverTotal "M11 consolidated (informative)" $p2 | Out-Null
Assert-MinPackageCoverage "M11 handler" $p2 "$mod/handler/" $minPct | Out-Null
Assert-MinPackageCoverage "M11 infrastructure" $p2 "$mod/infrastructure/" $minPct | Out-Null

Write-Host ""
Write-Host "M11 coverage OK (application, handler, infrastructure >= $minPct%)." -ForegroundColor Green
