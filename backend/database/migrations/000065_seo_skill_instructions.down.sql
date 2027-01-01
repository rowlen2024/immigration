-- 停写并备份后与旧执行器一起回退。新发布的完整文档与旧执行器的编辑指令可能冲突，存在新发布时用配套备份恢复。
SET NAMES utf8mb4;
DROP TEMPORARY TABLE IF EXISTS seo_instruction_check;
CREATE TEMPORARY TABLE seo_instruction_check (valid_definition TINYINT NOT NULL, CONSTRAINT ck_000065_known_definition CHECK(valid_definition=1));
INSERT INTO seo_instruction_check
SELECT NOT EXISTS (SELECT 1 FROM information_schema.COLUMNS WHERE TABLE_SCHEMA=DATABASE()
    AND TABLE_NAME='ai_skill_versions' AND COLUMN_NAME='legacy_instructions'
    AND (COLUMN_TYPE<>'text' OR IS_NULLABLE<>'YES' OR COLUMN_DEFAULT IS NOT NULL OR EXTRA<>''));
INSERT INTO seo_instruction_check
SELECT NOT EXISTS (SELECT 1 FROM ai_skill_versions WHERE skill_key IN ('writing-common','writing-seo') AND suite_version>=5);
ALTER TABLE ai_skill_versions DROP COLUMN legacy_instructions;
DROP TEMPORARY TABLE seo_instruction_check;
DELETE FROM migrations WHERE name='000065_seo_skill_instructions.up.sql';
