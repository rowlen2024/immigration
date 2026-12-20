SET NAMES utf8mb4;

-- A retry may see our previous row. A different owner of this code must fail.
INSERT INTO permissions (code, name, module, action, sort_order)
SELECT 'ai:body', '使用 AI 正文审校与优化', 'ai', 'body', 154
WHERE NOT EXISTS (SELECT 1 FROM permissions WHERE code='ai:body' AND module='ai' AND action='body');

INSERT IGNORE INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r JOIN permissions p
WHERE r.code='admin' AND p.code='ai:body';
