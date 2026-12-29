-- 以投入使用的库为基准，补齐只执行历史 SQL 时缺少的结构。只接受旧脚本或已升级的定义。
-- 先收集所有变化，再按表执行。中断重试只处理尚未完成的部分，不修补或删除孤立记录。
DROP TEMPORARY TABLE IF EXISTS schema_changes_60;
CREATE TEMPORARY TABLE schema_changes_60 (
    tbl VARCHAR(64) NOT NULL,
    change_sql VARCHAR(255),
    supported TINYINT NOT NULL,
    CONSTRAINT ck_000060_known_definition CHECK (supported = 1)
) ENGINE=InnoDB;

-- 保留已上线的毫秒精度和可空语义。业务层管理创建与更新时间，软删除时间仍可为 NULL。
INSERT INTO schema_changes_60 (tbl, change_sql, supported)
WITH targets (tbl, soft_delete, tracks_updates) AS (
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
), fields AS (
    SELECT tbl, 'created_at' AS col FROM targets
    UNION ALL SELECT tbl, 'updated_at' FROM targets WHERE tracks_updates
    UNION ALL SELECT tbl, 'deleted_at' FROM targets WHERE soft_delete
    UNION ALL SELECT 'users', 'last_login_at'
)
SELECT f.tbl,
       IF(c.DATETIME_PRECISION = 0, CONCAT('MODIFY COLUMN ', f.col, ' DATETIME(3) NULL'), NULL),
       IF(c.DATA_TYPE = 'datetime' AND (
          (c.DATETIME_PRECISION = 3 AND c.IS_NULLABLE = 'YES' AND c.COLUMN_DEFAULT IS NULL AND c.EXTRA = '')
          OR (c.DATETIME_PRECISION = 0 AND CASE f.col
            WHEN 'deleted_at' THEN c.IS_NULLABLE = 'YES' AND c.COLUMN_DEFAULT IS NULL AND c.EXTRA = ''
            WHEN 'last_login_at' THEN c.IS_NULLABLE = 'YES' AND c.COLUMN_DEFAULT IS NULL AND c.EXTRA = ''
            WHEN 'created_at' THEN c.IS_NULLABLE = 'NO' AND c.COLUMN_DEFAULT = 'CURRENT_TIMESTAMP' AND c.EXTRA = 'DEFAULT_GENERATED'
            WHEN 'updated_at' THEN c.IS_NULLABLE = 'NO' AND c.COLUMN_DEFAULT = 'CURRENT_TIMESTAMP' AND c.EXTRA = 'DEFAULT_GENERATED on update CURRENT_TIMESTAMP'
          END)), 1, 0)
FROM fields f LEFT JOIN information_schema.COLUMNS c
    ON c.TABLE_SCHEMA = DATABASE() AND c.TABLE_NAME = f.tbl AND c.COLUMN_NAME = f.col;

-- 币种保持可变长度及 USD 默认值，流程序号不收窄。案例路径由应用生成，禁止靠空串默认值占用唯一键。
INSERT INTO schema_changes_60 (tbl, change_sql, supported)
WITH fields (tbl, col) AS (
    SELECT 'projects', 'investment_currency' UNION ALL
    SELECT 'cost_items', 'amount_currency' UNION ALL
    SELECT 'timeline_phases', 'phase_number' UNION ALL
    SELECT 'cases', 'slug'
)
SELECT f.tbl,
       CASE
         WHEN c.DATA_TYPE = 'char' THEN CONCAT('MODIFY COLUMN ', f.col, ' VARCHAR(3) NOT NULL DEFAULT ''USD''')
         WHEN c.DATA_TYPE = 'int' THEN 'MODIFY COLUMN phase_number BIGINT NOT NULL'
         WHEN f.col = 'slug' AND c.COLUMN_DEFAULT = '' THEN 'ALTER COLUMN slug DROP DEFAULT'
       END,
       IF(c.IS_NULLABLE = 'NO' AND c.EXTRA = '' AND CASE f.col
          WHEN 'slug' THEN c.COLUMN_TYPE = 'varchar(36)' AND (c.COLUMN_DEFAULT IS NULL OR c.COLUMN_DEFAULT = '')
          WHEN 'phase_number' THEN c.DATA_TYPE IN ('int','bigint') AND c.COLUMN_TYPE NOT LIKE '%unsigned%' AND c.COLUMN_DEFAULT IS NULL
          ELSE c.COLUMN_TYPE IN ('char(3)','varchar(3)') AND c.COLUMN_DEFAULT = 'USD'
       END, 1, 0)
