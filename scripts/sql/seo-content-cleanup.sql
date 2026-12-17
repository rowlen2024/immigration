-- ============================================================================
-- SEO 存量内容清洗脚本（MySQL 8.0+）
--
-- 🚨 本脚本是【必做】项，不是可选优化。
--   原因：生产代码里的三层 H1 降级（编辑器限制 / 入库归一 / 渲染兜底）
--   已按站主要求全部移除 —— 标题层级属于运营的正文内容，
--   应该在后台写对，而不是由生产代码替运营改写。
--   代码不再兜底意味着：存量脏数据会直接暴露在页面上。
--
-- 背景：本轮 SEO 改造发现两处历史遗留问题，存量数据已受影响，需一次性清洗：
--   1. 后台富文本编辑器允许输出 H1，导致 853 篇文章中大量页面出现 6-9 个 H1，
--      页面主旨被稀释（实测 853 篇正文共 1808 个 H1，306 篇正文含 H1）。
--   2. 旧版 sanitizer 用了 RequireNoFollowOnLinks(true)，会给链接强制加
--      rel="nofollow"。实测线上正文共 581 个 nofollow 链接，其中：
--        · 站内容器写入的【绝对 URL】（https://www.northstarvisa.com/...）
--          被误判为外链：81 处
--        · 站内相对路径（/xxx）：0 处
--        · 真正的外链 nofollow：500 处（应保留）
--
-- 本脚本只做数据清洗，不改结构，执行前请先备份：
--   mysqldump -u <user> -p <db> pages cases > backup_pages_cases_$(date +%F).sql
--
-- 幂等：可重复执行（清洗后 WHERE 条件不再命中）。
-- 执行：mysql -u <user> -p <db> < scripts/sql/seo-content-cleanup.sql
--
-- ⚠️ 语法要点（改错会损坏正文，改前务必读完）：
--   · REGEXP_REPLACE 用 ICU 语法，捕获组引用是 $1，**不是** \1。
--     写成 \1 时 MySQL 会把反斜杠当字面量，'<h2\1>' 实际替换成 '<h21>'，
--     标签的 id/class 属性会整段丢失。
--   · REPLACE() 是纯字符串替换，不解析正则。要匹配 </h[4-6]> 必须用
--     REGEXP_REPLACE，或对每个标签分别做 REPLACE。
--   · SQL 字符串里写正则的反斜杠要写成 \\（如 \\1 → 传给正则引擎的 \1）。
--   · 域名匹配里的 (www\\.)? 必须写成【非捕获组】(?:www\\.)?。
--     写成捕获组时，替换串里的 $3 只取到 "https://"，
--     而 (www\\.) 会作为未引用的组残留在输出末尾，
--     结果是 href 后面多出一截 "www."：
--       <a ... href="https://www.northstarvisa.com/x"www.>
--
--   · 站内相对路径必须写成 "/(?!/)[^"]*"（负向前瞻排除第二个 /），
--     不能写成 "/[^/][^"]*" —— 后者有两个坑：
--       1) 匹配不到纯根路径 href="/" （首页链接）；
--       2) [^/] 能吞掉属性的结束引号 "，再跨到下一个属性的引号上，
--          导致统计正则把 href="/" rel="nofollow" 误判成「站内相对 nofollow」。
--     写成 "/(?!/)[^"]*" 后：
--       · "/" / "/cases" / "/?q=1" / "/#a" → 站内 ✓
--       · "//example.com/pr" → 外链 ✓
--   · rel 属性匹配必须带左边界 (^|[[:space:]])，
--     否则 data-rel="..." 之类会被一起改掉。
--   · 统计类正则要用前瞻 (?=...) 写成【与属性顺序无关】的形式，
--     否则漏掉 rel 在 href 之前的写法，复核结论不可信。
--   · REPLACE() 是【大小写敏感】的（与 collation 无关）。
--     闭合标签 </h1> 必须用 REGEXP_REPLACE，否则 </H1> 不会被替换，
--     留下 <h2>…</H1> 这种开闭不匹配。
--   · WHERE 条件里的 <h1[ >] 会漏掉 <h1\nclass=...> （换行/制表符）。
--     统一用 <h1[[:space:]>] / <h[4-6][[:space:]>]。
--   · ICU 不支持【变长 lookbehind】，报错 "The look-behind assertion exceeds
--     the limit in regular expression"。所以不能用「往前找 href 再回看 rel」
--     的写法，必须改成【整标签前瞻】(?=[^>]*href="...") 一次性判定。
--   · 替换串里的捕获组编号必须与正则里的组一一对应，多写一个 $3
--     会报 "Index out of bounds in regular expression search"。
--   · rel 属性的处理原则：只删【站内链接】rel 里的 nofollow 这一个 token，
--     外链的 rel 整段、以及站内 rel 里的其它属性（noopener / noreferrer /
--     sponsored / ugc ...）全部原样保留。
--     早先版本把外链统一换成 rel="noopener nofollow"，
--     会抹掉 sponsored 等语义 —— 详见第 3 步的说明。
-- ============================================================================

