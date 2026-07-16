# Runs telemetry-archiver against local DATABASE_URL and LocalStack S3.
$ErrorActionPreference = "Stop"
$repoRoot = Split-Path (Split-Path $PSScriptRoot -Parent) -Parent

if (-not $env:DATABASE_URL) {
    $env:DATABASE_URL = "postgres://tracking:tracking@localhost:5432/tracking?sslmode=disable"
}
if (-not $env:TRACKING_S3_BUCKET) {
    $env:TRACKING_S3_BUCKET = "tracking-dev-data"
}
if (-not $env:AWS_REGION) {
    $env:AWS_REGION = "us-east-1"
}
if (-not $env:AWS_ACCESS_KEY_ID) {
    $env:AWS_ACCESS_KEY_ID = "test"
}
if (-not $env:AWS_SECRET_ACCESS_KEY) {
    $env:AWS_SECRET_ACCESS_KEY = "test"
}
if (-not $env:AWS_ENDPOINT_URL) {
    $env:AWS_ENDPOINT_URL = "http://localhost:4566"
}
if (-not $env:JWT_SIGNING_KEYS_JSON) {
    $env:JWT_SIGNING_KEYS_JSON = '{"current":"dev-secret-change-in-prod","previous":""}'
}

Push-Location (Join-Path $repoRoot "backend")
try {
    go run ./cmd/telemetry-archiver @args
} finally {
    Pop-Location
}
