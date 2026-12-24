-- +goose Up
-- One order per customer and idempotency key. Orders that already share a key are
-- all kept, but only the first one keeps the key.
UPDATE orders o SET idempotency_key = NULL
WHERE EXISTS (SELECT 1 FROM orders first
    WHERE first.user_id = o.user_id AND first.idempotency_key = o.idempotency_key AND first.id < o.id);
DROP INDEX orders_user_key;
CREATE UNIQUE INDEX orders_user_key ON orders (user_id, idempotency_key);

DELETE FROM cart_items WHERE quantity < 1;
ALTER TABLE cart_items ADD CONSTRAINT cart_items_quantity_positive CHECK (quantity >= 1);

CREATE INDEX payments_reversing ON payments (id) WHERE status = 'reversing';

-- +goose Down
DROP INDEX payments_reversing;
ALTER TABLE cart_items DROP CONSTRAINT cart_items_quantity_positive;
DROP INDEX orders_user_key;
CREATE INDEX orders_user_key ON orders (user_id, idempotency_key);
