[CmdletBinding()]
param(
    [switch]$Full,
    [switch]$NoBuild,
    [switch]$ServerOnly,
    [switch]$DesktopOnly,
    [int]$Port = 23001
)
$ErrorActionPreference = "Stop"
if ($ServerOnly -and $DesktopOnly) { throw "Choose only one mode." }
$RepoRoot = Split-Path -Parent $PSScriptRoot
$DesktopDir = Join-Path $RepoRoot "desktop-native"
$DesktopExe = Join-Path $DesktopDir "build\d-alma.exe"
$ServerExe = Join-Path $RepoRoot "bin\d-alma-server.exe"
$HasMise = [bool](Get-Command mise -ErrorAction SilentlyContinue)
function Invoke-Tool {
    param([string]$Command, [string[]]$CommandArgs = @())
    if ($HasMise) { & mise exec -- $Command @CommandArgs } else { & $Command @CommandArgs }
    if ($LASTEXITCODE -ne 0) { throw "Command failed: $Command ($LASTEXITCODE)" }
}
Remove-Item Env:ELECTRON_RUN_AS_NODE -ErrorAction SilentlyContinue
$Version = (Get-Content (Join-Path $RepoRoot "package.json") -Raw | ConvertFrom-Json).version
$env:D_ALMA_SERVER_VERSION = $Version
$env:ALMA_VERSION = $Version
$env:ALMA_LITE = if ($Full) { "0" } else { "1" }
$env:ALMA_PORT = "$Port"
if ($Port -ne 23001 -and (-not $env:ALMA_DATA_DIR -or [IO.Path]::GetFullPath($env:ALMA_DATA_DIR) -eq [IO.Path]::GetFullPath((Join-Path $env:APPDATA "alma")))) { throw "A non-default port requires explicit isolated ALMA_DATA_DIR, set it in both terminals." }
if (-not $env:ALMA_DATA_DIR) { $env:ALMA_DATA_DIR = Join-Path $env:APPDATA "alma" }
Push-Location $RepoRoot
try {
    if ($ServerOnly) {
        if (Get-NetTCPConnection -LocalPort $Port -State Listen -ErrorAction SilentlyContinue) {
            throw "Port $Port is occupied. No process was stopped. Use the running compatible server."
        }
        if (-not $NoBuild) {
            Invoke-Tool pnpm @("build:server")
            Push-Location (Join-Path $RepoRoot "server-go")
            try { Invoke-Tool go @("build", "-ldflags=-X main.buildVersion=$Version", "-o", $ServerExe, "./cmd/alma-server") } finally { Pop-Location }
        }
        $env:ALMA_NODE_SERVER = Join-Path $RepoRoot "bin\server.mjs"
        $env:ALMA_NODE_BIN = (Invoke-Tool node @("-p", "process.execPath")).Trim()
        if ((Invoke-Tool $ServerExe @("--build-version")).Trim() -ne $Version) { throw "Stale Go server binary. Rebuild without -NoBuild." }
        if (-not (Get-Content $env:ALMA_NODE_SERVER -TotalCount 8 | Select-String -SimpleMatch "// alma-version: $Version")) { throw "Stale Node server bundle. Rebuild without -NoBuild." }
        $env:ALMA_KEYCHAIN_SERVICE = "com.yetone.alma"
        $env:D_ALMA_SERVER = "1"
        $env:ALMA_TOOL_APPROVAL = "ask"
        Write-Host "Explicit foreground server on port $Port ($($env:ALMA_DATA_DIR)). Ctrl+C stops it; closing the client doesn't."
        Invoke-Tool $ServerExe @("serve", "--daemon", "--port", "$Port", "--data-dir", $env:ALMA_DATA_DIR)
        return
    }
    Push-Location $DesktopDir
    try {
        if (-not $NoBuild) { Invoke-Tool go @("build", "-o", $DesktopExe, ".") }
        Write-Host "D-Alma attaches to the matching running server on port $Port. It never stops or starts a server."
        Invoke-Tool $DesktopExe
    } finally { Pop-Location }
} finally { Pop-Location }
