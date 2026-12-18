-- +goose Up
-- Link merchants to platform users (seller cabinet identity).
ALTER TABLE merchants ADD COLUMN user_id text NOT NULL DEFAULT '';

CREATE INDEX merchants_user_idx ON merchants (user_id) WHERE user_id <> '';

-- +goose Down
DROP INDEX IF EXISTS merchants_user_idx;
ALTER TABLE merchants DROP COLUMN IF EXISTS user_id;
