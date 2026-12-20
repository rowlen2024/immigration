-- 升级前备份两张技能表。仅退役四项原技能及其全部版本、草稿和测试记录。
DELETE FROM ai_skill_versions
WHERE CAST(skill_key AS BINARY) IN ('seo-common', 'seo-page', 'seo-news', 'seo-category');

DELETE FROM ai_skills
WHERE CAST(skill_key AS BINARY) IN ('seo-common', 'seo-page', 'seo-news', 'seo-category');
