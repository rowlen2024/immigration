SET @drop_guide_questions = IF(
    EXISTS (
        SELECT 1 FROM information_schema.COLUMNS
        WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'project_categories' AND COLUMN_NAME = 'guide_questions'
    ),
    'ALTER TABLE `project_categories` DROP COLUMN `guide_questions`',
    'SELECT 1'
);
PREPARE drop_guide_questions FROM @drop_guide_questions;
EXECUTE drop_guide_questions;
DEALLOCATE PREPARE drop_guide_questions;
