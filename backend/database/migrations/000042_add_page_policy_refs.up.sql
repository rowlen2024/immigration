CREATE TABLE IF NOT EXISTS page_policy_refs (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  page_id BIGINT UNSIGNED NOT NULL,
  policy_id BIGINT UNSIGNED NOT NULL,
  version BIGINT UNSIGNED NOT NULL,
  scope JSON NOT NULL,
  event_date VARCHAR(10) NOT NULL DEFAULT '',
  historical BOOLEAN NOT NULL DEFAULT FALSE,
  quote TEXT NOT NULL,
  saved_digest CHAR(64) NOT NULL,
  stale BOOLEAN NOT NULL DEFAULT FALSE,
  PRIMARY KEY (id),
  KEY idx_page_policy_page (page_id),
  KEY idx_page_policy_version (policy_id, version, page_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
