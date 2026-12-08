-- Deterministic ~100,010 order_line performance dataset for Section 6 Reverse-Index Experiment.
-- Fixed seed: setseed(0.3170).
-- Includes multi-dish orders (OP000001..OP000010 order BOTH M1=1600 and M2=400, total=2000 cents)
-- where the SAME ingredient lot (L_RARE / L_COMMON) hits BOTH dishes of those orders,
-- validating that the multi-item API Q2 query deduplicates by order without double-counting totals.

SELECT setseed(0.3170);

INSERT INTO account (username, display_name, phone, role, password_hash) VALUES
    ('perf_stu', 'Perf Student', '13800009999', 'student', 'x'),
    ('perf_adm', 'Perf Admin', '13900009999', 'admin', 'x');

INSERT INTO store (id, name) VALUES
    ('S1', 'Perf Canteen');

INSERT INTO menu_item (id, store_id, name, price_cents) VALUES
    ('M1', 'S1', 'Perf Noodles', 1600),
    ('M2', 'S1', 'Perf Braised Egg', 400);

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

-- 10,000 kitchen batches for M1 (produced = 10 each) + 1 multi-item batch KM2_01 for M2 (produced = 10).
INSERT INTO kitchen_batch (id, item_id, produced, cooked_at)
SELECT 'KB' || lpad(g::text, 5, '0'), 'M1', 10,
       now() - ((10001 - g) || ' seconds')::interval
FROM generate_series(1, 10000) g
UNION ALL
VALUES ('KM2_01', 'M2', 10, now() - interval '10000 seconds');

-- Each M1 batch uses 2 regular lots; batches 1..2 + KM2_01 use L_RARE (20 orders, 30 portions);
-- batches 1..4000 + KM2_01 use L_COMMON (40,000 orders, 40,010 portions).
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
FROM generate_series(1, 4000) g
UNION ALL
VALUES
    ('KM2_01', 'L_RARE'),
    ('KM2_01', 'L_COMMON');

-- 100,000 completed orders.
INSERT INTO food_order (id, buyer, store_id, status, courier_id, created_at)
SELECT 'OP' || lpad(g::text, 6, '0'), 'perf_stu', 'S1', 'completed', 'D1',
       now() - ((100001 - g) || ' seconds')::interval
FROM generate_series(1, 100000) g;

-- 100,000 order_lines for M1 + 10 second-dish order_lines (M2) on OP000001..OP000010.
INSERT INTO order_line (order_id, item_id, qty, unit_cents)
SELECT 'OP' || lpad(g::text, 6, '0'), 'M1', 1, 1600
FROM generate_series(1, 100000) g;

INSERT INTO order_line (order_id, item_id, qty, unit_cents)
SELECT 'OP' || lpad(g::text, 6, '0'), 'M2', 1, 400
FROM generate_series(1, 10) g;

-- Servings: exact conservation (10 per M1 batch, 10 from KM2_01).
INSERT INTO serving (line_id, batch_id, qty)
SELECT l.id, 'KB' || lpad((((l.id - 1) / 10) + 1)::text, 5, '0'), 1
FROM order_line l
WHERE l.item_id = 'M1';

INSERT INTO serving (line_id, batch_id, qty)
SELECT l.id, 'KM2_01', 1
FROM order_line l
WHERE l.item_id = 'M2';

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
    IF line_count <> 100010 THEN
        RAISE EXCEPTION 'Expected 100010 order_lines, got %', line_count;
    END IF;
END $$;
