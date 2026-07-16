# Shared helpers for cover-module*.ps1 (Windows-safe go tool cover paths).
# Dot-source: . (Join-Path $PSScriptRoot "_cover-common.ps1")

. (Join-Path $PSScriptRoot "_wsl-integration.ps1")

function Initialize-CoverWindowsDocker {
    # Deprecated for integration tests — use Initialize-IntegrationTestEnvironment + Invoke-IntegrationGoTest.
    # Kept for scripts not yet migrated; logs a hint only.
    $windows = Test-IsWindowsHost
    if (-not $windows) { return }
    Write-Host "[cover] NOTE: integration tests should use Invoke-IntegrationGoTest (WSL), not npipe." -ForegroundColor DarkYellow
}

function Initialize-IntegrationTestEnvironment {
    if (Test-IsWindowsHost) {
        $distro = Assert-WslDockerReady -Distro (Get-WslDistroName)
        Write-Host "[integration] Windows host: tests run in WSL ($distro) with unix docker socket" -ForegroundColor DarkCyan
    }
}

function Invoke-IntegrationGoTest {
    param(
        [Parameter(Mandatory = $true)]
        [string[]]$GoTestArgs
    )

    Initialize-IntegrationTestEnvironment
    $exit = Invoke-WslIntegrationGoTest -GoTestArgs $GoTestArgs -BackendDir (Join-Path $PSScriptRoot "..")
    if ($exit -ne 0) {
        throw "go test failed with exit code $exit"
    }
}

function Assert-CoverProfileExists {
    param([string]$CoverFile)
    if (-not (Test-Path -LiteralPath $CoverFile)) {
        throw "Cover profile not created: $CoverFile"
    }
}

function Get-CoverTotalPercent {
    param([string]$CoverFile)
    Assert-CoverProfileExists $CoverFile
    $line = go tool cover -func="$CoverFile" | Select-String "total:"
    if (-not $line) {
        throw "No total line in cover profile: $CoverFile"
    }
    $text = $line.ToString()
    if ($text -match 'total:\s+\(statements\)\s+([0-9.]+)%') {
        return [double]$matches[1]
    }
    throw "Could not parse coverage total from: $text"
}

function Get-CoverPackagePercent {
    param(
        [Parameter(Mandatory = $true)]
        [string]$CoverFile,
        [Parameter(Mandatory = $true)]
        [string]$PackagePrefix
    )
    Assert-CoverProfileExists $CoverFile
    $normalizedPrefix = $PackagePrefix.Replace('\', '/')
    if (-not $normalizedPrefix.EndsWith('/')) {
        $normalizedPrefix += '/'
    }

    $blockTotals = @{}
    $totalStatements = 0
    $coveredStatements = 0
    foreach ($line in Get-Content -LiteralPath $CoverFile) {
        if ($line -match '^mode:') { continue }
        if ($line -notmatch '^(.+\.go:\d+\.\d+,\d+\.\d+)\s+(\d+)\s+(\d+)') { continue }
        $blockKey = $matches[1]
        $filePath = ($blockKey -split ':')[0].Replace('\', '/')
        if (-not $filePath.Contains($normalizedPrefix)) { continue }

        $blockStatements = [int]$matches[2]
        $blockCount = [int]$matches[3]
        if ($blockTotals.ContainsKey($blockKey)) {
            $prev = $blockTotals[$blockKey]
            if ($blockCount -gt $prev.Count) {
                $blockTotals[$blockKey] = @{ Statements = $blockStatements; Count = $blockCount }
            }
        } else {
            $blockTotals[$blockKey] = @{ Statements = $blockStatements; Count = $blockCount }
        }
    }

    foreach ($entry in $blockTotals.Values) {
        $totalStatements += $entry.Statements
        if ($entry.Count -gt 0) {
            $coveredStatements += $entry.Statements
        }
    }
    if ($totalStatements -eq 0) { return 0.0 }
    return [math]::Round(($coveredStatements / $totalStatements) * 100.0, 1)
}

function Get-CoverFilePercent {
    param(
        [Parameter(Mandatory = $true)]
        [string]$CoverFile,
        [Parameter(Mandatory = $true)]
        [string]$FileSuffix
    )
    Assert-CoverProfileExists $CoverFile
    $normalizedSuffix = $FileSuffix.Replace('\', '/')
    if ($normalizedSuffix.StartsWith('/')) {
        $normalizedSuffix = $normalizedSuffix.Substring(1)
    }

    $blockTotals = @{}
    $totalStatements = 0
    $coveredStatements = 0
    foreach ($line in Get-Content -LiteralPath $CoverFile) {
        if ($line -match '^mode:') { continue }
        if ($line -notmatch '^(.+\.go:\d+\.\d+,\d+\.\d+)\s+(\d+)\s+(\d+)') { continue }
        $blockKey = $matches[1]
        $filePath = ($blockKey -split ':')[0].Replace('\', '/')
        if (-not $filePath.EndsWith($normalizedSuffix)) { continue }

        $blockStatements = [int]$matches[2]
        $blockCount = [int]$matches[3]
        if ($blockTotals.ContainsKey($blockKey)) {
            $prev = $blockTotals[$blockKey]
            if ($blockCount -gt $prev.Count) {
                $blockTotals[$blockKey] = @{ Statements = $blockStatements; Count = $blockCount }
            }
        } else {
            $blockTotals[$blockKey] = @{ Statements = $blockStatements; Count = $blockCount }
        }
    }

    foreach ($entry in $blockTotals.Values) {
        $totalStatements += $entry.Statements
        if ($entry.Count -gt 0) {
            $coveredStatements += $entry.Statements
        }
    }
    if ($totalStatements -eq 0) { return 0.0 }
    return [math]::Round(($coveredStatements / $totalStatements) * 100.0, 1)
}

function Assert-MinFileBlockCoverage {
    param(
        [Parameter(Mandatory = $true)]
        [string]$Label,
        [Parameter(Mandatory = $true)]
        [string]$CoverFile,
        [Parameter(Mandatory = $true)]
        [string]$FileSuffix,
        [double]$MinPct = 80.0
    )
    $pct = Get-CoverFilePercent -CoverFile $CoverFile -FileSuffix $FileSuffix
    $color = if ($pct -lt $MinPct) { "Red" } else { "Green" }
    Write-Host "$Label ($FileSuffix): $pct%" -ForegroundColor $color
    if ($pct -lt $MinPct) {
        throw "Coverage for $Label is $pct% (minimum $MinPct%)"
    }
    return $pct
}

function Assert-MinPackageCoverage {
    param(
        [Parameter(Mandatory = $true)]
        [string]$Label,
        [Parameter(Mandatory = $true)]
        [string]$CoverFile,
        [Parameter(Mandatory = $true)]
        [string]$PackagePrefix,
        [double]$MinPct = 80.0
    )
    $pct = Get-CoverPackagePercent -CoverFile $CoverFile -PackagePrefix $PackagePrefix
    $color = if ($pct -lt $MinPct) { "Red" } else { "Green" }
    Write-Host "$Label ($PackagePrefix): $pct%" -ForegroundColor $color
    if ($pct -lt $MinPct) {
        throw "Coverage for $Label is $pct% (minimum $MinPct%)"
    }
    return $pct
}

function Write-CoverTotal {
    param(
        [string]$Label,
        [string]$CoverFile,
        [double]$MinPct = 0
    )
    $pct = Get-CoverTotalPercent $CoverFile
    $color = if ($MinPct -gt 0 -and $pct -lt $MinPct) { "Red" } else { "Green" }
    Write-Host "$Label total: $pct%" -ForegroundColor $color
    return $pct
}
