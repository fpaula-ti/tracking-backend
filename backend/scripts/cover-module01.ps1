# Cobertura modulo 01 (tenants): unit domain + application; consolidado integracao >= 80%.
$ErrorActionPreference = "Stop"
Set-Location $PSScriptRoot\..
. (Join-Path $PSScriptRoot "_cover-common.ps1")

$mod = "github.com/FlavioVilaca/tracking/internal/tenant"
$t = [System.IO.Path]::GetTempPath()
$minPct = 80.0
$coverPkgs = "$mod/application,$mod/domain,$mod/handler,$mod/infrastructure"

function Assert-MinCoverage([string]$label, [string]$coverFile) {
    $pct = Write-CoverTotal $label $coverFile $minPct
    if ($pct -lt $minPct) {
        throw "Coverage for $label is $pct% (minimum $minPct%)"
    }
}

Write-Host ""
Write-Host "=== Unit - application ===" -ForegroundColor Cyan
$p0 = Join-Path $t "m01-unit-app.out"
go test -count=1 ./internal/tenant/application "-coverprofile=$p0" "-coverpkg=$mod/application"
Write-CoverTotal "M01 unit application" $p0 | Out-Null

Write-Host ""
Write-Host "=== Unit - domain ===" -ForegroundColor Cyan
$p1 = Join-Path $t "m01-domain.out"
go test -count=1 ./internal/tenant/domain "-coverprofile=$p1" "-coverpkg=$mod/domain"
Write-CoverTotal "M01 unit domain" $p1 | Out-Null

Write-Host ""
Write-Host "=== Consolidado - internal/tenant/... (-tags=integration, WSL on Windows) ===" -ForegroundColor Green
$p2 = Join-Path $t "m01-all.out"
Invoke-IntegrationGoTest @(
    "test", "-count=1", "-tags=integration", "./internal/tenant/...",
    "-coverprofile=$p2", "-coverpkg=$coverPkgs"
)
Assert-MinCoverage "M01 consolidated" $p2

Write-Host ""
Write-Host "M01 coverage OK (>= $minPct%)." -ForegroundColor Green
