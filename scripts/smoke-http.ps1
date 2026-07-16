# HTTP helper para smoke (PowerShell 5.1). Dot-source depois de definir $BaseUrl no script chamador:
#   $BaseUrl = 'http://localhost:8080/api/v1'
#   . (Join-Path $PSScriptRoot 'smoke-http.ps1')
# Expoe Invoke-Api com corpo JSON parseado em sucesso e em erros 4xx/5xx.

Add-Type -AssemblyName System.Net.Http

function Invoke-Api {
    param(
        [Parameter(Mandatory = $true)][ValidateSet('GET', 'POST', 'PUT', 'PATCH', 'DELETE')][string]$Method,
        [Parameter(Mandatory = $true)][string]$Path,
        [Parameter(Mandatory = $false)]$Body,
        [Parameter(Mandatory = $false)][string]$Token
    )

    if (-not $BaseUrl) { throw 'Defina $BaseUrl antes de dot-source smoke-http.ps1' }

    $client = New-Object System.Net.Http.HttpClient
    $uri = $BaseUrl + $Path
    try {
        if ($Token) {
            $client.DefaultRequestHeaders.Authorization =
                [System.Net.Http.Headers.AuthenticationHeaderValue]::new('Bearer', $Token)
        }

        $httpMethod = switch ($Method) {
            'GET' { [System.Net.Http.HttpMethod]::Get }
            'POST' { [System.Net.Http.HttpMethod]::Post }
            'PUT' { [System.Net.Http.HttpMethod]::Put }
            'PATCH' { New-Object System.Net.Http.HttpMethod 'PATCH' }
            'DELETE' { [System.Net.Http.HttpMethod]::Delete }
        }

        $msg = New-Object System.Net.Http.HttpRequestMessage $httpMethod, $uri
        if ($null -ne $Body -and $Method -ne 'GET' -and $Method -ne 'DELETE') {
            $json = $Body | ConvertTo-Json -Depth 20 -Compress
            $msg.Content = [System.Net.Http.StringContent]::new(
                $json,
                [System.Text.UTF8Encoding]::new($false),
                'application/json'
            )
        }

        $response = $client.SendAsync($msg).GetAwaiter().GetResult()
        $txt = $response.Content.ReadAsStringAsync().GetAwaiter().GetResult()
        $code = [int]$response.StatusCode
        $parsed = $null
        if ($txt) {
            try { $parsed = $txt | ConvertFrom-Json } catch { $parsed = $txt }
        }
        if ($code -ge 200 -and $code -lt 300) {
            return @{ ok = $true; status = $code; body = $parsed }
        }
        return @{ ok = $false; status = $code; body = $parsed }
    }
    finally {
        $client.Dispose()
    }
}
