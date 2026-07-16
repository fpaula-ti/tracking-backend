# Smoke HTTP — Tenants (403 tenant em listagem; 200 platform). API :8080 + seed.
$ErrorActionPreference = 'Stop'
$BaseUrl = 'http://localhost:8080/api/v1'
. (Join-Path $PSScriptRoot 'smoke-http.ps1')

function Get-OfficeToken {
    param([string]$Email, [string]$Password)
    $r = Invoke-Api -Method POST -Path '/auth/office/login' -Body @{ email = $Email; password = $Password }
    if (-not $r.ok) { throw "Login falhou ($Email): $($r | ConvertTo-Json -Depth 6)" }
    return $r.body.data.access_token
}

Write-Output '== Smoke API — Tenants =='

Write-Output ''
Write-Output '1) GET /tenants como tenant_admin — esperado 403 (platform scope)'
$tokDev = Get-OfficeToken 'dev@tracking.local' 'DevPass123!'
$r403 = Invoke-Api -Method GET -Path '/tenants?per_page=1' -Token $tokDev
if ($r403.ok -or $r403.status -ne 403) { throw "Esperava 403 tenant em GET /tenants, obtido $($r403.status)" }
Write-Output 'OK 403'

Write-Output ''
Write-Output '2) GET /tenants como platform_admin — esperado 200'
$tokPlat = Get-OfficeToken 'platform@tracking.local' 'DevPass123!'
$r200 = Invoke-Api -Method GET -Path '/tenants?per_page=5' -Token $tokPlat
if (-not $r200.ok) { throw "List tenants falhou: $($r200 | ConvertTo-Json -Depth 6)" }
if ($null -eq $r200.body.data) { throw 'Resposta sem data' }
Write-Output 'OK listagem tenants'

Write-Output ''
Write-Output '== Smoke tenants concluido =='