FROM fields f LEFT JOIN information_schema.COLUMNS c
    ON c.TABLE_SCHEMA = DATABASE() AND c.TABLE_NAME = f.tbl AND c.COLUMN_NAME = f.col;

-- 只为原本没有索引的列补建索引。已有唯一索引和资讯外键支撑索引只改名，不先删除。
INSERT INTO schema_changes_60 (tbl, change_sql, supported)
WITH expected (tbl, col, non_unique, old_name, target_name) AS (
    SELECT 'cases', 'deleted_at', 1, NULL, 'idx_cases_deleted_at' UNION ALL
    SELECT 'cost_items', 'deleted_at', 1, NULL, 'idx_cost_items_deleted_at' UNION ALL
    SELECT 'faqs', 'deleted_at', 1, NULL, 'idx_faqs_deleted_at' UNION ALL
    SELECT 'leads', 'deleted_at', 1, NULL, 'idx_leads_deleted_at' UNION ALL
    SELECT 'media', 'deleted_at', 1, NULL, 'idx_media_deleted_at' UNION ALL
    SELECT 'milestones', 'deleted_at', 1, NULL, 'idx_milestones_deleted_at' UNION ALL
    SELECT 'navigations', 'deleted_at', 1, NULL, 'idx_navigations_deleted_at' UNION ALL
    SELECT 'pages', 'deleted_at', 1, NULL, 'idx_pages_deleted_at' UNION ALL
    SELECT 'project_advantages', 'deleted_at', 1, NULL, 'idx_project_advantages_deleted_at' UNION ALL
    SELECT 'projects', 'deleted_at', 1, NULL, 'idx_projects_deleted_at' UNION ALL
    SELECT 'requirements', 'deleted_at', 1, NULL, 'idx_requirements_deleted_at' UNION ALL
    SELECT 'testimonials', 'deleted_at', 1, NULL, 'idx_testimonials_deleted_at' UNION ALL
    SELECT 'timeline_phases', 'deleted_at', 1, NULL, 'idx_timeline_phases_deleted_at' UNION ALL
    SELECT 'users', 'role', 1, NULL, 'idx_users_role' UNION ALL
    SELECT 'home_configs', 'config_key', 0, 'uk_config_key', 'idx_home_configs_config_key' UNION ALL
    SELECT 'projects', 'slug', 0, 'uk_slug', 'idx_projects_slug' UNION ALL
    SELECT 'pages', 'slug', 0, 'uk_slug', 'idx_pages_slug' UNION ALL
    SELECT 'permissions', 'code', 0, 'uk_permissions_code', 'idx_permissions_code' UNION ALL
    SELECT 'roles', 'code', 0, 'uk_roles_code', 'idx_roles_code' UNION ALL
    SELECT 'users', 'username', 0, 'uk_username', 'idx_users_username' UNION ALL
    SELECT 'project_news', 'page_id', 1, 'fk_pn_page', 'fk_project_news_page'
), actual AS (
    SELECT TABLE_NAME, INDEX_NAME, COUNT(*) AS parts, MAX(COLUMN_NAME) AS col,
           MAX(NON_UNIQUE) AS non_unique, MAX(INDEX_TYPE) = 'BTREE' AND MAX(SUB_PART) IS NULL
           AND MAX(COLLATION) = 'A' AND MAX(IS_VISIBLE) = 'YES' AS valid_index
    FROM information_schema.STATISTICS WHERE TABLE_SCHEMA = DATABASE()
    GROUP BY TABLE_NAME, INDEX_NAME
)
SELECT e.tbl,
       CASE
         WHEN COUNT(a.INDEX_NAME) = 0 THEN CONCAT('ADD INDEX ', e.target_name, ' (', e.col, ')')
         WHEN MAX(a.INDEX_NAME) = e.old_name THEN CONCAT('RENAME INDEX ', e.old_name, ' TO ', e.target_name)
       END,
       IF((COUNT(a.INDEX_NAME) = 0 AND e.old_name IS NULL) OR
          (COUNT(a.INDEX_NAME) = 1 AND MAX(a.parts) = 1 AND MAX(a.valid_index)
           AND MAX(a.col) = e.col AND MAX(a.non_unique) = e.non_unique
           AND MAX(a.INDEX_NAME) IN (e.old_name, e.target_name)), 1, 0)
