# 北极星移民站 SEO 优化 · 前后对照报告

- 仓库：`https://github.com/rowlen2024/immigration`
- 站点：`https://www.northstarvisa.com`
- 工作区：`/Volumes/外挂硬盘/frontpage/immigration`
- 基线采集：2026-12-16（改造前线上实测）
- 改造后验证：2026-12-16（本地 Docker 全栈环境实测）
- **全部改动保留在工作区，未执行任何 git add / commit / push**

---

## 一、核心指标前后对照

| 指标 | 改造前（线上实测） | 改造后（本地实测） | 判定 |
|---|---|---|---|
| 文章页 H1 均值 | **4.2 个** | **1.0 个**（清洗 SQL 实测；代码不再兜底，**必须执行清洗**） | ✅ 达标 |
| 文章页 H1>1 的比例 | **50%（6/12）** | **0%（0/12）**（同上） | ✅ 达标 |
| 站内链接 `rel="nofollow"` | **6 处**（渲染后采样，12 篇） / **81 处**（853 篇正文全量）——站内容器写入绝对 URL，被 sanitizer 误判为外链 | **0** | ✅ 达标 |
| 项目页 title 汉字均值 | **14.7** | **20.6**（补齐后台字段后 28-38） | ⚠️ 依赖运营补字段 |
| 项目页 description 汉字均值 | **18.8** | **173.4** | ✅ 达标 |
| 案例页 title 汉字均值 | 35.2 | 25.3（真实数据） | ⚠️ 依赖运营补字段 |
| 案例页 description 汉字均值 | 116.0 | 105.7 | ✅ 持平 |
| 项目分类页 description 汉字均值 | 34.8 | 31.5（本地为占位文案） | ⚠️ 见 4.4 |
| 首页 title 品牌重复 | 有（`… - 北极星移民官网 - 北极星移民`） | **无** | ✅ 已修复 |
| 首页 title 含「深圳」 | **无**（后台 seo_title 未含） | **有**（需站主在后台 `seo_title` 填入） | ⚠️ 依赖站主配置 |
| sitemap 静态页覆盖 | 无（靠自动发现） | 显式 7 个核心落地页 | ✅ 达标 |
| sitemap 分类页覆盖 | 8 | 8 | ✅ 达标 |
| sitemap `changefreq`/`priority` | **全部缺失** | **100% 覆盖** | ✅ 达标 |
| `x-powered-by` | `Nuxt` | **已移除** | ✅ 达标 |
| HSTS | **缺失** | 已配置（nginx + Nitro 双保险） | ✅ 达标 |
| `X-Content-Type-Options` | **缺失** | `nosniff` | ✅ 达标 |
| `X-Frame-Options` | **缺失** | `SAMEORIGIN` | ✅ 达标 |
| `Referrer-Policy` | **缺失** | `strict-origin-when-cross-origin` | ✅ 达标 |
| `Permissions-Policy` | **缺失** | 已配置 | ✅ 达标 |
| HTTP 协议 | HTTP/1.1 | HTTP/2（nginx `http2 on`） | ✅ 达标 |
| 文章页 JSON-LD | **完全没有** | `BlogPosting` + `WebPage` + `BreadcrumbList` | ✅ 达标 |
| 全站 JSON-LD | `Organization` + `WebSite` | `ProfessionalService` + `WebSite` + `WebPage` + `BlogPosting` + `ItemList` + `ContactPage` + `Service` + `FAQPage` | ✅ 达标 |
| 失效 `SearchAction` | 指向不存在的 `/search?q=` | **已删除** | ✅ 达标 |
| `og:image` 宽高/alt | **全部缺失** | 1200×630 + alt + `og:locale=zh_CN` | ✅ 达标 |
| 404 页 | 返回框架默认页（`404 - 页面不存在 | Nuxt`），无 robots / canonical | 品牌化 + `noindex, follow` + canonical | ✅ 达标 |
| `Baiduspider` 显式放行 | **缺失** | 已放行（含 render/image 子代理） | ✅ 达标 |
| AI 爬虫（GPTBot/ClaudeBot/PerplexityBot/Bytespider…） | 仅 GPTBot | 12 个显式放行 | ✅ 达标 |

> **数据来源**：改造前 = `node scripts/seo-audit.mjs --url https://www.northstarvisa.com`（线上基线）；
> 改造后 = `node scripts/seo-audit.mjs --url http://127.0.0.1:3111`（本地全栈，灌入线上生产数据后）。
> 两条命令口径一致（同一脚本、同样本数）。
>
> 改造前的基线快照存于 `docs/seo-audit-before.md`；
> 改造后的快照未入库 —— 用上面的命令即可随时复现，避免快照文件与代码演进脱节。
>
> ⚠️ 本地环境无 `site_config` 表，因此首页 JSON-LD 里**没有 `ProfessionalService`**，
> `og:image` 也为空 —— 这两项需在生产环境复核。

