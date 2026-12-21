DROP TABLE IF EXISTS ai_policy_intakes, ai_policy_maintenance;

SET @drop_column = IF(EXISTS (SELECT 1 FROM information_schema.COLUMNS
    WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'ai_policies' AND COLUMN_NAME = 'maintenance_paused'),
    'ALTER TABLE ai_policies DROP COLUMN maintenance_paused', 'SELECT 1');
PREPARE drop_column FROM @drop_column;
EXECUTE drop_column;
DEALLOCATE PREPARE drop_column;

SET @drop_column = IF(EXISTS (SELECT 1 FROM information_schema.COLUMNS
    WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'ai_policy_sources' AND COLUMN_NAME = 'intake'),
    'ALTER TABLE ai_policy_sources DROP COLUMN intake', 'SELECT 1');
PREPARE drop_column FROM @drop_column;
EXECUTE drop_column;
DEALLOCATE PREPARE drop_column;
