# Smoke HTTP — Motoristas (GET renata; POST operations sem driver.create = 403).
$ErrorActionPreference = 'Stop'
$BaseUrl = 'http://localhost:8080/api/v1'
. (Join-Path $PSScriptRoot 'smoke-http.ps1')

function Get-OfficeToken {
    param([string]$Email, [string]$Password)
    $r = Invoke-Api -Method POST -Path '/auth/office/login' -Body @{ email = $Email; password = $Password }
    if (-not $r.ok) { throw "Login falhou ($Email): $($r | ConvertTo-Json -Depth 6)" }
    return $r.body.data.access_token
}

Write-Output '== Smoke API — Motoristas =='

$tokRenata = Get-OfficeToken 'renata@tracking.local' 'DevPass123!'

Write-Output ''
Write-Output '1) GET /drivers como route_manager — esperado 200 (driver.read)'
$list = Invoke-Api -Method GET -Path '/drivers?per_page=10' -Token $tokRenata
if (-not $list.ok) { throw "GET /drivers falhou: $($list | ConvertTo-Json -Depth 6)" }
Write-Output 'OK listagem drivers'

Write-Output ''
Write-Output '2) POST /drivers como operations (sem driver.create) — esperado 403'
$tokMarcos = Get-OfficeToken 'marcos@tracking.local' 'DevPass123!'
$create = Invoke-Api -Method POST -Path '/drivers' -Token $tokMarcos -Body @{
    name     = 'Motorista Smoke'
    document = 'SMKDRV001'
}
if ($create.ok -or $create.status -ne 403) {
    throw "Esperava 403 POST /drivers para operations, obtido $($create.status)"
}
Write-Output 'OK 403 criar motorista negado'

Write-Output ''
Write-Output '== Smoke drivers concluido =='
