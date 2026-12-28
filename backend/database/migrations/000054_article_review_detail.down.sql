-- 仅移除脱敏明细，保留审查时间与统计。
SET @review_detail = IF(EXISTS (
    SELECT 1 FROM information_schema.COLUMNS
    WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'article_review_events' AND COLUMN_NAME = 'detail'
), 'ALTER TABLE article_review_events DROP COLUMN detail', 'SELECT 1');
PREPARE drop_review_detail FROM @review_detail;
EXECUTE drop_review_detail;
DEALLOCATE PREPARE drop_review_detail;