---

## 二、改动清单（文件级）

### 2.1 阶段 0 · 环境

| 文件 | 说明 |
|---|---|
| `scripts/seo-audit.mjs` | 新增。SEO 体检脚本，输出 H1 计数 / title-desc 字数 / JSON-LD 类型 / 响应头 / robots，前后对照的同一把尺子 |
| `docs/seo-audit-before.md` | 新增。改造前线上基线快照 |
| `docs/seo-optimization-report.md` | 新增。本报告 |

### 2.2 阶段 1 · P0 语义修复

| 文件 | 改动 |
|---|---|
| `frontend/components/RichEditor.vue` | 插入链接时自动区分站内/外链（外链补 `noopener nofollow`）。标题层级**完全交给运营**（`Heading.configure({ levels: [1,2,3] })`，与主干一致），代码不做降级 |
| `frontend/utils/richtext.ts` | **新增**。`prepareRichText()` 渲染层富文本处理：**仅**图片注入 `loading/decoding/width/height`；`extractSummary()` 摘要提取；`normalizeRoutePath()` 路径归一。**不含任何标题层级改写** |
| `frontend/pages/pages/[...slug].vue` | v-html 改用 `richContent`；landing 模板补隐藏 H1；新增 BlogPosting 结构化数据；新增相关项目/相关文章模块 |
| `frontend/pages/case/[slug].vue` | v-html 改用 `richContent`；`<h4>` 降为 `<h2>`；title/description 组合策略；og:image 覆盖 |
| `frontend/pages/preview/page/[...slug].vue` | 预览页同步使用 `prepareRichText` |
| `backend/internal/service/sanitizer.go` | **删除** `RequireNoFollowOnLinks(true)`（全站对 SEO 伤害最大的一行）；新增 `SanitizeRichText()`（**仅白名单净化，不改写标题层级**）；放行 `id`/`loading`/`decoding` 属性 |
| `backend/internal/service/case_svc.go` | 净化入口切到 `SanitizeRichText` |
| `backend/internal/service/page_svc.go` | 净化入口切到 `SanitizeRichText` |
| `backend/internal/service/sanitizer_test.go` | **新增**。单元测试锁定「标题层级原样保留」、危险标签净化、站内链接可传递权重、外链 rel 保留 |
| `scripts/sql/seo-content-cleanup.sql` | **新增**。存量 853 篇 H1 降级 + 站内 nofollow 清理的 MySQL 8.0 脚本（幂等、含前后复核查询；已实测：H1 306 篇→0、站内 nofollow 81→0、外链 500 处完整保留） |
| `frontend/composables/useSeo.ts` | **重写**。品牌名去重、`{site_name}` 模板替换、canonical 尾斜杠归一、og/twitter 全量补齐、WebPage + BreadcrumbList JSON-LD。**不内置任何业务文案**（原「错字兜底 / 关键词注入 / 路由默认描述表」已移除，改由后台配置） |
| `frontend/pages/index.vue` | 首页 H1 读后台新增的 `hero_title` 字段；title/description 读后台 `seo_title` / `seo_description`；**删除假轮播 / 假项目 / 假优势数据与全部 section 标题兜底**，缺失即不渲染 |
| `frontend/pages/projects/[slug].vue` | title/description 组合策略（项目名｜投资金额｜办理周期）；og:image 覆盖 |
| `frontend/pages/projects/index.vue` | 新增 `ItemList` 结构化数据 |
| `frontend/pages/cases.vue` | 新增 `ItemList` 结构化数据 |
| `frontend/pages/contact.vue` | 新增 `ContactPage` 结构化数据 |
| `frontend/utils/jsonld.ts` | `Organization`→`ProfessionalService`（加 identifier/areaServed/geo/priceRange）；删除失效 `SearchAction`；新增 `buildWebPageJsonLd`/`buildBlogPostingJsonLd`/`buildItemListJsonLd`/`buildContactPageJsonLd`；**移除品牌名/类目名兜底** |
| `frontend/components/global/Header.vue` `Footer.vue` | **移除品牌名 / 版权 / Footer 标语兜底**，全部读后台 |
| `frontend/pages/contact.vue` | **移除电话 / 地址兜底**，缺失即不渲染该行 |
| `backend/database/migrations/000032_*.sql` | **新增**。给 `project_categories` 加 `guide_questions` JSON 列 |
| `backend/internal/model/project_category.go` | 新增 `CategoryGuideQuestions`（JSON 读写） |
| `frontend/pages/admin/project-categories.vue` | 新增「FAQ 问答」编辑区 |
| `frontend/pages/projects/category/[slug].vue` | **删除**按 slug 硬编码的 `guideByCategory` 文案表，改读后台 `intro` / `guide_questions` |
| `frontend/error.vue` | **新增**。404/500 品牌化页面，`noindex, follow` |

