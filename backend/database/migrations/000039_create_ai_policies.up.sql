SET NAMES utf8mb4;

CREATE TABLE IF NOT EXISTS ai_policies (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
    policy_key VARCHAR(64) NOT NULL UNIQUE,
    title VARCHAR(120) NOT NULL,
    jurisdiction VARCHAR(40) NOT NULL,
    program VARCHAR(80) NOT NULL,
    topic VARCHAR(80) NOT NULL,
    subject_type VARCHAR(80) NOT NULL,
    current_version BIGINT UNSIGNED NOT NULL DEFAULT 0,
    draft_revision BIGINT UNSIGNED NOT NULL DEFAULT 1,
    base_version BIGINT UNSIGNED NOT NULL DEFAULT 0,
    draft_json JSON,
    state VARCHAR(16) NOT NULL DEFAULT 'draft',
    owner_id BIGINT UNSIGNED NOT NULL,
    review_due_at CHAR(10) NOT NULL DEFAULT '',
    updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    KEY idx_policy_scope (jurisdiction, program, topic),
    KEY idx_policy_state (state, updated_at, id),
    KEY idx_policy_due (review_due_at, id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS ai_policy_versions (
    policy_id BIGINT UNSIGNED NOT NULL,
    version BIGINT UNSIGNED NOT NULL,
    jurisdiction VARCHAR(40) NOT NULL,
    program VARCHAR(80) NOT NULL,
    topic VARCHAR(80) NOT NULL,
    subject_type VARCHAR(80) NOT NULL,
    event_type VARCHAR(60) NOT NULL,
    valid_from CHAR(10) NOT NULL,
    valid_until CHAR(10) NOT NULL DEFAULT '',
    review_due_at CHAR(10) NOT NULL,
    snapshot JSON NOT NULL,
    editor_id BIGINT UNSIGNED NOT NULL,
    reviewer_id BIGINT UNSIGNED NOT NULL,
    published_at DATETIME(3) NOT NULL,
    supersedes BIGINT UNSIGNED NOT NULL DEFAULT 0,
    PRIMARY KEY (policy_id, version),
    KEY idx_policy_active (jurisdiction, program, topic, subject_type, event_type, valid_from, valid_until),
    KEY idx_policy_review (review_due_at),
    CONSTRAINT fk_ai_policy_version FOREIGN KEY (policy_id) REFERENCES ai_policies(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS ai_policy_events (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
    policy_id BIGINT UNSIGNED NOT NULL,
    version BIGINT UNSIGNED NOT NULL,
    draft_revision BIGINT UNSIGNED NOT NULL,
    action VARCHAR(16) NOT NULL,
    actor_id BIGINT UNSIGNED NOT NULL,
    reason VARCHAR(400) NOT NULL,
    event_at DATETIME(3) NOT NULL,
    KEY idx_policy_event (policy_id, version, event_at, id),
    KEY idx_policy_withdraw (policy_id, version, action),
    CONSTRAINT fk_ai_policy_event FOREIGN KEY (policy_id) REFERENCES ai_policies(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

INSERT INTO permissions (code, name, module, action, sort_order)
SELECT 'ai:policy', '维护 AI 政策知识库', 'ai', 'policy', 155
WHERE NOT EXISTS (SELECT 1 FROM permissions WHERE code='ai:policy' AND module='ai' AND action='policy');

INSERT INTO permissions (code, name, module, action, sort_order)
SELECT 'ai:policy-publish', '审核、发布与撤回 AI 政策', 'ai', 'policy-publish', 156
WHERE NOT EXISTS (SELECT 1 FROM permissions WHERE code='ai:policy-publish' AND module='ai' AND action='policy-publish');

INSERT IGNORE INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r JOIN permissions p
WHERE r.code = 'admin' AND p.code IN ('ai:policy', 'ai:policy-publish');
