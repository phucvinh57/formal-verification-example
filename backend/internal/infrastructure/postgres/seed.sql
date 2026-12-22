INSERT INTO users (name, role, wallet_cents) VALUES
    ('Alice', 'customer', 50000),
    ('Bob', 'customer', 20000),
    ('Carol', 'customer', 100000),
    ('Dana', 'admin', 0);

INSERT INTO products (name, description, category, emoji, price_cents, stock) VALUES
    ('Mechanical Keyboard', 'Hot-swappable switches and a solid aluminium case.', 'Electronics', '⌨️', 8999, 25),
    ('Wireless Mouse', 'Quiet clicks and three months on a single charge.', 'Electronics', '🖱️', 3495, 40),
    ('Studio Headphones', 'Closed-back sound for long listening sessions.', 'Electronics', '🎧', 12900, 12),
    ('Desk Lamp', 'Warm to cool light with a dimmer you can reach.', 'Home', '💡', 4250, 18),
    ('Ceramic Mug', 'Holds 350 ml and survives the dishwasher.', 'Home', '☕', 1299, 60),
    ('House Plant', 'Hard to kill, easy to love.', 'Home', '🪴', 1850, 15),
    ('Canvas Backpack', 'Fits a 15-inch laptop and a rainy day.', 'Accessories', '🎒', 6400, 20),
    ('Analog Watch', 'Limited run with a sapphire glass face.', 'Accessories', '⌚', 15900, 5),
    ('Sunglasses', 'Polarised lenses in a light frame.', 'Accessories', '🕶️', 2799, 30),
    ('Notebook Set', 'Three dotted notebooks that lie flat.', 'Stationery', '📓', 1599, 50),
    ('Fountain Pen', 'A fine steel nib and a refillable converter.', 'Stationery', '🖋️', 4999, 10),
    ('Puzzle, 1000 pieces', 'A foggy harbour that will test your patience.', 'Games', '🧩', 2199, 22);

INSERT INTO stock_movements (product_id, delta, note)
SELECT id, stock, 'Opening stock' FROM products;

INSERT INTO coupons (code, kind, value, min_subtotal_cents, max_uses, expires_at) VALUES
    ('SAVE10', 'percent', 10, 0, 1000, NULL),
    ('WELCOME20', 'fixed', 2000, 0, 1000, NULL),
    ('BIG25', 'percent', 25, 10000, 100, NULL),
    ('FLASH50', 'percent', 50, 0, 3, NULL),
    ('SUMMER', 'percent', 15, 0, 1000, '2024-09-01');
