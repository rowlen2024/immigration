-- 原整稿摘要和待核标记保持不变，旧程序仍可按整稿待核处理。
SET @change_body_digest = IF(
    NOT EXISTS (
        SELECT 1 FROM information_schema.COLUMNS
        WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'page_policy_refs' AND COLUMN_NAME = 'body_digest'
    ),
    'ALTER TABLE page_policy_refs ADD COLUMN body_digest CHAR(64) NOT NULL DEFAULT ''''',
    'SELECT 1'
);
PREPARE change_body_digest FROM @change_body_digest;
EXECUTE change_body_digest;
DEALLOCATE PREPARE change_body_digest;