FROM expected e LEFT JOIN actual a ON a.TABLE_NAME = e.tbl
    AND (a.INDEX_NAME IN (e.old_name, e.target_name) OR (a.parts = 1 AND a.col = e.col))
GROUP BY e.tbl, e.col, e.non_unique, e.old_name, e.target_name;

-- 七种项目子项及导航父子关系原来都限制删除。保留外键检查，由 MySQL 拒绝悬空的存量引用。
INSERT INTO schema_changes_60 (tbl, change_sql, supported)
WITH expected (tbl, col, parent_tbl, fk) AS (
    SELECT 'cases', 'project_id', 'projects', 'fk_projects_cases' UNION ALL
    SELECT 'cost_items', 'project_id', 'projects', 'fk_projects_cost_items' UNION ALL
    SELECT 'faqs', 'project_id', 'projects', 'fk_projects_fa_qs' UNION ALL
    SELECT 'milestones', 'project_id', 'projects', 'fk_projects_milestones' UNION ALL
    SELECT 'requirements', 'project_id', 'projects', 'fk_projects_requirements' UNION ALL
    SELECT 'testimonials', 'project_id', 'projects', 'fk_projects_testimonials' UNION ALL
    SELECT 'timeline_phases', 'project_id', 'projects', 'fk_projects_timeline_phases' UNION ALL
    SELECT 'navigations', 'parent_id', 'navigations', 'fk_navigations_children'
), actual AS (
    SELECT k.TABLE_NAME, k.CONSTRAINT_NAME, MAX(k.COLUMN_NAME) AS col,
           MAX(k.REFERENCED_TABLE_NAME) AS parent_tbl, COUNT(*) = 1 AND MAX(k.REFERENCED_TABLE_SCHEMA) = DATABASE()
           AND MAX(k.REFERENCED_COLUMN_NAME) = 'id' AND MAX(r.UPDATE_RULE) = 'NO ACTION'
           AND MAX(r.DELETE_RULE) = 'NO ACTION' AS valid_fk
    FROM information_schema.KEY_COLUMN_USAGE k
    JOIN information_schema.REFERENTIAL_CONSTRAINTS r USING (CONSTRAINT_SCHEMA, TABLE_NAME, CONSTRAINT_NAME)
    WHERE k.CONSTRAINT_SCHEMA = DATABASE()
    GROUP BY k.TABLE_NAME, k.CONSTRAINT_NAME
)
SELECT e.tbl, IF(COUNT(a.CONSTRAINT_NAME) = 0,
       CONCAT('ADD CONSTRAINT ', e.fk, ' FOREIGN KEY (', e.col, ') REFERENCES ', e.parent_tbl, '(id) ON DELETE NO ACTION'), NULL),
       IF(COUNT(a.CONSTRAINT_NAME) = 0 OR
          (COUNT(a.CONSTRAINT_NAME) = 1 AND MAX(a.valid_fk) AND MAX(a.CONSTRAINT_NAME) = e.fk
           AND MAX(a.col) = e.col AND MAX(a.parent_tbl) = e.parent_tbl), 1, 0)
FROM expected e LEFT JOIN actual a ON a.TABLE_NAME = e.tbl AND (a.CONSTRAINT_NAME = e.fk OR a.col = e.col)
GROUP BY e.tbl, e.col, e.parent_tbl, e.fk;

-- 同表的变更合并执行，已符合目标的表不发出 ALTER。
SET @ddl = (SELECT COALESCE(CONCAT('ALTER TABLE cases ', GROUP_CONCAT(change_sql ORDER BY change_sql)), 'SELECT 1')
            FROM schema_changes_60 WHERE tbl = 'cases');
