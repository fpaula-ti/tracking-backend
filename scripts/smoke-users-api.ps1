# Smoke HTTP — Office users (GET lista; POST sem user.create = 403). API :8080 + seed.
$ErrorActionPreference = 'Stop'
$BaseUrl = 'http://localhost:8080/api/v1'
. (Join-Path $PSScriptRoot 'smoke-http.ps1')

function Get-OfficeToken {
    param([string]$Email, [string]$Password)
    $r = Invoke-Api -Method POST -Path '/auth/office/login' -Body @{ email = $Email; password = $Password }
    if (-not $r.ok) { throw "Login falhou ($Email): $($r | ConvertTo-Json -Depth 6)" }
    return $r.body.data.access_token
}

Write-Output '== Smoke API — Utilizadores escritorio =='

$tokDev = Get-OfficeToken 'dev@tracking.local' 'DevPass123!'

Write-Output ''
Write-Output '1) GET /users como tenant_admin — esperado 200 (user.read)'
$list = Invoke-Api -Method GET -Path '/users?page=1&per_page=10' -Token $tokDev
if (-not $list.ok) { throw "GET /users falhou: $($list | ConvertTo-Json -Depth 6)" }
Write-Output 'OK listagem users'

Write-Output ''
Write-Output '2) POST /users como finance (sem user.create) — esperado 403'
$tokCarlos = Get-OfficeToken 'carlos@tracking.local' 'DevPass123!'
$newUser = Invoke-Api -Method POST -Path '/users' -Token $tokCarlos -Body @{
    name     = 'Should Fail'
    email    = 'shouldfail@local.invalid'
    password = 'DevPass123!'
}
if ($newUser.ok -or $newUser.status -ne 403) {
    throw "Esperava 403 ao criar user sem permissao, obtido $($newUser.status) $($newUser.body | ConvertTo-Json -Compress)"
}
Write-Output 'OK 403 criar user negado para finance'

Write-Output ''
Write-Output '== Smoke users concluido =='
