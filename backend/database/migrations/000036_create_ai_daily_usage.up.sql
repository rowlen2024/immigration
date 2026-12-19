CREATE TABLE IF NOT EXISTS ai_daily_usage (
    user_id BIGINT UNSIGNED NOT NULL,
    usage_date DATE NOT NULL,
    calls INT UNSIGNED NOT NULL DEFAULT 0,
    PRIMARY KEY (user_id, usage_date)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
