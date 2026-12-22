USE app;

CREATE TABLE users (
    id         BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
    email      VARCHAR(120)    NOT NULL,
    age        TINYINT UNSIGNED NULL,
    role       ENUM('admin','user') NOT NULL,
    meta       JSON NULL,
    created_at TIMESTAMP       NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT fk_role FOREIGN KEY (role) REFERENCES roles (role) ON DELETE SET NULL ON UPDATE CASCADE,
    UNIQUE KEY uq_email (email),
    KEY idx_age (age),
    FULLTEXT KEY ft_role (role)
) ENGINE=InnoDB AUTO_INCREMENT=7 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='users' ROW_FORMAT=DYNAMIC;