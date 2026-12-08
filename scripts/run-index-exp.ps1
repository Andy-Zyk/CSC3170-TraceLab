$ErrorActionPreference = "Stop"

$Root = Split-Path -Parent $PSScriptRoot
Push-Location $Root
try {
    $rawDir = Join-Path $Root "experiments\raw"
    New-Item -ItemType Directory -Force -Path $rawDir | Out-Null

    Write-Host "Ensuring PostgreSQL is running..."
    docker compose up -d --wait
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

    function Run-Psql([string]$sql) {
        $out = $sql | docker compose exec -T db psql -v ON_ERROR_STOP=1 -U tracelab -d tracelab
        if ($LASTEXITCODE -ne 0) { throw "psql failed" }
        return $out
    }

    Write-Host "Resetting schema and loading 100,000-row perf dataset..."
    Run-Psql "DROP SCHEMA public CASCADE; CREATE SCHEMA public;" | Out-Null
    Get-Content "db\01_schema.sql" -Raw | docker compose exec -T db psql -v ON_ERROR_STOP=1 -U tracelab -d tracelab | Out-Null
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

    # Drop reverse indexes for baseline measurement
    Run-Psql "DROP INDEX IF EXISTS idx_batch_input_lot_batch, idx_serving_batch_line;" | Out-Null
    Get-Content "db\perf\gen_perf.sql" -Raw | docker compose exec -T db psql -v ON_ERROR_STOP=1 -U tracelab -d tracelab | Out-Null
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
    Run-Psql "ANALYZE;" | Out-Null

    $q2Template = @"
SELECT l.order_id, o.status, i.name AS dish,
       l.qty::bigint * l.unit_cents AS total_cents,
       sum(v.qty) AS portions,
       json_agg(json_build_object('batch', v.batch_id, 'qty', v.qty) ORDER BY v.batch_id) AS paths
FROM batch_input b
JOIN serving v ON v.batch_id = b.batch_id
JOIN order_line l ON l.id = v.line_id
JOIN food_order o ON o.id = l.order_id
JOIN menu_item i ON i.id = l.item_id
WHERE b.lot_id = '{0}'
GROUP BY l.order_id, o.status, i.name, l.qty, l.unit_cents
ORDER BY l.order_id
"@

    $verifyTemplate = @"
SELECT count(*) AS affected_orders, COALESCE(sum(portions), 0) AS total_portions
FROM ({0}) sub;
"@

    foreach ($lot in @("L_RARE", "L_COMMON")) {
        $q = [string]::Format($q2Template, $lot)
        $check = [string]::Format($verifyTemplate, $q)
        Write-Host "Running BASELINE (no reverse indexes) for $lot..."
        # Warm run 1 + measured run 2
        Run-Psql ("EXPLAIN (ANALYZE, BUFFERS) " + $q + ";") | Out-Null
        $plan = Run-Psql ("EXPLAIN (ANALYZE, BUFFERS) " + $q + ";")
        $stats = Run-Psql $check
        ($plan + "`n--- Result Set Check ---`n" + $stats) | Set-Content -Path (Join-Path $rawDir "baseline_$lot.txt") -Encoding UTF8
    }

    Write-Host "Creating reverse composite indexes and running ANALYZE..."
    Run-Psql "CREATE INDEX idx_batch_input_lot_batch ON batch_input (lot_id, batch_id); CREATE INDEX idx_serving_batch_line ON serving (batch_id, line_id); ANALYZE;" | Out-Null

    foreach ($lot in @("L_RARE", "L_COMMON")) {
        $q = [string]::Format($q2Template, $lot)
        $check = [string]::Format($verifyTemplate, $q)
        Write-Host "Running INDEXED (with reverse indexes) for $lot..."
        Run-Psql ("EXPLAIN (ANALYZE, BUFFERS) " + $q + ";") | Out-Null
        $plan = Run-Psql ("EXPLAIN (ANALYZE, BUFFERS) " + $q + ";")
        $stats = Run-Psql $check
        ($plan + "`n--- Result Set Check ---`n" + $stats) | Set-Content -Path (Join-Path $rawDir "indexed_$lot.txt") -Encoding UTF8
    }

    Write-Host "Restoring clean demo dataset..."
    .\scripts\reset-db.ps1 -Dataset demo | Out-Null
    Write-Host "Index experiment complete. Raw plans saved under experiments\raw\."
} finally {
    Pop-Location
}
