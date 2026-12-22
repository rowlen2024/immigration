-- SQL NULL 是站点从未配置的标记。旧版站点已保存的 JSON 可以没有 revision。
CREATE TABLE IF NOT EXISTS site_settings (
    id TINYINT UNSIGNED NOT NULL PRIMARY KEY,
    revision BIGINT UNSIGNED NOT NULL,
    config_value JSON NULL,
    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
    CONSTRAINT ck_site_settings_singleton CHECK (id = 1),
    CONSTRAINT ck_site_settings_state CHECK (config_value IS NOT NULL OR revision = 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- 首次升级保留原始 JSON、操作人和时间。建表后中断可以重试，已有新配置不会被旧快照替换。
INSERT INTO site_settings (id, revision, config_value, created_at, updated_at)
SELECT 1, COALESCE(h.config_value->>'$.revision', 0), h.config_value,
       COALESCE(h.created_at, CURRENT_TIMESTAMP), COALESCE(h.updated_at, CURRENT_TIMESTAMP)
FROM (SELECT 1 AS id) AS base
LEFT JOIN home_configs AS h ON h.config_key = 'site'
LEFT JOIN site_settings AS s ON s.id = base.id
WHERE s.id IS NULL;

-- 旧程序接管并保存过新修订时，重新升级要沿用旧程序最后一次提交。
UPDATE site_settings AS s
JOIN home_configs AS h ON h.config_key = 'site'
SET s.revision = h.config_value->>'$.revision', s.config_value = h.config_value,
    s.created_at = h.created_at, s.updated_at = h.updated_at
WHERE s.id = 1 AND CAST(h.config_value->>'$.revision' AS UNSIGNED) > s.revision;
