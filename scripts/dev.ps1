$ErrorActionPreference = "Stop"

$Root = Split-Path -Parent $PSScriptRoot
Push-Location $Root

$apiProcess = $null
$tmpExe = Join-Path $env:TEMP "tracelab-api-$PID.exe"

try {
    if (-not (Test-Path "web\node_modules\.package-lock.json")) {
        Write-Host "Installing frontend dependencies..."
        npm --prefix web ci
        if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
    }

    Write-Host "Starting PostgreSQL via Docker Compose..."
    docker compose up -d --wait
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

    Write-Host "Building Go API server..."
    Push-Location api
    try {
        go build -o $tmpExe .
        if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
    } finally {
        Pop-Location
    }

    Write-Host "Starting Go API server on http://127.0.0.1:8081 ..."
    $apiProcess = Start-Process -FilePath $tmpExe -PassThru -NoNewWindow
    Start-Sleep -Seconds 1
    if ($apiProcess.HasExited) {
        throw "Go API server exited unexpectedly with code $($apiProcess.ExitCode)."
    }

    Write-Host "Starting Vite frontend on http://127.0.0.1:5173 ..."
    npm --prefix web run dev
} finally {
    if ($apiProcess -and -not $apiProcess.HasExited) {
        Stop-Process -Id $apiProcess.Id -Force -ErrorAction SilentlyContinue
    }
    if (Test-Path $tmpExe) {
        Remove-Item $tmpExe -Force -ErrorAction SilentlyContinue
    }
    Pop-Location
}
