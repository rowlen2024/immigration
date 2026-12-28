-- 仅清理本次增加的单次授权和未核准候选，不影响已发布政策与审计记录。
SET @discovery_queue = IF(EXISTS (
    SELECT 1 FROM information_schema.COLUMNS
    WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'ai_policy_intakes' AND COLUMN_NAME = 'discovery_queue'
), 'ALTER TABLE ai_policy_intakes DROP COLUMN discovery_queue', 'SELECT 1');
PREPARE drop_queue FROM @discovery_queue;
EXECUTE drop_queue;
DEALLOCATE PREPARE drop_queue;

SET @discovery_revision = IF(EXISTS (
    SELECT 1 FROM information_schema.COLUMNS
    WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'ai_policy_intakes' AND COLUMN_NAME = 'queued_revision'
), 'ALTER TABLE ai_policy_intakes DROP COLUMN queued_revision', 'SELECT 1');
PREPARE drop_revision FROM @discovery_revision;
EXECUTE drop_revision;
DEALLOCATE PREPARE drop_revision;
