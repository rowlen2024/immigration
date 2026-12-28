-- 仅在停用纠错服务、已备份时撤销。保留任务数据。
SET @scope_sql = IF(EXISTS (
    SELECT 1 FROM information_schema.REFERENTIAL_CONSTRAINTS WHERE CONSTRAINT_SCHEMA=DATABASE()
    AND TABLE_NAME='ai_correction_tasks' AND CONSTRAINT_NAME='fk_correction_page'
), 'ALTER TABLE ai_correction_tasks DROP FOREIGN KEY fk_correction_page', 'SELECT 1');
PREPARE undo_scope FROM @scope_sql;
EXECUTE undo_scope;
DEALLOCATE PREPARE undo_scope;

SET @scope_sql = IF(EXISTS (
    SELECT 1 FROM information_schema.COLUMNS WHERE TABLE_SCHEMA=DATABASE()
    AND TABLE_NAME='ai_correction_tasks' AND COLUMN_NAME='requires_projects'
), 'ALTER TABLE ai_correction_tasks DROP COLUMN requires_projects', 'SELECT 1');
PREPARE undo_scope FROM @scope_sql;
EXECUTE undo_scope;
DEALLOCATE PREPARE undo_scope;
