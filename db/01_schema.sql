CREATE EXTENSION pgcrypto;
CREATE TABLE account (
    username text PRIMARY KEY, display_name text NOT NULL,
    role text NOT NULL CHECK (role IN ('student','admin')), password_hash text NOT NULL
);
CREATE TABLE store (id text PRIMARY KEY, name text NOT NULL);
CREATE TABLE menu_item (
    id text PRIMARY KEY, store_id text NOT NULL REFERENCES store, name text NOT NULL,
    price_cents integer NOT NULL CHECK (price_cents >= 0)
);
CREATE TABLE courier (id text PRIMARY KEY);
CREATE SEQUENCE order_no START 503;
CREATE TABLE food_order (
    id text PRIMARY KEY DEFAULT ('O' || nextval('order_no')),
    buyer text NOT NULL REFERENCES account, store_id text NOT NULL REFERENCES store,
    status text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','delivery','completed')),
    courier_id text REFERENCES courier, CHECK (status='pending' OR courier_id IS NOT NULL)
);
CREATE TABLE order_line (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, order_id text NOT NULL REFERENCES food_order,
    item_id text NOT NULL REFERENCES menu_item, qty integer NOT NULL CHECK(qty>0),
    unit_cents integer NOT NULL CHECK(unit_cents>=0), UNIQUE(order_id)
);
CREATE TABLE ingredient_lot (id text PRIMARY KEY, name text NOT NULL);
CREATE TABLE kitchen_batch (
    id text PRIMARY KEY, item_id text NOT NULL REFERENCES menu_item,
    produced integer NOT NULL CHECK(produced>0)
);
CREATE TABLE batch_input (
    batch_id text REFERENCES kitchen_batch, lot_id text REFERENCES ingredient_lot, PRIMARY KEY(batch_id,lot_id)
);
CREATE TABLE serving (
    line_id bigint REFERENCES order_line, batch_id text REFERENCES kitchen_batch,
    qty integer NOT NULL CHECK(qty>0), PRIMARY KEY(line_id,batch_id)
);
CREATE INDEX ON batch_input(lot_id,batch_id);
CREATE INDEX ON serving(batch_id,line_id);
CREATE VIEW available_batch AS
SELECT b.id,b.item_id,b.produced-COALESCE(sum(s.qty),0) AS remaining
FROM kitchen_batch b LEFT JOIN serving s ON s.batch_id=b.id GROUP BY b.id;
