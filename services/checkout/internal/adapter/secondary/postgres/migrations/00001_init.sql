-- +goose Up
CREATE TABLE orders (
    id              uuid PRIMARY KEY,
    idempotency_key text NOT NULL,
    user_id         text NOT NULL DEFAULT '',
    status          text NOT NULL CHECK (status IN ('pending', 'reserved', 'paid', 'cancelled', 'failed')),
    total_minor     bigint NOT NULL CHECK (total_minor >= 0),
    currency        char(3) NOT NULL DEFAULT 'RUB',
    failure_reason  text,
    insufficient    jsonb,
    payment_tx_id   text,
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now()
);

-- Retry-safety: one logical order per idempotency key, enforced by the DB.
ALTER TABLE orders ADD CONSTRAINT orders_idempotency_key_key UNIQUE (idempotency_key);
CREATE INDEX orders_user_created_idx ON orders (user_id, created_at DESC);

CREATE TABLE order_items (
    order_id         uuid NOT NULL REFERENCES orders (id) ON DELETE CASCADE,
    sku              text NOT NULL,
    title            text NOT NULL,
    quantity         integer NOT NULL CHECK (quantity > 0),
    unit_price_minor bigint NOT NULL CHECK (unit_price_minor >= 0),
    currency         char(3) NOT NULL,
    PRIMARY KEY (order_id, sku)
);

-- Transactional outbox (published by the stage-3 Kafka relay).
CREATE TABLE outbox (
    id           bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    aggregate_id text NOT NULL,
    event_type   text NOT NULL,
    payload      jsonb NOT NULL,
    created_at   timestamptz NOT NULL DEFAULT now(),
    published_at timestamptz
);
CREATE INDEX outbox_unpublished_idx ON outbox (id) WHERE published_at IS NULL;

-- +goose Down
DROP TABLE outbox;
DROP TABLE order_items;
DROP TABLE orders;
