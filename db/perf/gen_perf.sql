-- Deterministic ~100,000 order_line performance dataset for Section 6 Reverse-Index Experiment.
-- Fixed seed: setseed(0.3170).
-- Creates:
--   - 200 ingredient lots + L_RARE (high selectivity, ~0.02%) + L_COMMON (low selectivity, ~40%)
--   - 10,000 kitchen batches (each produced = 10 portions)
--   - 100,000 completed orders & 100,000 order_lines & 100,000 serving rows (10 per batch, exact conservation)

SELECT setseed(0.3170);

INSERT INTO account (username, display_name, phone, role, password_hash) VALUES
    ('perf_stu', 'Perf Student', '13800009999', 'student', 'x'),
    ('perf_adm', 'Perf Admin', '13900009999', 'admin', 'x');

INSERT INTO store (id, name) VALUES
    ('S1', 'Perf Canteen');

INSERT INTO menu_item (id, store_id, name, price_cents) VALUES
    ('M1', 'S1', 'Perf Noodles', 1600);

INSERT INTO courier (id, name) VALUES
    ('D1', 'Perf Courier');

-- 200 regular lots + 2 benchmark lots (L_RARE and L_COMMON).
INSERT INTO ingredient_lot (id, name, supplier_label)
SELECT 'L' || lpad(g::text, 4, '0'), 'Ingredient ' || g, 'Supplier-' || (g % 20)
FROM generate_series(1, 200) g
UNION ALL
VALUES
    ('L_RARE', 'Rare Spice Lot (High Selectivity)', 'RareFarm-01'),
    ('L_COMMON', 'Common Base Oil Lot (Low Selectivity)', 'BulkOil-01');

-- 10,000 kitchen batches, each producing 10 portions.
INSERT INTO kitchen_batch (id, item_id, produced, cooked_at)
SELECT 'KB' || lpad(g::text, 5, '0'), 'M1', 10,
       now() - ((10001 - g) || ' seconds')::interval
FROM generate_series(1, 10000) g;

-- Each batch uses 2 regular lots; batches 1..2 use L_RARE (20 orders = 0.02%);
-- batches 1..4000 use L_COMMON (40,000 orders = 40%).
INSERT INTO batch_input (batch_id, lot_id)
SELECT 'KB' || lpad(g::text, 5, '0'), 'L' || lpad(((g % 200) + 1)::text, 4, '0')
FROM generate_series(1, 10000) g
UNION ALL
SELECT 'KB' || lpad(g::text, 5, '0'), 'L' || lpad((((g + 37) % 200) + 1)::text, 4, '0')
FROM generate_series(1, 10000) g
UNION ALL
SELECT 'KB' || lpad(g::text, 5, '0'), 'L_RARE'
FROM generate_series(1, 2) g
UNION ALL
SELECT 'KB' || lpad(g::text, 5, '0'), 'L_COMMON'
FROM generate_series(1, 4000) g;

-- 100,000 orders, 100,000 order_lines, 100,000 serving rows (10 orders per batch -> exact conservation).
INSERT INTO food_order (id, buyer, store_id, status, courier_id, created_at)
SELECT 'OP' || lpad(g::text, 6, '0'), 'perf_stu', 'S1', 'completed', 'D1',
       now() - ((100001 - g) || ' seconds')::interval
FROM generate_series(1, 100000) g;

INSERT INTO order_line (order_id, item_id, qty, unit_cents)
SELECT 'OP' || lpad(g::text, 6, '0'), 'M1', 1, 1600
FROM generate_series(1, 100000) g;

INSERT INTO serving (line_id, batch_id, qty)
SELECT l.id, 'KB' || lpad((((l.id - 1) / 10) + 1)::text, 5, '0'), 1
FROM order_line l;

-- Conservation & integrity verification (must return 0 violations).
DO $$
DECLARE
    oversold integer;
    line_count integer;
BEGIN
    SELECT count(*) INTO oversold FROM available_batch WHERE remaining < 0;
    SELECT count(*) INTO line_count FROM order_line;
    IF oversold > 0 THEN
        RAISE EXCEPTION 'Batch conservation violated: % batches oversold', oversold;
    END IF;
    IF line_count <> 100000 THEN
        RAISE EXCEPTION 'Expected 100000 order_lines, got %', line_count;
    END IF;
END $$;
