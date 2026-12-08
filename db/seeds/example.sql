-- Example Set seed data (aligned with CSC3170 Example Set F01-F25 & F-E1-F-E4).
-- Admin account is pre-seeded; students register via F01 (or use demo login).

INSERT INTO account (username, display_name, phone, role, password_hash) VALUES
    ('admin001', 'Example Admin', '13900001001', 'admin', crypt('Admin12345', gen_salt('bf')));

INSERT INTO store (id, name) VALUES
    ('S01', 'South Canteen'),
    ('S02', 'North Cafe');

INSERT INTO menu_item (id, store_id, name, price_cents) VALUES
    ('M01', 'S01', 'Braised Beef Rice', 1200),
    ('M02', 'S01', 'Soy Milk', 400),
    ('M03', 'S02', 'Roast Chicken Pasta', 1800);

INSERT INTO courier (id, name) VALUES
    ('C01', 'Courier C01'),
    ('C02', 'Courier C02');

INSERT INTO ingredient_lot (id, name, supplier_label) VALUES
    ('L01', 'Beef Chuck', 'CampusMeat Lot-01'),
    ('L02', 'Organic Soybeans', 'BeanFarm Lot-02'),
    ('L03', 'Chicken Breast', 'CampusPoultry Lot-03');

INSERT INTO kitchen_batch (id, item_id, produced, cooked_at) VALUES
    ('K01', 'M01', 20, now() - interval '20 minutes'),
    ('K02', 'M02', 20, now() - interval '15 minutes'),
    ('K03', 'M03', 20, now() - interval '10 minutes');

INSERT INTO batch_input (batch_id, lot_id) VALUES
    ('K01', 'L01'),
    ('K02', 'L02'),
    ('K03', 'L03');
