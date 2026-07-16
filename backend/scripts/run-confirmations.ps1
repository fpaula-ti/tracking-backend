# Runs confirmation suite and writes logs under backend/.test-logs/
$ErrorActionPreference = "Continue"
Set-Location $PSScriptRoot\..

$logDir = Join-Path (Get-Location) ".test-logs"
New-Item -ItemType Directory -Force -Path $logDir | Out-Null
$summary = Join-Path $logDir "summary.txt"
"" | Set-Content $summary

function Log([string]$msg) {
    $line = "[$(Get-Date -Format 'HH:mm:ss')] $msg"
    Add-Content $summary $line
    Write-Host $line
}

function Run-Step([string]$name, [scriptblock]$block) {
    $outFile = Join-Path $logDir "$name.log"
    Log "START $name -> $outFile"
    try {
        & $block *>&1 | Tee-Object -FilePath $outFile
        $code = $LASTEXITCODE
        if ($code -ne 0) { Log "FAIL $name exit=$code" } else { Log "PASS $name exit=0" }
        return $code
    } catch {
        Log "ERROR $name $_"
        $_ | Out-String | Add-Content $outFile
        return 1
    }
}

$windows = (($PSVersionTable.PSVersion.Major -ge 6) -and $IsWindows) -or ($env:OS -match "Windows")
if ($windows) {
    $env:DOCKER_HOST = "npipe:////./pipe/docker_engine"
    Remove-Item Env:DOCKER_CONTEXT -ErrorAction SilentlyContinue
}

$exit = 0

$c1 = Run-Step "01-unit-passenger" { go test -count=1 ./internal/passenger/application/... ./internal/passenger/domain/... ./internal/passenger/infrastructure/... }
if ($c1 -ne 0) { $exit = $c1 }

$c2 = Run-Step "02-cover-module07" { & (Join-Path $PSScriptRoot "cover-module07.ps1") }
if ($c2 -ne 0) { $exit = $c2 }

Remove-Item Env:DOCKER_HOST -ErrorAction SilentlyContinue
Remove-Item Env:DOCKER_CONTEXT -ErrorAction SilentlyContinue

$c3 = Run-Step "03-cost-financial-no-env" { go test -count=1 -tags=integration ./internal/cost/handler/... ./internal/financial/handler/... }
if ($c3 -ne 0) { $exit = $c3 }

if ($windows) {
    $env:DOCKER_HOST = "npipe:////./pipe/docker_engine"
    Remove-Item Env:DOCKER_CONTEXT -ErrorAction SilentlyContinue
}

$c4 = Run-Step "04-integration-all" { go test -count=1 -tags=integration ./... }
if ($c4 -ne 0) { $exit = $c4 }

Log "FINAL exit=$exit"
exit $exit
