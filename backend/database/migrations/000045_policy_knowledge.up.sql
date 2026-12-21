SET NAMES utf8mb4;

-- 单次 ALTER 可在后续建表中断后安全重跑，既有来源须另行核对基线。
SET @source_columns = IF(
    EXISTS (SELECT 1 FROM information_schema.COLUMNS
        WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'ai_policy_sources' AND COLUMN_NAME = 'confirmed_digest'),
    'SELECT 1',
    'ALTER TABLE ai_policy_sources ADD COLUMN confirmed_digest CHAR(64) NOT NULL DEFAULT '''',
      ADD COLUMN confirmed_material MEDIUMTEXT NULL,
      ADD COLUMN confirmed_at DATETIME(3),
      ADD COLUMN success_count INT UNSIGNED NOT NULL DEFAULT 0,
      ADD COLUMN failure_count INT UNSIGNED NOT NULL DEFAULT 0,
      ADD COLUMN last_error VARCHAR(160) NOT NULL DEFAULT '''',
      ADD COLUMN directory BOOLEAN NOT NULL DEFAULT FALSE,
      ADD COLUMN directory_checked BOOLEAN NOT NULL DEFAULT FALSE,
      ADD COLUMN parent_id BIGINT UNSIGNED NOT NULL DEFAULT 0'
);
PREPARE source_columns FROM @source_columns;
EXECUTE source_columns;
DEALLOCATE PREPARE source_columns;

ALTER TABLE ai_policy_sources ALTER COLUMN interval_hours SET DEFAULT 168;
UPDATE ai_policy_sources SET interval_hours = 24 WHERE interval_hours < 24;

-- 所有后端实例共享同一个自动抓取时隙。迁移重跑不重置下次时间。
CREATE TABLE IF NOT EXISTS ai_policy_monitor_schedule (
    id TINYINT UNSIGNED NOT NULL PRIMARY KEY,
    next_at DATETIME(3) NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
INSERT IGNORE INTO ai_policy_monitor_schedule (id) VALUES (1);

CREATE TABLE IF NOT EXISTS ai_policy_source_links (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
    source_id BIGINT UNSIGNED NOT NULL,
    url VARBINARY(1500) NOT NULL,
    state VARCHAR(16) NOT NULL DEFAULT 'pending',
    found_at DATETIME(3) NOT NULL,
    UNIQUE KEY uq_source_link (source_id, url),
    KEY idx_policy_link_queue (state, id),
    CONSTRAINT fk_policy_link_source FOREIGN KEY (source_id) REFERENCES ai_policy_sources(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS ai_policy_verifications (
    policy_id BIGINT UNSIGNED NOT NULL,
    version BIGINT UNSIGNED NOT NULL,
    fingerprint CHAR(64) NOT NULL,
    verified_at DATETIME(3) NOT NULL,
    actor_id BIGINT UNSIGNED NOT NULL,
    auto_until CHAR(10) NOT NULL DEFAULT '',
    PRIMARY KEY (policy_id, version),
    KEY idx_policy_verification_due (auto_until),
    CONSTRAINT fk_policy_verified_version FOREIGN KEY (policy_id, version) REFERENCES ai_policy_versions(policy_id, version)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS ai_policy_research (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
    fingerprint CHAR(64) NOT NULL UNIQUE,
    question VARCHAR(240) NOT NULL,
    source_id BIGINT UNSIGNED NOT NULL DEFAULT 0,
    source_revision BIGINT UNSIGNED NOT NULL DEFAULT 0,
    excerpt VARCHAR(600) NOT NULL DEFAULT '',
    occurrences INT UNSIGNED NOT NULL DEFAULT 1,
    resolved BOOLEAN NOT NULL DEFAULT FALSE,
    updated_at DATETIME(3) NOT NULL,
    KEY idx_policy_research_queue (resolved, updated_at, id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
