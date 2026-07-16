$ErrorActionPreference = "Stop"

$BaseUrl = "http://localhost:8080/api/v1"
. (Join-Path $PSScriptRoot "smoke-http.ps1")

# Valores por defeito do `scripts/dev-seed.sql` (rota `ROTA-SMOKE-PAX`). O script tenta
# descobrir IDs reais pela API se a listagem devolver dados.
$DefaultSmokeRouteId = "cccccccc-cccc-cccc-cccc-ccccccccccc1"
$DefaultSmokePickupId = "cccccccc-cccc-cccc-cccc-ccccccccccc2"
$DefaultSmokeClientId = "bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbc1"

$logPath = Join-Path $PSScriptRoot "smoke-passengers-api-last-run.log"

function Write-Log {
    param([string]$Message)
    $line = ('[' + (Get-Date).ToString("o") + '] ' + $Message)
    Write-Output $line
    Add-Content -Path $logPath -Value $line -Encoding utf8
}

Set-Content -Path $logPath -Value "" -Encoding utf8
Write-Log '== Smoke API - Passageiros (Atividade 15) =='
Write-Log ('BaseUrl: ' + $BaseUrl)
Write-Log ''

Write-Log '1) Erro esperado: 401 sem token (GET /passengers)'
$r401 = Invoke-Api -Method GET -Path "/passengers?page=1&per_page=5"
Write-Log ($r401 | ConvertTo-Json -Depth 6)

Write-Log ''
Write-Log '2) Erro esperado: 401 sem token (GET /routes/{id}/pickup-points)'
$r401b = Invoke-Api -Method GET -Path ("/routes/" + $DefaultSmokeRouteId + "/pickup-points")
Write-Log ($r401b | ConvertTo-Json -Depth 6)

Write-Log ''
Write-Log '3) Login office (dev@tracking.local)'
$login = Invoke-Api -Method POST -Path "/auth/office/login" -Body @{
    email    = "dev@tracking.local"
    password = "DevPass123!"
}
if (-not $login.ok) {
    throw "Login falhou: $($login | ConvertTo-Json -Depth 10)"
}

$Token = $login.body.data.access_token
Write-Log ('Token OK (prefixo): ' + $Token.Substring(0, [Math]::Min(24, $Token.Length)) + '...')

Write-Log ''
Write-Log '4) Resolver rota smoke (código ROTA-SMOKE-PAX) e pickup'
$SmokeRouteId = $DefaultSmokeRouteId
$SmokePickupId = $DefaultSmokePickupId
$SmokeClientId = $DefaultSmokeClientId

$routesList = Invoke-Api -Method GET -Path "/routes?per_page=100" -Token $Token
if (-not $routesList.ok) {
    Write-Log ('AVISO: GET /routes falhou status=' + $routesList.status)
}
if ($routesList.ok -and $null -ne $routesList.body.data -and @($routesList.body.data).Count -gt 0) {
    $hit = @($routesList.body.data | Where-Object { $_.code -eq 'ROTA-SMOKE-PAX' }) | Select-Object -First 1
    if ($hit) {
        $SmokeRouteId = $hit.id
        $SmokeClientId = $hit.client_id
        Write-Log ('Rota encontrada via API: id=' + $SmokeRouteId + ' client_id=' + $SmokeClientId)
    }
    else {
        Write-Log 'Rota ROTA-SMOKE-PAX não encontrada na listagem — uso de IDs por defeito do seed.'
    }
}
else {
    Write-Log 'Listagem de rotas indisponível — uso de IDs por defeito do seed.'
}

function Try-ListPickups([string]$RouteId, [string]$Tok) {
    return Invoke-Api -Method GET -Path ("/routes/" + $RouteId + "/pickup-points") -Token $Tok
}

