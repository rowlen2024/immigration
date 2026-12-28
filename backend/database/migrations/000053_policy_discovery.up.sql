-- 单次分析授权仅适用于指定来源修订。待核事项不保存完整网页或模型对话。
SET @discovery_revision = IF(EXISTS (
    SELECT 1 FROM information_schema.COLUMNS
    WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'ai_policy_intakes' AND COLUMN_NAME = 'queued_revision'
), 'SELECT 1', 'ALTER TABLE ai_policy_intakes ADD COLUMN queued_revision BIGINT UNSIGNED NOT NULL DEFAULT 0');
PREPARE add_revision FROM @discovery_revision;
EXECUTE add_revision;
DEALLOCATE PREPARE add_revision;

SET @discovery_queue = IF(EXISTS (
    SELECT 1 FROM information_schema.COLUMNS
    WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'ai_policy_intakes' AND COLUMN_NAME = 'discovery_queue'
), 'SELECT 1', 'ALTER TABLE ai_policy_intakes ADD COLUMN discovery_queue JSON NULL');
PREPARE add_queue FROM @discovery_queue;
EXECUTE add_queue;
DEALLOCATE PREPARE add_queue;
