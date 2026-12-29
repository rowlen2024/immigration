SET NAMES utf8mb4;

-- 退役旧稿优化及其试跑、版本依赖。独立新稿创作和政策核验仍使用审核技能。
DELETE FROM ai_skill_versions WHERE skill_key = 'writing-optimize';
DELETE FROM ai_skills WHERE skill_key = 'writing-optimize';
UPDATE ai_skill_versions
SET dependencies = JSON_REMOVE(dependencies, '$."writing-optimize"'), tests = NULL
WHERE skill_key = 'writing-common' AND JSON_CONTAINS_PATH(dependencies, 'one', '$."writing-optimize"');

-- 通用技能的旧测试包含新闻改写及其依赖快照，不能用于新测例。
UPDATE ai_skills SET tests = NULL
WHERE skill_key = 'writing-common' AND JSON_CONTAINS_PATH(tests, 'one', '$."writing-common-optimize-seo-news"', '$.*.dependencies."writing-optimize"');

-- 使用新版本切换内置 SEO 规则。已发布的自定义版本和团队草稿归编辑维护。
INSERT INTO ai_skill_versions (skill_key, version, note, dependencies, rules, suite_version)
SELECT s.skill_key, 2, '依据完整正文生成搜索文案，排除营销干扰',
       JSON_OBJECT('writing-common', c.active_version),
       JSON_SET(v.rules, '$.steps', '通读完整正文或类目简介，找出读者的核心问题。忽略营销口号、机构自荐、咨询引流、联系方式和相关推荐，不把这些内容当作主题、卖点或事实依据。保留影响结论的适用人群、日期、否定和例外。普通页面点明任务和方法，新闻说明具体变化、对象与时点，项目类目概括共同主题和实际可比较的维度。标题直达主题，描述补充具体信息。', '$.requirements', '保留已有 {site_name} 模板，不重复站名或堆砌关键词。标题和描述各自有原文依据，合并后也不误导。禁止用原 SEO 补写正文没有的内容，禁止把单个项目举例写成统一门槛。仅做 SEO 时不声称已审核全文。'), 3
FROM ai_skills s
JOIN ai_skill_versions v ON v.skill_key = s.skill_key AND v.version = 1
JOIN ai_skills c ON c.skill_key = 'writing-common'
WHERE s.skill_key = 'writing-seo' AND s.active_version = 1;

UPDATE ai_skills SET active_version = 2, base_version = IF(draft IS NULL, 2, base_version),
    tests = NULL, updated_at = CURRENT_TIMESTAMP(3)
WHERE skill_key = 'writing-seo' AND active_version = 1;

-- 仅清除旧工作台的单独复核记录。文章、当前政策引用、联网纠错和共享计费数据不变。
DELETE FROM operation_logs WHERE action = 'confirm_seo' AND target = 'pages';
DROP TABLE IF EXISTS article_review_events;
