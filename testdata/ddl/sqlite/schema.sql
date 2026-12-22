CREATE TABLE people (
    id       INTEGER PRIMARY KEY,
    name     TEXT NOT NULL,
    nickname VARCHAR(30),
    payload  BLOB,
    score    REAL CHECK (score >= 0)
) STRICT;

CREATE TABLE documents (
    id   INTEGER PRIMARY KEY,
    body TEXT,
    UNIQUE (body)
) WITHOUT ROWID;