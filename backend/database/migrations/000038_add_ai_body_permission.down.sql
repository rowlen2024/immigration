-- Keep any grants or overrides made after installation for manual review.
DELETE p FROM permissions p
WHERE p.code='ai:body' AND p.module='ai' AND p.action='body'
  AND NOT EXISTS (SELECT 1 FROM user_permission_overrides u WHERE u.permission_id=p.id)
  AND NOT EXISTS (SELECT 1 FROM role_permissions rp JOIN roles r ON r.id=rp.role_id
                  WHERE rp.permission_id=p.id AND r.code<>'admin');
