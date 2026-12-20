SET NAMES utf8mb4;

CREATE TABLE IF NOT EXISTS ai_policy_sources (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
    title VARCHAR(180) NOT NULL,
    url VARBINARY(1500) NOT NULL UNIQUE,
    interval_hours SMALLINT UNSIGNED NOT NULL DEFAULT 24,
    enabled BOOLEAN NOT NULL DEFAULT FALSE,
    revision BIGINT UNSIGNED NOT NULL DEFAULT 1,
    owner_id BIGINT UNSIGNED NOT NULL,
    status VARCHAR(16) NOT NULL DEFAULT 'unchecked',
    digest CHAR(64) NOT NULL DEFAULT '',
    material MEDIUMTEXT NOT NULL,
    difference VARCHAR(600) NOT NULL DEFAULT '',
    attempted_at DATETIME(3),
    checked_at DATETIME(3),
    changed_at DATETIME(3),
    next_check_at DATETIME(3) NOT NULL,
    KEY idx_policy_source_due (enabled, next_check_at, id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS ai_policy_source_checks (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
    source_id BIGINT UNSIGNED NOT NULL,
    actor_id BIGINT UNSIGNED NOT NULL,
    checked_at DATETIME(3) NOT NULL,
    status VARCHAR(16) NOT NULL,
    previous_digest CHAR(64) NOT NULL,
    digest CHAR(64) NOT NULL,
    difference VARCHAR(600) NOT NULL,
    KEY idx_policy_check_source (source_id, checked_at, id),
    CONSTRAINT fk_policy_source_check FOREIGN KEY (source_id) REFERENCES ai_policy_sources(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
