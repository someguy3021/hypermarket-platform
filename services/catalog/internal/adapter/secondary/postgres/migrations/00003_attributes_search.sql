-- +goose Up
-- Ozon-style taxonomy + hybrid search schema (roadmap stage E1).
--
-- Extensions: pg_trgm ships in postgres contrib; `vector` requires the
-- pgvector-enabled image (compose uses pgvector/pgvector:pg17 — the plain
-- postgres:17-alpine image has no pgvector, plan-B switch recorded in the
-- roadmap risk table).

CREATE EXTENSION IF NOT EXISTS pg_trgm;
CREATE EXTENSION IF NOT EXISTS vector;

-- Category tree: roots have parent_id NULL. Subtree membership is resolved
-- with a recursive CTE at query time (the tree is small; ltree would be
-- overkill and adds an extension dependency for nothing).
CREATE TABLE categories (
    id        uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    parent_id uuid REFERENCES categories (id) ON DELETE CASCADE,
    slug      text NOT NULL UNIQUE,
    title     text NOT NULL
);

CREATE INDEX categories_parent_idx ON categories (parent_id);

-- Attribute definitions attach to a category node and are inherited by its
-- subtree: a category's effective defs = its own defs + every ancestor's.
CREATE TABLE attribute_defs (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    category_id uuid NOT NULL REFERENCES categories (id) ON DELETE CASCADE,
    key         text NOT NULL,
    title       text NOT NULL,
    type        text NOT NULL CHECK (type IN ('string', 'number', 'enum', 'bool')),
    unit        text NOT NULL DEFAULT '',
    required    boolean NOT NULL DEFAULT false,
    filterable  boolean NOT NULL DEFAULT false,
    enum_values text[] NOT NULL DEFAULT '{}',
    UNIQUE (category_id, key)
);

-- Typed attribute values on SKUs (EAV-normalized; exactly one value column
-- is meaningful, chosen by the def's type).
CREATE TABLE product_attributes (
    product_id       uuid NOT NULL REFERENCES products (id) ON DELETE CASCADE,
    attribute_def_id uuid NOT NULL REFERENCES attribute_defs (id) ON DELETE CASCADE,
    value_string     text,
    value_number     double precision,
    value_bool       boolean,
    UNIQUE (product_id, attribute_def_id),
    CHECK (
        (value_string IS NOT NULL)::int
      + (value_number IS NOT NULL)::int
      + (value_bool IS NOT NULL)::int
        <= 1
    )
);

CREATE INDEX product_attributes_def_string_idx
    ON product_attributes (attribute_def_id, value_string);
CREATE INDEX product_attributes_def_number_idx
    ON product_attributes (attribute_def_id, value_number);
CREATE INDEX product_attributes_def_bool_idx
    ON product_attributes (attribute_def_id, value_bool);

-- The tree node this product belongs to (backfilled from the flat `category`
-- column by the seed migration; new rows keep both in sync at the adapter).
ALTER TABLE products ADD COLUMN category_id uuid REFERENCES categories (id);

-- Hybrid search: lexical via the russian text-search config (stems
-- "коврики"→"коврик"), typo tolerance via trigram similarity on the
-- short text (title+brand), semantics via a pgvector embedding
-- (harrier-oss-v1-0.6b / Qwen3-Embedding-0.6B / BGE-M3 — all 1024-dim,
-- see roadmap stage E2.2).
ALTER TABLE products ADD COLUMN search_vector tsvector
    GENERATED ALWAYS AS (
        to_tsvector('russian', coalesce(title, '') || ' ' || coalesce(brand, '')
            || ' ' || coalesce(description, ''))
    ) STORED;
ALTER TABLE products ADD COLUMN embedding vector(1024);

CREATE INDEX products_search_vector_idx ON products USING GIN (search_vector);
CREATE INDEX products_trgm_idx ON products
    USING GIN ((lower(title || ' ' || brand)) gin_trgm_ops);
CREATE INDEX products_embedding_idx ON products
    USING hnsw (embedding vector_cosine_ops);

-- +goose Down
DROP INDEX IF EXISTS products_embedding_idx;
DROP INDEX IF EXISTS products_trgm_idx;
DROP INDEX IF EXISTS products_search_vector_idx;
ALTER TABLE products DROP COLUMN IF EXISTS embedding;
ALTER TABLE products DROP COLUMN IF EXISTS search_vector;
ALTER TABLE products DROP COLUMN IF EXISTS category_id;
DROP TABLE IF EXISTS product_attributes;
DROP TABLE IF EXISTS attribute_defs;
DROP TABLE IF EXISTS categories;
DROP EXTENSION IF EXISTS vector;
DROP EXTENSION IF EXISTS pg_trgm;
