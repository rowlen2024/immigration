-- 停写后通过 server migrate 执行。先由 RunMigrations 在本事务中重绑旧报告和断点。
DROP TEMPORARY TABLE IF EXISTS model_cleanup_61;
CREATE TEMPORARY TABLE model_cleanup_61 (
    tbl VARCHAR(64) PRIMARY KEY,
    present TINYINT NOT NULL,
    matched TINYINT NOT NULL,
    CONSTRAINT ck_000061_known_definition CHECK (matched = 1)
) ENGINE=InnoDB;

-- 允许重试已完成的删列，不接受未知定义、缺表或直接跳过密文迁移。
INSERT INTO model_cleanup_61 (tbl, present, matched)
WITH expected (tbl, col, initial) AS (
    SELECT 'ai_model_settings', 'version', '0' UNION ALL
    SELECT 'ai_skill_versions', 'model_settings_version', '0' UNION ALL
    SELECT 'ai_correction_tasks', 'settings_version', NULL
)
SELECT e.tbl, c.COLUMN_NAME IS NOT NULL,
       t.TABLE_NAME IS NOT NULL AND (c.COLUMN_NAME IS NULL OR (
           c.COLUMN_TYPE = 'bigint unsigned' AND c.IS_NULLABLE = 'NO' AND c.EXTRA = ''
           AND (c.COLUMN_DEFAULT <=> e.initial)
           AND NOT EXISTS (SELECT 1 FROM information_schema.STATISTICS s WHERE s.TABLE_SCHEMA = DATABASE()
                           AND s.TABLE_NAME = e.tbl AND s.COLUMN_NAME = e.col)
           AND (e.tbl <> 'ai_correction_tasks' OR (@correction_rebound_61 <=> DATABASE())
                OR (NOT EXISTS (SELECT 1 FROM ai_correction_reports)
                    AND NOT EXISTS (SELECT 1 FROM ai_correction_tasks WHERE checkpoint IS NOT NULL)))
       ))
FROM expected e
LEFT JOIN information_schema.TABLES t ON t.TABLE_SCHEMA = DATABASE() AND t.TABLE_NAME = e.tbl
LEFT JOIN information_schema.COLUMNS c ON c.TABLE_SCHEMA = DATABASE() AND c.TABLE_NAME = e.tbl AND c.COLUMN_NAME = e.col;
SET @correction_rebound_61 = NULL;

-- 只令原本已经失效的排队或运行任务过期，当前连接下的断点可继续使用。
SET @sql61 = IF((SELECT present FROM model_cleanup_61 WHERE tbl='ai_correction_tasks'),
    'UPDATE ai_correction_tasks t JOIN ai_model_settings m ON m.id=1
     SET t.status=''expired'',t.stage=''模型设置已更新'',t.error=''请重新发起纠错。'',
         t.owner='''',t.lease_until=0,t.checkpoint=NULL,t.updated_at=NOW(3)
     WHERE t.status IN (''queued'',''running'') AND t.settings_version<>m.version', 'SELECT 1');
PREPARE model_cleanup FROM @sql61;
EXECUTE model_cleanup;
DEALLOCATE PREPARE model_cleanup;

-- 草稿的旧试跑凭证不再可用。已发布技能的样例结果只移除模型编号，保留其余字段。
UPDATE ai_skills SET tests=NULL WHERE JSON_CONTAINS_PATH(tests, 'one', '$.*.model_settings_version');
UPDATE ai_skill_versions v
JOIN (
    SELECT h.skill_key, h.version,
           JSON_OBJECTAGG(k.sample, JSON_REMOVE(JSON_EXTRACT(h.tests, CONCAT('$.', JSON_QUOTE(k.sample))),
                                               '$.model_settings_version')) AS cleaned
    FROM ai_skill_versions h
    JOIN JSON_TABLE(JSON_KEYS(h.tests), '$[*]' COLUMNS(sample VARCHAR(255) PATH '$')) k
    WHERE JSON_CONTAINS_PATH(h.tests, 'one', '$.*.model_settings_version')
    GROUP BY h.skill_key, h.version
) receipt ON receipt.skill_key=v.skill_key AND receipt.version=v.version
SET v.tests=receipt.cleaned;

SET @sql61 = IF((SELECT present FROM model_cleanup_61 WHERE tbl='ai_correction_tasks'),
    'ALTER TABLE ai_correction_tasks DROP COLUMN settings_version', 'SELECT 1');
PREPARE model_cleanup FROM @sql61;
EXECUTE model_cleanup;
DEALLOCATE PREPARE model_cleanup;

SET @sql61 = IF((SELECT present FROM model_cleanup_61 WHERE tbl='ai_skill_versions'),
    'ALTER TABLE ai_skill_versions DROP COLUMN model_settings_version', 'SELECT 1');
PREPARE model_cleanup FROM @sql61;
EXECUTE model_cleanup;
DEALLOCATE PREPARE model_cleanup;

SET @sql61 = IF((SELECT present FROM model_cleanup_61 WHERE tbl='ai_model_settings'),
    'ALTER TABLE ai_model_settings DROP COLUMN version', 'SELECT 1');
PREPARE model_cleanup FROM @sql61;
EXECUTE model_cleanup;
DEALLOCATE PREPARE model_cleanup;
DROP TEMPORARY TABLE model_cleanup_61;
