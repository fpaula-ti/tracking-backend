# Runs all backend integration tests (`//go:build integration`).
# Windows: go test runs inside WSL (Linux) with Docker unix socket.
# Linux/macOS/CI: native go test in this shell.
# See docs/TODO/dev-lessons.md §08 / §21.
$ErrorActionPreference = "Stop"
Set-Location (Join-Path $PSScriptRoot "..")

. (Join-Path $PSScriptRoot "_wsl-integration.ps1")

Write-Host "[run-integration-tests] go test -tags=integration ./..." -ForegroundColor Cyan
$exit = Invoke-WslIntegrationGoTest -GoTestArgs @("test", "-tags=integration", "-count=1", "./...")
exit $exit
