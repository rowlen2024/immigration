-- 空串表示按任务使用默认值，不改模型、密钥或原有连接参数。
SET NAMES utf8mb4;
DROP TEMPORARY TABLE IF EXISTS model_effort_check;
CREATE TEMPORARY TABLE model_effort_check (valid_definition TINYINT NOT NULL, CONSTRAINT ck_000064_known_definition CHECK(valid_definition=1));
INSERT INTO model_effort_check
SELECT NOT EXISTS (SELECT 1 FROM information_schema.COLUMNS WHERE TABLE_SCHEMA=DATABASE()
    AND TABLE_NAME='ai_model_settings' AND COLUMN_NAME='reasoning_effort'
    AND (COLUMN_TYPE<>'varchar(16)' OR IS_NULLABLE<>'NO' OR NOT (COLUMN_DEFAULT <=> '') OR EXTRA<>''));

SET @effort_ddl = IF(EXISTS(SELECT 1 FROM information_schema.COLUMNS WHERE TABLE_SCHEMA=DATABASE()
    AND TABLE_NAME='ai_model_settings' AND COLUMN_NAME='reasoning_effort'), 'DO 0',
    'ALTER TABLE ai_model_settings ADD COLUMN reasoning_effort VARCHAR(16) NOT NULL DEFAULT ''''');
PREPARE effort_stmt FROM @effort_ddl;
EXECUTE effort_stmt;
DEALLOCATE PREPARE effort_stmt;
DROP TEMPORARY TABLE model_effort_check;
