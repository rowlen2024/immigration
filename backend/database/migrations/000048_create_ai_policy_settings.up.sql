-- 单站点只保留一行。修订号 0 和 SQL NULL 表示尚未保存，读取时仍采用环境初值。
-- JSON 原样保留来源、开关、预算、模型、操作人和旧版回退需要的修订号。
CREATE TABLE IF NOT EXISTS ai_policy_settings (
    id TINYINT UNSIGNED NOT NULL PRIMARY KEY,
    revision BIGINT UNSIGNED NOT NULL,
    config_value JSON NULL,
    created_at DATETIME(3) NOT NULL,
    updated_at DATETIME(3) NOT NULL,
    CONSTRAINT ck_policy_settings_singleton CHECK (id = 1),
    CONSTRAINT ck_policy_settings_state CHECK (
        (revision = 0 AND config_value IS NULL) OR
        (revision > 0 AND config_value IS NOT NULL)
    )
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- 建表后中断可续跑。旧记录缺失与已保存但无修订号必须分开处理。
INSERT INTO ai_policy_settings (id, revision, config_value, created_at, updated_at)
SELECT 1, IF(h.id IS NULL, 0, h.config_value->>'$.revision'), h.config_value,
       COALESCE(h.created_at, CURRENT_TIMESTAMP), COALESCE(h.updated_at, CURRENT_TIMESTAMP)
FROM (SELECT 1 AS id) AS base
LEFT JOIN home_configs AS h ON h.config_key = 'ai_policy_settings'
LEFT JOIN ai_policy_settings AS s ON s.id = base.id
WHERE s.id IS NULL;

-- 回退到旧程序后再升级，仅接收旧端在此期间产生的更高修订。
UPDATE ai_policy_settings AS s
JOIN home_configs AS h ON h.config_key = 'ai_policy_settings'
SET s.revision = h.config_value->>'$.revision', s.config_value = h.config_value,
    s.created_at = h.created_at, s.updated_at = h.updated_at
WHERE s.id = 1 AND CAST(h.config_value->>'$.revision' AS UNSIGNED) > s.revision;
