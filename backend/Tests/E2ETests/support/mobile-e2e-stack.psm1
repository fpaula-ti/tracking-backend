Set-StrictMode -Version Latest

function Get-FreeLocalPort {
    $listener = [System.Net.Sockets.TcpListener]::new([System.Net.IPAddress]::Loopback, 0)
    try {
        $listener.Start()
        return ([System.Net.IPEndPoint]$listener.LocalEndpoint).Port
    } finally {
        $listener.Stop()
    }
}

function Invoke-ComposePsql {
    param(
        [Parameter(Mandatory)] [string] $BackendRoot,
        [Parameter(Mandatory)] [string] $Database,
        [Parameter(Mandatory)] [string] $Sql,
        [string] $ConnectDatabase = 'postgres'
    )

    $compose = Join-Path $BackendRoot 'docker-compose.yml'
    $Sql | docker compose -f $compose exec -T postgres psql -v ON_ERROR_STOP=1 -U tracking -d $ConnectDatabase | Out-Host
    if ($LASTEXITCODE -ne 0) { throw "psql failed while preparing $Database." }
}

function Start-MobileE2EStack {
    [CmdletBinding()]
    param(
        [Parameter(Mandatory)] [string] $ArtifactsDir,
        [string] $Database = 'tracking_e2e'
    )

    $backendGoRoot = Split-Path -Parent (Split-Path -Parent (Split-Path -Parent $PSScriptRoot))
    $backendRoot = Split-Path -Parent $backendGoRoot
    $workspaceRoot = Split-Path -Parent $backendRoot
    $compose = Join-Path $backendRoot 'docker-compose.yml'
    $seed = Join-Path $backendRoot 'scripts\dev-seed.sql'
    $port = Get-FreeLocalPort
    $apiLog = Join-Path $ArtifactsDir 'api.out.log'
    $apiErrorLog = Join-Path $ArtifactsDir 'api.err.log'
    $apiExecutable = Join-Path $ArtifactsDir 'tracking-mobile-e2e-api.exe'

    if (-not (Test-Path -LiteralPath $seed)) { throw "E2E seed not found: $seed" }
    New-Item -ItemType Directory -Force -Path $ArtifactsDir | Out-Null

    docker compose -f $compose up -d postgres | Out-Host
    if ($LASTEXITCODE -ne 0) { throw 'Unable to start PostgreSQL for mobile E2E.' }

    Invoke-ComposePsql -BackendRoot $backendRoot -Database $Database -ConnectDatabase postgres -Sql "DROP DATABASE IF EXISTS $Database WITH (FORCE);`nCREATE DATABASE $Database;"

    $previousDatabaseURL = $env:DATABASE_URL
    $env:DATABASE_URL = "postgres://tracking:tracking@localhost:5432/${Database}?sslmode=disable"
    try {
        Push-Location $backendGoRoot
        try {
            go run ./cmd/migrate up | Out-Host
            if ($LASTEXITCODE -ne 0) { throw 'Mobile E2E migration failed.' }
            go build -o $apiExecutable ./cmd/api | Out-Host
            if ($LASTEXITCODE -ne 0) { throw 'Could not build cmd/api for mobile E2E.' }
        } finally {
            Pop-Location
        }

        Get-Content -LiteralPath $seed -Raw | docker compose -f $compose exec -T postgres psql -v ON_ERROR_STOP=1 -U tracking -d $Database | Out-Host
        if ($LASTEXITCODE -ne 0) { throw 'Mobile E2E seed failed.' }

        $oldPort = $env:PORT
        $oldEnv = $env:ENV
        $oldJWT = $env:JWT_SIGNING_KEYS_JSON
        try {
            $env:PORT = "$port"
            $env:ENV = 'development'
            $env:JWT_SIGNING_KEYS_JSON = '{"current":"dev-secret-change-in-prod","previous":""}'
            $api = Start-Process -FilePath $apiExecutable -PassThru -WindowStyle Hidden -RedirectStandardOutput $apiLog -RedirectStandardError $apiErrorLog
        } finally {
            $env:PORT = $oldPort
            $env:ENV = $oldEnv
            $env:JWT_SIGNING_KEYS_JSON = $oldJWT
        }
    } finally {
        $env:DATABASE_URL = $previousDatabaseURL
    }

    $health = "http://127.0.0.1:$port/health"
    $deadline = (Get-Date).AddSeconds(45)
    do {
        try { $ready = (Invoke-WebRequest -UseBasicParsing -TimeoutSec 2 $health).StatusCode -eq 200 } catch { $ready = $false }
        if (-not $ready) { Start-Sleep -Seconds 1 }
    } while (-not $ready -and (Get-Date) -lt $deadline)
    if (-not $ready) {
        Stop-Process -Id $api.Id -Force -ErrorAction SilentlyContinue
        throw "Mobile E2E API did not become healthy. See $ArtifactsDir"
    }

    [pscustomobject]@{
        Database = $Database
        Port = $port
        HealthUrl = $health
        EmulatorApiBaseUrl = "http://10.0.2.2:$port/api/v1"
        ApiProcess = $api
        ArtifactsDir = $ArtifactsDir
        WorkspaceRoot = $workspaceRoot
    }
}

function Stop-MobileE2EStack {
    param([Parameter(Mandatory)] $Stack)

    if ($Stack.ApiProcess -and -not $Stack.ApiProcess.HasExited) {
        Stop-Process -Id $Stack.ApiProcess.Id -Force -ErrorAction SilentlyContinue
    }
}

Export-ModuleMember -Function Start-MobileE2EStack, Stop-MobileE2EStack