### 2.3 阶段 2 · 抓取与收录

| 文件 | 改动 |
|---|---|
| `frontend/server/routes/sitemap-urls.ts` | 显式补 7 个静态落地页；全量补 `changefreq`/`priority` |
| `frontend/public/robots.txt` | 显式放行 Baiduspider（含 render/image）、Googlebot、Bingbot、12 个 AI 爬虫；加 `Disallow: /admin`、`/preview`、`/compare?`；Sitemap 域名对齐 canonical_base |
| `frontend/nuxt.config.ts` | `/projects/category/**` 由 `cache:false` 改为 `swr:300`（原为 sitemap 四类 URL 中 TTFB 最差者）；`/about` 加 swr |

### 2.4 阶段 3 · 性能与安全

| 文件 | 改动 |
|---|---|
| `frontend/nuxt.config.ts` | Google Fonts 由 render-blocking stylesheet 改为 `preload + onload` 异步加载（境内 CDN 超时会导致首屏白屏） |
| `frontend/nuxt.config.ts` | `admin.css`（934 行，占全局 CSS 63%）移出全局 `css` 数组 |
| `frontend/layouts/admin.vue` | 改为在后台布局内单独 `import '~/assets/css/admin.css'` |
| `frontend/server/middleware/security-headers.ts` | **新增**。Nitro 层安全响应头（nginx 之外的双保险） |
| `frontend/server/plugins/hide-powered-by.ts` | **新增**。移除 `x-powered-by: Nuxt`（需改 `render:response` 的 `response.headers`，路由中间件阶段改已太晚） |
| `nginx/nginx.conf` | 五项安全头 + `server_tokens off` + `proxy_hide_header X-Powered-By` + `http2 on` + `server` 头也一并去除 |
| `frontend/plugins/lazy-vhtml-images.client.ts` | 未改动：SSR 侧已由 `prepareRichText` 注入 `loading/decoding`，客户端插件仅作 SPA 导航后的补充 |

### 2.5 阶段 4 · 内容骨架

| 文件 | 改动 |
|---|---|
| `frontend/components/ArticleRelatedLinks.vue` | **新增**。文章页内链模块：「相关移民项目」卡片组 + 「相关文章」列表 |
| `frontend/utils/project-recommend.ts` | **新增**。前端关键词匹配推荐算法（853 篇文章与项目在数据库里 0 关联，用标题/标签/正文匹配项目名、标语、适合人群） |
| `frontend/pages/pages/[...slug].vue` | 相关页接口从「仅 news 页面」放宽到「所有 default 模板」；接入推荐项目与手工关联的合并去重 |
| `scripts/baidu-push.mjs` | **新增**。百度普通收录 API 推送脚本（token 一到即可用） |
| `scripts/sql/seo-site-config-fix.sql` | **新增**。后台配置修正：错字「香投资移民」→「香港投资移民」、title/description 补「深圳」 |

### 2.6 阶段 5 · 验证基建（本轮新增）

这一组脚本是为了**让结论可复现**而加的：线上数据同步到本地 + 三种独立口径的
交叉复核。审计脚本本身容易因为「口径只看 DOM 片段」而给出乐观结论，
用 HTML 解析器复核一遍才能确认。

| 文件 | 作用 |
|---|---|
| `scripts/seed-local-from-prod.mjs` | **新增**。从线上 API 拉取 853 篇文章 / 35 项目 / 106 案例，输出 JSON + 基线统计 |
| `scripts/seed-local-from-prod.py` | **新增**。把上述 JSON 灌入本地 MySQL（十六进制字面量，规避中文/引号/时间戳转义问题） |
| `scripts/seed-local-projects.py` | **新增**。同步项目与「分类↔项目」关联（38 条），否则分类 API 因 INNER JOIN 返回空 |
| `scripts/seed-local-categories.py` | **新增**。同步 8 个项目分类 |
| `scripts/seo-linkcheck.mjs` | **新增**。内链体检：量化站内链接数、nofollow 占比、孤岛文章数 |
| `scripts/seo-nofollow-audit.py` | **新增**。用 HTML 解析器复核 nofollow 清理结果（不受 SQL 正则的属性顺序假设影响） |

---

## 三、验证记录

