-- +goose Up
-- One payment per order; the partial unique index makes a second charged
-- row impossible at the storage level.
CREATE TABLE payments (
    order_id     uuid PRIMARY KEY,
    status       text NOT NULL CHECK (status IN ('pending', 'charged', 'declined', 'refunded')),
    amount_minor bigint NOT NULL CHECK (amount_minor >= 0),
    currency     char(3) NOT NULL DEFAULT 'RUB',
    tx_id        text,
    attempts     integer NOT NULL DEFAULT 0,
    updated_at   timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX payments_status_idx ON payments (status, updated_at DESC);

CREATE TABLE webhook_deliveries (
    delivery_id text PRIMARY KEY,
    order_id    uuid NOT NULL,
    status      text NOT NULL,
    tx_id       text,
    created_at  timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE webhook_deliveries;
DROP TABLE payments;
