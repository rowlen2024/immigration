-- 已有任务无法还原发起时的项目关联，保守要求项目读取权。新任务显式保存权限范围。
SET @scope_sql = IF(EXISTS (
    SELECT 1 FROM information_schema.COLUMNS WHERE TABLE_SCHEMA=DATABASE()
    AND TABLE_NAME='ai_correction_tasks' AND COLUMN_NAME='requires_projects'
), 'SELECT 1', 'ALTER TABLE ai_correction_tasks ADD COLUMN requires_projects TINYINT(1) NOT NULL DEFAULT 1');
PREPARE set_scope FROM @scope_sql;
EXECUTE set_scope;
DEALLOCATE PREPARE set_scope;

-- 页面为硬删除。任务的下级报告、建议和引用已有级联外键。发现孤儿记录应中止，由运维核对。
SET @scope_sql = IF(EXISTS (
    SELECT 1 FROM information_schema.REFERENTIAL_CONSTRAINTS WHERE CONSTRAINT_SCHEMA=DATABASE()
    AND TABLE_NAME='ai_correction_tasks' AND CONSTRAINT_NAME='fk_correction_page'
), 'SELECT 1', 'ALTER TABLE ai_correction_tasks ADD CONSTRAINT fk_correction_page FOREIGN KEY(page_id) REFERENCES pages(id) ON DELETE CASCADE');
PREPARE set_scope FROM @scope_sql;
EXECUTE set_scope;
DEALLOCATE PREPARE set_scope;
