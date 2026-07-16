# Cobertura Telemetry Archiver (Fase 3): >= 80% em todos os pacotes criados.
$ErrorActionPreference = "Stop"
Set-Location $PSScriptRoot\..
. (Join-Path $PSScriptRoot "_cover-common.ps1")

$minPct = 80.0
$t = [System.IO.Path]::GetTempPath()

$modApp = "github.com/FlavioVilaca/tracking/internal/telemetryarchive/application"
$modDomain = "github.com/FlavioVilaca/tracking/internal/telemetryarchive/domain"
$modInfra = "github.com/FlavioVilaca/tracking/internal/telemetryarchive/infrastructure"
$modS3 = "github.com/FlavioVilaca/tracking/internal/platform/storage/s3"
$modConfig = "github.com/FlavioVilaca/tracking/internal/platform/config"

Write-Host ""
Write-Host "=== Unit - telemetryarchive/application ===" -ForegroundColor Cyan
$pApp = Join-Path $t "archiver-app.out"
go test -count=1 ./internal/telemetryarchive/application "-coverprofile=$pApp" "-coverpkg=$modApp"
Assert-MinPackageCoverage "archiver application" $pApp "$modApp/" $minPct | Out-Null

Write-Host ""
Write-Host "=== Unit - telemetryarchive/domain ===" -ForegroundColor Cyan
$pDomain = Join-Path $t "archiver-domain.out"
go test -count=1 ./internal/telemetryarchive/domain "-coverprofile=$pDomain" "-coverpkg=$modDomain"
Assert-MinPackageCoverage "archiver domain" $pDomain "$modDomain/" $minPct | Out-Null

Write-Host ""
Write-Host "=== Unit - platform/storage/s3 ===" -ForegroundColor Cyan
$pS3 = Join-Path $t "archiver-s3.out"
go test -count=1 ./internal/platform/storage/s3 "-coverprofile=$pS3" "-coverpkg=$modS3"
Assert-MinPackageCoverage "platform s3" $pS3 "$modS3/" $minPct | Out-Null

Write-Host ""
Write-Host "=== Unit - platform/config (archiver) ===" -ForegroundColor Cyan
$pCfg = Join-Path $t "archiver-config.out"
go test -count=1 ./internal/platform/config -run "Archiver|LoadArchiver" "-coverprofile=$pCfg" "-coverpkg=$modConfig"
Assert-MinFileBlockCoverage "config LoadArchiver" $pCfg "archiver.go" $minPct | Out-Null

Write-Host ""
Write-Host "=== Integracao - telemetryarchive/infrastructure (-tags=integration) ===" -ForegroundColor Green
$pInfra = Join-Path $t "archiver-infra.out"
Invoke-IntegrationGoTest @(
    "test", "-count=1", "-tags=integration",
    "./internal/telemetryarchive/infrastructure/",
    "-coverprofile=$pInfra", "-coverpkg=$modInfra"
)
Assert-MinPackageCoverage "archiver infrastructure" $pInfra "$modInfra/" $minPct | Out-Null

Write-Host ""
Write-Host "Telemetry Archiver coverage OK (todos os pacotes >= $minPct%)." -ForegroundColor Green