PREPARE apply_schema FROM @ddl;
EXECUTE apply_schema;
DEALLOCATE PREPARE apply_schema;

SET @ddl = (SELECT COALESCE(CONCAT('ALTER TABLE cost_items ', GROUP_CONCAT(change_sql ORDER BY change_sql)), 'SELECT 1')
            FROM schema_changes_60 WHERE tbl = 'cost_items');
PREPARE apply_schema FROM @ddl;
EXECUTE apply_schema;
DEALLOCATE PREPARE apply_schema;

SET @ddl = (SELECT COALESCE(CONCAT('ALTER TABLE faqs ', GROUP_CONCAT(change_sql ORDER BY change_sql)), 'SELECT 1')
            FROM schema_changes_60 WHERE tbl = 'faqs');
PREPARE apply_schema FROM @ddl;
EXECUTE apply_schema;
DEALLOCATE PREPARE apply_schema;

SET @ddl = (SELECT COALESCE(CONCAT('ALTER TABLE home_configs ', GROUP_CONCAT(change_sql ORDER BY change_sql)), 'SELECT 1')
            FROM schema_changes_60 WHERE tbl = 'home_configs');
PREPARE apply_schema FROM @ddl;
EXECUTE apply_schema;
DEALLOCATE PREPARE apply_schema;

SET @ddl = (SELECT COALESCE(CONCAT('ALTER TABLE lawyers ', GROUP_CONCAT(change_sql ORDER BY change_sql)), 'SELECT 1')
            FROM schema_changes_60 WHERE tbl = 'lawyers');
PREPARE apply_schema FROM @ddl;
EXECUTE apply_schema;
DEALLOCATE PREPARE apply_schema;

SET @ddl = (SELECT COALESCE(CONCAT('ALTER TABLE leads ', GROUP_CONCAT(change_sql ORDER BY change_sql)), 'SELECT 1')
            FROM schema_changes_60 WHERE tbl = 'leads');
PREPARE apply_schema FROM @ddl;
EXECUTE apply_schema;
DEALLOCATE PREPARE apply_schema;

SET @ddl = (SELECT COALESCE(CONCAT('ALTER TABLE media ', GROUP_CONCAT(change_sql ORDER BY change_sql)), 'SELECT 1')
            FROM schema_changes_60 WHERE tbl = 'media');
PREPARE apply_schema FROM @ddl;
EXECUTE apply_schema;
DEALLOCATE PREPARE apply_schema;

SET @ddl = (SELECT COALESCE(CONCAT('ALTER TABLE milestones ', GROUP_CONCAT(change_sql ORDER BY change_sql)), 'SELECT 1')
            FROM schema_changes_60 WHERE tbl = 'milestones');
PREPARE apply_schema FROM @ddl;
EXECUTE apply_schema;
DEALLOCATE PREPARE apply_schema;

SET @ddl = (SELECT COALESCE(CONCAT('ALTER TABLE navigations ', GROUP_CONCAT(change_sql ORDER BY change_sql)), 'SELECT 1')
            FROM schema_changes_60 WHERE tbl = 'navigations');
PREPARE apply_schema FROM @ddl;
EXECUTE apply_schema;
DEALLOCATE PREPARE apply_schema;

SET @ddl = (SELECT COALESCE(CONCAT('ALTER TABLE operation_logs ', GROUP_CONCAT(change_sql ORDER BY change_sql)), 'SELECT 1')
            FROM schema_changes_60 WHERE tbl = 'operation_logs');
PREPARE apply_schema FROM @ddl;
EXECUTE apply_schema;
DEALLOCATE PREPARE apply_schema;

SET @ddl = (SELECT COALESCE(CONCAT('ALTER TABLE pages ', GROUP_CONCAT(change_sql ORDER BY change_sql)), 'SELECT 1')
            FROM schema_changes_60 WHERE tbl = 'pages');
PREPARE apply_schema FROM @ddl;
EXECUTE apply_schema;
DEALLOCATE PREPARE apply_schema;

SET @ddl = (SELECT COALESCE(CONCAT('ALTER TABLE permissions ', GROUP_CONCAT(change_sql ORDER BY change_sql)), 'SELECT 1')
            FROM schema_changes_60 WHERE tbl = 'permissions');