$pickups = Try-ListPickups -RouteId $SmokeRouteId -Tok $Token
$hasPickups = ($pickups.ok -and $pickups.body.data -and @($pickups.body.data).Count -gt 0)
if (-not $hasPickups -and $routesList.ok -and $null -ne $routesList.body.data -and @($routesList.body.data).Count -gt 0) {
    foreach ($cand in @($routesList.body.data)) {
        $tryPick = Try-ListPickups -RouteId $cand.id -Tok $Token
        if ($tryPick.ok -and $tryPick.body.data -and @($tryPick.body.data).Count -gt 0) {
            $SmokeRouteId = $cand.id
            $SmokeClientId = $cand.client_id
            $pickups = $tryPick
            Write-Log ('Rota com pickup: id=' + $SmokeRouteId + ' code=' + $cand.code)
            break
        }
    }
}
if (-not $pickups.ok) {
    throw ("List pickups falhou (verifique permissão route.read e se a rota existe): " + ($pickups | ConvertTo-Json -Depth 10))
}
if (-not $pickups.body.data -or @($pickups.body.data).Count -eq 0) {
    throw "Nenhum ponto de coleta em nenhuma rota do tenant. Rode `scripts/dev-seed.sql` (bloco rota smoke + pickup) ou crie pickups."
}
$SmokePickupId = $pickups.body.data[0].id
Write-Log ('Pickup usado: id=' + $SmokePickupId)
Write-Log ($pickups.body.data | ConvertTo-Json -Depth 8)

Write-Log ''
Write-Log '4b) Garantir pickup ativo (execucao anterior: PATCH passageiro inactive pode cascatear para o ponto)'
$actPick = Invoke-Api -Method PATCH -Path ("/routes/" + $SmokeRouteId + "/pickup-points/" + $SmokePickupId) -Token $Token -Body @{ status = "active" }
if (-not $actPick.ok) {
    throw ("PATCH pickup active falhou: " + ($actPick | ConvertTo-Json -Depth 8))
}
Write-Log 'pickup status=active OK'

Write-Log ''
Write-Log '5) POST /passengers — cliente inconsistente (CLIENT_MISMATCH esperado 422)'
$badClient = Invoke-Api -Method POST -Path "/passengers" -Token $Token -Body @{
    name                    = "Smoke Client Mismatch"
    client_id               = "00000000-0000-0000-0000-000000000099"
    pickup_point_id         = $SmokePickupId
    residential_street      = "Rua A"
    residential_city        = "Manaus"
    residential_state       = "AM"
}
if ($badClient.ok) { throw "Esperava erro ao criar passageiro com client_id errado" }
if ($badClient.status -ne 422) { throw ("Esperava HTTP 422, obtido " + $badClient.status) }
$badCode = $badClient.body.error.code
if ($badCode -ne "CLIENT_MISMATCH") {
    throw ("Esperava error.code CLIENT_MISMATCH, obtido: " + ($badClient.body | ConvertTo-Json -Depth 6 -Compress))
}
Write-Log ('status=422 code=CLIENT_MISMATCH message=' + $badClient.body.error.message)

Write-Log ''
Write-Log '6) Criar passageiro (happy path)'
$passName = "Smoke Pax " + ([Guid]::NewGuid().ToString("N").Substring(0, 8))
$created = Invoke-Api -Method POST -Path "/passengers" -Token $Token -Body @{
    name                    = $passName
    client_id               = $SmokeClientId
    pickup_point_id         = $SmokePickupId
    residential_street      = "Rua Smoke 100"
    residential_city        = "Manaus"
    residential_state       = "AM"
}
if (-not $created.ok) { throw "Create passenger falhou: $($created | ConvertTo-Json -Depth 10)" }
$passengerId = $created.body.data.passenger.id
Write-Log ('passenger_id=' + $passengerId)

Write-Log ''
Write-Log '7) GET passageiro'
$got = Invoke-Api -Method GET -Path ("/passengers/" + $passengerId) -Token $Token
if (-not $got.ok) { throw "Get passenger falhou" }
Write-Log ($got.body.data.name)

