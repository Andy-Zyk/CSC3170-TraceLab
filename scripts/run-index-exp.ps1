$ErrorActionPreference = "Stop"

$Root = Split-Path -Parent $PSScriptRoot
$expDB = "tracelab_perf_exp"
Push-Location $Root
try {
    $rawDir = Join-Path $Root "experiments\raw"
    New-Item -ItemType Directory -Force -Path $rawDir | Out-Null

    Write-Host "Ensuring PostgreSQL is running (live 'tracelab' database will NOT be modified)..."
    docker compose up -d --wait
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

    function Run-Psql([string]$dbName, [string]$sql) {
        $out = $sql | docker compose exec -T db psql -v ON_ERROR_STOP=1 -U tracelab -d $dbName
        if ($LASTEXITCODE -ne 0) { throw "psql failed on $dbName" }
        return $out
    }

    function Run-PsqlFile([string]$dbName, [string]$filePath) {
        Get-Content $filePath -Raw | docker compose exec -T db psql -v ON_ERROR_STOP=1 -U tracelab -d $dbName | Out-Null
        if ($LASTEXITCODE -ne 0) { throw "psql file $filePath failed on $dbName" }
    }

    Write-Host "Creating isolated temporary database '$expDB'..."
    Run-Psql "postgres" "DROP DATABASE IF EXISTS $expDB WITH (FORCE); CREATE DATABASE $expDB;" | Out-Null

    Write-Host "Loading schema (without reverse indexes) and 100,010-row multi-item perf dataset..."
    Run-PsqlFile $expDB "db\01_schema.sql"
    Run-Psql $expDB "DROP INDEX IF EXISTS idx_batch_input_lot_batch, idx_serving_batch_line;" | Out-Null
    Run-PsqlFile $expDB "db\perf\gen_perf.sql"
    Run-Psql $expDB "ANALYZE;" | Out-Null

    # Exact multi-item Q2 traceability SQL used by GET /api/trace/{lot} in api/orders.go.
    $q2Template = @"
SELECT o.id AS order_id, o.status,
       string_agg(DISTINCT i.name, ', ' ORDER BY i.name) AS dish,
       COALESCE((SELECT SUM(ol.qty::bigint * ol.unit_cents) FROM order_line ol WHERE ol.order_id = o.id), 0) AS total_cents,
       sum(v.qty) AS portions,
       json_agg(json_build_object('batch', v.batch_id, 'item', l.item_id, 'dish', i.name, 'qty', v.qty) ORDER BY v.batch_id, l.item_id) AS paths
FROM batch_input b
JOIN serving v ON v.batch_id = b.batch_id
JOIN order_line l ON l.id = v.line_id
JOIN food_order o ON o.id = l.order_id
JOIN menu_item i ON i.id = l.item_id
WHERE b.lot_id = '{0}'
GROUP BY o.id, o.status
ORDER BY o.id
"@

    $verifyTemplate = @"
SELECT count(*) AS affected_orders,
       COALESCE(sum(portions), 0) AS total_portions,
       COALESCE(sum(total_cents), 0) AS sum_order_total_cents
FROM ({0}) sub;
SELECT order_id, dish, total_cents, portions
FROM ({0}) sub
WHERE order_id = 'OP000001';
"@

    foreach ($lot in @("L_RARE", "L_COMMON")) {
        $q = [string]::Format($q2Template, $lot)
        $check = [string]::Format($verifyTemplate, $q)
        Write-Host "Running BASELINE (no reverse indexes) for $lot..."
        Run-Psql $expDB ("EXPLAIN (ANALYZE, BUFFERS) " + $q + ";") | Out-Null
        $plan = Run-Psql $expDB ("EXPLAIN (ANALYZE, BUFFERS) " + $q + ";")
        $stats = Run-Psql $expDB $check
        ($plan + "`n--- Result Set Check ---`n" + $stats) | Set-Content -Path (Join-Path $rawDir "baseline_$lot.txt") -Encoding UTF8
    }

    Write-Host "Creating reverse composite indexes and running ANALYZE..."
    Run-Psql $expDB "CREATE INDEX idx_batch_input_lot_batch ON batch_input (lot_id, batch_id); CREATE INDEX idx_serving_batch_line ON serving (batch_id, line_id); ANALYZE;" | Out-Null

    foreach ($lot in @("L_RARE", "L_COMMON")) {
        $q = [string]::Format($q2Template, $lot)
        $check = [string]::Format($verifyTemplate, $q)
        Write-Host "Running INDEXED (with reverse indexes) for $lot..."
        Run-Psql $expDB ("EXPLAIN (ANALYZE, BUFFERS) " + $q + ";") | Out-Null
        $plan = Run-Psql $expDB ("EXPLAIN (ANALYZE, BUFFERS) " + $q + ";")
        $stats = Run-Psql $expDB $check
        ($plan + "`n--- Result Set Check ---`n" + $stats) | Set-Content -Path (Join-Path $rawDir "indexed_$lot.txt") -Encoding UTF8
    }

    Write-Host "Index experiment complete. Raw plans saved under experiments\raw\."
} finally {
    Write-Host "Cleaning up isolated temporary database '$expDB'..."
    "DROP DATABASE IF EXISTS $expDB WITH (FORCE);" | docker compose exec -T db psql -U tracelab -d postgres | Out-Null
    Pop-Location
}
