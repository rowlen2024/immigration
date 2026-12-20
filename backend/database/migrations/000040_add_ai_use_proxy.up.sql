-- 旧连接默认直连。MySQL 隐式提交 DDL 后重试时保留已保存的代理选择。
SET @add_ai_use_proxy = IF(
    EXISTS (
        SELECT 1 FROM information_schema.COLUMNS
        WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'ai_model_settings' AND COLUMN_NAME = 'use_proxy'
    ),
    'SELECT 1',
    'ALTER TABLE `ai_model_settings` ADD COLUMN `use_proxy` BOOLEAN NOT NULL DEFAULT FALSE'
);
PREPARE add_ai_use_proxy FROM @add_ai_use_proxy;
EXECUTE add_ai_use_proxy;
DEALLOCATE PREPARE add_ai_use_proxy;
