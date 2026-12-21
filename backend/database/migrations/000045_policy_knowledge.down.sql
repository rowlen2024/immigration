DROP TABLE IF EXISTS ai_policy_research, ai_policy_verifications, ai_policy_source_links, ai_policy_monitor_schedule;
ALTER TABLE ai_policy_sources ALTER COLUMN interval_hours SET DEFAULT 24;

SET @source_columns = IF(
    NOT EXISTS (SELECT 1 FROM information_schema.COLUMNS
        WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'ai_policy_sources' AND COLUMN_NAME = 'confirmed_digest'),
    'SELECT 1',
    'ALTER TABLE ai_policy_sources DROP COLUMN confirmed_digest,
      DROP COLUMN confirmed_material,
      DROP COLUMN confirmed_at,
      DROP COLUMN success_count,
      DROP COLUMN failure_count,
      DROP COLUMN last_error,
      DROP COLUMN directory,
      DROP COLUMN directory_checked,
      DROP COLUMN parent_id'
);
PREPARE source_columns FROM @source_columns;
EXECUTE source_columns;
DEALLOCATE PREPARE source_columns;
