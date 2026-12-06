INSERT INTO account VALUES
 ('zhen001','Xuesheng Zhen','student',crypt('Zhen12345',gen_salt('bf'))),
 ('jia001','Laoshi Jia','admin',crypt('Jia12345',gen_salt('bf')));
INSERT INTO store VALUES ('S11','校园面馆'),('S12','校园食堂');
INSERT INTO menu_item VALUES ('M11','S11','时蔬面',1600),('M12','S12','鸡肉饭',1800);
INSERT INTO courier VALUES ('D11');
INSERT INTO food_order(id,buyer,store_id,status,courier_id) VALUES
 ('O501','zhen001','S11','delivery','D11'),('O502','zhen001','S12','pending',NULL);
INSERT INTO order_line(order_id,item_id,qty,unit_cents) VALUES
 ('O501','M11',1,1600),('O502','M12',1,1800);
INSERT INTO ingredient_lot VALUES ('L17','本次到货青菜'),('L18','上次到货青菜'),('L19','鸡肉');
INSERT INTO kitchen_batch VALUES ('K30','M11',1),('K31','M11',1),('K32','M11',1),('K33','M12',8);
INSERT INTO batch_input VALUES ('K30','L18'),('K31','L17'),('K32','L17'),('K33','L19');
INSERT INTO serving SELECT id,'K30',1 FROM order_line WHERE order_id='O501';
