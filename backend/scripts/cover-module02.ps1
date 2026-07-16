# Cobertura modulo 02 (identity/auth): unit application; consolidado integracao >= 80%.
$ErrorActionPreference = "Stop"
Set-Location $PSScriptRoot\..
. (Join-Path $PSScriptRoot "_cover-common.ps1")

$mod = "github.com/FlavioVilaca/tracking/internal/identity"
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
Write-Host "=== Unit - application (no integration tag) ===" -ForegroundColor Cyan
$p0 = Join-Path $t "m02-unit-app.out"
go test -count=1 ./internal/identity/application "-coverprofile=$p0" "-coverpkg=$mod/application"
Write-CoverTotal "M02 unit application" $p0 | Out-Null

Write-Host ""
Write-Host "=== Unit - domain (no integration tag) ===" -ForegroundColor Cyan
$p1 = Join-Path $t "m02-domain-unit.out"
go test -count=1 ./internal/identity/domain "-coverprofile=$p1" "-coverpkg=$mod/domain"
Write-CoverTotal "M02 unit domain" $p1 | Out-Null

Write-Host ""
Write-Host "=== Consolidado - internal/identity/... (-tags=integration, WSL on Windows) ===" -ForegroundColor Green
$p2 = Join-Path $t "m02-all.out"
Invoke-IntegrationGoTest @(
    "test", "-count=1", "-tags=integration", "./internal/identity/...",
    "-coverprofile=$p2", "-coverpkg=$coverPkgs"
)
Assert-MinCoverage "M02 consolidated" $p2

Write-Host ""
Write-Host "M02 coverage OK (>= $minPct%)." -ForegroundColor Green
