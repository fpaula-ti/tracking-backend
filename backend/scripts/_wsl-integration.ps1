# Runs go test -tags=integration inside WSL (Linux) on Windows.
# On Linux/macOS, delegates to native go test in the current shell.
# Dot-source from _cover-common.ps1 or run-integration-tests.ps1.

function Test-IsWindowsHost {
    return (($PSVersionTable.PSVersion.Major -ge 6) -and $IsWindows) -or ($env:OS -match "Windows")
}

function Convert-WslTextOutput {
    param([object]$Raw)

    $text = if ($null -eq $Raw) { "" } elseif ($Raw -is [array]) { ($Raw -join "`n") } else { [string]$Raw }
    # wsl.exe may emit UTF-16LE with NUL bytes between ASCII characters on Windows PowerShell.
    if ($text.Contains([char]0)) {
        $text = ($text.ToCharArray() | Where-Object { $_ -ne [char]0 }) -join ''
    }
    return $text
}

function Get-WslDistroCandidates {
    $quiet = Convert-WslTextOutput (wsl -l -q 2>&1)
    $names = @()
    foreach ($line in ($quiet -split "`r?`n")) {
        $name = $line.Trim()
        if ($name -and $name -ne 'docker-desktop') {
            $names += $name
        }
    }
    return $names
}

function Get-WslDistroName {
    if (-not [string]::IsNullOrWhiteSpace($env:WSL_DISTRO)) {
        return $env:WSL_DISTRO.Trim()
    }

    $candidates = Get-WslDistroCandidates
    if ($candidates.Count -gt 0) {
        return $candidates[0]
    }
    return "Ubuntu-22.04"
}

function Find-WslDistroWithDocker {
    param([string[]]$Candidates = (Get-WslDistroCandidates))

    foreach ($distro in $Candidates) {
        wsl -d $distro -e bash -lc @"
export DOCKER_HOST=unix:///var/run/docker.sock
unset DOCKER_CONTEXT
docker info >/dev/null 2>&1
"@ | Out-Null
        if ($LASTEXITCODE -eq 0) {
            return $distro
        }
    }
    return $null
}

function Assert-WslDockerReady {
    param([string]$Distro = (Get-WslDistroName))

    if ([string]::IsNullOrWhiteSpace($Distro)) {
        $Distro = Find-WslDistroWithDocker
    } else {
        wsl -d $Distro -e bash -lc @"
export DOCKER_HOST=unix:///var/run/docker.sock
unset DOCKER_CONTEXT
docker info >/dev/null 2>&1
"@ | Out-Null
        if ($LASTEXITCODE -ne 0) {
            $Distro = Find-WslDistroWithDocker
        }
    }

    if ([string]::IsNullOrWhiteSpace($Distro)) {
        throw @"
Integration tests on Windows must run inside WSL with Docker available.
Enable Docker Desktop -> Settings -> Resources -> WSL Integration for your distro,
or set WSL_DISTRO (e.g. Ubuntu-22.04). Verify: wsl -d Ubuntu-22.04 docker info
"@
    }
    return $Distro
}

function Get-BackendWslPath {
    param([string]$BackendDir)

    $resolved = (Resolve-Path -LiteralPath $BackendDir).Path -replace '\\', '/'
    $wslPath = Convert-WslTextOutput (wsl wslpath -u $resolved 2>&1)
    if ($LASTEXITCODE -ne 0 -or [string]::IsNullOrWhiteSpace($wslPath)) {
        throw "Could not convert backend path to WSL: $resolved"
    }
    return $wslPath.Trim()
}

function Get-WslGoPathPrefix {
    param([string]$Distro)

    $scriptWsl = Get-BackendWslPath -BackendDir (Join-Path $PSScriptRoot ".")
    $ensureScript = "$scriptWsl/ensure-wsl-go.sh"
    $versionLine = Convert-WslTextOutput (wsl -d $Distro -e bash -lc "sed -i 's/\r$//' '$ensureScript' 2>/dev/null; bash '$ensureScript' 2>&1")
    if ($LASTEXITCODE -ne 0) {
        throw @"
Go is not installed in WSL ($Distro) and auto-install failed.
Install Go 1.25+ in WSL or run: wsl -d $Distro bash $ensureScript
Output: $versionLine
"@
    }
    Write-Host "[integration] WSL Go: $($versionLine.Trim())" -ForegroundColor DarkGray
    return 'export PATH="$HOME/.local/go/bin:$PATH"'
}

function Convert-GoTestArgsForWsl {
    param([string[]]$GoTestArgs)

    $converted = @()
    foreach ($arg in $GoTestArgs) {
        if ($arg -match '^-coverprofile=(.+)$') {
            $profilePath = $matches[1]
            if ($profilePath -match '^[A-Za-z]:[\\/]') {
                $dir = Split-Path -Parent $profilePath
                if (-not (Test-Path -LiteralPath $dir)) {
                    New-Item -ItemType Directory -Path $dir -Force | Out-Null
                }
                $wslProfile = Convert-WslTextOutput (wsl wslpath -u ($profilePath -replace '\\', '/') 2>&1)
                if ($LASTEXITCODE -eq 0 -and -not [string]::IsNullOrWhiteSpace($wslProfile)) {
                    $converted += "-coverprofile=$($wslProfile.Trim())"
                    continue
                }
            }
        }
        $converted += $arg
    }
    return $converted
}

function Test-WindowsDockerReady {
    docker info 2>$null | Out-Null
    return ($LASTEXITCODE -eq 0)
}

function Invoke-WslIntegrationGoTest {
    param(
        [Parameter(Mandatory = $true)]
        [string[]]$GoTestArgs,

        [string]$BackendDir = (Join-Path $PSScriptRoot "..")
    )

    if (-not (Test-IsWindowsHost)) {
        Push-Location $BackendDir
        try {
            & go @GoTestArgs
            return $LASTEXITCODE
        } finally {
            Pop-Location
        }
    }

    # Prefer WSL+Docker when available; otherwise fall back to native Windows Docker Desktop.
    $distro = $null
    try {
        $distro = Assert-WslDockerReady -Distro (Get-WslDistroName)
    } catch {
        if (-not (Test-WindowsDockerReady)) {
            throw $_
        }
        Write-Host "[integration] WSL Docker unavailable; falling back to native Windows Docker Desktop" -ForegroundColor DarkYellow
        Push-Location $BackendDir
        try {
            & go @GoTestArgs
            return $LASTEXITCODE
        } finally {
            Pop-Location
        }
    }

    $backendWsl = Get-BackendWslPath -BackendDir $BackendDir
    $goPathExport = Get-WslGoPathPrefix -Distro $distro
    $wslArgs = Convert-GoTestArgsForWsl -GoTestArgs $GoTestArgs
    $argLine = ($wslArgs | ForEach-Object {
        if ($_ -match '\s|["''\$`]') { "'$($_ -replace "'", "'\\''")'" } else { $_ }
    }) -join ' '

    Write-Host "[integration] WSL ($distro): go $argLine" -ForegroundColor DarkCyan

    $prevEAP = $ErrorActionPreference
    $ErrorActionPreference = 'Continue'
    try {
        $output = & wsl -d $distro -e bash -lc "cd '$backendWsl' && $goPathExport && export DOCKER_HOST=unix:///var/run/docker.sock && unset DOCKER_CONTEXT && go $argLine" 2>&1
    } finally {
        $ErrorActionPreference = $prevEAP
    }
    $exitCode = $LASTEXITCODE
    if ($null -ne $output) {
        $output | ForEach-Object { Write-Host $_ }
    }
    return $exitCode
}
