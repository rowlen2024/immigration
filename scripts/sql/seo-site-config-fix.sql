-- 历史站点文案修订，日常发布不要执行。优先通过后台逐项维护，见 docs/官网搜索优化与验收.md。
-- 仅在已备份、隔离预演并获得业务确认后考虑使用。这里写入的是当时的具体文案。
-- 需已执行 000049、通过 migrate --check 并暂停网站编辑。在同一连接先 SET @operator_id = 实际后台操作人编号。
-- 脚本遇错必须停止并 ROLLBACK。仅在实际发生变化时更新一次网站版本并记录字段名。
-- 脚本修正指定错字、替换部分默认标题、补首页 H1、清理机构名称两端空格。
-- 描述缺失、为空或不含“深圳”时会整段覆盖，包括已有的自定义描述。
-- JSON_EXTRACT 缺键返回 SQL NULL，JSON null 需用 JSON_TYPE 单独判断。

-- ── 0. 在临时表上逐项修订，不输出通知地址或自定义脚本 ──
DROP TEMPORARY TABLE IF EXISTS site_copy_fix;
CREATE TEMPORARY TABLE site_copy_fix (
    id TINYINT NOT NULL PRIMARY KEY,
    actor BIGINT UNSIGNED NOT NULL,
    config_value JSON NOT NULL,
    CONSTRAINT ck_site_copy_target CHECK (id=1 AND actor>0)
) ENGINE=InnoDB;

START TRANSACTION;
INSERT INTO site_copy_fix (id, actor, config_value)
SELECT s.id, @operator_id, COALESCE(s.config_value,
       JSON_OBJECT('site_name', '北极星移民', 'copyright_text', '© {year} {site_name}. All rights reserved.'))
FROM (SELECT 1 AS id) AS base
LEFT JOIN site_settings AS s ON s.id=base.id
FOR UPDATE;

-- ── 1. 修错字：「香投资移民」→「香港投资移民」 ──
--    JSON_SET 定位到 $.seo_title 上，REPLACE 做字面替换。
--    注意用的是 JSON_UNQUOTE(JSON_EXTRACT(...)) 取值，
--    因为 JSON_SET 的 path 参数要是字符串。
UPDATE site_copy_fix
SET `config_value` = JSON_SET(
    `config_value`,
    '$.seo_title',
    REPLACE(
        JSON_UNQUOTE(JSON_EXTRACT(`config_value`, '$.seo_title')),
        '香投资移民',
        '香港投资移民'
    )
)
WHERE id = 1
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
UPDATE site_copy_fix
SET `config_value` = JSON_SET(
    `config_value`,
    '$.seo_title',
    '北极星移民官网 - 深圳海外身份规划与全球资产配置｜香港优才·高才·EB-5投资移民'
)
WHERE id = 1
  AND (
    JSON_EXTRACT(`config_value`, '$.seo_title') IS NULL
    OR JSON_TYPE(JSON_EXTRACT(`config_value`, '$.seo_title')) = 'NULL'
    OR TRIM(JSON_UNQUOTE(JSON_EXTRACT(`config_value`, '$.seo_title'))) = ''
    OR TRIM(JSON_UNQUOTE(JSON_EXTRACT(`config_value`, '$.seo_title'))) = '{site_name}'
    OR TRIM(JSON_UNQUOTE(JSON_EXTRACT(`config_value`, '$.seo_title')))
       IN ('{site_name} - 专业投资移民服务', '{site_name} - 专业投资移民')
  );

-- ── 3. 替换缺失、空白或不含“深圳”的描述 ──
-- 包括非空的自定义描述，需在写入前确认具体服务承诺。
UPDATE site_copy_fix
SET `config_value` = JSON_SET(
    `config_value`,
    '$.seo_description',
    '北极星移民（深圳福瑞特出入境信息咨询有限公司）专注海外身份规划13年+，为深圳及珠三角家庭提供美国EB-5/EB-1A、香港优才/高才/专才/进修、土耳其投资移民、巴拿马购房移民、欧洲黄金签证、加勒比护照项目的一站式咨询与代办服务。深圳本地顾问一对一辅导，提供免费材料预审与方案评估。'
)
WHERE id = 1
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
UPDATE site_copy_fix
SET `config_value` = JSON_SET(
    `config_value`,
    '$.hero_title',
    '北极星移民｜深圳海外身份规划与全球资产配置'
)
WHERE id = 1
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
UPDATE site_copy_fix
SET `config_value` = JSON_SET(
    `config_value`,
    '$.organization_name',
    TRIM(JSON_UNQUOTE(JSON_EXTRACT(`config_value`, '$.organization_name')))
)
WHERE id = 1
  AND JSON_EXTRACT(`config_value`, '$.organization_name') IS NOT NULL
  AND JSON_TYPE(JSON_EXTRACT(`config_value`, '$.organization_name')) <> 'NULL'
  AND CHAR_LENGTH(JSON_UNQUOTE(JSON_EXTRACT(`config_value`, '$.organization_name')))
      > CHAR_LENGTH(TRIM(JSON_UNQUOTE(JSON_EXTRACT(`config_value`, '$.organization_name'))));

-- 在行锁内比较实际变化，二次执行相同修订不重复记账，也不刷新版本。
INSERT INTO operation_logs (operator_id, action, target, target_id, details)
SELECT f.actor, 'update', 'site_settings', s.id,
    JSON_OBJECT('revision', s.revision + 1, 'fields', JSON_MERGE_PRESERVE(
        IF(s.config_value->'$.hero_title' <=> f.config_value->'$.hero_title', JSON_ARRAY(), JSON_ARRAY('hero_title')),
        IF(s.config_value->'$.organization_name' <=> f.config_value->'$.organization_name', JSON_ARRAY(), JSON_ARRAY('organization_name')),
        IF(s.config_value->'$.seo_description' <=> f.config_value->'$.seo_description', JSON_ARRAY(), JSON_ARRAY('seo_description')),
        IF(s.config_value->'$.seo_title' <=> f.config_value->'$.seo_title', JSON_ARRAY(), JSON_ARRAY('seo_title'))
    ))
FROM site_settings AS s JOIN site_copy_fix AS f ON s.id=f.id
WHERE NOT (s.config_value <=> f.config_value);

UPDATE site_settings AS s JOIN site_copy_fix AS f ON s.id=f.id
SET s.config_value=JSON_SET(f.config_value, '$.revision', s.revision + 1, '$.updated_by', f.actor),
    s.revision=s.revision + 1, s.updated_at=CURRENT_TIMESTAMP
WHERE NOT (s.config_value <=> f.config_value);
COMMIT;
DROP TEMPORARY TABLE site_copy_fix;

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
FROM site_settings
WHERE id = 1;

-- 提示：JSON_SET 会保留其它所有字段，但请在执行后核对一次上面这条 SELECT 的输出，
-- 确认 organization_name / site_name / og_image 等字段没被意外改动。
--
-- ⚠️ 如果 seo_title 显示的是站主自己写的文案（而不是脚本内置的
--    「北极星移民官网 - 深圳海外身份规划与全球资产配置｜...」），
--    说明站主之前已经定制过标题，脚本按设计【没有覆盖】它 —— 这是正确行为。
--    只有当 seo_title 是空值 / JSON null / 纯占位符 / 已知旧模板时才会被写入。
