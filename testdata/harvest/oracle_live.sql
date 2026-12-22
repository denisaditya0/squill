-- Live schema fixture for Oracle harvest parity (run as the target user).
CREATE TABLE users (
    id         NUMBER(10,0) PRIMARY KEY,
    email      VARCHAR2(255) NOT NULL,
    created_at TIMESTAMP(6) WITH TIME ZONE NOT NULL,
    notes      CLOB
);

CREATE TABLE docs (
    id   NUMBER PRIMARY KEY,
    body BLOB
);