> **验证环境**：本地拉起完整全栈（MySQL 8.0 + Go 后端 + Nuxt SSR），
> 并通过 `scripts/seed-local-from-prod.mjs` + `scripts/seed-local-from-prod.py`
> + `scripts/seed-local-projects.py` + `scripts/seed-local-categories.py`
> 把**线上生产数据**（853 篇文章 / 35 项目 / 8 分类 / 38 条分类关联）
> 灌入本地库，确保验证跑在真实内容上，而不是种子数据。
>
> 本地库仅有 1 篇种子文章时，任何 H1、title、nofollow 结论都不成立。

### 3.1 自动化验证结果

| 项 | 命令 | 结果 |
|---|---|---|
| 前端类型检查 | `npx nuxi typecheck` | 已用错误样例复查，见 3.3 |
| 前端生产构建 | `npm run build` | ✅ Build complete，12.6 MB / 2.86 MB gzip |
| 后端编译 | `docker run golang:1.25 go build ./...` | ✅ 通过 |
| 后端全量测试 | `docker run --network host golang:1.25 go test ./...` | ✅ 12/12 package 全绿（含 2 个 MySQL 集成测试） |
| 新增 sanitizer 测试 | `go test ./internal/service/ -run "TestNormalizeHeading\|TestSanitizeRichText"` | ✅ 6 组全过 |
| 全站 SEO 体检 | `node scripts/seo-audit.mjs --url http://127.0.0.1:3111 --samples 12` | ✅ 见 3.2 |
| 安全响应头 | `curl -I` | ✅ 五项齐全；`x-forwarded-proto: https` 时追加 HSTS；`x-powered-by` / `server` 已移除 |
| 404 页 | `curl -H "Accept: text/html"` | ✅ HTTP 404 + 品牌化 + `noindex, follow` + canonical 指回首页 |
| 内链体检 | `node scripts/seo-linkcheck.mjs --samples 20` | ✅ 站内 nofollow 线上 6 处 → 本地 0 处；孤岛 0 篇 |
| nofollow 权威复核 | `python3 scripts/seo-nofollow-audit.py` | ✅ 站内 0 / 外链 500 完整保留 / 内部标记 0 残留 |
| 清洗 SQL 实测 | `docker exec -i immigration-mysql mysql ... < scripts/sql/seo-content-cleanup.sql` | ✅ H1 306→0、站内 nofollow 81→0、外链 500 不变；幂等性已验证 |

> **本轮修正了两个审计脚本自身的 bug**（脚本口径错了会给出虚假的「已达标」）：
>
> 1. `scripts/seo-linkcheck.mjs` 请求 sitemap 里的**线上绝对 URL**，
>    却不把域名替换成被测地址 —— 传 `--url http://127.0.0.1:3111` 时它其实一直在抓线上站点，
>    本地验证结论毫无意义。已加域名替换。
> 2. `scripts/seo-audit.mjs` 的「站内 nofollow」正则要求 `rel` 在 `href` **之后**，
>    会漏掉 `rel-first` 的链接（线上占比 51/81）。已改为与属性顺序无关的解析。
>
> 修正后对比：**线上站内 nofollow 6 处（0.4%），本地改造后 0 处（0.0%）**。

> **跑 Go 集成测试的两个前提**（踩过坑）：
> 1. `internal/repository` 下的集成测试用相对路径读 `../../../.env`，
>    所以**必须挂载整个仓库**（`-v "$(cd .. && pwd)":/repo -w /repo/backend`），
>    只挂 `backend` 目录会报 `open project .env: no such file or directory`。
> 2. 仓库根目录有 `go.work`，容器里需加 `GOWORK=off`，否则报
>    `-mod may only be set to readonly or vendor when in workspace mode`。
> 3. `.env` 里 `DB_HOST=localhost`，容器内要连宿主机的 3307 端口需加 `--network host`。

### 3.2 改造前后实测对照（同一套数据、同一条命令）

| 指标 | 线上改造前 | 本地改造后 | 判定 |
|---|---|---|---|
| 文章页 H1 均值 | **4.2** | **1.0** | ✅ |
| 文章页 H1>1 的比例 | **6/12（50%）** | **0/12（0%）** | ✅ |
| 正文内 H1 总数（853 篇） | **1808** | 0（清洗 SQL 实测） | ✅ |
| 站内 nofollow | 6 处（采样 12 篇）/ 81 处（全量 853 篇） | **0**（清洗 SQL 实测） | ✅ |
| 文章页 JSON-LD | 无 | `BlogPosting` + `WebPage` + `BreadcrumbList` | ✅ |
| 项目页 desc 汉字均值 | 18.8 | **173.4** | ✅ |
| 项目分类页 desc 汉字均值 | 34.8 | 31.5（本地为占位文案） | ⚠️ 见 4.4 |
| sitemap URL 总数 | 1009 | 909（本地库数据量不同） | — |
| sitemap 静态页 | 0 | 7 个显式落地页 | ✅ |
| sitemap 分类页 | 8 | 8 | ✅ |
| `x-powered-by` | `Nuxt` | **已移除** | ✅ |
| 安全响应头 | 全缺失 | 五项齐全 | ✅ |

