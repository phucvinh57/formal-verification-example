-- +goose Up
CREATE TABLE IF NOT EXISTS users (
    id           BIGSERIAL PRIMARY KEY,
    name         TEXT NOT NULL,
    role         TEXT NOT NULL DEFAULT 'customer',
    wallet_cents BIGINT NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS products (
    id          BIGSERIAL PRIMARY KEY,
    name        TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    category    TEXT NOT NULL,
    emoji       TEXT NOT NULL DEFAULT '📦',
    price_cents BIGINT NOT NULL,
    stock       INT NOT NULL DEFAULT 0,
    reserved    INT NOT NULL DEFAULT 0,
    active      BOOLEAN NOT NULL DEFAULT TRUE
);

CREATE TABLE IF NOT EXISTS cart_items (
    user_id    BIGINT NOT NULL REFERENCES users (id),
    product_id BIGINT NOT NULL REFERENCES products (id),
    quantity   INT NOT NULL,
    added_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, product_id)
);

CREATE TABLE IF NOT EXISTS coupons (
    id                 BIGSERIAL PRIMARY KEY,
    code               TEXT NOT NULL UNIQUE,
    kind               TEXT NOT NULL CHECK (kind IN ('percent', 'fixed')),
    value              BIGINT NOT NULL,
    min_subtotal_cents BIGINT NOT NULL DEFAULT 0,
    max_uses           INT NOT NULL,
    expires_at         TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS orders (
    id              BIGSERIAL PRIMARY KEY,
    user_id         BIGINT NOT NULL REFERENCES users (id),
    status          TEXT NOT NULL,
    subtotal_cents  BIGINT NOT NULL,
    discount_cents  BIGINT NOT NULL,
    total_cents     BIGINT NOT NULL,
    coupon_id       BIGINT REFERENCES coupons (id),
    idempotency_key TEXT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at      TIMESTAMPTZ NOT NULL
);
CREATE INDEX IF NOT EXISTS orders_user_key ON orders (user_id, idempotency_key);
CREATE INDEX IF NOT EXISTS orders_pending ON orders (expires_at) WHERE status = 'pending';

CREATE TABLE IF NOT EXISTS order_items (
    order_id    BIGINT NOT NULL REFERENCES orders (id),
    product_id  BIGINT NOT NULL REFERENCES products (id),
    name        TEXT NOT NULL,
    price_cents BIGINT NOT NULL,
    quantity    INT NOT NULL,
    PRIMARY KEY (order_id, product_id)
);

CREATE TABLE IF NOT EXISTS coupon_redemptions (
    id          BIGSERIAL PRIMARY KEY,
    coupon_id   BIGINT NOT NULL REFERENCES coupons (id),
    user_id     BIGINT NOT NULL REFERENCES users (id),
    order_id    BIGINT NOT NULL REFERENCES orders (id),
    released_at TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS coupon_redemptions_coupon ON coupon_redemptions (coupon_id, user_id);

CREATE TABLE IF NOT EXISTS payments (
    id           BIGSERIAL PRIMARY KEY,
    order_id     BIGINT NOT NULL REFERENCES orders (id),
    method       TEXT NOT NULL,
    amount_cents BIGINT NOT NULL,
    status       TEXT NOT NULL, -- processing, succeeded, failed, reversed
    provider_ref TEXT NOT NULL DEFAULT '',
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS payments_one_live_per_order
    ON payments (order_id) WHERE status IN ('processing', 'succeeded');

CREATE TABLE IF NOT EXISTS refunds (
    id           BIGSERIAL PRIMARY KEY,
    order_id     BIGINT NOT NULL REFERENCES orders (id),
    amount_cents BIGINT NOT NULL,
    status       TEXT NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS refunds_order ON refunds (order_id);

CREATE TABLE IF NOT EXISTS stock_movements (
    id         BIGSERIAL PRIMARY KEY,
    product_id BIGINT NOT NULL REFERENCES products (id),
    delta      INT NOT NULL,
    note       VARCHAR(60) NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS stock_movements_product ON stock_movements (product_id, id);

-- +goose Down
DROP TABLE stock_movements, refunds, payments, coupon_redemptions, order_items,
    orders, coupons, cart_items, products, users;
