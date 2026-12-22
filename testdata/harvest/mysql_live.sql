-- Live schema fixture for MySQL harvest parity.
CREATE TABLE users (
    id         BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
    email      VARCHAR(120)    NOT NULL,
    age        TINYINT UNSIGNED NULL,
    role       ENUM('admin','user') NOT NULL,
    meta       JSON NULL,
    created_at TIMESTAMP       NOT NULL DEFAULT CURRENT_TIMESTAMP
);