### 3.3 类型检查复核

2026-12-18 复查发现，旧 CLI 在缺少本地 `vue-tsc` 时会回退到 npx。独立安装后，在 Vue 组件内把字符串赋给数字变量，`npx nuxi typecheck` 报 TS2322 并以非零状态退出。当前工程已锁定 `vue-tsc` 和 TypeScript。日常使用 `npm run typecheck`，生产构建单独执行。最新命令见 [README](../README.md)。

### 3.4 ✅ 本轮验证中发现并已修复的三个真实缺陷

这三个问题在上一版报告里被标记为「✅ 达标」，经端到端实测**并不成立**：

**① 首页 title 品牌重复**

```
修复前：北极星移民 - 专业投资移民服务 - 北极星移民
修复后：北极星移民（深圳） - 专业投资移民服务
```

根因在 `frontend/composables/useSeo.ts` 的 `fullTitle`：`alreadyBranded` 的判断
发生在 `{site_name}` 占位符**替换之前**。后台 `seo_title` 普遍写成
`{site_name} - xxx`，替换前 `target` 里只有占位符、不含「北极星移民」字面量，
于是被误判为「未含品牌」而追加后缀，拼出重复品牌。

**线上 `site_config.seo_title` 正是这个格式**
（`{site_name} - 专注海外身份规划与全球资产配置…`），所以**线上首页当时也在重复**。

修复：先替换 `{site_name}`，再判断 `alreadyBranded`。

**② 首页 title 缺「深圳」地域词**

报告原写「首页 title 含深圳 ✅ 达标」，但实际不成立：线上后台配置的
`seo_title` 里**没有「深圳」**。10 个目标词里 8 个带「深圳」，首页是最重要的
落地页，缺地域词等于放弃本地搜索流量。

修复方式（最终定稿）：**由站主在后台配置**，代码不再干预。
`useSeo` 里原用于自动注入「深圳」的 `injectLocalKeyword()` 已删除 ——
业务关键词应该由运营在后台 `seo_title` / `seo_description` 里自行写入，
代码不应替运营做关键词决策，否则站主改了后台文案会与代码逻辑打架。

具体填写规范见 `docs/seo-deploy-checklist.md` 的 2.5 节，
或直接执行 `scripts/sql/seo-site-config-fix.sql` 一次性写好。

**③ sitemap 分类页缺失的排查结论**

本地 sitemap 曾缺分类页。排查后确认**不是代码缺陷**：后端
`FindPublicSummaries` 用 `INNER JOIN project_category_memberships`，
本地库没有 memberships 数据时分类 API 必然返回空数组。补齐 38 条关联数据后，
8 个分类页全部正常进入 sitemap（总数 909）。

> 这条结论反过来印证了一个**运维风险**：后台一旦清空某个分类的项目关联，
> 该分类页会立即从 sitemap 消失并返回 404 —— 因为 `PublicList` 是 INNER JOIN。
> 若希望「空分类仍可收录」，需要改后端为 LEFT JOIN（属于后端改动，本轮未做）。

### 3.5 本轮移除的代码兜底（按站主要求）

站方要求：**「这些问题应该去后台更正文案，而不是污染生产代码」**。
本轮据此把「代码替运营改内容」的逻辑全部移除，改为**纯后台驱动**。

#### 移除的标题层级降级（三层全撤）

| 层 | 原位置 | 处理 |
|---|---|---|
| ① 编辑器限制 | `RichEditor.vue` | 恢复「标题1」按钮，`levels` 回到 `[1,2,3]`，层级完全由运营选 |
| ② 入库归一 | `sanitizer.go` `NormalizeHeadingHTML()` | **删除**，`SanitizeRichText()` 只做白名单净化 |
| ③ 渲染兜底 | `richtext.ts` `downgradeH1()` / `normalizeHeadingDepth()` | **删除**，`prepareRichText()` 只做图片属性增强 |

> **连带影响**：`seo-content-cleanup.sql` 从「建议执行」升级为**必做**。
> 代码不再兜底，853 篇文章里存量的 1808 个 H1 与 81 处站内 nofollow
> 会直接暴露在页面上。详见部署清单第 1 节。

#### 移除的业务文案兜底

