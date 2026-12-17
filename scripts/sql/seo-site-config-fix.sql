-- ============================================================================
-- 站点配置 SEO 文案修正
--
-- ⚠️ 存储位置说明（改错会执行失败）：
--   站点配置【不在】独立的 site_config 表里，而是存在
--   home_configs 表的 config_key = 'site' 这一行，config_value 是 JSON。
--   表结构：home_configs (id, config_key, config_value JSON)
--   对应代码：backend/internal/service/home_config_svc.go
--       GetSiteConfig() → s.repo.FindByKey("site") → json.Unmarshal 到 SiteConfig
--   JSON 字段名（SiteConfig 结构体的 tag）：
--       seo_title / seo_description / site_name / organization_name 等
--
-- 背景：线上后台配置的 seo_title 存在错字「香投资移民」（漏「港」字），
-- 这个字同时污染 title / og:title / twitter:title / 结构化数据，
-- 是首轮外部审计报告点名的问题。
--
-- 另外，10 个目标搜索词里有 8 个带「深圳」，但当前 title 与 description
-- 完全没有出现「深圳」，严重削弱本地词覆盖。
--
-- 脚本做五件事：
--   1. 修 seo_title 里的错字「香投资移民」→「香港投资移民」
--   2. seo_title 为空/仍是占位符时，写入含「深圳」的推荐标题
--   3. seo_description 缺失或少于 120 字时，写入含「深圳」的推荐描述
--   4. hero_title 缺失时，写入首页 H1 文案
--   5. 去掉 organization_name 的尾部空格
--
-- ⚠️ 关于「代码兜底」：
--   本轮 SEO 改造已把代码里的文案兜底逻辑全部移除
--   （错字自动修正、关键词自动注入、路由默认描述），
--   所以这个脚本（或后台手工修改）是【必须执行】的，
--   否则错字会重新出现在 title / og:title / twitter:title / 结构化数据中。
--   字段与文案说明见 docs/seo-deploy-checklist.md 的 2.5 节。
--
-- 🚨 判空必须用 JSON_TYPE()，不能只用 IS NULL：
--   JSON_UNQUOTE(JSON_EXTRACT(cfg, '$.seo_title')) 对【值是 JSON null】的
--   情况返回的是字符串 'null'（4 个字符），不是 SQL NULL。
--   于是下面三种判空全部失效：
--       JSON_UNQUOTE(...) IS NULL            → false（'null' 不是 NULL）
--       TRIM(JSON_UNQUOTE(...)) = ''         → false（'null' 非空串）
--       CHAR_LENGTH(JSON_UNQUOTE(...)) < 120 → TRUE（'null' 长度 4）
--   结果：seo_title / hero_title 被【静默跳过】（脚本显示成功，实际没写入），
--   首页就既没有 title 也没有 H1。seo_description 反而因为 <120 侥幸写进去了。
--   所以下面每处判空都同时检查：
--       JSON_EXTRACT(...) IS NULL                 → 键不存在
--       JSON_TYPE(JSON_EXTRACT(...)) = 'NULL'      → 值为 JSON null
--       TRIM(JSON_UNQUOTE(...)) = ''              → 空字符串
--
-- 本脚本只改配置表，不动结构。执行前请先备份：
--   mysqldump -u <user> -p <db> home_configs > backup_home_configs_$(date +%F).sql
--
-- 执行：mysql -u <user> -p <db> < scripts/sql/seo-site-config-fix.sql
-- ============================================================================

-- ── 0. 变更前确认现状 ──
SELECT `config_key`, `config_value` FROM `home_configs` WHERE `config_key` = 'site';

-- ── 0.5 确保 config_key='site' 这一行存在 ──
--    全新部署（或从未在后台保存过「站点设置」）时，home_configs 里
--    根本没有 config_key='site' 的行 —— 站点信息全部来自后端
--    DefaultSiteConfig()（只有 site_name 与版权格式，其余为空）。
--    后面所有 UPDATE 都以 WHERE config_key='site' 为前提，
--    行不存在时会【静默匹配 0 条】：脚本显示「执行成功」，
--    但 seo_title / seo_description 一个字都没写进去，
--    结果就是页面既没有 title 也没有 description。
--    所以先补一行【完整结构】：
--    字段名必须与 SiteConfig struct 的 json tag 完全一致，
--    缺字段会让 json.Unmarshal 把它们置成空值。
INSERT INTO `home_configs` (`config_key`, `config_value`)
SELECT 'site',
       JSON_OBJECT(
         'site_name',                '北极星移民',
         'site_logo',                '',
         'site_favicon',             '',
         'seo_title',                '',
         'seo_description',          '',
         'seo_keywords',             '',
         'og_image',                 '',
         'canonical_base',           '',
         'hero_title',               '',
         'organization_name',        '',
         'organization_description', '',
         'organization_logo',        '',
         'organization_url',         '',
         'same_as',                  JSON_ARRAY(),
         'contact_phone',            '',
         'contact_phone_2',          '',
         'contact_email',            '',
         'contact_address',          '',
         'contact_wechat',           '',
         'contact_wechat_mp',        '',
         'contact_wechat_video',     '',
         'ga_tracking_id',           '',
         'baidu_tongji_id',          '',
         'custom_head_code',         '',
         'custom_body_code',         '',
         'copyright_text',           '© {year} {site_name}. All rights reserved.',
         'icp_number',               '',
         'footer_tagline',           '',
         'notification_email',       ''
       )
