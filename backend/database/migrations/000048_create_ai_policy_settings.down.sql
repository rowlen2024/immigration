-- 先停配置编辑和监测作业，并用新程序核对配置。以下语句须在同一连接执行，遇错立即回滚。
-- 单例丢失、旧端版本更高或同版本内容不符时，禁止旧程序直接接管监测授权。
DROP TEMPORARY TABLE IF EXISTS policy_settings_rollback;
CREATE TEMPORARY TABLE policy_settings_rollback (
    id TINYINT NOT NULL PRIMARY KEY,
    CONSTRAINT ck_policy_settings_rollback_safe CHECK (id = 1)
) ENGINE=InnoDB;

START TRANSACTION;
INSERT INTO policy_settings_rollback (id)
SELECT IF(s.id IS NOT NULL AND (
    h.id IS NULL OR s.config_value = h.config_value OR
    CAST(h.config_value->>'$.revision' AS UNSIGNED) < s.revision
), 1, 0)
FROM (SELECT 1 AS id) AS base
LEFT JOIN ai_policy_settings AS s ON s.id = base.id
LEFT JOIN home_configs AS h ON h.config_key = 'ai_policy_settings'
FOR UPDATE;

-- 原来有记录时保留主键。原来没有记录且升级后首次保存时才创建旧键。
UPDATE home_configs AS h
JOIN ai_policy_settings AS s ON s.id = 1
JOIN policy_settings_rollback AS guard ON guard.id = s.id
SET h.config_value = s.config_value, h.created_at = s.created_at, h.updated_at = s.updated_at
WHERE h.config_key = 'ai_policy_settings' AND s.revision > 0;

INSERT INTO home_configs (config_key, config_value, created_at, updated_at)
SELECT 'ai_policy_settings', s.config_value, s.created_at, s.updated_at
FROM ai_policy_settings AS s
JOIN policy_settings_rollback AS guard ON guard.id = s.id
LEFT JOIN home_configs AS h ON h.config_key = 'ai_policy_settings'
WHERE s.revision > 0 AND h.id IS NULL;

-- 校对完整快照后再撤销登记。保留新表，重新升级时可以比较两端修订号。
DELETE m FROM migrations AS m
JOIN ai_policy_settings AS s ON s.id = 1
JOIN policy_settings_rollback AS guard ON guard.id = s.id
LEFT JOIN home_configs AS h ON h.config_key = 'ai_policy_settings'
WHERE m.name = '000048_create_ai_policy_settings.up.sql'
  AND ((s.revision = 0 AND h.id IS NULL) OR
       (s.config_value = h.config_value AND s.created_at = h.created_at AND s.updated_at = h.updated_at));
COMMIT;
DROP TEMPORARY TABLE policy_settings_rollback;
