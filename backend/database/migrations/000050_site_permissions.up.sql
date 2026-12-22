SET NAMES utf8mb4;

-- 原网站权限只保留基础资料。原有普通角色及个人允许保持原码，不自动取得新分组。
UPDATE permissions SET name = '查看网站基础资料' WHERE code = 'settings:read';
UPDATE permissions SET name = '维护网站基础资料' WHERE code = 'settings:write';

INSERT IGNORE INTO permissions (code, name, module, action, sort_order) VALUES
('seo:read', '查看网站 SEO 和机构信息', 'seo', 'read', 122),
('seo:write', '维护网站 SEO 和机构信息', 'seo', 'write', 123),
('integration:read', '查看统计和第三方脚本', 'integration', 'read', 124),
('integration:write', '维护统计和第三方脚本', 'integration', 'write', 125),
('notification:read', '查看咨询通知邮箱', 'notification', 'read', 126),
('notification:write', '维护咨询通知邮箱', 'notification', 'write', 127),
('canonical:read', '查看规范域名', 'canonical', 'read', 128),
('canonical:write', '维护规范域名', 'canonical', 'write', 129);

-- 管理员角色不能在后台重配，随迁移显式初始化八项权限。
INSERT IGNORE INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r CROSS JOIN permissions p
WHERE r.code = 'admin'
  AND p.code IN ('seo:read', 'seo:write', 'integration:read', 'integration:write',
                 'notification:read', 'notification:write', 'canonical:read', 'canonical:write');

-- 按读写分别继承个人拒绝，包括管理员账号。重试不得覆盖迁移后显式设置的个人授权。
INSERT IGNORE INTO user_permission_overrides (user_id, permission_id, effect)
SELECT o.user_id, p.id, 'deny'
FROM user_permission_overrides o
JOIN permissions origin ON origin.id = o.permission_id
JOIN permissions p ON p.action = origin.action
WHERE o.effect = 'deny' AND origin.code IN ('settings:read', 'settings:write')
  AND p.code IN ('seo:read', 'seo:write', 'integration:read', 'integration:write',
                 'notification:read', 'notification:write', 'canonical:read', 'canonical:write');