WHERE NOT EXISTS (
    SELECT 1 FROM `home_configs` WHERE `config_key` = 'site'
);

-- ── 1. 修错字：「香投资移民」→「香港投资移民」 ──
--    JSON_SET 定位到 $.seo_title 上，REPLACE 做字面替换。
--    注意用的是 JSON_UNQUOTE(JSON_EXTRACT(...)) 取值，
--    因为 JSON_SET 的 path 参数要是字符串。
UPDATE `home_configs`
SET `config_value` = JSON_SET(
    `config_value`,
    '$.seo_title',
    REPLACE(
        JSON_UNQUOTE(JSON_EXTRACT(`config_value`, '$.seo_title')),
        '香投资移民',
        '香港投资移民'
    )
)
WHERE `config_key` = 'site'
  AND JSON_UNQUOTE(JSON_EXTRACT(`config_value`, '$.seo_title')) LIKE '%香投资移民%';

-- ── 2. 补「深圳」地域词 ──
--    目标 title：北极星移民官网 - 深圳海外身份规划与全球资产配置｜香港优才·高才·EB-5投资移民
--    字数约 38 汉字，落在百度建议的 30-40 区间。
--
--    🚨 「未定制」的判定必须精确，不能用 LIKE '%{site_name}%'：
--       那会把【含有占位符的合法自定义标题】也当成未定制而覆盖，
--       例如站主自己写的「{site_name}｜深圳海外身份规划」就是合法自定义文案，
--       却被误判并覆盖成脚本内置文案 —— 站主的运营成果被脚本抹掉。
--       正确判定只有三种情况：
--         1) 字段缺失 / 值为 JSON null / 空串 → 确实没配
--         2) 【整个值就是占位符】（去掉首尾空白后等于 '{site_name}'）
--         3) 等于【已知的历史默认模板】（曾经代码里的硬编码兜底文案）
--       其余情况一律视为站主已定制，不覆盖。
UPDATE `home_configs`
SET `config_value` = JSON_SET(
    `config_value`,
    '$.seo_title',
    '北极星移民官网 - 深圳海外身份规划与全球资产配置｜香港优才·高才·EB-5投资移民'
)
WHERE `config_key` = 'site'
  AND (
    JSON_EXTRACT(`config_value`, '$.seo_title') IS NULL
    OR JSON_TYPE(JSON_EXTRACT(`config_value`, '$.seo_title')) = 'NULL'
    OR TRIM(JSON_UNQUOTE(JSON_EXTRACT(`config_value`, '$.seo_title'))) = ''
    OR TRIM(JSON_UNQUOTE(JSON_EXTRACT(`config_value`, '$.seo_title'))) = '{site_name}'
    OR TRIM(JSON_UNQUOTE(JSON_EXTRACT(`config_value`, '$.seo_title')))
       IN ('{site_name} - 专业投资移民服务', '{site_name} - 专业投资移民')
  );

-- ── 3. description 补「深圳」与办理闭环 ──
--    目标文案约 130 汉字，落在百度建议的 120-150 区间。
--
--    覆盖规则（比按长度判断更精确）：
--      · 字段缺失 / 值为 JSON null / 空串 → 直接写入
--      · 已有文案但【缺少地域词「深圳」】→ 补写（线上现有 description
--        是 106 字且没有「深圳」，属于这种情况，属于有意为之）
--      · 已有文案且【已含「深圳」】→ 【不覆盖】，保留站主原文
--
--    为什么不用「长度 < 120」当条件：
--      那会导致站主后续自己写的短描述被反复覆盖 ——
--      脚本每跑一次就把站主的文案换掉，变成「谁最后跑脚本谁说了算」。
--      按「是否含地域词」判断，既能一次性补齐线上缺口，
--      又能保证站主写的内容不再被动。
UPDATE `home_configs`
SET `config_value` = JSON_SET(
    `config_value`,
    '$.seo_description',
    '北极星移民（深圳福瑞特出入境信息咨询有限公司）专注海外身份规划13年+，为深圳及珠三角家庭提供美国EB-5/EB-1A、香港优才/高才/专才/进修、土耳其投资移民、巴拿马购房移民、欧洲黄金签证、加勒比护照项目的一站式咨询与代办服务。深圳本地顾问一对一辅导，提供免费材料预审与方案评估。'
)
WHERE `config_key` = 'site'
  AND (
    JSON_EXTRACT(`config_value`, '$.seo_description') IS NULL
    OR JSON_TYPE(JSON_EXTRACT(`config_value`, '$.seo_description')) = 'NULL'
    OR TRIM(JSON_UNQUOTE(JSON_EXTRACT(`config_value`, '$.seo_description'))) = ''
    OR JSON_UNQUOTE(JSON_EXTRACT(`config_value`, '$.seo_description')) NOT LIKE '%深圳%'
  );

