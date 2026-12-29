SET NAMES utf8mb4;

-- 只清理退役技能及其版本，保留两项 SEO 技能的团队草稿和自定义规则。
DELETE FROM ai_skill_versions WHERE skill_key IN ('writing-create', 'writing-review', 'writing-revise');
DELETE FROM ai_skills WHERE skill_key IN ('writing-create', 'writing-review', 'writing-revise');

UPDATE ai_skill_versions
SET dependencies = JSON_REMOVE(dependencies, '$."writing-create"', '$."writing-review"', '$."writing-revise"'),
    tests = NULL
WHERE skill_key = 'writing-common'
  AND JSON_CONTAINS_PATH(dependencies, 'one', '$."writing-create"', '$."writing-review"', '$."writing-revise"');

-- 第四版试跑套件只覆盖 SEO。重试迁移时保留已经按新套件完成的试跑。
UPDATE ai_skills
SET tests = NULL
WHERE skill_key IN ('writing-common', 'writing-seo')
  AND JSON_CONTAINS(JSON_ARRAY(1, 2, 3), JSON_EXTRACT(tests, '$.*.suite_version'));

-- 政策纠错沿用原权限码和授权，知识库管理及发布权限保持不变。
UPDATE permissions SET name = '使用 AI 政策纠错' WHERE module = 'ai' AND code = 'ai:body';
