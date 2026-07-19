# Cobertura modulo 03 (carriers): unit domain + application; consolidado integracao >= 80%.
$ErrorActionPreference = "Stop"
Set-Location $PSScriptRoot\..
. (Join-Path $PSScriptRoot "_cover-common.ps1")

$mod = "github.com/FlavioVilaca/tracking/internal/carrier"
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
$p0 = Join-Path $t "m03-unit-app.out"
go test -count=1 ./internal/carrier/application "-coverprofile=$p0" "-coverpkg=$mod/application"
Write-CoverTotal "M03 unit application" $p0 | Out-Null

Write-Host ""
Write-Host "=== Unit - domain ===" -ForegroundColor Cyan
$p1 = Join-Path $t "m03-domain.out"
go test -count=1 ./internal/carrier/domain "-coverprofile=$p1" "-coverpkg=$mod/domain"
Write-CoverTotal "M03 unit domain" $p1 | Out-Null

Write-Host ""
Write-Host "=== Consolidado - internal/carrier/... (-tags=integration, WSL on Windows) ===" -ForegroundColor Green
$p2 = Join-Path $t "m03-all.out"
Invoke-IntegrationGoTest @(
    "test", "-count=1", "-tags=integration", "./internal/carrier/...",
    "-coverprofile=$p2", "-coverpkg=$coverPkgs"
)
Assert-MinCoverage "M03 consolidated" $p2

Write-Host ""
Write-Host "M03 coverage OK (>= $minPct%)." -ForegroundColor Green
