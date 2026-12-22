-- Live schema fixture for the Codegen live SQLite job.
CREATE TABLE people (
    id       INTEGER PRIMARY KEY,
    name     TEXT NOT NULL,
    nickname VARCHAR(30),
    payload  BLOB,
    score    REAL
);

CREATE TABLE documents (
    id   INTEGER PRIMARY KEY,
    body TEXT
);
