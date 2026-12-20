-- 删除该列会丢失代理选择，回退应用镜像时可保留此列。
SET @drop_ai_use_proxy = IF(
    EXISTS (
        SELECT 1 FROM information_schema.COLUMNS
        WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'ai_model_settings' AND COLUMN_NAME = 'use_proxy'
    ),
    'ALTER TABLE `ai_model_settings` DROP COLUMN `use_proxy`',
    'SELECT 1'
);
PREPARE drop_ai_use_proxy FROM @drop_ai_use_proxy;
EXECUTE drop_ai_use_proxy;
DEALLOCATE PREPARE drop_ai_use_proxy;
