SET NAMES utf8mb4;

INSERT IGNORE INTO permissions (code, name, module, action, sort_order) VALUES
('ai:seo', '使用 SEO 文案助手', 'ai', 'seo', 150),
('ai:manage', '管理 AI 模型设置', 'ai', 'manage', 151),
('ai:skills', '编辑与试跑 AI 技能', 'ai', 'skills', 152),
('ai:publish', '发布与回滚 AI 技能', 'ai', 'publish', 153);

INSERT IGNORE INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r JOIN permissions p
WHERE r.code = 'admin' AND p.code IN ('ai:seo', 'ai:manage', 'ai:skills', 'ai:publish');
