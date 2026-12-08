$ErrorActionPreference = "Stop"

$Root = Split-Path -Parent $PSScriptRoot
Push-Location $Root
try {
    Write-Host "Resetting TraceLab PostgreSQL volume..."
    docker compose down -v
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
    docker compose up -d --wait
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
    Write-Host "Database reset complete."
} finally {
    Pop-Location
}
