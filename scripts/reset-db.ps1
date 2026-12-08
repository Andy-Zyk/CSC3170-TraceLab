param(
    [ValidateSet("demo", "example", "k90")]
    [string]$Dataset = "demo"
)

$ErrorActionPreference = "Stop"

$Root = Split-Path -Parent $PSScriptRoot
Push-Location $Root
try {
    Write-Host "Resetting TraceLab PostgreSQL volume (dataset: $Dataset)..."
    docker compose down -v
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
    docker compose up -d --wait
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

    if ($Dataset -ne "demo") {
        $seedFile = switch ($Dataset) {
            "example" { "db\seeds\example.sql" }
            "k90" { "db\seeds\concurrency_k90.sql" }
        }
        Write-Host "Loading $seedFile..."
        docker compose exec -T db psql -v ON_ERROR_STOP=1 -U tracelab -d tracelab -c "DROP SCHEMA public CASCADE; CREATE SCHEMA public;"
        if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
        Get-Content "db\01_schema.sql" -Raw | docker compose exec -T db psql -v ON_ERROR_STOP=1 -U tracelab -d tracelab
        if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
        Get-Content $seedFile -Raw | docker compose exec -T db psql -v ON_ERROR_STOP=1 -U tracelab -d tracelab
        if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
    }
    Write-Host "Database reset complete ($Dataset)."
} finally {
    Pop-Location
}
