-- +goose Up
CREATE TABLE order_events_ingested (
    delivery_id text PRIMARY KEY,
    ingested_at timestamptz NOT NULL DEFAULT now()
);

-- Daily aggregates per status; revenue counts charged orders only at the
-- dashboard layer (this table keeps raw per-status order+revenue sums).
CREATE TABLE analytics_daily (
    day           date NOT NULL,
    status        text NOT NULL,
    orders        bigint NOT NULL DEFAULT 0,
    revenue_minor bigint NOT NULL DEFAULT 0,
    updated_at    timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (day, status)
);

-- +goose Down
DROP TABLE analytics_daily;
DROP TABLE order_events_ingested;