Write-Log ''
Write-Log '8) PUT passageiro'
$upd = Invoke-Api -Method PUT -Path ("/passengers/" + $passengerId) -Token $Token -Body @{
    name = ($passName + " (atualizado)")
}
if (-not $upd.ok) { throw "Update falhou" }

Write-Log ''
Write-Log '9) PATCH status inactive'
$st = Invoke-Api -Method PATCH -Path ("/passengers/" + $passengerId) -Token $Token -Body @{ status = "inactive" }
if (-not $st.ok) { throw "Patch status falhou" }

Write-Log ''
Write-Log '10) POST regenerate-activation'
$reg = Invoke-Api -Method POST -Path ("/passengers/" + $passengerId + "/regenerate-activation") -Token $Token -Body @{}
if (-not $reg.ok) { throw "Regenerate falhou" }
Write-Log ('activation_code length=' + $reg.body.data.activation_code.Length)

Write-Log ''
Write-Log '11) POST novo pickup (lat/lng perto do seed — pode falhar PICKUP_TOO_CLOSE; regista resultado)'
$newPickup = Invoke-Api -Method POST -Path ("/routes/" + $SmokeRouteId + "/pickup-points") -Token $Token -Body @{
    reference_name      = "Ponto extra smoke"
    address_description   = "Teste API"
    lat                   = -3.1172
    lng                   = -60.0195
}
Write-Log ($newPickup | ConvertTo-Json -Depth 8)
if (-not $newPickup.ok -and $newPickup.status -eq 422) {
    $pCode = $newPickup.body.error.code
    if ($pCode -ne "PICKUP_TOO_CLOSE") {
        throw ("Esperava PICKUP_TOO_CLOSE em 422 ao duplicar coordenadas, obtido: " + ($newPickup.body | ConvertTo-Json -Compress))
    }
    Write-Log "confirmado: 422 PICKUP_TOO_CLOSE"
}
elseif ($newPickup.ok) {
    Write-Log "novo pickup criado (coordenadas distantes o suficiente)"
}

Write-Log ''
Write-Log '11a) POST /pickup-points/geocode (requer GOOGLE_MAPS_API_KEY)'
$geocode = Invoke-Api -Method POST -Path "/pickup-points/geocode" -Token $Token -Body @{
    address = "Rua Ramos Ferreira, 100, Centro"
    city    = "Manaus"
    state   = "AM"
}
Write-Log ($geocode | ConvertTo-Json -Depth 8)
if (-not $geocode.ok) {
    if ($geocode.status -eq 503) {
        Write-Log 'AVISO: geocode indisponível — configure GOOGLE_MAPS_API_KEY'
    }
    else {
        throw ("Geocode falhou status=" + $geocode.status)
    }
}

Write-Log ''
Write-Log '11b) POST /pickup-points/snap (Manaus — requer OSRM_BASE_URL acessível)'
$snap = Invoke-Api -Method POST -Path "/pickup-points/snap" -Token $Token -Body @{
    lat      = -3.118
    lng      = -60.021
    route_id = $SmokeRouteId
}
Write-Log ($snap | ConvertTo-Json -Depth 8)
if (-not $snap.ok) {
    if ($snap.status -eq 503) {
        Write-Log 'AVISO: snap indisponível (OSRM) — verifique OSRM_BASE_URL'
    }
    else {
        throw ("Snap falhou status=" + $snap.status)
    }
}
else {
    Write-Log ('snap OK lat=' + $snap.body.data.lat + ' distance_m=' + $snap.body.data.distance_m)
}

Write-Log ''
Write-Log '12) GET passageiro UUID aleatório — esperado 404'
$randId = [Guid]::NewGuid().ToString()
$n404 = Invoke-Api -Method GET -Path ("/passengers/" + $randId) -Token $Token
if ($n404.ok -or $n404.status -ne 404) { throw "Esperava 404 em passageiro inexistente" }

Write-Log ''
Write-Log '== Smoke passageiros concluído (ver log). =='
