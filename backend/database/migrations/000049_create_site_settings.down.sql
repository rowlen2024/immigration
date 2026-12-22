-- 先停配置编辑和相关旧程序，并用新程序核对配置。以下语句须在同一连接执行，遇错立即回滚。
-- 单例丢失、旧端版本更高或同版本内容不符时，禁止旧程序直接接管网站设置。
DROP TEMPORARY TABLE IF EXISTS site_settings_rollback;
CREATE TEMPORARY TABLE site_settings_rollback (
    id TINYINT NOT NULL PRIMARY KEY,
    CONSTRAINT ck_site_settings_rollback_safe CHECK (id = 1)
) ENGINE=InnoDB;

START TRANSACTION;
INSERT INTO site_settings_rollback (id)
SELECT IF(s.id IS NOT NULL AND (
    h.id IS NULL OR s.config_value = h.config_value OR
    COALESCE(CAST(h.config_value->>'$.revision' AS UNSIGNED), 0) < s.revision
), 1, 0)
FROM (SELECT 1 AS id) AS base
LEFT JOIN site_settings AS s ON s.id = base.id
LEFT JOIN home_configs AS h ON h.config_key = 'site'
FOR UPDATE;

-- 原来有记录时保留主键。原来没有记录且升级后首次保存时才创建旧键。
UPDATE home_configs AS h
JOIN site_settings AS s ON s.id = 1
JOIN site_settings_rollback AS guard ON guard.id = s.id
SET h.config_value = s.config_value, h.created_at = s.created_at, h.updated_at = s.updated_at
WHERE h.config_key = 'site' AND s.config_value IS NOT NULL;

INSERT INTO home_configs (config_key, config_value, created_at, updated_at)
SELECT 'site', s.config_value, s.created_at, s.updated_at
FROM site_settings AS s
JOIN site_settings_rollback AS guard ON guard.id = s.id
LEFT JOIN home_configs AS h ON h.config_key = 'site'
WHERE s.config_value IS NOT NULL AND h.id IS NULL;

-- 校对完整快照后再撤销登记。保留新表，重新升级时可以比较两端修订号。
DELETE m FROM migrations AS m
JOIN site_settings AS s ON s.id = 1
JOIN site_settings_rollback AS guard ON guard.id = s.id
LEFT JOIN home_configs AS h ON h.config_key = 'site'
WHERE m.name = '000049_create_site_settings.up.sql'
  AND ((s.config_value IS NULL AND h.id IS NULL) OR
       (s.config_value = h.config_value AND s.created_at = h.created_at AND s.updated_at = h.updated_at));
COMMIT;
DROP TEMPORARY TABLE site_settings_rollback;
