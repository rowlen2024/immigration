-- ============================================================================
-- 项目类目引导文案与 FAQ 存量导入 —— 必做
--
-- 背景：
--   改造前，前端 pages/projects/category/[slug].vue 里写死了一张
--   guideByCategory 表 —— 8 个类目各有一段引导 intro，
--   其中 investment 有 2 条 FAQ、property 有 1 条 FAQ。
--   那些是【内容】，却写死在【生产代码】里，运营改不了。
--   本轮改造已把这段代码删除，改为后台字段：
--       project_categories.intro            —— 类目引导文案
--       project_categories.guide_questions  —— 类目 FAQ（JSON 数组）
--
--   ⚠️ 必须执行本脚本，否则内容会丢：
--     线上实测（2026-12-17）：
--       · 8 个类目的 intro 站主都已在后台填好 → 本脚本的 intro 段
--         【不会覆盖】它们（WHERE 条件为「为空时才写」），
--         只在全新部署/后台未填的类目上兜底；
--       · seo_description 8 个类目全为空 → 类目页的 meta description
--         来自 intro（categoryIntro = category.intro || guide.intro），
--         改造后这条回落链保持不变；
--       · guide_questions 线上【不存在】—— 那 3 条 FAQ（investment 2 条、
--         property 1 条）此前只存在于前端代码里，
--         investment / property 类目页正在渲染它们。
--         代码删了、字段没数据 → 这 3 条 FAQ 直接消失。
--
-- 说明：
--   · intro 只在【为空】时写入，不覆盖站主已在后台填好的内容；
--   · guide_questions 只在【为 NULL】时写入；
--   · 幂等：重复执行无副作用；
--   · 执行顺序：先跑 backend/database/migrations/000032_add_project_category_guide_questions.up.sql
--     （没有 guide_questions 列，下面的 JSON_SET 会报错）。
--
-- 执行前请先备份：
--   mysqldump -u <user> -p <db> project_categories > backup_project_categories_$(date +%F).sql
--
-- 执行：mysql -u <user> -p <db> < scripts/sql/seo-category-guide-import.sql
-- ============================================================================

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
--   期望：8 个类目 intro 都有值（长度 30-40），
--         faq_count：investment=2 / property=1 / 其余 6 个=0
SELECT
    `slug`,
    CHAR_LENGTH(`intro`)                              AS intro_len,
    IFNULL(JSON_LENGTH(`guide_questions`), -1)        AS faq_count
FROM `project_categories`
ORDER BY `slug`;
