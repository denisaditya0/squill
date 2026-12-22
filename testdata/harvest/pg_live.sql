-- Live schema fixture for the Codegen live workflow. Mirrors
-- testdata/harvest/pg.tsv / testdata/codegen/schema.json closely enough that
-- harvest must generate the committed golden schema.go.
CREATE EXTENSION IF NOT EXISTS ltree;
CREATE SCHEMA IF NOT EXISTS audit;

CREATE TABLE public.users (
    id           bigint         GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    email        text           NOT NULL,
    display_name varchar(120),
    created_at   timestamptz    NOT NULL,
    meta         jsonb,
    score        numeric(12,2)
);

CREATE TABLE public.user_events (
    id      uuid   NOT NULL PRIMARY KEY,
    user_id bigint NOT NULL REFERENCES public.users (id) ON DELETE CASCADE,
    payload jsonb  NOT NULL
);

CREATE TABLE public.documents (
    id   bigserial PRIMARY KEY,
    path ltree     NOT NULL,
    tags text[]
);
