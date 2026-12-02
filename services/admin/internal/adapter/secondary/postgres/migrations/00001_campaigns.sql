-- +goose Up
CREATE TABLE campaigns (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name            text NOT NULL,
    discount_percent integer NOT NULL CHECK (discount_percent BETWEEN 1 AND 99),
    skus            text[] NOT NULL DEFAULT '{}',
    active          boolean NOT NULL DEFAULT false,
    starts_at       timestamptz,
    ends_at         timestamptz,
    created_at      timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX campaigns_active_idx ON campaigns (active, created_at DESC);

-- Webhook-style deliveries are not needed here; campaigns are admin-managed.

-- +goose Down
DROP TABLE campaigns;
