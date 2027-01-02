-- 级联移除该权限的角色和个人授权，保留日志记录。
DELETE FROM permissions WHERE code = 'operation_logs:read';
