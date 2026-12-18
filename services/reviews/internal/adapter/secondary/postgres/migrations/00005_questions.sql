-- +goose Up
-- Buyer Q&A (S5): questions land on a SKU, the merchant answers once;
-- both are public on the product card.
CREATE TABLE questions (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    sku         text NOT NULL,
    author      text NOT NULL,
    user_id     text NOT NULL DEFAULT '',
    text        text NOT NULL,
    answer_text text NOT NULL DEFAULT '',
    answered_at timestamptz,
    created_at  timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX idx_questions_sku ON questions (sku, created_at DESC);

-- +goose Down
DROP TABLE IF EXISTS questions;
