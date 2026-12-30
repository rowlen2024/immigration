-- 仅在停写、已备份、尚无已绑定任务时撤销结构。保留技能版本和团队草稿供再升级使用。
DROP TEMPORARY TABLE IF EXISTS policy_rollback;
CREATE TEMPORARY TABLE policy_rollback (safe_to_drop TINYINT NOT NULL, CONSTRAINT ck_000062_no_work CHECK(safe_to_drop=1));
INSERT INTO policy_rollback SELECT NOT EXISTS(SELECT 1 FROM ai_correction_tasks WHERE correction_skill_version IS NOT NULL);
UPDATE permissions SET name='编辑与试跑 AI 技能' WHERE code='ai:skills' AND name='编辑与测试 AI 技能';
ALTER TABLE ai_correction_tasks DROP COLUMN correction_skill_version;
DROP TEMPORARY TABLE policy_rollback;
DELETE FROM migrations WHERE name='000062_policy_correction_skill.up.sql';
