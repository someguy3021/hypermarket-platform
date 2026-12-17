-- +goose Up
-- Phase E (UGC): helpful votes and identity-bound authors.
ALTER TABLE reviews ADD COLUMN user_id text NOT NULL DEFAULT '';

CREATE TABLE review_votes (
    review_id uuid NOT NULL REFERENCES reviews (id) ON DELETE CASCADE,
    voter     text NOT NULL,
    PRIMARY KEY (review_id, voter)
);

-- +goose Down
DROP TABLE review_votes;
ALTER TABLE reviews DROP COLUMN IF EXISTS user_id;
