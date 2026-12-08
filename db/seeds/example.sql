-- Example Set seed data calibrated to CSC3170 Example Set (pages 6-7, F01-F25 & F-E1-F-E4).
-- Only the administrator account (jia001) is pre-created; student zhen001 is registered in F01.

INSERT INTO account (username, display_name, phone, role, password_hash) VALUES
    ('jia001', 'Laoshi Jia', '', 'admin', crypt('Jia12345', gen_salt('bf')));

INSERT INTO store (id, name) VALUES
    ('S01', 'Campus Noodle Shop'),
    ('S02', 'Campus Canteen');

INSERT INTO menu_item (id, store_id, name, price_cents) VALUES
    ('M01', 'S01', 'Beef Noodles', 1200),
    ('M02', 'S02', 'Chicken Rice', 1500);

INSERT INTO courier (id, name) VALUES
    ('D01', 'Courier D01');

INSERT INTO ingredient_lot (id, name, supplier_label) VALUES
    ('L01', 'Beef Chuck', 'CampusMeat Lot-01'),
    ('L02', 'Chicken Breast', 'CampusPoultry Lot-02');

INSERT INTO kitchen_batch (id, item_id, produced, cooked_at) VALUES
    ('K01', 'M01', 20, now() - interval '20 minutes'),
    ('K02', 'M02', 20, now() - interval '15 minutes');

INSERT INTO batch_input (batch_id, lot_id) VALUES
    ('K01', 'L01'),
    ('K02', 'L02');
