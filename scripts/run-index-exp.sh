#!/usr/bin/env sh
set -eu

ROOT="$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)"
EXP_DB="tracelab_perf_exp"
RAW_DIR="$ROOT/experiments/raw"
mkdir -p "$RAW_DIR"

cd "$ROOT"

cleanup() {
  echo "Cleaning up isolated temporary database '$EXP_DB'..."
  docker compose exec -T db psql -U tracelab -d postgres -c "DROP DATABASE IF EXISTS $EXP_DB WITH (FORCE);" >/dev/null 2>&1 || true
}
trap cleanup EXIT

echo "Ensuring PostgreSQL is running (live 'tracelab' database will NOT be modified)..."
docker compose up -d --wait

echo "Creating isolated temporary database '$EXP_DB'..."
docker compose exec -T db psql -v ON_ERROR_STOP=1 -U tracelab -d postgres \
  -c "DROP DATABASE IF EXISTS $EXP_DB WITH (FORCE); CREATE DATABASE $EXP_DB;" >/dev/null

echo "Loading schema (without reverse indexes) and 100,010-row multi-item perf dataset..."
docker compose exec -T db psql -v ON_ERROR_STOP=1 -U tracelab -d "$EXP_DB" < db/01_schema.sql >/dev/null
docker compose exec -T db psql -v ON_ERROR_STOP=1 -U tracelab -d "$EXP_DB" \
  -c "DROP INDEX IF EXISTS idx_batch_input_lot_batch, idx_serving_batch_line;" >/dev/null
docker compose exec -T db psql -v ON_ERROR_STOP=1 -U tracelab -d "$EXP_DB" < db/perf/gen_perf.sql >/dev/null
docker compose exec -T db psql -v ON_ERROR_STOP=1 -U tracelab -d "$EXP_DB" -c "ANALYZE;" >/dev/null

run_case() {
  phase="$1"
  lot="$2"
  out="$RAW_DIR/${phase}_${lot}.txt"
  echo "Running $phase for $lot..."
  q="SELECT o.id AS order_id, o.status,
       string_agg(DISTINCT i.name, ', ' ORDER BY i.name) AS dish,
       COALESCE((SELECT SUM(ol.qty::bigint * ol.unit_cents) FROM order_line ol WHERE ol.order_id = o.id), 0) AS total_cents,
       sum(v.qty) AS portions,
       json_agg(json_build_object('batch', v.batch_id, 'item', l.item_id, 'dish', i.name, 'qty', v.qty) ORDER BY v.batch_id, l.item_id) AS paths
FROM batch_input b
JOIN serving v ON v.batch_id = b.batch_id
JOIN order_line l ON l.id = v.line_id
JOIN food_order o ON o.id = l.order_id
JOIN menu_item i ON i.id = l.item_id
WHERE b.lot_id = '$lot'
GROUP BY o.id, o.status
ORDER BY o.id"

  # Warm buffer pool once, then measure.
  docker compose exec -T db psql -v ON_ERROR_STOP=1 -U tracelab -d "$EXP_DB" -c "EXPLAIN (ANALYZE, BUFFERS) $q;" >/dev/null
  {
    docker compose exec -T db psql -v ON_ERROR_STOP=1 -U tracelab -d "$EXP_DB" -c "EXPLAIN (ANALYZE, BUFFERS) $q;"
    printf "\n--- Result Set Check ---\n"
    docker compose exec -T db psql -v ON_ERROR_STOP=1 -U tracelab -d "$EXP_DB" -c "SELECT count(*) AS affected_orders, COALESCE(sum(portions), 0) AS total_portions, COALESCE(sum(total_cents), 0) AS sum_order_total_cents FROM ($q) sub;"
    docker compose exec -T db psql -v ON_ERROR_STOP=1 -U tracelab -d "$EXP_DB" -c "SELECT order_id, dish, total_cents, portions FROM ($q) sub WHERE order_id = 'OP000001';"
  } > "$out"
}

run_case baseline L_RARE
run_case baseline L_COMMON

echo "Creating reverse composite indexes and running ANALYZE..."
docker compose exec -T db psql -v ON_ERROR_STOP=1 -U tracelab -d "$EXP_DB" \
  -c "CREATE INDEX idx_batch_input_lot_batch ON batch_input (lot_id, batch_id); CREATE INDEX idx_serving_batch_line ON serving (batch_id, line_id); ANALYZE;" >/dev/null

run_case indexed L_RARE
run_case indexed L_COMMON

echo "Index experiment complete. Raw plans saved under experiments/raw/."
