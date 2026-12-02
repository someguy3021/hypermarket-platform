-- +goose Up
CREATE TABLE notifications (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    order_id   uuid NOT NULL,
    event_type text NOT NULL,
    text       text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);

-- At-least-once outbox delivery deduplication: one feed entry per
// (order, event type).
ALTER TABLE notifications ADD CONSTRAINT notifications_order_event_key UNIQUE (order_id, event_type);

-- Keyset pagination walks (created_at, id) from the tail.
CREATE INDEX notifications_keyset_idx ON notifications (created_at DESC, id DESC);
CREATE INDEX notifications_order_idx ON notifications (order_id, created_at DESC, id DESC);

-- +goose Down
DROP TABLE notifications;
