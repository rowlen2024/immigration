-- 仅新审查事件可记录脱敏明细。旧事件和仅有统计的事件保留 NULL。
SET @review_detail = IF(EXISTS (
    SELECT 1 FROM information_schema.COLUMNS
    WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'article_review_events' AND COLUMN_NAME = 'detail'
), 'SELECT 1', 'ALTER TABLE article_review_events ADD COLUMN detail JSON NULL');
PREPARE add_review_detail FROM @review_detail;
EXECUTE add_review_detail;
DEALLOCATE PREPARE add_review_detail;
