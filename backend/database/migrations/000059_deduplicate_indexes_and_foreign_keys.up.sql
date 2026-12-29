-- 仅删除旧版 AutoMigrate 生成的副本。先核对所有定义，再执行会隐式提交的 ALTER TABLE。
-- 空库和中断重试允许副本不存在。原定义缺失或同名对象用途不同时，在首条 DDL 前中止。
DROP TEMPORARY TABLE IF EXISTS schema_cleanup_59;
CREATE TEMPORARY TABLE schema_cleanup_59 (
    tbl VARCHAR(64) NOT NULL,
    drop_clause VARCHAR(128),
    matched TINYINT NOT NULL,
    CONSTRAINT ck_000059_expected_definition CHECK (matched = 1)
) ENGINE=InnoDB;

-- 两个索引都必须是指定列的完整、升序、可见、非唯一单列 BTREE。
INSERT INTO schema_cleanup_59 (tbl, drop_clause, matched)
WITH expected (tbl, col, original, duplicate_name) AS (
    SELECT 'requirements', 'project_id', 'idx_requirements_project', 'idx_requirements_project_id' UNION ALL
    SELECT 'cost_items', 'project_id', 'idx_cost_items_project', 'idx_cost_items_project_id' UNION ALL
    SELECT 'timeline_phases', 'project_id', 'idx_timeline_phases_project', 'idx_timeline_phases_project_id' UNION ALL
    SELECT 'milestones', 'project_id', 'idx_milestones_project', 'idx_milestones_project_id' UNION ALL
    SELECT 'faqs', 'project_id', 'idx_faqs_project', 'idx_faqs_project_id' UNION ALL
    SELECT 'cases', 'project_id', 'idx_cases_project', 'idx_cases_project_id' UNION ALL
    SELECT 'pages', 'project_id', 'idx_pages_project', 'idx_pages_project_id' UNION ALL
    SELECT 'leads', 'interested_project', 'idx_leads_project', 'idx_leads_interested_project' UNION ALL
    SELECT 'operation_logs', 'operator_id', 'idx_oplogs_operator', 'idx_operation_logs_operator_id' UNION ALL
    SELECT 'operation_logs', 'action', 'idx_oplogs_action', 'idx_operation_logs_action' UNION ALL
    SELECT 'operation_logs', 'created_at', 'idx_oplogs_created', 'idx_operation_logs_created_at' UNION ALL
    SELECT 'navigations', 'parent_id', 'idx_navigations_parent', 'idx_navigations_parent_id' UNION ALL
    SELECT 'navigations', 'project_id', 'idx_nav_project_id', 'idx_navigations_project_id' UNION ALL
    SELECT 'navigations', 'page_id', 'idx_nav_page_id', 'idx_navigations_page_id' UNION ALL
    SELECT 'lawyers', 'deleted_at', 'idx_deleted_at', 'idx_lawyers_deleted_at' UNION ALL
    SELECT 'testimonials', 'project_id', 'idx_testimonials_project', 'idx_testimonials_project_id'
), actual AS (
    SELECT TABLE_NAME, INDEX_NAME, MAX(COLUMN_NAME) AS col,
           COUNT(*) = 1 AND MAX(NON_UNIQUE) = 1 AND MAX(INDEX_TYPE) = 'BTREE'
           AND MAX(SUB_PART) IS NULL AND MAX(COLLATION) = 'A' AND MAX(IS_VISIBLE) = 'YES' AS valid_index
    FROM information_schema.STATISTICS
    WHERE TABLE_SCHEMA = DATABASE()
    GROUP BY TABLE_NAME, INDEX_NAME
)
SELECT e.tbl, IF(d.INDEX_NAME IS NULL, NULL, CONCAT('DROP INDEX ', e.duplicate_name)),
       IF(o.valid_index AND o.col = e.col AND
          (d.INDEX_NAME IS NULL OR (d.valid_index AND d.col = e.col)), 1, 0)
