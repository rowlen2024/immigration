CREATE TABLE IF NOT EXISTS ai_model_settings (
    id TINYINT UNSIGNED NOT NULL PRIMARY KEY,
    version BIGINT UNSIGNED NOT NULL DEFAULT 0,
    enabled BOOLEAN NOT NULL DEFAULT FALSE,
    provider VARCHAR(40) NOT NULL DEFAULT 'sub2api',
    protocol VARCHAR(40) NOT NULL DEFAULT 'chat_completions',
    base_url VARCHAR(512) NOT NULL DEFAULT '',
    model VARCHAR(128) NOT NULL DEFAULT '',
    token_cipher BLOB,
    timeout_seconds INT NOT NULL DEFAULT 10,
    max_concurrent INT NOT NULL DEFAULT 1,
    per_minute INT NOT NULL DEFAULT 5,
    per_day INT NOT NULL DEFAULT 30,
    updated_by BIGINT UNSIGNED NOT NULL DEFAULT 0,
    updated_at DATETIME(3) NULL,
    CHECK (id = 1)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

INSERT IGNORE INTO ai_model_settings (id) VALUES (1);
