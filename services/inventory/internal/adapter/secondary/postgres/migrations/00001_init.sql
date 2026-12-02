-- +goose Up
CREATE TABLE stock (
    sku        text PRIMARY KEY,
    available  integer NOT NULL CHECK (available >= 0),
    reserved   integer NOT NULL CHECK (reserved >= 0),
    version    bigint  NOT NULL DEFAULT 0,
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE reservations (
    reservation_id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    order_id       uuid NOT NULL,
    status         text NOT NULL CHECK (status IN ('active', 'released')),
    created_at     timestamptz NOT NULL DEFAULT now(),
    released_at    timestamptz
);

-- The one-active-reservation-per-order invariant: enforced by the database,
-- not by application code, so concurrent retries cannot double-reserve.
CREATE UNIQUE INDEX reservations_one_active_per_order
    ON reservations (order_id) WHERE status = 'active';

CREATE TABLE reservation_items (
    reservation_id uuid NOT NULL REFERENCES reservations (reservation_id) ON DELETE CASCADE,
    sku            text NOT NULL,
    quantity       integer NOT NULL CHECK (quantity > 0),
    PRIMARY KEY (reservation_id, sku)
);

-- +goose Down
DROP TABLE reservation_items;
DROP TABLE reservations;
DROP TABLE stock;