-- ── 4. 写入首页首屏标题（H1）──
--    hero_title 是首页 <h1> 的文案来源（模板层已改为读这个字段）。
--    与 seo_title 分开：seo_title 是搜索结果标题，hero_title 是页面主旨。
--    判定「未定制」的口径与第 2 步一致：只认空值 / JSON null /
--    【整个值就是占位符】，不用 LIKE '%{site_name}%'（会误伤含占位符的合法自定义文案）。
UPDATE `home_configs`
SET `config_value` = JSON_SET(
    `config_value`,
    '$.hero_title',
    '北极星移民｜深圳海外身份规划与全球资产配置'
)
WHERE `config_key` = 'site'
  AND (
    JSON_EXTRACT(`config_value`, '$.hero_title') IS NULL
    OR JSON_TYPE(JSON_EXTRACT(`config_value`, '$.hero_title')) = 'NULL'
    OR TRIM(JSON_UNQUOTE(JSON_EXTRACT(`config_value`, '$.hero_title'))) = ''
    OR TRIM(JSON_UNQUOTE(JSON_EXTRACT(`config_value`, '$.hero_title'))) = '{site_name}'
  );

-- ── 5. 去掉 organization_name 的尾部空格 ──
--    线上是 '深圳福瑞特出入境信息咨询有限公司 '（尾部多一个空格），
--    会污染结构化数据的 Organization.name。
--
--    ⚠️ 这里不能用 `<> TRIM(...)` 做条件判断：
--       MySQL 的 utf8mb4_unicode_ci 是【PAD SPACE】排序规则，
--       比较时忽略尾部空格 —— 实测 'a' = 'a   ' 返回 1、
--       'a' <> 'a   ' 返回 0。所以用 <> 判断永远为假，UPDATE 不会执行。
--       正确做法是比较长度：CHAR_LENGTH(原值) > CHAR_LENGTH(TRIM(原值))。
--
-- ⚠️ 同样要排除 JSON null：
--       值是 JSON null 时 JSON_UNQUOTE 返回字符串 'null'（长度 4），
--       恰好满足「长度相等」所以不会被 TRIM 改写（安全），
--       但为避免误判，这里显式把 JSON null 排除掉。
UPDATE `home_configs`
SET `config_value` = JSON_SET(
    `config_value`,
    '$.organization_name',
    TRIM(JSON_UNQUOTE(JSON_EXTRACT(`config_value`, '$.organization_name')))
)
WHERE `config_key` = 'site'
  AND JSON_EXTRACT(`config_value`, '$.organization_name') IS NOT NULL
  AND JSON_TYPE(JSON_EXTRACT(`config_value`, '$.organization_name')) <> 'NULL'
  AND CHAR_LENGTH(JSON_UNQUOTE(JSON_EXTRACT(`config_value`, '$.organization_name')))
      > CHAR_LENGTH(TRIM(JSON_UNQUOTE(JSON_EXTRACT(`config_value`, '$.organization_name'))));

-- ── 6. 变更后复核 ──
--    注意看 *_type 列：若显示 NULL，说明该字段的值是 JSON null，
--    说明写入没生效（脚本已对 JSON null 做兼容，这里是二次确认）。
SELECT
    JSON_UNQUOTE(JSON_EXTRACT(`config_value`, '$.seo_title'))       AS seo_title,
    CHAR_LENGTH(JSON_UNQUOTE(JSON_EXTRACT(`config_value`, '$.seo_title')))       AS title_len,
    JSON_TYPE(JSON_EXTRACT(`config_value`, '$.seo_title'))         AS seo_title_type,
    JSON_UNQUOTE(JSON_EXTRACT(`config_value`, '$.hero_title'))      AS hero_title,
    JSON_TYPE(JSON_EXTRACT(`config_value`, '$.hero_title'))        AS hero_title_type,
    JSON_UNQUOTE(JSON_EXTRACT(`config_value`, '$.seo_description')) AS seo_description,
    CHAR_LENGTH(JSON_UNQUOTE(JSON_EXTRACT(`config_value`, '$.seo_description'))) AS desc_len,
    JSON_UNQUOTE(JSON_EXTRACT(`config_value`, '$.organization_name')) AS organization_name
FROM `home_configs`
WHERE `config_key` = 'site';

-- 提示：JSON_SET 会保留其它所有字段，但请在执行后核对一次上面这条 SELECT 的输出，
-- 确认 organization_name / site_name / og_image 等字段没被意外改动。
--
-- ⚠️ 如果 seo_title 显示的是站主自己写的文案（而不是脚本内置的
--    「北极星移民官网 - 深圳海外身份规划与全球资产配置｜...」），
--    说明站主之前已经定制过标题，脚本按设计【没有覆盖】它 —— 这是正确行为。
--    只有当 seo_title 是空值 / JSON null / 纯占位符 / 已知旧模板时才会被写入。
