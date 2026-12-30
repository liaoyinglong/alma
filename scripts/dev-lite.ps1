[CmdletBinding()]
param(
    [switch]$Full,
    [switch]$NoBuild,
    [switch]$ServerOnly,
    [switch]$DesktopOnly,
    [int]$Port = 23001
)

$ErrorActionPreference = "Stop"

if ($ServerOnly -and $DesktopOnly) {
    throw "Cannot specify both -ServerOnly and -DesktopOnly."
}

$RepoRoot = Split-Path -Parent $PSScriptRoot
$DesktopDir = Join-Path $RepoRoot "desktop-native"
$DesktopExe = Join-Path $DesktopDir "build\alma-lite.exe"
$HasMise = [bool](Get-Command mise -ErrorAction SilentlyContinue)

function Invoke-Tool {
    param(
        [string]$Command,
        [string[]]$CommandArgs = @()
    )
    if ($HasMise) {
        & mise exec -- $Command @CommandArgs
    } else {
        & $Command @CommandArgs
    }
    if ($LASTEXITCODE -ne 0) {
        throw "Command failed with exit code ${LASTEXITCODE}: $Command $($CommandArgs -join ' ')"
    }
}

function Stop-Desktop {
    Get-Process alma-lite -ErrorAction SilentlyContinue | Stop-Process -Force -ErrorAction SilentlyContinue
}

function Stop-Server {
    Get-NetTCPConnection -LocalPort $Port -State Listen -ErrorAction SilentlyContinue |
        Select-Object -ExpandProperty OwningProcess -Unique |
        ForEach-Object {
            if ($_ -and $_ -gt 0) {
                Stop-Process -Id $_ -Force -ErrorAction SilentlyContinue
            }
        }
}

# Avoid inheriting VS Code's ELECTRON_RUN_AS_NODE=1 into the desktop app or server.
Remove-Item Env:ELECTRON_RUN_AS_NODE -ErrorAction SilentlyContinue

if ($Full) {
    $env:ALMA_LITE = "0"
    Write-Host "[dev-lite] Mode: FULL (ALMA_LITE=0)" -ForegroundColor Yellow
} else {
    Remove-Item Env:ALMA_LITE -ErrorAction SilentlyContinue
    Write-Host "[dev-lite] Mode: LITE (default)" -ForegroundColor Cyan
}

if (-not $ServerOnly) {
    Write-Host "[dev-lite] Stopping existing alma-lite..."
    Stop-Desktop
}
if (-not $DesktopOnly) {
    Write-Host "[dev-lite] Stopping existing server on port $Port..."
    Stop-Server
}

Push-Location $RepoRoot
try {
    if (-not $NoBuild -and -not $DesktopOnly) {
        Write-Host "[dev-lite] Building server (pnpm build:server)..."
        Invoke-Tool -Command "pnpm" -CommandArgs @("build:server")
    }

    if ($ServerOnly) {
        Write-Host "[dev-lite] Starting server (node bin/server.mjs)..."
        $env:ALMA_PORT = "$Port"
        Invoke-Tool -Command "node" -CommandArgs @("bin/server.mjs")
        return
    }

    Push-Location $DesktopDir
    try {
        if (-not $NoBuild) {
            Write-Host "[dev-lite] Building desktop app (go build -o build/alma-lite.exe .)..."
            Invoke-Tool -Command "go" -CommandArgs @("build", "-o", "build/alma-lite.exe", ".")
        }

        if (-not (Test-Path $DesktopExe)) {
            throw "Desktop binary not found: $DesktopExe (run without -NoBuild first)."
        }

        Write-Host "[dev-lite] Starting desktop app ($DesktopExe)..."
        $env:ALMA_PORT = "$Port"
        Invoke-Tool -Command $DesktopExe
    } finally {
        Pop-Location
    }
} finally {
    Pop-Location
}
