-- 启动和 migrate --check 共用，只返回不符合当前结构的对象。历史升级脚本不依赖这份只读断言。
WITH time_tables (tbl, soft_delete, tracks_updates) AS (
    SELECT 'cases', 1, 1 UNION ALL
    SELECT 'cost_items', 1, 1 UNION ALL
    SELECT 'faqs', 1, 1 UNION ALL
    SELECT 'home_configs', 0, 1 UNION ALL
    SELECT 'lawyers', 1, 1 UNION ALL
    SELECT 'leads', 1, 1 UNION ALL
    SELECT 'media', 1, 0 UNION ALL
    SELECT 'milestones', 1, 1 UNION ALL
    SELECT 'navigations', 1, 1 UNION ALL
    SELECT 'operation_logs', 0, 0 UNION ALL
    SELECT 'pages', 1, 1 UNION ALL
    SELECT 'permissions', 0, 1 UNION ALL
    SELECT 'project_advantages', 1, 1 UNION ALL
    SELECT 'projects', 1, 1 UNION ALL
    SELECT 'requirements', 1, 1 UNION ALL
    SELECT 'role_permissions', 0, 0 UNION ALL
    SELECT 'roles', 0, 1 UNION ALL
    SELECT 'testimonials', 1, 1 UNION ALL
    SELECT 'timeline_phases', 1, 1 UNION ALL
    SELECT 'user_permission_overrides', 0, 1 UNION ALL
    SELECT 'users', 0, 1
), time_fields AS (
    SELECT tbl, 'created_at' AS col FROM time_tables
    UNION ALL SELECT tbl, 'updated_at' FROM time_tables WHERE tracks_updates
    UNION ALL SELECT tbl, 'deleted_at' FROM time_tables WHERE soft_delete
    UNION ALL SELECT 'users', 'last_login_at'
), expected_columns (tbl, col, col_type, nullable, default_value) AS (
    SELECT tbl, col, 'datetime(3)', 'YES', NULL FROM time_fields
    UNION ALL SELECT 'projects', 'investment_currency', 'varchar(3)', 'NO', 'USD'
    UNION ALL SELECT 'cost_items', 'amount_currency', 'varchar(3)', 'NO', 'USD'
    UNION ALL SELECT 'cases', 'slug', 'varchar(36)', 'NO', NULL
    UNION ALL SELECT 'timeline_phases', 'phase_number', 'bigint', 'NO', NULL
    UNION ALL SELECT 'ai_skill_versions','legacy_instructions','text','YES',NULL
    UNION ALL SELECT 'ai_model_settings','reasoning_effort','varchar(16)','NO',''
    UNION ALL SELECT 'ai_correction_tasks','correction_skill_version','bigint unsigned','YES',NULL
), expected_indexes (tbl, col, idx, non_unique) AS (
    SELECT 'requirements', 'project_id', 'idx_requirements_project', 1 UNION ALL
    SELECT 'cost_items', 'project_id', 'idx_cost_items_project', 1 UNION ALL
    SELECT 'timeline_phases', 'project_id', 'idx_timeline_phases_project', 1 UNION ALL
    SELECT 'milestones', 'project_id', 'idx_milestones_project', 1 UNION ALL
    SELECT 'faqs', 'project_id', 'idx_faqs_project', 1 UNION ALL
    SELECT 'cases', 'project_id', 'idx_cases_project', 1 UNION ALL
    SELECT 'pages', 'project_id', 'idx_pages_project', 1 UNION ALL
    SELECT 'leads', 'interested_project', 'idx_leads_project', 1 UNION ALL
    SELECT 'operation_logs', 'operator_id', 'idx_oplogs_operator', 1 UNION ALL
    SELECT 'operation_logs', 'action', 'idx_oplogs_action', 1 UNION ALL
    SELECT 'operation_logs', 'created_at', 'idx_oplogs_created', 1 UNION ALL
    SELECT 'navigations', 'parent_id', 'idx_navigations_parent', 1 UNION ALL
    SELECT 'navigations', 'project_id', 'idx_nav_project_id', 1 UNION ALL
    SELECT 'navigations', 'page_id', 'idx_nav_page_id', 1 UNION ALL
    SELECT 'lawyers', 'deleted_at', 'idx_deleted_at', 1 UNION ALL
    SELECT 'testimonials', 'project_id', 'idx_testimonials_project', 1 UNION ALL
    SELECT 'cases', 'deleted_at', 'idx_cases_deleted_at', 1 UNION ALL
    SELECT 'cost_items', 'deleted_at', 'idx_cost_items_deleted_at', 1 UNION ALL
    SELECT 'faqs', 'deleted_at', 'idx_faqs_deleted_at', 1 UNION ALL
    SELECT 'leads', 'deleted_at', 'idx_leads_deleted_at', 1 UNION ALL
    SELECT 'media', 'deleted_at', 'idx_media_deleted_at', 1 UNION ALL
    SELECT 'milestones', 'deleted_at', 'idx_milestones_deleted_at', 1 UNION ALL
    SELECT 'navigations', 'deleted_at', 'idx_navigations_deleted_at', 1 UNION ALL
    SELECT 'pages', 'deleted_at', 'idx_pages_deleted_at', 1 UNION ALL
    SELECT 'project_advantages', 'deleted_at', 'idx_project_advantages_deleted_at', 1 UNION ALL
    SELECT 'projects', 'deleted_at', 'idx_projects_deleted_at', 1 UNION ALL
    SELECT 'requirements', 'deleted_at', 'idx_requirements_deleted_at', 1 UNION ALL
    SELECT 'testimonials', 'deleted_at', 'idx_testimonials_deleted_at', 1 UNION ALL
    SELECT 'timeline_phases', 'deleted_at', 'idx_timeline_phases_deleted_at', 1 UNION ALL
    SELECT 'users', 'role', 'idx_users_role', 1 UNION ALL
    SELECT 'home_configs', 'config_key', 'idx_home_configs_config_key', 0 UNION ALL
    SELECT 'projects', 'slug', 'idx_projects_slug', 0 UNION ALL
    SELECT 'pages', 'slug', 'idx_pages_slug', 0 UNION ALL
    SELECT 'permissions', 'code', 'idx_permissions_code', 0 UNION ALL
    SELECT 'roles', 'code', 'idx_roles_code', 0 UNION ALL
    SELECT 'users', 'username', 'idx_users_username', 0 UNION ALL
    SELECT 'project_news', 'page_id', 'fk_project_news_page', 1 UNION ALL
    SELECT 'project_advantages', 'project_id', 'idx_project_advantages_project_id', 1
), actual_indexes AS (
    SELECT TABLE_NAME, INDEX_NAME, COUNT(*) AS parts, MAX(COLUMN_NAME) AS col, MAX(NON_UNIQUE) AS non_unique,
           MAX(INDEX_TYPE) = 'BTREE' AND MAX(SUB_PART) IS NULL AND MAX(COLLATION) = 'A' AND MAX(IS_VISIBLE) = 'YES' AS full_index
    FROM information_schema.STATISTICS WHERE TABLE_SCHEMA = DATABASE()
    GROUP BY TABLE_NAME, INDEX_NAME
), expected_keys (tbl, col, parent_tbl, fk, on_delete) AS (
    SELECT 'cases', 'project_id', 'projects', 'fk_projects_cases', 'NO ACTION' UNION ALL
    SELECT 'cost_items', 'project_id', 'projects', 'fk_projects_cost_items', 'NO ACTION' UNION ALL
    SELECT 'faqs', 'project_id', 'projects', 'fk_projects_fa_qs', 'NO ACTION' UNION ALL
    SELECT 'milestones', 'project_id', 'projects', 'fk_projects_milestones', 'NO ACTION' UNION ALL
    SELECT 'requirements', 'project_id', 'projects', 'fk_projects_requirements', 'NO ACTION' UNION ALL
    SELECT 'testimonials', 'project_id', 'projects', 'fk_projects_testimonials', 'NO ACTION' UNION ALL
    SELECT 'timeline_phases', 'project_id', 'projects', 'fk_projects_timeline_phases', 'NO ACTION' UNION ALL
    SELECT 'navigations', 'parent_id', 'navigations', 'fk_navigations_children', 'NO ACTION' UNION ALL
    SELECT 'project_advantages', 'project_id', 'projects', 'fk_project_advantages_project', 'CASCADE' UNION ALL
    SELECT 'project_news', 'project_id', 'projects', 'fk_pn_project', 'CASCADE' UNION ALL
    SELECT 'project_news', 'page_id', 'pages', 'fk_pn_page', 'CASCADE' UNION ALL
    SELECT 'navigations', 'project_id', 'projects', 'fk_navigations_project', 'RESTRICT' UNION ALL
    SELECT 'navigations', 'page_id', 'pages', 'fk_navigations_page', 'RESTRICT'
), actual_keys AS (
    SELECT k.TABLE_NAME, k.CONSTRAINT_NAME, MAX(k.COLUMN_NAME) AS col,
           MAX(k.REFERENCED_TABLE_NAME) AS parent_tbl, MAX(r.DELETE_RULE) AS on_delete,
           COUNT(*) = 1 AND MAX(k.REFERENCED_TABLE_SCHEMA) = DATABASE()
           AND MAX(k.REFERENCED_COLUMN_NAME) = 'id' AND MAX(r.UPDATE_RULE) = 'NO ACTION' AS single_fk
    FROM information_schema.KEY_COLUMN_USAGE k
    JOIN information_schema.REFERENTIAL_CONSTRAINTS r USING (CONSTRAINT_SCHEMA, TABLE_NAME, CONSTRAINT_NAME)
    WHERE k.CONSTRAINT_SCHEMA = DATABASE()
    GROUP BY k.TABLE_NAME, k.CONSTRAINT_NAME
)
SELECT CONCAT('列 ', e.tbl, '.', e.col) AS problem
FROM expected_columns e LEFT JOIN information_schema.COLUMNS c
    ON c.TABLE_SCHEMA = DATABASE() AND c.TABLE_NAME = e.tbl AND c.COLUMN_NAME = e.col
