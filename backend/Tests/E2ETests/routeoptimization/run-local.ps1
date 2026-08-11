param(
  [string]$DatabaseName = 'tracking_route_optimization_e2e'
)

$ErrorActionPreference = 'Stop'

function Assert-LastExitCode([string]$Step) {
  if ($LASTEXITCODE -ne 0) {
    throw "$Step failed with exit code $LASTEXITCODE."
  }
}
$backend = (Resolve-Path (Join-Path $PSScriptRoot '..\..\..')).Path
$repo = (Resolve-Path (Join-Path $backend '..')).Path
Set-Location $repo

docker compose up -d postgres osrm vroom
Assert-LastExitCode 'Starting PostgreSQL, OSRM and VROOM'
docker compose exec -T postgres pg_isready -U tracking -d postgres | Out-Null
Assert-LastExitCode 'Waiting for PostgreSQL'
docker compose exec -T postgres psql -U tracking -d postgres -v ON_ERROR_STOP=1 -c "DROP DATABASE IF EXISTS $DatabaseName WITH (FORCE)"
Assert-LastExitCode 'Dropping E2E database'
docker compose exec -T postgres psql -U tracking -d postgres -v ON_ERROR_STOP=1 -c "CREATE DATABASE $DatabaseName"
Assert-LastExitCode 'Creating E2E database'

Set-Location $backend
$env:DATABASE_URL = "postgres://tracking:tracking@localhost:5432/$($DatabaseName)?sslmode=disable"
$env:VROOM_BASE_URL = 'http://localhost:3001'
go run ./cmd/migrate up
Assert-LastExitCode 'Applying migration'
Get-Content -Raw (Join-Path $PSScriptRoot 'fixtures\route_optimization_seed.sql') | docker compose -f (Join-Path $repo 'docker-compose.yml') exec -T postgres psql -U tracking -d $DatabaseName -v ON_ERROR_STOP=1
Assert-LastExitCode 'Loading deterministic E2E seed'
go run ./Tests/E2ETests/routeoptimization
Assert-LastExitCode 'Running route optimization scenario'
