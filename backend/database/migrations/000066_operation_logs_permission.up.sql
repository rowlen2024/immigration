SET NAMES utf8mb4;

-- 沿用已有操作日志表。只有管理员角色默认获得查看权限。
INSERT IGNORE INTO permissions (code, name, module, action, sort_order)
VALUES ('operation_logs:read', '查看操作日志', 'operation_logs', 'read', 142);

INSERT IGNORE INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r CROSS JOIN permissions p
WHERE r.code = 'admin' AND p.code = 'operation_logs:read';
