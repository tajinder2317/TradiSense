param(
    [int]$EnginePort = 8000,
    [int]$FrontendPort = 3000
)

$ErrorActionPreference = "Stop"
$RootDir = Split-Path -Parent $PSScriptRoot
$EngineDir = Join-Path $RootDir "engine"
$FrontendDir = Join-Path $RootDir "frontend"
$LogDir = Join-Path $env:TEMP "tradisense"
$EngineLog = Join-Path $LogDir "engine.log"
$EngineErrorLog = Join-Path $LogDir "engine-error.log"
$FrontendLog = Join-Path $LogDir "frontend.log"
$FrontendErrorLog = Join-Path $LogDir "frontend-error.log"
$EngineProcess = $null
$FrontendProcess = $null

New-Item -ItemType Directory -Force -Path $LogDir | Out-Null

function Stop-Port {
    param([int]$Port, [string]$Label)

    $connections = Get-NetTCPConnection -State Listen -LocalPort $Port -ErrorAction SilentlyContinue
    foreach ($connection in $connections) {
        $process = Get-Process -Id $connection.OwningProcess -ErrorAction SilentlyContinue
        if ($process) {
            Write-Host "Stopping stale $Label process on port $Port (PID $($process.Id))..."
            Stop-Process -Id $process.Id -Force -ErrorAction SilentlyContinue
        }
    }
}

function Stop-ProcessTree {
    param([System.Diagnostics.Process]$Process)

    if ($null -eq $Process) { return }

    $children = Get-CimInstance Win32_Process -Filter "ParentProcessId = $($Process.Id)" -ErrorAction SilentlyContinue
    foreach ($child in $children) {
        $childProcess = Get-Process -Id $child.ProcessId -ErrorAction SilentlyContinue
        if ($childProcess) {
            Stop-ProcessTree -Process $childProcess
        }
    }

    if (-not $Process.HasExited) {
        Stop-Process -Id $Process.Id -Force -ErrorAction SilentlyContinue
    }
}

function Wait-ForUrl {
    param([string]$Url, [int]$Attempts, [int]$DelayMilliseconds)

    for ($attempt = 0; $attempt -lt $Attempts; $attempt++) {
        try {
            Invoke-WebRequest -Uri $Url -UseBasicParsing -TimeoutSec 2 | Out-Null
            return $true
        } catch {
            Start-Sleep -Milliseconds $DelayMilliseconds
        }
    }
    return $false
}

Stop-Port -Port $EnginePort -Label "Go engine"
Stop-Port -Port $FrontendPort -Label "Next.js dashboard"

try {
    if (-not (Test-Path (Join-Path $FrontendDir "node_modules"))) {
        Write-Host "Installing frontend dependencies..."
        Push-Location $FrontendDir
        npm ci
        if ($LASTEXITCODE -ne 0) { throw "npm ci failed" }
        Pop-Location
    }

    Write-Host "Starting Go engine on http://127.0.0.1:$EnginePort"
    $EngineProcess = Start-Process -FilePath "powershell.exe" `
        -ArgumentList "-NoProfile", "-ExecutionPolicy", "Bypass", "-Command", "Set-Location '$EngineDir'; `$env:TRADISENSE_HTTP_ADDR='127.0.0.1:$EnginePort'; go run ./cmd/tradisense" `
        -RedirectStandardOutput $EngineLog `
        -RedirectStandardError $EngineErrorLog `
        -PassThru

    if (-not (Wait-ForUrl -Url "http://127.0.0.1:$EnginePort/api/health" -Attempts 50 -DelayMilliseconds 200)) {
        throw "Go engine did not start on port $EnginePort. Log: $EngineLog"
    }

    Write-Host "Starting Next.js dashboard on http://127.0.0.1:$FrontendPort"
    $FrontendProcess = Start-Process -FilePath "powershell.exe" `
        -ArgumentList "-NoProfile", "-ExecutionPolicy", "Bypass", "-Command", "Set-Location '$FrontendDir'; `$env:TRADISENSE_API_URL='http://127.0.0.1:$EnginePort'; npm run dev -- --hostname 127.0.0.1 --port $FrontendPort" `
        -RedirectStandardOutput $FrontendLog `
        -RedirectStandardError $FrontendErrorLog `
        -PassThru

    if (-not (Wait-ForUrl -Url "http://127.0.0.1:$FrontendPort" -Attempts 120 -DelayMilliseconds 250)) {
        throw "Next.js dashboard did not start on port $FrontendPort. Log: $FrontendLog"
    }

    Write-Host ""
    Write-Host "TradiSense is running"
    Write-Host "Dashboard:  http://127.0.0.1:$FrontendPort"
    Write-Host "API:        http://127.0.0.1:$EnginePort"
    Write-Host "Engine log: $EngineLog"
    Write-Host "Engine error log: $EngineErrorLog"
    Write-Host "Frontend log: $FrontendLog"
    Write-Host "Frontend error log: $FrontendErrorLog"
    Write-Host "Press Ctrl+C to stop both services."

    while (-not $FrontendProcess.HasExited) {
        if ($EngineProcess.HasExited) {
            throw "Go engine stopped unexpectedly. Log: $EngineLog"
        }
        Start-Sleep -Milliseconds 500
    }
} finally {
    Write-Host ""
    Write-Host "Stopping TradiSense..."
    Stop-ProcessTree -Process $FrontendProcess
    Stop-ProcessTree -Process $EngineProcess
    Write-Host "Stopped."
}
