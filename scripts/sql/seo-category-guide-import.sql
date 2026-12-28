-- 历史类目文案回填，日常发布不要执行。操作边界见 docs/官网搜索优化与验收.md。
-- 确认迁移 000032 已完成，备份并在隔离库中逐项审核匹配的类目和文案。
-- 此脚本会补齐指定的 8 个类目中缺失或空白的 intro，也可能影响主动留空的记录。
-- 仅对 guide_questions 为 SQL NULL 的 investment、property 写入旧 FAQ。
-- 已明确清空的 JSON 数组 [] 会保留。

-- ────────────────────────────── intro（引导文案）──────────────────────────────
-- hot
UPDATE `project_categories` SET `intro` = '浏览北极星移民精选项目，了解不同目的地的身份规划选择。'
WHERE `slug` = 'hot' AND TRIM(IFNULL(`intro`, '')) = '';

-- investment
UPDATE `project_categories` SET `intro` = '通过投资规划海外身份。先按目的地找到相关方案，再查看各项目的投资方式、申请条件与办理流程。'
WHERE `slug` = 'investment' AND TRIM(IFNULL(`intro`, '')) = '';

-- property
UPDATE `project_categories` SET `intro` = '有海外置业计划，可以先了解购房与身份申请的关系，再对照各项目的房产及申请条件。'
WHERE `slug` = 'property' AND TRIM(IFNULL(`intro`, '')) = '';

-- entrepreneur
UPDATE `project_categories` SET `intro` = '从计划经营的国家或地区出发，了解各方案的申请条件和经营要求。'
WHERE `slug` = 'entrepreneur' AND TRIM(IFNULL(`intro`, '')) = '';

-- citizenship-by-donation
UPDATE `project_categories` SET `intro` = '浏览捐款入籍项目，逐项查看申请条件、办理流程与家庭成员相关要求。'
WHERE `slug` = 'citizenship-by-donation' AND TRIM(IFNULL(`intro`, '')) = '';

-- talent-and-study
UPDATE `project_categories` SET `intro` = '从职业背景、专业经历或升学计划出发，了解各地的人才及留学方案。'
WHERE `slug` = 'talent-and-study' AND TRIM(IFNULL(`intro`, '')) = '';

-- long-stay-visas
UPDATE `project_categories` SET `intro` = '从工作或生活的目的地出发，查看各地的长期签证与居留选择。'
WHERE `slug` = 'long-stay-visas' AND TRIM(IFNULL(`intro`, '')) = '';

-- cross-border-services
UPDATE `project_categories` SET `intro` = '浏览面向跨境生活和经营的服务，查看各项服务的办理条件和所需材料。'
WHERE `slug` = 'cross-border-services' AND TRIM(IFNULL(`intro`, '')) = '';

-- ────────────────────────── guide_questions（FAQ）──────────────────────────────
-- investment：原硬编码 2 条
UPDATE `project_categories`
SET `guide_questions` = JSON_ARRAY(
      JSON_OBJECT('title', '选投资项目时，先看哪些信息？',
                  'answer', '可以先确认目标地区、可投入预算和家庭成员安排，再逐项查看投资方式、申请条件和办理流程。'),
      JSON_OBJECT('title', '同一地区有多个项目，怎么选？',
                  'answer', '先按地区缩小范围，再进入项目详情，对照各项目的申请条件、投资方式和费用构成。')
    )
WHERE `slug` = 'investment' AND `guide_questions` IS NULL;

-- property：原硬编码 1 条
UPDATE `project_categories`
SET `guide_questions` = JSON_ARRAY(
      JSON_OBJECT('title', '看购房项目时，先确认什么？',
                  'answer', '先确认计划置业的地区，再到对应项目详情核对房产要求、申请条件和持有要求。')
    )
WHERE `slug` = 'property' AND `guide_questions` IS NULL;

-- ── 复核 ──
-- 按类目对照导入前后的值。faq_count 为 -1 表示 SQL NULL，0 表示空数组。
SELECT
    `slug`,
    CHAR_LENGTH(`intro`)                              AS intro_len,
    IFNULL(JSON_LENGTH(`guide_questions`), -1)        AS faq_count
FROM `project_categories`
ORDER BY `slug`;