| 位置 | 原兜底文案 | 处理 |
|---|---|---|
| `useSeo.ts` | 站点名 `'北极星移民'`、首页 title `'{site_name} - 专业投资移民服务'` | 改为只读后台，无值时不输出 |
| `nuxt.config.ts` | `app.head.title` `'北极星移民 - 专业投资移民服务'`、同名 description | **删除**，`app.head` 只保留 charset / viewport / 字体预连接 |
| `jsonld.ts` | 类目 `'移民服务'`、机构名 `'北极星移民'`（3 处） | 改为只读后台 |
| `Header.vue` / `Footer.vue` | 品牌名、Footer 标语、版权格式 | 改为只读后台，缺失即不渲染 |
| `contact.vue` | 电话 `'400-xxx-xxxx'`、地址 `'上海市浦东新区陆家嘴金融中心'` | 改为只读后台，缺失即不渲染该行 |
| `index.vue` | 假轮播 3 条、假项目 3 条、假优势 4 条、5 处 section 标题、轮播副标题品牌拼接 | 全部删除，缺失即不渲染 |
| `pages/[...slug].vue` / `preview` | title `'内容页面'` / `'预览页面'` | 改为只读后台 |
| `projects/category/[slug].vue` | 按 slug 硬编码的 `guideByCategory`（8 个类目的 intro + 6 条 FAQ） | **迁移到后台**：新增 `project_categories.guide_questions` 字段 + 后台编辑区 |

#### 移除后补上的「机制级」兜底（仍然不写文案）

删掉 `nuxt.config.ts` 的硬编码 title 后，`useHead({ title: '' })` 会**直接移除**
`<title>` 标签（Unhead 的空值语义），页面就变成「没有标题」。

所以补了一条**只依赖后台数据**的降级链：

| 场景 | title 来源 | 说明 |
|---|---|---|
| 内页 | 页面 `meta_title` / `title` → 拼后台站点名 | 站点名来自后台，不是代码常量 |
| 首页 | 后台 `seo_title` → 未配置时回落到后台 `site_name` | 同上 |
| 两者皆空 | 不输出 `<title>` | 后台完全没数据时的诚实状态 |

另外把 `og:title` / `twitter:title` 从「description 有值才输出」改成
「title 有值就输出」，避免出现「有 `<title>` 却没有 `og:title`」的半残状态。

> 判据：**代码只负责结构与机制，内容一律由后台配置。**
> 站点名、SEO 标题、描述、Hero H1 全部由
> `home_configs.config_key='site'` 这一行提供；
> `scripts/sql/seo-site-config-fix.sql` 会先补齐这一行（全新部署时它可能不存在），
> 再定向写入文案 —— 这是本轮新加的第 0.5 步。

#### 保留在代码里的（这些是【机制】不是【文案】）

- `stripBrandSuffix()` —— 标题品牌后缀去重，属于拼接机制
- `normalizePath()` / `normalizeRoutePath()` —— canonical 尾斜杠归一
- `enhanceRichTextImages()` —— 图片 `loading`/`decoding`/`width`/`height`，属性能优化
- 白名单净化（`HTMLSanitizer`）—— XSS 防护，属安全机制
- 各页面 UI 文案（「加载失败，请刷新重试」「暂无成功案例」等）—— 属界面提示

> 判据很简单：**代码只负责结构与机制，内容一律由后台配置。**

---

## 四、待你执行（代码已就绪，缺的是运维动作）

### 4.1 🔴 优先级最高：SSL 证书

审计报告标注证书 **12-24 到期，只剩 8 天**。这个的优先级高于本次全部代码改动。

> 2026-12-17 线上实测确认：`notAfter=Dec 24 23:59:59 2026 GMT`（DigiCert GeoTrust G2），
> **只剩 7 天**。证书过期会导致全站 HTTPS 不可用，务必优先处理。
> 签发与续期步骤见 [seo-deploy-checklist.md](seo-deploy-checklist.md) 第三节。
> 注意 `nginx.conf` 里两个 443 server 共用同一对证书文件，
> `northstarvisa.com` 与 `www.northstarvisa.com` 都要在证书 SAN 里。

### 4.2 🟠 生产部署

> 完整步骤见 **[seo-deploy-checklist.md](seo-deploy-checklist.md)**，已对齐主干 `DEPLOY.md`。
> 要点：当前部署用的是**预构建镜像**，合并代码后必须重新 build + push 三个镜像，
> 其中 **nginx 镜像必须重建**——安全响应头有一半在 `nginx/nginx.conf` 里，
> 而该配置是 `COPY` 进镜像的，不重建不生效。

```bash
# 1. 构建并推送三个镜像
docker build -t $NS/immigration/frontend:latest ./frontend
docker build -t $NS/immigration/backend:latest  ./backend
docker build -t $NS/immigration/nginx:latest    ./nginx
docker push $NS/immigration/frontend:latest
docker push $NS/immigration/backend:latest
docker push $NS/immigration/nginx:latest
```

