# Smoke HTTP — Veiculos (GET lista; POST sem vehicle.create = 403).
$ErrorActionPreference = 'Stop'
$BaseUrl = 'http://localhost:8080/api/v1'
. (Join-Path $PSScriptRoot 'smoke-http.ps1')

function Get-OfficeToken {
    param([string]$Email, [string]$Password)
    $r = Invoke-Api -Method POST -Path '/auth/office/login' -Body @{ email = $Email; password = $Password }
    if (-not $r.ok) { throw "Login falhou ($Email): $($r | ConvertTo-Json -Depth 6)" }
    return $r.body.data.access_token
}

Write-Output '== Smoke API — Veiculos =='

$tokCarlos = Get-OfficeToken 'carlos@tracking.local' 'DevPass123!'

Write-Output ''
Write-Output '1) GET /vehicles como finance — esperado 200 (vehicle.read)'
$list = Invoke-Api -Method GET -Path '/vehicles?per_page=10' -Token $tokCarlos
if (-not $list.ok) { throw "GET /vehicles falhou: $($list | ConvertTo-Json -Depth 6)" }
Write-Output 'OK listagem veiculos'

Write-Output ''
Write-Output '2) POST /vehicles como finance (sem vehicle.create) — esperado 403'
$create = Invoke-Api -Method POST -Path '/vehicles' -Token $tokCarlos -Body @{
    license_plate       = 'SMK9999'
    passenger_capacity  = 20
}
if ($create.ok -or $create.status -ne 403) {
    throw "Esperava 403 POST /vehicles para finance, obtido $($create.status)"
}
Write-Output 'OK 403 criar veiculo negado'

Write-Output ''
Write-Output '== Smoke vehicles concluido =='
