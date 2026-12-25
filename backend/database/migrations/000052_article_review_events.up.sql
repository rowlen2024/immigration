CREATE TABLE IF NOT EXISTS article_review_events (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  page_id BIGINT UNSIGNED NOT NULL,
  actor_id BIGINT UNSIGNED NOT NULL,
  digest CHAR(64) NOT NULL,
  action VARCHAR(16) NOT NULL,
  result VARCHAR(16) NOT NULL,
  total INT UNSIGNED NOT NULL DEFAULT 0,
  assessed INT UNSIGNED NOT NULL DEFAULT 0,
  missing INT UNSIGNED NOT NULL DEFAULT 0,
  created_at BIGINT NOT NULL COMMENT 'UTC Unix milliseconds',
  PRIMARY KEY (id),
  KEY idx_review_event_page (page_id, id),
  KEY idx_review_event_created (created_at, page_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
