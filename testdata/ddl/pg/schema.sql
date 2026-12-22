-- Codegen DDL fixture: mirrors testdata/codegen/schema.json.
-- Parsed by ParseDDL (docs/codegen.md §DDL subset) and must generate the same
-- schema.go as the JSON pipeline, so both sources stay in lockstep.

CREATE SCHEMA IF NOT EXISTS audit;

CREATE INDEX users_email_idx ON public.users (email);

CREATE TABLE IF NOT EXISTS public.users (
    id           bigint         GENERATED ALWAYS AS IDENTITY,
    email        text           NOT NULL,
    display_name varchar(120),
    created_at   timestamptz    NOT NULL,
    meta         jsonb,
    score        numeric(12,2),
    CONSTRAINT users_pkey PRIMARY KEY (id),
    UNIQUE (email)
);

CREATE TABLE user_events (
    id      uuid   NOT NULL PRIMARY KEY,
    user_id bigint NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    payload jsonb  NOT NULL
);

CREATE TABLE documents (
    id   bigserial PRIMARY KEY,
    path ltree     NOT NULL,
    tags text[]
);

COMMENT ON TABLE users IS 'fixture';

DROP TABLE IF EXISTS scratch;