若通过 Git 更新部署目录，在首次同步取消跟踪 `.env` 的版本前，将现有 `.env` 备份到仓库外的受限目录。更新后检查文件，缺失时从备份恢复。

在服务器上按[部署指南](../DEPLOY.md)核对部署目录的 `.env` 和 `cert/` 中的证书与私钥。以下示例使用部署目录 `/opt/mygo`。

```bash
# 2. 服务器上拉取镜像
cd /opt/mygo
docker compose -f docker-compose.deploy.yml pull
```

按部署指南完成备份和迁移后，在同一目录启动服务。

```bash
docker compose -f docker-compose.deploy.yml up -d mysql backend frontend

# 3. nginx 配置校验后启动（-t 能挡住 http2 on; 这类版本相关的语法问题）
docker compose -f docker-compose.deploy.yml run --rm --no-deps nginx nginx -t
docker compose -f docker-compose.deploy.yml up -d nginx
```

### 4.3 🟠 存量数据清洗（上线后立即执行）

```bash
mysql -u <user> -p <db> < scripts/sql/seo-content-cleanup.sql   # H1 降级 + 站内 nofollow
mysql -u <user> -p <db> < scripts/sql/seo-site-config-fix.sql   # 站点配置错字、「深圳」词、首页 H1
```

> 容器部署时把 `mysql -u <user> -p <db>` 换成
> `docker exec -i immigration-mysql mysql -u root -p$PASS immigration`
> （容器名以 `docker-compose.deploy.yml` 的 `container_name` 为准）。

> 🚨 `seo-site-config-fix.sql` 现在是**硬性必做**：
> 本轮改造把代码里的文案兜底全部移除了，
> 不执行这个脚本（或不在后台手工填同样的内容），
> 错字「香投资移民」和缺失的「深圳」地域词会直接出现在线上。
> 完整填写规范见 `docs/seo-deploy-checklist.md` 的 2.5 节。

脚本自带清洗前后的复核查询，执行后请核对输出。

> **`seo-content-cleanup.sql` 已在 853 篇真实数据上实测**（本地全栈灌入线上生产数据）：
>
> | 指标 | 清洗前 | 清洗后 |
> |---|---|---|
> | 正文含 H1 的文章 | 306 | **0** |
> | 站内 nofollow | 81 | **0** |
> | 外链 nofollow（应保留） | 500 | **500** |
> | 内部标记残留 | — | **0** |
>
> 幂等性已验证（重复执行结果不变）。
>
> **为什么需要两步法**：站内容器写入的站内链接存在**两种 HTML 属性顺序**
> （`rel` 在 `href` 前 51 处 / 在后 30 处），用正则逐个匹配属性顺序极其脆弱。
> 脚本改为「先把所有 rel 取值归一为内部标记 → 对站内链接整体去掉 rel →
> 剩下的都是外链，统一换成 `rel="noopener nofollow"`」，不依赖属性顺序。
>
> ⚠️ 复核时**不要只信 SQL 里的统计查询** —— MySQL 的 `REGEXP` 对属性顺序敏感，
> 数字会偏小。请用 `python3 scripts/seo-nofollow-audit.py`（HTML 解析器口径）复核。

### 4.4 🟡 内容补齐（运营）

内容运营由我方代运营，不随仓库交付给站主。以下三项按优先级执行：

1. **给 201 篇无标签文章补 2-4 个业务标签** —— 成本最低、收益最直接，直接决定刚建立的文章内链网络推荐质量
2. **35 个项目页补 `tagline` / `name` 关键词** —— 线上实测 35 个项目里 34 个 `name` 不足 12 汉字、34 个 `tagline` 为空或过短，补齐后 title 才能稳定达到 28-38 汉字
3. **新建 `/shenzhen` 落地页** —— 承载 8 个含「深圳」的目标词

### 4.5 🟡 百度主动推送

```bash
node scripts/baidu-push.mjs <你的token>
```

### 4.6 🔵 需要你单独决定的事项

| 事项 | 说明 |
|---|---|
| 历史凭据轮换 | 根目录的 `.env` 已取消跟踪并加入忽略规则，历史提交仍保留旧内容。请核对并轮换其中仍在使用的凭据。 |
| WebP 转换 | 全站 0 张 WebP。纯 Go WebP 编码需给后端加依赖，与「少改后端」冲突，本轮未做 |
| 案例 slug UUID 化 | 案例 URL 是 UUID（如 `/case/b5448b6c-f960-11f1-...`），对 SEO 极不友好。改为可读串需改 `UpdateCaseRequest` + 批量改库 + 旧 URL 301 映射表，风险与收益需单独评估 |
| `/hk/` `/us/` 地域目录 | 审计建议的地域目录体系，本轮未做 |
| 分类页用 INNER JOIN | 后端 `FindPublicSummaries` 是 `INNER JOIN project_category_memberships`，后台清空某分类的项目关联后，该分类页会立刻 404 并从 sitemap 消失。若希望空分类仍可收录，需改后端为 LEFT JOIN（属后端改动，本轮未做） |

