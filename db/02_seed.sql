INSERT INTO account (username, display_name, phone, role, password_hash) VALUES
    ('zhen001', 'Xuesheng Zhen', '13800000001', 'student', crypt('Zhen12345', gen_salt('bf'))),
    ('jia001', 'Laoshi Jia', '13900000002', 'admin', crypt('Jia12345', gen_salt('bf')));

INSERT INTO store (id, name) VALUES
    ('S11', 'Campus Noodle Shop'),
    ('S12', 'Campus Canteen');

INSERT INTO menu_item (id, store_id, name, price_cents) VALUES
    ('M11', 'S11', 'Vegetable Noodles', 1600),
    ('M13', 'S11', 'Braised Egg', 400),
    ('M12', 'S12', 'Chicken Rice', 1800),
    ('M14', 'S12', 'Iced Lemon Tea', 600);

INSERT INTO courier (id, name) VALUES
    ('D11', 'Courier D11');

INSERT INTO food_order (id, buyer, store_id, status, courier_id, created_at) VALUES
    ('O501', 'zhen001', 'S11', 'delivery', 'D11', now() - interval '40 minutes'),
    ('O502', 'zhen001', 'S12', 'pending', NULL, now() - interval '20 minutes');

INSERT INTO order_line (order_id, item_id, qty, unit_cents) VALUES
    ('O501', 'M11', 1, 1600),
    ('O502', 'M12', 1, 1800);

INSERT INTO ingredient_lot (id, name, supplier_label) VALUES
    ('L17', 'Fresh Greens (Current Lot)', 'GreenFarm Lot-17'),
    ('L18', 'Fresh Greens (Previous Lot)', 'GreenFarm Lot-18'),
    ('L19', 'Chicken', 'CampusPoultry Lot-19'),
    ('L20', 'Free-Range Eggs', 'EggFarm Lot-20'),
    ('L21', 'Fresh Lemons', 'CitrusCo Lot-21');

INSERT INTO kitchen_batch (id, item_id, produced, cooked_at) VALUES
    ('K30', 'M11', 1, now() - interval '45 minutes'),
    ('K31', 'M11', 1, now() - interval '15 minutes'),
    ('K32', 'M11', 1, now() - interval '10 minutes'),
    ('K34', 'M13', 10, now() - interval '8 minutes'),
    ('K33', 'M12', 8, now() - interval '5 minutes'),
    ('K35', 'M14', 10, now() - interval '3 minutes');

INSERT INTO batch_input (batch_id, lot_id) VALUES
    ('K30', 'L18'),
    ('K31', 'L17'),
    ('K32', 'L17'),
    ('K34', 'L20'),
    ('K33', 'L19'),
    ('K35', 'L21');

INSERT INTO serving (line_id, batch_id, qty)
SELECT id, 'K30', 1 FROM order_line WHERE order_id = 'O501';