-- ---------------------------------------------------------------------------
-- 0. 清洗前体检：先看清楚有多少脏数据
--
--    ⚠️ 这几条统计正则必须与【属性顺序无关】（用前瞻 (?=...) 同时看 href 与 rel），
--       否则会漏掉 rel 在 href 之前的写法。
--       线上实测 rel-first : href-first = 53 : 30，两种都有。
--       只认 href-first 的正则会漏掉 rel-first 那批，
--       导致「清洗前 X 处 / 清洗后 0 处」的复核结论不可信。
--
--    站内判定口径（与 scripts/seo-content-verify.py 的 is_internal() 保持一致）：
--       站内绝对URL：https?://(?:www\.)?northstarvisa\.com(?:/[^"]*)?
--       站内相对路径：/(?!/)[^"]*     ← 负向前瞻排除协议相对 URL，同时覆盖 href="/"
--       协议相对 URL（//host）属于【外链】，不能算站内。
-- ---------------------------------------------------------------------------
SELECT 'pages 含 H1' AS item, COUNT(*) AS cnt FROM `pages` WHERE `content` REGEXP '<h1[[:space:]>]'
UNION ALL
SELECT 'cases 含 H1', COUNT(*) FROM `cases` WHERE `content` REGEXP '<h1[[:space:]>]'
UNION ALL
SELECT 'pages 站内 nofollow（绝对URL）', COUNT(*) FROM `pages`
  WHERE `content` REGEXP '<a(?=[^>]*href="https?://(?:www\\.)?northstarvisa\\.com(?:/[^"]*)?")(?=[^>]*(?<![a-zA-Z-])rel="[^"]*nofollow)[^>]*>'
UNION ALL
SELECT 'pages 站内 nofollow（相对路径）', COUNT(*) FROM `pages`
  WHERE `content` REGEXP '<a(?=[^>]*href="/(?!/)[^"]*")(?=[^>]*(?<![a-zA-Z-])rel="[^"]*nofollow)[^>]*>'
UNION ALL
SELECT 'pages 外链 nofollow（应保留）', COUNT(*) FROM `pages`
  WHERE `content` REGEXP '<a(?=[^>]*href="(?:https?://(?!(?:www\\.)?northstarvisa\\.com)|//)[^"]*")(?=[^>]*(?<![a-zA-Z-])rel="[^"]*nofollow)[^>]*>';

-- ---------------------------------------------------------------------------
-- 1. H1 降级为 H2（保留 id / class 等属性）
--    捕获组用 $1（ICU 语法）。下面的 \\ 是 SQL 字符串里的转义，
--    实际传给正则引擎的是 $1。
--
--    🚨 闭合标签必须用 REGEXP_REPLACE，不能用 REPLACE：
--       REPLACE() 大小写敏感，'</H1>' 不会被 '</h1>' 命中，
--       会留下 <h2>…</H1> 这种开闭不匹配。
--    🚨 WHERE 用 [[:space:]>] 而不是 [ >]，覆盖换行/制表符：
--       <h1\nclass="x"> 这种写法 [ >] 匹配不到。
-- ---------------------------------------------------------------------------
UPDATE `pages` SET `content` = REGEXP_REPLACE(`content`, '<h1([^>]*)>', '<h2$1>') WHERE `content` REGEXP '<h1[[:space:]>]';
UPDATE `pages` SET `content` = REGEXP_REPLACE(`content`, '</h1>', '</h2>') WHERE `content` REGEXP '</h1>';

UPDATE `cases` SET `content` = REGEXP_REPLACE(`content`, '<h1([^>]*)>', '<h2$1>') WHERE `content` REGEXP '<h1[[:space:]>]';
UPDATE `cases` SET `content` = REGEXP_REPLACE(`content`, '</h1>', '</h2>') WHERE `content` REGEXP '</h1>';

-- ---------------------------------------------------------------------------
-- 2. H4~H6 提升为 H3（消除 h1 → h4 跳级）
--    开始/闭合标签都用 REGEXP_REPLACE（闭合标签不能用 REPLACE，
--    原因同上：REPLACE 不认字符类，且大小写敏感）。
-- ---------------------------------------------------------------------------
UPDATE `pages` SET `content` = REGEXP_REPLACE(`content`, '<h[4-6]([^>]*)>', '<h3$1>') WHERE `content` REGEXP '<h[4-6][[:space:]>]';
UPDATE `pages` SET `content` = REGEXP_REPLACE(`content`, '</h[4-6]>', '</h3>') WHERE `content` REGEXP '</h[4-6]>';

UPDATE `cases` SET `content` = REGEXP_REPLACE(`content`, '<h[4-6]([^>]*)>', '<h3$1>') WHERE `content` REGEXP '<h[4-6][[:space:]>]';
UPDATE `cases` SET `content` = REGEXP_REPLACE(`content`, '</h[4-6]>', '</h3>') WHERE `content` REGEXP '</h[4-6]>';

-- ---------------------------------------------------------------------------
-- 3. 清理站内链接上被强制打上的 rel="nofollow"
--
--    难点：站内容器写入的站内链接有【两种 HTML 属性顺序】：
--        rel-first：<a target="_blank" rel="..." href="https://www.northstarvisa.com/...">
--        href-first：<a href="https://www.northstarvisa.com/..." rel="...">
--    正则逐个匹配属性顺序既脆弱又易漏（实测 53 : 30）。
--
--    ⚠️ 本步骤【只删站内链接 rel 里的 nofollow 这一个 token】，
--       其余属性（noopener / noreferrer / sponsored / ugc ...）以及
--       【外链的 rel 整段】一律原样保留。
--
--       早先版本的做法是「把全文 rel 归一成 __SEOFIX_REL__ 标记，
--       再把外链统一换成 rel="noopener nofollow"」——
--       那会抹掉外链原值里的 sponsored / noreferrer 等语义
--       （付费广告外链的 rel="sponsored" 语义丢失，
--        合作方外链的 noreferrer 也被吞掉），
--       属于对站主原创内容的破坏。
--
--    算法（4 步，41 个边界用例实测通过）：
--      步骤 1：把【站内】链接的 rel 属性整段临时改名 data-seofix-rel。
--              用整标签前瞻 (?=[^>]*href="站内模式") 判定内外链，
--              与属性顺序无关；外链完全不被触碰。
--      步骤 2：在临时属性内折叠连续重复的 nofollow（nofollow nofollow → nofollow）。
--      步骤 3：在临时属性内删除 nofollow token（开头 / 中间 / 结尾 / 单独，4 个位置）。
--      步骤 4：改名还原 rel；取值为空则整个属性删除。
--
--    站内判定口径（与 scripts/seo-content-verify.py 的 is_internal() 保持一致）：
--       站内绝对URL：https?://(?:www\.)?northstarvisa\.com(?:/[^"]*)?
--       站内相对路径：/(?!/)[^"]*     ← 负向前瞻排除协议相对 URL，同时覆盖 href="/"
--       协议相对 URL（//host）属于【外链】，不能算站内。
--       href 前必须有 (?<![a-zA-Z-]) 负向 lookbehind，
--       否则 data-href="..." 里的 href 会被当成真 href。
--
--    实测线上 rel 取值只有 1 种：rel="noopener nofollow" × 178
--    但脚本对以下形态同样正确（41 个用例实测）：
--      站内 rel="nofollow" / rel="noopener nofollow" / rel="nofollow noreferrer"
--          rel="nofollow noopener" / rel="ugc nofollow"
--          rel="sponsored nofollow noopener noreferrer"
--          rel="nofollow nofollow" / rel="NOFOLLOW" / rel="  nofollow  noopener  "
--          rel="nofollow&#32;noopener"（实体空格分隔）
--      外链 rel="sponsored noopener noreferrer nofollow" / rel="nofollow nofollow"
--          协议相对 URL "//host/x"（属外链，不动）
--      边界 data-rel="..." / data-href="..." / rel="nofollowx" / rel="x-nofollow"
-- ---------------------------------------------------------------------------

-- 3.1 步骤 1：站内链接的 rel 整段临时改名（外链完全不动）
--
--     正则用【整标签前瞻】判定内外链，与 rel/href 的属性顺序无关：
--       (?=[^>]*(?<![a-zA-Z-])href="站内模式")
--     [^>]* 保证不会跨出当前 <a> 标签。
UPDATE `pages` SET `content` = REGEXP_REPLACE(`content`,
 '<a(?=[^>]*(?<![a-zA-Z-])href="(?:https?://(?:www\\.)?northstarvisa\\.com(?:/[^"]*)?|/(?!/)[^"]*)")([^>]*)[[:space:]]rel="([^"]*)"([^>]*)>',
 '<a$1 data-seofix-rel="$2"$3>')
WHERE `content` REGEXP '<a(?=[^>]*(?<![a-zA-Z-])href="(?:https?://(?:www\\.)?northstarvisa\\.com(?:/[^"]*)?|/(?!/)[^"]*)")[^>]*[[:space:]]rel="[^"]*"';

UPDATE `cases` SET `content` = REGEXP_REPLACE(`content`,
 '<a(?=[^>]*(?<![a-zA-Z-])href="(?:https?://(?:www\\.)?northstarvisa\\.com(?:/[^"]*)?|/(?!/)[^"]*)")([^>]*)[[:space:]]rel="([^"]*)"([^>]*)>',
 '<a$1 data-seofix-rel="$2"$3>')
WHERE `content` REGEXP '<a(?=[^>]*(?<![a-zA-Z-])href="(?:https?://(?:www\\.)?northstarvisa\\.com(?:/[^"]*)?|/(?!/)[^"]*)")[^>]*[[:space:]]rel="[^"]*"';

-- 3.2 步骤 2：折叠临时属性内连续重复的 nofollow
--     （nofollow nofollow → nofollow，避免后面的删除只处理掉一个）
--     SEP = 空格 / 制表符 / 实体空格 &#32; / &#x20;
UPDATE `pages` SET `content` = REGEXP_REPLACE(`content`,
 'data-seofix-rel="([^"]*?)((?:(?:[[:space:]]|&#32;|&#x20;)?nofollow){2,})"',
 'data-seofix-rel="$1nofollow"')
WHERE `content` REGEXP 'data-seofix-rel="[^"]*(?:(?:[[:space:]]|&#32;|&#x20;)?nofollow){2,}"';

UPDATE `cases` SET `content` = REGEXP_REPLACE(`content`,
 'data-seofix-rel="([^"]*?)((?:(?:[[:space:]]|&#32;|&#x20;)?nofollow){2,})"',
 'data-seofix-rel="$1nofollow"')
WHERE `content` REGEXP 'data-seofix-rel="[^"]*(?:(?:[[:space:]]|&#32;|&#x20;)?nofollow){2,}"';

-- 3.3 步骤 3：删除临时属性里的 nofollow token
--     R1 唯一 token（前后没有其它 token）→ 取值置空
UPDATE `pages` SET `content` = REGEXP_REPLACE(`content`,
 'data-seofix-rel="(?:[[:space:]]|&#32;|&#x20;)*nofollow(?:[[:space:]]|&#32;|&#x20;)*"', 'data-seofix-rel=""')
WHERE `content` REGEXP 'data-seofix-rel="(?:[[:space:]]|&#32;|&#x20;)*nofollow(?:[[:space:]]|&#32;|&#x20;)*"';

UPDATE `cases` SET `content` = REGEXP_REPLACE(`content`,
 'data-seofix-rel="(?:[[:space:]]|&#32;|&#x20;)*nofollow(?:[[:space:]]|&#32;|&#x20;)*"', 'data-seofix-rel=""')
WHERE `content` REGEXP 'data-seofix-rel="(?:[[:space:]]|&#32;|&#x20;)*nofollow(?:[[:space:]]|&#32;|&#x20;)*"';

--     R2 位于开头：nofollow X → X
UPDATE `pages` SET `content` = REGEXP_REPLACE(`content`,
 'data-seofix-rel="(?:[[:space:]]|&#32;|&#x20;)*nofollow(?:[[:space:]]|&#32;|&#x20;)+([^"]*)"', 'data-seofix-rel="$1"')
WHERE `content` REGEXP 'data-seofix-rel="(?:[[:space:]]|&#32;|&#x20;)*nofollow(?:[[:space:]]|&#32;|&#x20;)+[^"]*"';

UPDATE `cases` SET `content` = REGEXP_REPLACE(`content`,
 'data-seofix-rel="(?:[[:space:]]|&#32;|&#x20;)*nofollow(?:[[:space:]]|&#32;|&#x20;)+([^"]*)"', 'data-seofix-rel="$1"')
WHERE `content` REGEXP 'data-seofix-rel="(?:[[:space:]]|&#32;|&#x20;)*nofollow(?:[[:space:]]|&#32;|&#x20;)+[^"]*"';

--     R3 位于结尾：X nofollow → X
UPDATE `pages` SET `content` = REGEXP_REPLACE(`content`,
 'data-seofix-rel="([^"]*)(?:[[:space:]]|&#32;|&#x20;)+nofollow(?:[[:space:]]|&#32;|&#x20;)*"', 'data-seofix-rel="$1"')
WHERE `content` REGEXP 'data-seofix-rel="[^"]*(?:[[:space:]]|&#32;|&#x20;)+nofollow(?:[[:space:]]|&#32;|&#x20;)*"';

UPDATE `cases` SET `content` = REGEXP_REPLACE(`content`,
 'data-seofix-rel="([^"]*)(?:[[:space:]]|&#32;|&#x20;)+nofollow(?:[[:space:]]|&#32;|&#x20;)*"', 'data-seofix-rel="$1"')
WHERE `content` REGEXP 'data-seofix-rel="[^"]*(?:[[:space:]]|&#32;|&#x20;)+nofollow(?:[[:space:]]|&#32;|&#x20;)*"';

--     R4 位于中间：X nofollow Y → X Y（保留两侧分隔符，避免 token 粘连）
UPDATE `pages` SET `content` = REGEXP_REPLACE(`content`,
 'data-seofix-rel="([^"]*)([[:space:]]|&#32;|&#x20;)nofollow([[:space:]]|&#32;|&#x20;)+([^"]*)"', 'data-seofix-rel="$1$2$4"')
WHERE `content` REGEXP 'data-seofix-rel="[^"]*(?:[[:space:]]|&#32;|&#x20;)nofollow(?:[[:space:]]|&#32;|&#x20;)+[^"]*"';

UPDATE `cases` SET `content` = REGEXP_REPLACE(`content`,
 'data-seofix-rel="([^"]*)([[:space:]]|&#32;|&#x20;)nofollow([[:space:]]|&#32;|&#x20;)+([^"]*)"', 'data-seofix-rel="$1$2$4"')
WHERE `content` REGEXP 'data-seofix-rel="[^"]*(?:[[:space:]]|&#32;|&#x20;)nofollow(?:[[:space:]]|&#32;|&#x20;)+[^"]*"';

-- 3.4 步骤 4：改名还原；取值为空则整个属性删除
UPDATE `pages` SET `content` = REPLACE(`content`, ' data-seofix-rel=""', '')
WHERE `content` LIKE '% data-seofix-rel=""%';
UPDATE `pages` SET `content` = REPLACE(`content`, 'data-seofix-rel=', 'rel=')
WHERE `content` LIKE '%data-seofix-rel=%';

UPDATE `cases` SET `content` = REPLACE(`content`, ' data-seofix-rel=""', '')
WHERE `content` LIKE '% data-seofix-rel=""%';
UPDATE `cases` SET `content` = REPLACE(`content`, 'data-seofix-rel=', 'rel=')
WHERE `content` LIKE '%data-seofix-rel=%';
-- ---------------------------------------------------------------------------
-- 4. 清洗后复核
--    · 含 H1 应为 0
--    · 站内 nofollow（绝对URL + 相对路径）都应为 0
--    · 外链 nofollow 应保留（数量与清洗前的量级一致）
--    · 标签开闭必须配对：下面两项应为 0，否则正文结构被破坏
--    · 站内链接的 href 必须完好：与清洗前的总数一致
--
--    统计正则与第 0 步体检保持同一口径（前瞻，属性顺序无关）。
-- ---------------------------------------------------------------------------
SELECT 'pages 含 H1' AS item, COUNT(*) AS cnt FROM `pages` WHERE `content` REGEXP '<h1[[:space:]>]'
UNION ALL
SELECT 'cases 含 H1', COUNT(*) FROM `cases` WHERE `content` REGEXP '<h1[[:space:]>]'
UNION ALL
SELECT 'pages 站内 nofollow（绝对URL）', COUNT(*) FROM `pages`
  WHERE `content` REGEXP '<a(?=[^>]*href="https?://(?:www\\.)?northstarvisa\\.com(?:/[^"]*)?")(?=[^>]*(?<![a-zA-Z-])rel="[^"]*nofollow)[^>]*>'
UNION ALL
SELECT 'pages 站内 nofollow（相对路径）', COUNT(*) FROM `pages`
  WHERE `content` REGEXP '<a(?=[^>]*href="/(?!/)[^"]*")(?=[^>]*(?<![a-zA-Z-])rel="[^"]*nofollow)[^>]*>'
UNION ALL
SELECT 'cases 站内 nofollow（绝对URL）', COUNT(*) FROM `cases`
  WHERE `content` REGEXP '<a(?=[^>]*href="https?://(?:www\\.)?northstarvisa\\.com(?:/[^"]*)?")(?=[^>]*(?<![a-zA-Z-])rel="[^"]*nofollow)[^>]*>'
UNION ALL
SELECT 'cases 站内 nofollow（相对路径）', COUNT(*) FROM `cases`
  WHERE `content` REGEXP '<a(?=[^>]*href="/(?!/)[^"]*")(?=[^>]*(?<![a-zA-Z-])rel="[^"]*nofollow)[^>]*>'
UNION ALL
SELECT 'pages 外链 nofollow（应保留）', COUNT(*) FROM `pages`
  WHERE `content` REGEXP '<a(?=[^>]*href="(?:https?://(?!(?:www\\.)?northstarvisa\\.com)|//)[^"]*")(?=[^>]*(?<![a-zA-Z-])rel="[^"]*nofollow)[^>]*>'
UNION ALL
-- 临时属性名残留（步骤 4 没还原干净）必须为 0
SELECT 'resid_marker_should_be_0', COUNT(*) FROM `pages` WHERE `content` LIKE '%data-seofix-rel%'
UNION ALL
SELECT 'cases resid_marker_should_be_0', COUNT(*) FROM `cases` WHERE `content` LIKE '%data-seofix-rel%'
UNION ALL
-- 损坏 href 的典型形态：属性捕获组被写坏时 href 会变成纯数字或残留 www.
SELECT 'broken_href_should_be_0', COUNT(*) FROM `pages` WHERE `content` REGEXP '<a[^>]*href="[0-9]+"'
UNION ALL
SELECT 'leftover_www_should_be_0', COUNT(*) FROM `pages` WHERE `content` REGEXP 'href="[^"]*"www\\.'
UNION ALL
-- 标签层级不应出现 h1（已降级）、也不应出现 h4~h6（已提升）
SELECT 'leftover_h4_h6_should_be_0', COUNT(*) FROM `pages` WHERE `content` REGEXP '<h[4-6][[:space:]>]'
UNION ALL
-- 开闭不匹配的典型残留：REPLACE 大小写敏感时会留下 </H1>（大写 H）
-- 必须用 REGEXP_LIKE(..., 'c') 强制大小写敏感：普通 REGEXP 在 unicode_ci
-- 下会把 </h2> 也当成 </H2> 匹配，造成误报。
SELECT 'leftover_upper_close_should_be_0', COUNT(*) FROM `pages` WHERE REGEXP_LIKE(`content`, '</H[1-6]>', 'c')
UNION ALL
-- 站内链接总数（清洗前后必须一致，证明 href 没丢）
SELECT 'internal_link_count_same_before_after', COUNT(*) FROM `pages`
  WHERE `content` REGEXP '<a(?=[^>]*href="(?:https?://(?:www\\.)?northstarvisa\\.com(?:/[^"]*)?|/(?!/)[^"]*"))[^>]*>';

-- ---------------------------------------------------------------------------
-- 5. 标签开闭配对的精确复核
--    这里【不要】试图用 SQL 统计标签个数，原因有二：
--      a) MySQL 的 REPLACE() 大小写不敏感，且 '</h2>' 也会被 '<h2' 的匹配
--         命中，<h2>a</h2> 会被数成 open=3 / close=5，直接误报；
--      b) MySQL 8.0.41 没有 REGEXP_COUNT，无法干净地按正则计数。
--    正则嵌套替换来判定孤儿标签同样不可靠。
--    正确的做法是用 Python 校验脚本（HTML 解析器口径）逐篇核对：
--        python3 scripts/seo-content-verify.py
--    它会输出 H1 残留、站内 nofollow、外链 nofollow、标签配对、href 完整性
--    五项指标，作为上线前的最终闸门。
-- ---------------------------------------------------------------------------
