-- Disposable schema teardown only. Application rollback leaves policy
-- records, source history, events and assigned privileges in place.
DROP TABLE IF EXISTS ai_policy_events;
DROP TABLE IF EXISTS ai_policy_versions;
DROP TABLE IF EXISTS ai_policies;

-- Never delete another module's permission, a custom role grant or a user
-- override. Check each permission independently.
DELETE p FROM permissions p
WHERE p.module='ai'
  AND ((p.code='ai:policy' AND p.action='policy')
    OR (p.code='ai:policy-publish' AND p.action='policy-publish'))
  AND NOT EXISTS (SELECT 1 FROM user_permission_overrides u WHERE u.permission_id=p.id)
  AND NOT EXISTS (SELECT 1 FROM role_permissions rp JOIN roles r ON r.id=rp.role_id
                  WHERE rp.permission_id=p.id AND r.code<>'admin');
