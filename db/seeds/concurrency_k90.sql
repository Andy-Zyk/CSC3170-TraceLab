-- Lecture 18 Concurrency Control Experiment Seed:
-- Batch K90 has exactly 1 portion remaining.
-- Orders O901 and O902 both want 1 portion of M11 and already have courier D11 assigned.

INSERT INTO account (username, display_name, phone, role, password_hash) VALUES
    ('zhen001', 'Xuesheng Zhen', '13800000001', 'student', crypt('Zhen12345', gen_salt('bf'))),
    ('jia001', 'Laoshi Jia', '13900000002', 'admin', crypt('Jia12345', gen_salt('bf')));

INSERT INTO store (id, name) VALUES
    ('S11', 'Campus Noodle Shop');

INSERT INTO menu_item (id, store_id, name, price_cents) VALUES
    ('M11', 'S11', 'Vegetable Noodles', 1600);

INSERT INTO courier (id, name) VALUES
    ('D11', 'Courier D11');

INSERT INTO food_order (id, buyer, store_id, status, courier_id, created_at) VALUES
    ('O901', 'zhen001', 'S11', 'pending', 'D11', now() - interval '10 minutes'),
    ('O902', 'zhen001', 'S11', 'pending', 'D11', now() - interval '5 minutes');

INSERT INTO order_line (order_id, item_id, qty, unit_cents) VALUES
    ('O901', 'M11', 1, 1600),
    ('O902', 'M11', 1, 1600);

INSERT INTO ingredient_lot (id, name, supplier_label) VALUES
    ('L90', 'Fresh Greens (Concurrency Lot)', 'GreenFarm Lot-90');

INSERT INTO kitchen_batch (id, item_id, produced, cooked_at) VALUES
    ('K90', 'M11', 1, now() - interval '15 minutes');

INSERT INTO batch_input (batch_id, lot_id) VALUES
    ('K90', 'L90');
