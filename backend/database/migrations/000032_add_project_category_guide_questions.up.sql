-- 类目 FAQ 问答：原前端按 slug 硬编码了一份引导文案与问答，
-- 移到后台由运营维护，代码不再内置业务文案。
-- 存储为 JSON 数组：[{"title":"...","answer":"..."}]
-- MySQL 会隐式提交 DDL，重试时检测列是否已存在。
SET @add_guide_questions = IF(
    EXISTS (
        SELECT 1 FROM information_schema.COLUMNS
        WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'project_categories' AND COLUMN_NAME = 'guide_questions'
    ),
    'SELECT 1',
    'ALTER TABLE `project_categories` ADD COLUMN `guide_questions` JSON NULL'
);
PREPARE add_guide_questions FROM @add_guide_questions;
EXECUTE add_guide_questions;
DEALLOCATE PREPARE add_guide_questions;
