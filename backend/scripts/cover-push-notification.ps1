# Cobertura push FCM (platform/notification + adapters relacionados).
# Metas: >= 80% unit (sem -tags=integration), >= 60% integracao (-tags=integration).
$ErrorActionPreference = "Stop"
Set-Location $PSScriptRoot\..

$unitPkgs = @(
    "github.com/FlavioVilaca/tracking/internal/platform/notification/..."
)
$integrationPkgs = @(
    "./internal/platform/notification/infrastructure"
)
$integrationCoverPkg = "github.com/FlavioVilaca/tracking/internal/platform/notification/infrastructure"

$t = [System.IO.Path]::GetTempPath()

Write-Host ""
Write-Host "=== Unit - platform/notification (meta >= 80%) ===" -ForegroundColor Cyan
$pUnit = Join-Path $t "push-unit.out"
go test -count=1 ./internal/platform/notification/... "-coverprofile=$pUnit" "-coverpkg=github.com/FlavioVilaca/tracking/internal/platform/notification/..."
if ($LASTEXITCODE -ne 0) { throw "unit tests failed" }
$unitLine = go tool cover "-func=$pUnit" | Select-String "total:"
Write-Host $unitLine
if ($unitLine -notmatch "(\d+\.\d+)%") { throw "could not parse unit coverage" }
$unitPct = [double]$Matches[1]
if ($unitPct -lt 80) { throw "unit coverage $unitPct% below 80% target" }

Write-Host ""
Write-Host "=== Integracao - platform/notification/infrastructure (meta >= 60%) ===" -ForegroundColor Cyan
$pInt = Join-Path $t "push-integration.out"
go test -count=1 -tags=integration `
    ./internal/platform/notification/infrastructure `
    "-coverprofile=$pInt" "-coverpkg=$integrationCoverPkg"
if ($LASTEXITCODE -ne 0) { throw "integration tests failed" }
$intLine = go tool cover "-func=$pInt" | Select-String "total:"
Write-Host $intLine
if ($intLine -notmatch "(\d+\.\d+)%") { throw "could not parse integration coverage" }
$intPct = [double]$Matches[1]
if ($intPct -lt 60) { throw "integration coverage $intPct% below 60% target" }

Write-Host ""
Write-Host "OK: unit $unitPct% (>= 80%), integration $intPct% (>= 60%)" -ForegroundColor Green
