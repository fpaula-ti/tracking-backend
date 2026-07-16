# Corre todos os smoke HTTP da web admin / Inc. 1 (API real :8080).
# Pre-requisitos: .\scripts\dev-up.ps1 + API (.\scripts\dev-api.ps1 ou equivalente).
$ErrorActionPreference = 'Stop'
$Root = $PSScriptRoot
$scripts = @(
    'smoke-auth-api.ps1',
    'smoke-tenants-api.ps1',
    'smoke-users-api.ps1',
    'smoke-clients-api.ps1',
    'smoke-vehicles-api.ps1',
    'smoke-drivers-api.ps1',
    'smoke-routes-api.ps1',
    'smoke-passengers-api.ps1'
)
foreach ($s in $scripts) {
    Write-Host ">> $s" -ForegroundColor Cyan
    powershell -NoProfile -File (Join-Path $Root $s)
    if ($LASTEXITCODE -ne 0) { throw "Falhou: $s (exit $LASTEXITCODE)" }
}
Write-Host '== Todos os smoke HTTP web-admin OK ==' -ForegroundColor Green
