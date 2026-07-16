$ErrorActionPreference = "Stop"

$BaseUrl = "http://localhost:8080/api/v1"
. (Join-Path $PSScriptRoot "smoke-http.ps1")

Write-Output '== Smoke API - Rotas (Atividade 14) =='
Write-Output ('BaseUrl: ' + $BaseUrl)
Write-Output ''
Write-Output '1) Erro esperado: 401 sem token (GET /routes)'
Invoke-Api -Method GET -Path "/routes?limit=1" | ConvertTo-Json -Depth 5 | Write-Output

Write-Output ''
Write-Output '2) Login (dev@tracking.local)'
$login = Invoke-Api -Method POST -Path "/auth/office/login" -Body @{
    email    = "dev@tracking.local"
    password = "DevPass123!"
}
if (-not $login.ok) {
    throw "Login falhou: $($login | ConvertTo-Json -Depth 10)"
}

$Token = $login.body.data.access_token
Write-Output ("Token OK (prefixo): " + $Token.Substring(0, [Math]::Min(24, $Token.Length)) + "...")
Write-Output ''
Write-Output '3) List routes (GET /routes)'
$routes = Invoke-Api -Method GET -Path "/routes?per_page=20" -Token $Token
if (-not $routes.ok) { throw "List routes falhou: $($routes | ConvertTo-Json -Depth 10)" }
# Backend: { "data": [ ... ], "meta": { ... } } — não há data.items.
($routes.body.data | Select-Object -First 3) | ConvertTo-Json -Depth 10 | Write-Output

Write-Output ''
Write-Output '4) Obter IDs seed (clients / vehicles / drivers)'
$clients = Invoke-Api -Method GET -Path "/clients?per_page=5" -Token $Token
$vehicles = Invoke-Api -Method GET -Path "/vehicles?per_page=5" -Token $Token
$drivers = Invoke-Api -Method GET -Path "/drivers?per_page=5" -Token $Token

if (-not $clients.ok) { throw "List clients falhou: $($clients | ConvertTo-Json -Depth 10)" }
if (-not $vehicles.ok) { throw "List vehicles falhou: $($vehicles | ConvertTo-Json -Depth 10)" }
if (-not $drivers.ok) { throw "List drivers falhou: $($drivers | ConvertTo-Json -Depth 10)" }

# Clients/vehicles: pagination.Result => { "data": [ ... ], "pagination": { ... } }
# Drivers: { "data": [ ... ], "meta": { ... } }
$clientId = $clients.body.data[0].id
$vehicleId = $vehicles.body.data[0].id
$driverId = $drivers.body.data[0].id
if (-not $clientId -or -not $vehicleId -or -not $driverId) {
    throw "Seed incompleto: precisa de pelo menos 1 client, 1 vehicle e 1 driver no tenant de dev."
}

Write-Output ('client_id=' + $clientId)
Write-Output ('vehicle_id=' + $vehicleId)
Write-Output ('driver_id=' + $driverId)
Write-Output ''
Write-Output '5) Create route (POST /routes) - caminho feliz'
$code = "RT-" + ([Guid]::NewGuid().ToString("N").Substring(0, 6))
$created = Invoke-Api -Method POST -Path "/routes" -Token $Token -Body @{
    name             = "Rota Teste API"
    code             = $code
    client_id        = $clientId
    driver_id        = $driverId
    vehicle_id       = $vehicleId
    capacity         = 20
    arrival_deadline = "08:30"
}
if (-not $created.ok) { throw "Create route falhou: $($created | ConvertTo-Json -Depth 10)" }

$routeId = $created.body.data.id
Write-Output ('route_id=' + $routeId + ' code=' + $code)
Write-Output ''
Write-Output '6) Get route (GET /routes/{id}) - caminho feliz'
(Invoke-Api -Method GET -Path "/routes/$routeId" -Token $Token).body.data |
    Select-Object id, name, code, status, operational_status | ConvertTo-Json -Depth 10 | Write-Output

Write-Output ''
Write-Output '7) Update route (PUT /routes/{id}) - caminho feliz'
(Invoke-Api -Method PUT -Path "/routes/$routeId" -Token $Token -Body @{
        name             = "Rota Teste API (edit)"
        code             = $code
        client_id        = $clientId
        driver_id        = $driverId
        vehicle_id       = $vehicleId
        capacity         = 21
        arrival_deadline = "08:45"
    }).body.data |
    Select-Object id, name, capacity, arrival_deadline | ConvertTo-Json -Depth 10 | Write-Output

Write-Output ''
Write-Output '8) Patch route (PATCH /routes/{id}) - caminho feliz'
(Invoke-Api -Method PATCH -Path "/routes/$routeId" -Token $Token -Body @{ name = "Rota Teste API (patch)" }).body.data |
    Select-Object id, name | ConvertTo-Json -Depth 10 | Write-Output

Write-Output ''
Write-Output '9) Erro esperado: create sem code (POST /routes) - 400/422'
Invoke-Api -Method POST -Path "/routes" -Token $Token -Body @{
    name             = "Sem code"
    client_id        = $clientId
    driver_id        = $driverId
    vehicle_id       = $vehicleId
    capacity         = 10
    arrival_deadline = "08:30"
} | ConvertTo-Json -Depth 10 | Write-Output

Write-Output ''
Write-Output '10) Erro esperado: GET rota inexistente - 404'
Invoke-Api -Method GET -Path ("/routes/" + [Guid]::NewGuid().ToString()) -Token $Token |
    ConvertTo-Json -Depth 10 | Write-Output

Write-Output ''
Write-Output '11) Archive route (POST /routes/{id}/archive) - caminho feliz'
(Invoke-Api -Method POST -Path "/routes/$routeId/archive" -Token $Token -Body @{}).body.data |
    Select-Object id, status | ConvertTo-Json -Depth 10 | Write-Output

Write-Output ''
Write-Output '12) Actions (calculate/publish/approve) em rota existente (se houver)'
$seed = $routes.body.data | Where-Object { $_.status -eq "draft" -or $_.status -eq "published" } | Select-Object -First 1
if (-not $seed) {
    Write-Output 'Nenhuma rota seed encontrada para tentar acoes (calculate/publish/approve).'
    exit 0
}

$seedId = $seed.id
Write-Output ('seed_route_id=' + $seedId + ' status=' + $seed.status)
Write-Output ''
Write-Output '12a) Calculate geometry (POST /routes/{id}/calculate-geometry)'
Invoke-Api -Method POST -Path "/routes/$seedId/calculate-geometry" -Token $Token -Body @{} |
    ConvertTo-Json -Depth 10 | Write-Output

Write-Output ''
Write-Output '12b) Publish (POST /routes/{id}/publish)'
Invoke-Api -Method POST -Path "/routes/$seedId/publish" -Token $Token -Body @{} |
    ConvertTo-Json -Depth 10 | Write-Output

Write-Output ''
Write-Output '12c) Approve duration override (POST /routes/{id}/approve-duration-override)'
Invoke-Api -Method POST -Path "/routes/$seedId/approve-duration-override" -Token $Token -Body @{} |
    ConvertTo-Json -Depth 10 | Write-Output

Write-Output ''
Write-Output 'OK.'
