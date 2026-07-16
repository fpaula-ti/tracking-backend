# Smoke HTTP — Auth (401, login invalido, login OK). Requer API em :8080.
$ErrorActionPreference = 'Stop'
$BaseUrl = 'http://localhost:8080/api/v1'
. (Join-Path $PSScriptRoot 'smoke-http.ps1')

Write-Output '== Smoke API — Auth =='
Write-Output ''

Write-Output '1) GET /tenants sem token — esperado 401'
$t401 = Invoke-Api -Method GET -Path '/tenants?per_page=1'
if ($t401.ok -or $t401.status -ne 401) { throw "Esperava 401 sem token, obtido $($t401.status)" }
if ($t401.body.error.code -ne 'UNAUTHORIZED') { throw "Esperava error.code UNAUTHORIZED" }
Write-Output 'OK 401 UNAUTHORIZED'

Write-Output ''
Write-Output '2) POST /auth/office/login credenciais invalidas — esperado 401'
$bad = Invoke-Api -Method POST -Path '/auth/office/login' -Body @{
    email    = 'dev@tracking.local'
    password = 'WrongPassword!!!'
}
if ($bad.ok -or $bad.status -ne 401) { throw "Esperava 401 login invalido, obtido $($bad.status)" }
Write-Output 'OK login invalido'

Write-Output ''
Write-Output '3) POST /auth/office/login dev@ — esperado 200 + access_token'
$ok = Invoke-Api -Method POST -Path '/auth/office/login' -Body @{
    email    = 'dev@tracking.local'
    password = 'DevPass123!'
}
if (-not $ok.ok) { throw "Login dev falhou: $($ok | ConvertTo-Json -Depth 6)" }
if (-not $ok.body.data.access_token) { throw 'Sem access_token no body' }
Write-Output 'OK login dev'

Write-Output ''
Write-Output '== Smoke auth concluido =='
