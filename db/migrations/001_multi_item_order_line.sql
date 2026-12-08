-- Idempotent, non-destructive migration for upgrading an existing prototype PostgreSQL volume
-- (which had single-item UNIQUE(order_id) on order_line) to multi-item UNIQUE(order_id, item_id).
-- Preserves all existing accounts, stores, orders, order lines, batches, and servings.

DO $$
DECLARE
    con_name text;
BEGIN
    -- Drop any existing single-column UNIQUE constraint on order_line(order_id).
    FOR con_name IN
        SELECT c.conname
        FROM pg_constraint c
        JOIN pg_class t ON t.oid = c.conrelid
        JOIN pg_namespace n ON n.oid = t.relnamespace
        WHERE n.nspname = current_schema()
          AND t.relname = 'order_line'
          AND c.contype = 'u'
          AND (
              SELECT array_agg(a.attname::text ORDER BY u.ord)
              FROM unnest(c.conkey) WITH ORDINALITY AS u(attnum, ord)
              JOIN pg_attribute a ON a.attrelid = t.oid AND a.attnum = u.attnum
          ) = ARRAY['order_id']
    LOOP
        EXECUTE format('ALTER TABLE order_line DROP CONSTRAINT %I', con_name);
    END LOOP;

    -- Add composite UNIQUE(order_id, item_id) if not already present.
    IF NOT EXISTS (
        SELECT 1
        FROM pg_constraint c
        JOIN pg_class t ON t.oid = c.conrelid
        JOIN pg_namespace n ON n.oid = t.relnamespace
        WHERE n.nspname = current_schema()
          AND t.relname = 'order_line'
          AND c.contype = 'u'
          AND (
              SELECT array_agg(a.attname::text ORDER BY u.ord)
              FROM unnest(c.conkey) WITH ORDINALITY AS u(attnum, ord)
              JOIN pg_attribute a ON a.attrelid = t.oid AND a.attnum = u.attnum
          ) = ARRAY['order_id', 'item_id']
    ) THEN
        ALTER TABLE order_line
            ADD CONSTRAINT order_line_order_id_item_id_key UNIQUE (order_id, item_id);
    END IF;
END $$;
