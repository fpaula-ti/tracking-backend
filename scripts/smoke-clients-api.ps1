# Smoke HTTP — Clientes (GET lista finance; POST sem client.manage = 403).
$ErrorActionPreference = 'Stop'
$BaseUrl = 'http://localhost:8080/api/v1'
. (Join-Path $PSScriptRoot 'smoke-http.ps1')

function Get-OfficeToken {
    param([string]$Email, [string]$Password)
    $r = Invoke-Api -Method POST -Path '/auth/office/login' -Body @{ email = $Email; password = $Password }
    if (-not $r.ok) { throw "Login falhou ($Email): $($r | ConvertTo-Json -Depth 6)" }
    return $r.body.data.access_token
}

Write-Output '== Smoke API — Clientes =='

$tokCarlos = Get-OfficeToken 'carlos@tracking.local' 'DevPass123!'

Write-Output ''
Write-Output '1) GET /clients como finance — esperado 200 (client.read)'
$list = Invoke-Api -Method GET -Path '/clients?per_page=10' -Token $tokCarlos
if (-not $list.ok) { throw "GET /clients falhou: $($list | ConvertTo-Json -Depth 6)" }
Write-Output 'OK listagem clients'

Write-Output ''
Write-Output '2) POST /clients como finance (sem client.manage) — esperado 403'
$create = Invoke-Api -Method POST -Path '/clients' -Token $tokCarlos -Body @{
    name       = 'Fabrica X'
    legal_name = 'Fabrica X LTDA'
    document   = '11222333000181'
}
if ($create.ok -or $create.status -ne 403) {
    throw "Esperava 403 POST /clients para finance, obtido $($create.status)"
}
$errCode = $create.body.error.code
if ($errCode -ne 'FORBIDDEN') {
    throw "Esperava error.code FORBIDDEN, obtido $errCode"
}
Write-Output 'OK 403 criar cliente negado'

Write-Output ''
Write-Output '== Smoke clients concluido =='