FROM expected e
LEFT JOIN actual o ON o.TABLE_NAME = e.tbl AND o.INDEX_NAME = e.original
LEFT JOIN actual d ON d.TABLE_NAME = e.tbl AND d.INDEX_NAME = e.duplicate_name;

-- 000019 和 000020 的级联外键继续生效。只撤销同列、同目标的旧 NO ACTION 外键。
-- 旧库的 fk_project_news_page 也可能是唯一以 page_id 开头的索引，不能随同名外键删除。
INSERT INTO schema_cleanup_59 (tbl, drop_clause, matched)
WITH expected (tbl, col, parent_tbl, original, duplicate_name) AS (
    SELECT 'project_advantages', 'project_id', 'projects', 'fk_project_advantages_project', 'fk_projects_advantages' UNION ALL
    SELECT 'project_news', 'project_id', 'projects', 'fk_pn_project', 'fk_project_news_project' UNION ALL
    SELECT 'project_news', 'page_id', 'pages', 'fk_pn_page', 'fk_project_news_page'
), actual AS (
    SELECT k.TABLE_NAME, k.CONSTRAINT_NAME, MAX(k.COLUMN_NAME) AS col,
           MAX(k.REFERENCED_TABLE_NAME) AS parent_tbl, MAX(r.DELETE_RULE) AS on_delete,
           COUNT(*) = 1 AND MAX(k.REFERENCED_TABLE_SCHEMA) = DATABASE()
           AND MAX(k.REFERENCED_COLUMN_NAME) = 'id' AND MAX(r.UPDATE_RULE) = 'NO ACTION' AS valid_fk
    FROM information_schema.KEY_COLUMN_USAGE k
    JOIN information_schema.REFERENTIAL_CONSTRAINTS r USING (CONSTRAINT_SCHEMA, TABLE_NAME, CONSTRAINT_NAME)
    WHERE k.CONSTRAINT_SCHEMA = DATABASE()
    GROUP BY k.TABLE_NAME, k.CONSTRAINT_NAME
)
SELECT e.tbl, IF(d.CONSTRAINT_NAME IS NULL, NULL, CONCAT('DROP FOREIGN KEY ', e.duplicate_name)),
       IF(o.valid_fk AND o.col = e.col AND o.parent_tbl = e.parent_tbl AND o.on_delete = 'CASCADE'
          AND (d.CONSTRAINT_NAME IS NULL OR
              (d.valid_fk AND d.col = e.col AND d.parent_tbl = e.parent_tbl AND d.on_delete = 'NO ACTION')), 1, 0)
FROM expected e
LEFT JOIN actual o ON o.TABLE_NAME = e.tbl AND o.CONSTRAINT_NAME = e.original
LEFT JOIN actual d ON d.TABLE_NAME = e.tbl AND d.CONSTRAINT_NAME = e.duplicate_name;

-- 每张表合并为一次变更。已处理的表没有待删项，重试时跳过。
SET @ddl = (SELECT COALESCE(CONCAT('ALTER TABLE requirements ', GROUP_CONCAT(drop_clause)), 'SELECT 1')
            FROM schema_cleanup_59 WHERE tbl = 'requirements');
PREPARE cleanup FROM @ddl;
EXECUTE cleanup;
DEALLOCATE PREPARE cleanup;

SET @ddl = (SELECT COALESCE(CONCAT('ALTER TABLE cost_items ', GROUP_CONCAT(drop_clause)), 'SELECT 1')
            FROM schema_cleanup_59 WHERE tbl = 'cost_items');
PREPARE cleanup FROM @ddl;
EXECUTE cleanup;
DEALLOCATE PREPARE cleanup;

SET @ddl = (SELECT COALESCE(CONCAT('ALTER TABLE timeline_phases ', GROUP_CONCAT(drop_clause)), 'SELECT 1')
            FROM schema_cleanup_59 WHERE tbl = 'timeline_phases');
PREPARE cleanup FROM @ddl;
EXECUTE cleanup;
DEALLOCATE PREPARE cleanup;

