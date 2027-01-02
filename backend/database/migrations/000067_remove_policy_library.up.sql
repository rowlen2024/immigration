-- 仅移除知识库。升级前停旧服务并备份，历史纠错报告、文章和用量继续保留。
-- 检查同名对象，缺表允许重试。跨模块引用由 InnoDB 外键保护。
DROP TEMPORARY TABLE IF EXISTS policy_removal_check;
CREATE TEMPORARY TABLE policy_removal_check (
    valid_definition TINYINT NOT NULL,
    CONSTRAINT ck_000067_known_definition CHECK (valid_definition=1)
);
INSERT INTO policy_removal_check
SELECT NOT EXISTS (
    SELECT 1 FROM permissions
    WHERE code IN ('ai:policy', 'ai:policy-publish') AND (module <> 'ai' OR code <> CONCAT('ai:', action))
) AND NOT EXISTS (
    SELECT 1 FROM (
        SELECT 'page_policy_refs' tbl, 'policy_id' col
        UNION ALL SELECT 'ai_policy_maintenance', 'policy_id'
        UNION ALL SELECT 'ai_policy_events', 'policy_id'
        UNION ALL SELECT 'ai_policy_versions', 'policy_id'
        UNION ALL SELECT 'ai_policies', 'policy_key'
        UNION ALL SELECT 'ai_policy_intakes', 'source_id'
        UNION ALL SELECT 'ai_policy_source_links', 'source_id'
        UNION ALL SELECT 'ai_policy_source_checks', 'source_id'
        UNION ALL SELECT 'ai_policy_sources', 'url'
        UNION ALL SELECT 'ai_policy_research', 'fingerprint'
        UNION ALL SELECT 'ai_policy_monitor_schedule', 'next_at'
        UNION ALL SELECT 'ai_policy_settings', 'config_value'
    ) expected
    JOIN information_schema.TABLES t ON t.TABLE_SCHEMA=DATABASE() AND t.TABLE_NAME=expected.tbl
    LEFT JOIN information_schema.COLUMNS c ON c.TABLE_SCHEMA=t.TABLE_SCHEMA AND c.TABLE_NAME=t.TABLE_NAME
        AND c.COLUMN_NAME=expected.col
    WHERE t.TABLE_TYPE <> 'BASE TABLE' OR t.ENGINE <> 'InnoDB' OR c.COLUMN_NAME IS NULL
);
DROP TEMPORARY TABLE policy_removal_check;

-- 一条原子 DDL 按子表到父表的顺序移除，隐式提交后可从任意后续语句重试。
DROP TABLE IF EXISTS
    page_policy_refs, ai_policy_maintenance, ai_policy_events, ai_policy_versions, ai_policies,
    ai_policy_intakes, ai_policy_source_links, ai_policy_source_checks, ai_policy_sources,
    ai_policy_research, ai_policy_monitor_schedule, ai_policy_settings;

-- 000048 迁移前的备份键也须清理。000024 的外键会级联删除角色授权和个人覆盖。
DELETE FROM home_configs WHERE config_key='ai_policy_settings';
DELETE FROM permissions WHERE code IN ('ai:policy', 'ai:policy-publish');
