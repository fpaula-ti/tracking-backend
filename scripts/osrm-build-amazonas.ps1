# Builds the local-only OSRM MLD dataset used by route E2E tests and development.
# It is intentionally manual: do not invoke it from CI/CD.
[CmdletBinding()]
param()

$ErrorActionPreference = 'Stop'
if ($env:CI -eq 'true') { throw 'OSRM preprocessing is local-only and must not run in CI/CD.' }
if (-not (Get-Command docker -ErrorAction SilentlyContinue)) { throw 'Docker Desktop is required.' }

$repoRoot = Split-Path -Parent $PSScriptRoot
$dataDir = Join-Path $repoRoot 'infra\osrm\data'
$pbf = Join-Path $dataDir 'norte-latest.osm.pbf'
$datasetMarker = Join-Path $dataDir 'amazonas.osrm.properties'
if (-not (Test-Path $pbf)) { throw "Missing source map: $pbf" }
if (Test-Path $datasetMarker) {
    Write-Host "OSRM dataset already exists: $datasetMarker" -ForegroundColor Yellow
    exit 0
}

$mount = "$dataDir`:/data"
$image = 'ghcr.io/project-osrm/osrm-backend:latest'
Write-Host 'Generating the local MLD dataset (this may take several minutes and requires about 4 GB RAM)...' -ForegroundColor Cyan
docker run --rm -t -v $mount $image osrm-extract -p /opt/car.lua /data/norte-latest.osm.pbf -o /data/amazonas.osrm
if ($LASTEXITCODE -ne 0) { throw 'osrm-extract failed.' }
docker run --rm -t -v $mount $image osrm-partition /data/amazonas.osrm
if ($LASTEXITCODE -ne 0) { throw 'osrm-partition failed.' }
docker run --rm -t -v $mount $image osrm-customize /data/amazonas.osrm
if ($LASTEXITCODE -ne 0) { throw 'osrm-customize failed.' }
if (-not (Test-Path $datasetMarker)) { throw 'OSRM preprocessing completed without amazonas.osrm.properties.' }
Write-Host "OSRM dataset ready: $datasetMarker" -ForegroundColor Green
