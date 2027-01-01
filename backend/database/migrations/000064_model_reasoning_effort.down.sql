-- 先备份并在后台切回「按任务使用默认值」。停写后执行，拒绝删除仍有自定义值的列。
SET NAMES utf8mb4;
DROP TEMPORARY TABLE IF EXISTS model_effort_check;
CREATE TEMPORARY TABLE model_effort_check (valid_definition TINYINT NOT NULL, CONSTRAINT ck_000064_known_definition CHECK(valid_definition=1));
INSERT INTO model_effort_check
SELECT NOT EXISTS (SELECT 1 FROM information_schema.COLUMNS WHERE TABLE_SCHEMA=DATABASE()
    AND TABLE_NAME='ai_model_settings' AND COLUMN_NAME='reasoning_effort'
    AND (COLUMN_TYPE<>'varchar(16)' OR IS_NULLABLE<>'NO' OR NOT (COLUMN_DEFAULT <=> '') OR EXTRA<>''));
INSERT INTO model_effort_check
SELECT NOT EXISTS (SELECT 1 FROM ai_model_settings WHERE reasoning_effort<>'');
ALTER TABLE ai_model_settings DROP COLUMN reasoning_effort;
DROP TEMPORARY TABLE model_effort_check;
DELETE FROM migrations WHERE name='000064_model_reasoning_effort.up.sql';
