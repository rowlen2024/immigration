SET NAMES utf8mb4;

SET @add_column = IF(EXISTS (SELECT 1 FROM information_schema.COLUMNS
    WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'ai_policy_sources' AND COLUMN_NAME = 'intake'),
    'SELECT 1', 'ALTER TABLE ai_policy_sources ADD COLUMN intake BOOLEAN NOT NULL DEFAULT FALSE');
PREPARE add_column FROM @add_column;
EXECUTE add_column;
DEALLOCATE PREPARE add_column;

SET @add_column = IF(EXISTS (SELECT 1 FROM information_schema.COLUMNS
    WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'ai_policies' AND COLUMN_NAME = 'maintenance_paused'),
    'SELECT 1', 'ALTER TABLE ai_policies ADD COLUMN maintenance_paused BOOLEAN NOT NULL DEFAULT FALSE');
PREPARE add_column FROM @add_column;
EXECUTE add_column;
DEALLOCATE PREPARE add_column;

-- 可变核验记录与只追加的事实版本分离。旧核验表保留作历史审计。
CREATE TABLE IF NOT EXISTS ai_policy_maintenance (
    policy_id BIGINT UNSIGNED NOT NULL,
    version BIGINT UNSIGNED NOT NULL,
    fingerprint CHAR(64) NOT NULL DEFAULT '',
    checked_on CHAR(10) NOT NULL DEFAULT '',
    review_due_at CHAR(10) NOT NULL DEFAULT '',
    verified_at DATETIME(3),
    actor_id BIGINT UNSIGNED NOT NULL DEFAULT 0,
    last_update_at DATETIME(3),
    blocked BOOLEAN NOT NULL DEFAULT FALSE,
    system_verified BOOLEAN NOT NULL DEFAULT FALSE,
    status VARCHAR(24) NOT NULL DEFAULT '',
    reason VARCHAR(255) NOT NULL DEFAULT '',
    attempts INT UNSIGNED NOT NULL DEFAULT 0,
    attempt_digest CHAR(64) NOT NULL DEFAULT '',
    next_attempt_at DATETIME(3),
    lease_token CHAR(32) NOT NULL DEFAULT '',
    PRIMARY KEY (policy_id, version),
    KEY idx_maintenance_due (next_attempt_at),
    CONSTRAINT fk_maintenance_version FOREIGN KEY (policy_id,version) REFERENCES ai_policy_versions(policy_id,version)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS ai_policy_intakes (
    source_id BIGINT UNSIGNED NOT NULL PRIMARY KEY,
    candidate_id BIGINT UNSIGNED NOT NULL DEFAULT 0,
    candidate_version BIGINT UNSIGNED NOT NULL DEFAULT 0,
    candidate_revision BIGINT UNSIGNED NOT NULL DEFAULT 0,
    status VARCHAR(24) NOT NULL DEFAULT '',
    reason VARCHAR(255) NOT NULL DEFAULT '',
    attempts INT UNSIGNED NOT NULL DEFAULT 0,
    attempt_digest CHAR(64) NOT NULL DEFAULT '',
    next_attempt_at DATETIME(3),
    lease_token CHAR(32) NOT NULL DEFAULT '',
    KEY idx_intake_due (next_attempt_at),
    CONSTRAINT fk_intake_source FOREIGN KEY (source_id) REFERENCES ai_policy_sources(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