WHERE c.COLUMN_NAME IS NULL OR c.COLUMN_TYPE <> e.col_type OR c.IS_NULLABLE <> e.nullable
   OR NOT (c.COLUMN_DEFAULT <=> e.default_value) OR c.EXTRA <> ''
UNION ALL
SELECT CONCAT('索引 ', e.tbl, '.', e.idx)
FROM expected_indexes e LEFT JOIN actual_indexes a
    ON a.TABLE_NAME = e.tbl AND (a.INDEX_NAME = e.idx OR (a.parts = 1 AND a.col = e.col))
GROUP BY e.tbl, e.col, e.idx, e.non_unique
HAVING COUNT(a.INDEX_NAME) <> 1 OR MAX(a.INDEX_NAME) <> e.idx OR MAX(a.parts) <> 1
    OR NOT (MAX(a.col) <=> e.col) OR MAX(a.non_unique) <> e.non_unique OR NOT MAX(a.full_index)
UNION ALL
SELECT CONCAT('外键 ', e.tbl, '.', e.fk)
FROM expected_keys e LEFT JOIN actual_keys a
    ON a.TABLE_NAME = e.tbl AND (a.CONSTRAINT_NAME = e.fk OR a.col = e.col)
GROUP BY e.tbl, e.col, e.parent_tbl, e.fk, e.on_delete
HAVING COUNT(a.CONSTRAINT_NAME) <> 1 OR MAX(a.CONSTRAINT_NAME) <> e.fk OR NOT MAX(a.single_fk)
    OR MAX(a.col) <> e.col OR MAX(a.parent_tbl) <> e.parent_tbl OR MAX(a.on_delete) <> e.on_delete
UNION ALL
SELECT CONCAT('已退役的列 ', TABLE_NAME, '.', COLUMN_NAME)
FROM information_schema.COLUMNS
WHERE TABLE_SCHEMA = DATABASE() AND (TABLE_NAME, COLUMN_NAME) IN (
    ('ai_model_settings', 'version'),
    ('ai_skill_versions', 'model_settings_version'),
    ('ai_correction_tasks', 'settings_version')
)
UNION ALL
SELECT CONCAT('已退役的表 ', TABLE_NAME)
FROM information_schema.TABLES
WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME IN (
    'page_policy_refs', 'ai_policy_maintenance', 'ai_policy_events', 'ai_policy_versions', 'ai_policies',
    'ai_policy_intakes', 'ai_policy_source_links', 'ai_policy_source_checks', 'ai_policy_sources',
    'ai_policy_research', 'ai_policy_monitor_schedule', 'ai_policy_settings'
)
ORDER BY problem;