PREPARE apply_schema FROM @ddl;
EXECUTE apply_schema;
DEALLOCATE PREPARE apply_schema;

SET @ddl = (SELECT COALESCE(CONCAT('ALTER TABLE project_advantages ', GROUP_CONCAT(change_sql ORDER BY change_sql)), 'SELECT 1')
            FROM schema_changes_60 WHERE tbl = 'project_advantages');
PREPARE apply_schema FROM @ddl;
EXECUTE apply_schema;
DEALLOCATE PREPARE apply_schema;

SET @ddl = (SELECT COALESCE(CONCAT('ALTER TABLE projects ', GROUP_CONCAT(change_sql ORDER BY change_sql)), 'SELECT 1')
            FROM schema_changes_60 WHERE tbl = 'projects');
PREPARE apply_schema FROM @ddl;
EXECUTE apply_schema;
DEALLOCATE PREPARE apply_schema;

SET @ddl = (SELECT COALESCE(CONCAT('ALTER TABLE requirements ', GROUP_CONCAT(change_sql ORDER BY change_sql)), 'SELECT 1')
            FROM schema_changes_60 WHERE tbl = 'requirements');
PREPARE apply_schema FROM @ddl;
EXECUTE apply_schema;
DEALLOCATE PREPARE apply_schema;

SET @ddl = (SELECT COALESCE(CONCAT('ALTER TABLE role_permissions ', GROUP_CONCAT(change_sql ORDER BY change_sql)), 'SELECT 1')
            FROM schema_changes_60 WHERE tbl = 'role_permissions');
PREPARE apply_schema FROM @ddl;
EXECUTE apply_schema;
DEALLOCATE PREPARE apply_schema;

SET @ddl = (SELECT COALESCE(CONCAT('ALTER TABLE roles ', GROUP_CONCAT(change_sql ORDER BY change_sql)), 'SELECT 1')
            FROM schema_changes_60 WHERE tbl = 'roles');
PREPARE apply_schema FROM @ddl;
EXECUTE apply_schema;
DEALLOCATE PREPARE apply_schema;

SET @ddl = (SELECT COALESCE(CONCAT('ALTER TABLE testimonials ', GROUP_CONCAT(change_sql ORDER BY change_sql)), 'SELECT 1')
            FROM schema_changes_60 WHERE tbl = 'testimonials');
PREPARE apply_schema FROM @ddl;
EXECUTE apply_schema;
DEALLOCATE PREPARE apply_schema;

SET @ddl = (SELECT COALESCE(CONCAT('ALTER TABLE timeline_phases ', GROUP_CONCAT(change_sql ORDER BY change_sql)), 'SELECT 1')
            FROM schema_changes_60 WHERE tbl = 'timeline_phases');
PREPARE apply_schema FROM @ddl;
EXECUTE apply_schema;
DEALLOCATE PREPARE apply_schema;

SET @ddl = (SELECT COALESCE(CONCAT('ALTER TABLE user_permission_overrides ', GROUP_CONCAT(change_sql ORDER BY change_sql)), 'SELECT 1')
            FROM schema_changes_60 WHERE tbl = 'user_permission_overrides');
PREPARE apply_schema FROM @ddl;
EXECUTE apply_schema;
DEALLOCATE PREPARE apply_schema;

SET @ddl = (SELECT COALESCE(CONCAT('ALTER TABLE users ', GROUP_CONCAT(change_sql ORDER BY change_sql)), 'SELECT 1')
            FROM schema_changes_60 WHERE tbl = 'users');
PREPARE apply_schema FROM @ddl;
EXECUTE apply_schema;
DEALLOCATE PREPARE apply_schema;

SET @ddl = (SELECT COALESCE(CONCAT('ALTER TABLE project_news ', GROUP_CONCAT(change_sql ORDER BY change_sql)), 'SELECT 1')
            FROM schema_changes_60 WHERE tbl = 'project_news');
PREPARE apply_schema FROM @ddl;
EXECUTE apply_schema;
DEALLOCATE PREPARE apply_schema;

DROP TEMPORARY TABLE schema_changes_60;