SET @ddl = (SELECT COALESCE(CONCAT('ALTER TABLE milestones ', GROUP_CONCAT(drop_clause)), 'SELECT 1')
            FROM schema_cleanup_59 WHERE tbl = 'milestones');
PREPARE cleanup FROM @ddl;
EXECUTE cleanup;
DEALLOCATE PREPARE cleanup;

SET @ddl = (SELECT COALESCE(CONCAT('ALTER TABLE faqs ', GROUP_CONCAT(drop_clause)), 'SELECT 1')
            FROM schema_cleanup_59 WHERE tbl = 'faqs');
PREPARE cleanup FROM @ddl;
EXECUTE cleanup;
DEALLOCATE PREPARE cleanup;

SET @ddl = (SELECT COALESCE(CONCAT('ALTER TABLE cases ', GROUP_CONCAT(drop_clause)), 'SELECT 1')
            FROM schema_cleanup_59 WHERE tbl = 'cases');
PREPARE cleanup FROM @ddl;
EXECUTE cleanup;
DEALLOCATE PREPARE cleanup;

SET @ddl = (SELECT COALESCE(CONCAT('ALTER TABLE pages ', GROUP_CONCAT(drop_clause)), 'SELECT 1')
            FROM schema_cleanup_59 WHERE tbl = 'pages');
PREPARE cleanup FROM @ddl;
EXECUTE cleanup;
DEALLOCATE PREPARE cleanup;

SET @ddl = (SELECT COALESCE(CONCAT('ALTER TABLE leads ', GROUP_CONCAT(drop_clause)), 'SELECT 1')
            FROM schema_cleanup_59 WHERE tbl = 'leads');
PREPARE cleanup FROM @ddl;
EXECUTE cleanup;
DEALLOCATE PREPARE cleanup;

SET @ddl = (SELECT COALESCE(CONCAT('ALTER TABLE operation_logs ', GROUP_CONCAT(drop_clause)), 'SELECT 1')
            FROM schema_cleanup_59 WHERE tbl = 'operation_logs');
PREPARE cleanup FROM @ddl;
EXECUTE cleanup;
DEALLOCATE PREPARE cleanup;

SET @ddl = (SELECT COALESCE(CONCAT('ALTER TABLE navigations ', GROUP_CONCAT(drop_clause)), 'SELECT 1')
            FROM schema_cleanup_59 WHERE tbl = 'navigations');
PREPARE cleanup FROM @ddl;
EXECUTE cleanup;
DEALLOCATE PREPARE cleanup;

SET @ddl = (SELECT COALESCE(CONCAT('ALTER TABLE lawyers ', GROUP_CONCAT(drop_clause)), 'SELECT 1')
            FROM schema_cleanup_59 WHERE tbl = 'lawyers');
PREPARE cleanup FROM @ddl;
EXECUTE cleanup;
DEALLOCATE PREPARE cleanup;

SET @ddl = (SELECT COALESCE(CONCAT('ALTER TABLE testimonials ', GROUP_CONCAT(drop_clause)), 'SELECT 1')
            FROM schema_cleanup_59 WHERE tbl = 'testimonials');
PREPARE cleanup FROM @ddl;
EXECUTE cleanup;
DEALLOCATE PREPARE cleanup;

SET @ddl = (SELECT COALESCE(CONCAT('ALTER TABLE project_advantages ', GROUP_CONCAT(drop_clause)), 'SELECT 1')
            FROM schema_cleanup_59 WHERE tbl = 'project_advantages');
PREPARE cleanup FROM @ddl;
EXECUTE cleanup;
DEALLOCATE PREPARE cleanup;

SET @ddl = (SELECT COALESCE(CONCAT('ALTER TABLE project_news ', GROUP_CONCAT(drop_clause)), 'SELECT 1')
            FROM schema_cleanup_59 WHERE tbl = 'project_news');
PREPARE cleanup FROM @ddl;
EXECUTE cleanup;
DEALLOCATE PREPARE cleanup;

DROP TEMPORARY TABLE schema_cleanup_59;
