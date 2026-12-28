-- 新任务不沿用旧审核凭证。租约只在领取与提交的短事务内加锁。
CREATE TABLE IF NOT EXISTS ai_correction_tasks (
 id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
 user_id BIGINT UNSIGNED NOT NULL,
 page_id BIGINT UNSIGNED NOT NULL,
 request_id CHAR(36) NOT NULL,
 request_hash CHAR(64) NOT NULL,
 base_revision CHAR(64) NOT NULL,
 settings_version BIGINT UNSIGNED NOT NULL,
 title VARCHAR(255) NOT NULL,
 status VARCHAR(16) NOT NULL,
 stage VARCHAR(128) NOT NULL,
 error VARCHAR(512) NOT NULL DEFAULT '',
 attempts INT NOT NULL DEFAULT 0,
 calls INT NOT NULL DEFAULT 0,
 tokens INT NOT NULL DEFAULT 0,
 finding_count INT NOT NULL DEFAULT 0,
 owner CHAR(36) NOT NULL DEFAULT '',
 lease_until BIGINT NOT NULL DEFAULT 0,
 checkpoint LONGBLOB NULL,
 created_at DATETIME(3) NOT NULL,
 updated_at DATETIME(3) NOT NULL,
 PRIMARY KEY(id),
 UNIQUE KEY uk_correction_request(user_id,request_id,page_id),
 KEY idx_correction_user(user_id,id),
 KEY idx_correction_page(user_id,page_id,id),
 KEY idx_correction_ready(status,lease_until,id),
 KEY idx_correction_day(user_id,status,updated_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS ai_correction_reports (
 task_id BIGINT UNSIGNED NOT NULL,
 body MEDIUMBLOB NOT NULL,
 PRIMARY KEY(task_id),
 CONSTRAINT fk_correction_report FOREIGN KEY(task_id) REFERENCES ai_correction_tasks(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS ai_correction_findings (
 id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
 task_id BIGINT UNSIGNED NOT NULL,
 line INT UNSIGNED NOT NULL,
 quote TEXT NOT NULL,
 fix TEXT NOT NULL,
 problem TEXT NOT NULL,
 basis TEXT NOT NULL,
 priority VARCHAR(32) NOT NULL,
 decision VARCHAR(16) NOT NULL DEFAULT 'pending',
 decided_at DATETIME(3) NULL,
 PRIMARY KEY(id),
 KEY idx_correction_items(task_id,id),
 CONSTRAINT fk_correction_items FOREIGN KEY(task_id) REFERENCES ai_correction_reports(task_id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS ai_correction_evidence (
 id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
 finding_id BIGINT UNSIGNED NOT NULL,
 title TEXT NOT NULL,
 url TEXT NOT NULL,
 excerpt TEXT NOT NULL,
 page INT NOT NULL DEFAULT 0,
 retrieved_at DATETIME(3) NOT NULL,
 PRIMARY KEY(id),
 KEY idx_correction_proof(finding_id,id),
 CONSTRAINT fk_correction_proof FOREIGN KEY(finding_id) REFERENCES ai_correction_findings(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