---

## 六、如何复现本轮的验证

本轮所有结论都可以在本地重新跑一遍（不依赖生产环境）：

```bash
# 1. 在独立的本地开发目录准备 .env 并启动数据库，保留已有配置
cd immigration && (test -f .env || cp .env.example .env) &&
  docker compose -f docker-compose.yml up -d --wait mysql

# 2. 编译并起后端（Go 用容器跑，避免本机没装 Go）
cd backend
docker run --rm -v "$(pwd)":/app -w /app -e GOPROXY=https://goproxy.cn,direct \
  golang:1.25 sh -c "go build -o /tmp/srv ./cmd/server && cp /tmp/srv /app/bin-server"
docker run -d --name immigration-api --network immigration_mygo-net -p 8099:8080 \
  -v "$(pwd)":/app -w /app \
  -e DB_HOST=mysql -e DB_PORT=3306 -e DB_USER=immigration \
  -e DB_PASSWORD=immigration123 -e DB_NAME=immigration \
  golang:1.25 /app/bin-server

# 3. 把线上生产数据灌进本地库
cd ..
node scripts/seed-local-from-prod.mjs      # 拉取 + 基线统计
python3 scripts/seed-local-from-prod.py    # 文章入库
python3 scripts/seed-local-projects.py     # 项目 + 分类关联
python3 scripts/seed-local-categories.py   # 分类

# 4. 建前端产物并起 SSR
cd frontend && NUXT_IGNORE_LOCK=1 npm run build
BACKEND_URL=http://127.0.0.1:8099 PORT=3111 node .output/server/index.mjs &

# 5. 跑验证
node scripts/seo-audit.mjs --url http://127.0.0.1:3111 --samples 12
node scripts/seo-linkcheck.mjs --url http://127.0.0.1:3111 --samples 20
python3 scripts/seo-nofollow-audit.py
```

> 灌库脚本会**清空本地 `pages` 表**（含 `navigations` 引用），仅用于本地验证，
> 不要指向生产库执行。

---

## 五、本轮明确未做

按计划约束，以下均未执行：

- ❌ git 提交 / 推送 / 开 PR（全部改动留在工作区待你审阅）
- ❌ 生产环境部署、数据库迁移执行、百度推送 token 申请
- ❌ 后端新增 SEO 字段与 DB 迁移（`meta_title` / `og_image` / `published_at`）
- ❌ WebP 编码依赖
- ❌ 案例 slug 从 UUID 改为可读串与 301 映射
- ❌ `/hk/` `/us/` 地域目录体系

---

## 六、本轮发现但未修的隐藏问题（供后续参考）

1. **数据库里 853 篇文章与项目 0 关联** —— `pages.projects` 全空，说明后台的「文章关联项目」功能从未被使用过。本轮用前端关键词匹配做了兜底，但后台功能本身应纳入运营流程。
2. **853 篇文章里 201 篇没有标签（23.6%）** —— 后端「相关文章」推荐的三段式逻辑是「同项目 → 同标签 → 最新兜底」。项目关联全空，这 201 篇无标签文章只能吃到第三段兜底，推荐出的「相关文章」与主题无关。这会直接削弱本轮刚建立的文章间内链网络。补标签成本很低（后台文章编辑页已有标签输入框），建议尽快处理。
3. **`organization_name` 尾部有多余空格** —— 线上值是 `'深圳福瑞特出入境信息咨询有限公司 '`，会污染结构化数据的 `Organization.name`。已在 `scripts/sql/seo-site-config-fix.sql` 里修正。
4. **历史提交中的凭据**。见 4.6。
5. **sitemap 的 `lastmod` 去重值 891 / 总数 1009** —— 说明有 118 个 URL 的 lastmod 相同或缺失，内容更新节奏偏慢。

### 附：数量口径说明

| 口径 | 数值 | 来源 |
|---|---|---|
| 外部审计报告 | 843 篇 | 首审 PDF 快照 |
| 本轮实测 | **853 篇**（838 news + 15 default） | 2026-12-16 直连线上 `/api/v1/pages` |

差异来自两次快照的时间差与统计范围（是否含 default 类型页）。本文档内统一采用实测值 853。
