# 官网 SEO 维护与验收

日常发布按[部署指南](../DEPLOY.md)操作。**发布前端和 Nginx 均无需执行 SEO 清洗 SQL。** 旧版数据修复的适用范围见文末。

## 编辑和保存内容

在后台[网站设置](../frontend/pages/admin/settings.vue)的「SEO 设置」中维护站点默认值。保存前核对其他配置，接口会[整份替换网站配置](api-contracts.md#保存项目和网站配置)。服务地域、经营年限和服务承诺由业务负责人核实后再发布。

| 位置 | 字段 | 发布前核对 |
|---|---|---|
| 首页搜索标题 | `seo_title`、`site_name` | 支持 `{site_name}`，检查品牌名是否重复。标题留空时回落到站点名 |
| 首页首屏 | `hero_title` | 作为首页 H1。留空时依次尝试 SEO 标题中的业务描述和站点名 |
| 页面摘要 | `seo_description` | 优先使用页面自身描述，缺失时取站点默认值。两者都为空时不输出描述 |
| 分享图 | `og_image` | 页面图片优先。检查实际图片可访问、裁剪和替代文本，单看宽高声明无法验证图片 |
| 首选域名 | `canonical_base` | 留空时用前端配置的站点域名。修改域名时一并检查 sitemap 和 robots.txt |
| 项目类目 | `intro`、`guide_questions` | 在类目编辑页维护。核对已发布的关联项目及问答展示 |

文章和案例由模板提供页面主标题。[正文编辑器](../frontend/components/RichEditor.vue)提供 H2 和 H3，粘贴的 H1 自动转成 H2，应用源码时会阻止增加 H1 数量。历史正文中的 H1 保留并提示，保存时需要确认。源码修改先应用或取消，再保存表单。此限制仅在编辑器生效，不会批量修改历史内容。

[站内链接](../frontend/utils/internal-link.ts)包括相对地址、锚点、官网主域名和 www 地址。编辑器不再为内链默认添加 `nofollow`，作者明确填写的属性会保留。保存后核对页面主标题数量、链接目标和 `rel`。标题与描述的长度提示供编辑参考，验收时以准确描述该页内容为准。参见 Google 的[标题建议](https://developers.google.com/search/docs/appearance/title-link)和[摘要说明](https://developers.google.com/search/docs/appearance/snippet)。

上传后保留原件，按用途生成一套 WebP。插入正文图片时描述图片传达的信息，纯装饰图勾选装饰选项，保留 `alt=""`。编辑按原图核实历史说明。旧图先做[图片回填预演](media-variants.md#历史图片补生成)。站点地图监测、百度增量推送和首屏性能见[后续待办](todo.md)。

发布后在桌面和手机检查项目头图、轮播、文章及案例。对比 SSR 中的 `width`、`height`、`alt` 与实际图片，查看浏览器选择的 `currentSrc` 和请求大小。禁用缓存后阻止一个 WebP 请求，确认仅回退原图、无重复请求循环，检查图片加载前后布局和 CLS。

## 页面和收录范围

- [useSeo](../frontend/composables/useSeo.ts) 生成标题、描述、分享标签和 canonical。默认使用当前路径，去掉非根路径末尾的斜杠，页面可以显式指定规范路径。检查服务端返回的 HTML，尤其注意带查询参数的地址。
- [结构化数据](../frontend/utils/jsonld.ts) 需要与可见内容一致。文章核对 `BlogPosting`、`WebPage` 和面包屑，机构数据核对 `organization_name`。搜索平台的收录、排名、点击和流量需另行查看平台数据。
- [站点地图数据源](../frontend/server/routes/sitemap-urls.ts) 合并七个静态入口、`/api/v1/sitemap-resources` 中的公开项目、内容页和案例，以及 `/api/v1/project-categories` 中的类目。日期优先取 `updated_at`，缺失时用 `created_at`。首次切换时先确认新版后端资源接口可用，再发布前端。
- [Nuxt 配置](../frontend/nuxt.config.ts) 读取 `/sitemap-urls` 的 JSON，最终 `/sitemap.xml` 不应列出数据接口、后台或预览地址。
- 已发布的空类目可访问详情，使用 `noindex, follow`，不进入公开列表或 sitemap。下架项目要检查详情 404、关联页面和 sitemap 同步消失，重发后重新出现。详见[类目与导航](project-region-navigation.md)。
- 分类请求失败时数据源可能省略整个分类集合。即使 XML 与数据源相符，也要按当次公开内容核对各类数量和代表性页面。检查 [robots.txt](../frontend/public/robots.txt) 的站点地图地址和页面 robots 指令。按[站点地图指南](https://developers.google.com/search/docs/crawling-indexing/sitemaps/build-sitemap)核实规范 URL 和有效更新时间，不按历史总数验收。

## 本地回归

在仓库根目录执行。第一条会构建前端并启动临时 Nitro 与模拟后端，不导入线上数据。第二条需要 Docker 和 OpenSSL，使用临时证书与模拟上游。

```bash
node scripts/check.mjs --build
node scripts/test-nginx.mjs
```

- [SSR 检查](../scripts/test-ssr.mjs) 核对文章首屏、项目上下架、JSON 数据源与 XML 成品。源接口可用和最终 XML 正确需分别验证。
- 本机有 Chrome 时加上 `--browser` 运行 `node scripts/check.mjs --build --browser`，覆盖[项目资讯分页](../scripts/test-project-compare.mjs)和[编辑器保存内容](../scripts/test-rich-editor.mjs)。
- [Nginx 检查](../scripts/test-nginx.mjs) 验证代理响应头。直连前端时由 [Nitro](../frontend/server/middleware/security-headers.ts) 提供保护。经 [Nginx](../nginx/nginx.conf) 时，由入口统一输出同名安全头。上传路径还要保留图片缓存头。

## 发布后验收

前端镜像包含站点地图规则，Nginx 镜像包含代理配置。两处都改动时需分别发布对应镜像，重载旧入口容器无法更新镜像内的文件。

从有仓库脚本和 Python 3 的电脑执行下列只读检查。它只读取公开首页、站点地图和 JSON 数据源，无需登录服务器或连接数据库。

```bash
python3 scripts/check-seo.py https://www.northstarvisa.com
```

1. 确认首页 HTTPS 响应中每种安全头只有一份。若出现重复，检查 Nginx 的上游响应头过滤和各层配置继承。
2. 以发布清单为准，抽查首页、文章、项目、类目、案例和下架地址的 HTTP 状态、首屏标题、canonical、robots 和结构化数据。核对新增及撤下的 URL，记录检查时间和样本。
3. 若发布期间内容仍在变化，待更新完成后重查差异。保留失败路径与对应镜像版本，按[部署指南](../DEPLOY.md)排障或回滚。

### 按需提交百度

先核对目标站点、URL、授权和剩余配额。确认需要提交时，在可信环境注入 `BAIDU_TOKEN`，以下命令会实际发送首页地址。脚本将令牌作为命令行参数传递，勿在共享主机或开启命令跟踪的任务中运行。

```bash
node scripts/baidu-push.mjs "${BAIDU_TOKEN:?}" --url https://www.northstarvisa.com/
```

省略 `--url` 时，[推送脚本](../scripts/baidu-push.mjs) 从 sitemap 开头取最多 `--limit` 条，默认 2000 条。重复运行会再次提交相同地址。核对实际成功数和剩余配额，收录情况需在平台另查。

## 历史数据修复

以下脚本只用于已确认的旧数据问题。优先在后台按条修订。批量变更前核实目标库和数据卷，暂停写入，按[备份与回滚](../DEPLOY.md#备份与回滚)完成备份和隔离恢复演练。逐行审核预演差异后再确定写入范围。

| 工具 | 影响和限制 |
|---|---|
| [正文清洗](../scripts/sql/seo-content-cleanup.sql) | 批量改写文章和案例，包括未发布记录。H1 改为 H2，H4 至 H6 改为 H3，还会改链接属性。无显式事务。比对正文、链接目标及完整 `rel` 值，[辅助检查](../scripts/seo-content-verify.py)的计数无法证明每个外链都保留 |
| [类目引导与 FAQ](../scripts/sql/seo-category-guide-import.sql) | 先确认迁移 `000032` 已完成。脚本会补八个指定类目的空简介，并为两个指定类目填入旧 FAQ。只写 SQL `NULL` 的问答字段，保留主动清空的 `[]` |
| [历史站点文案](../scripts/sql/seo-site-config-fix.sql) | 可能新建站点配置。描述不含“深圳”时，即使已有自定义内容也会整段覆盖。请逐项审核业务承诺和现有文案 |

需要还原时先在隔离实例恢复备份，按主键和字段比对，排除之后的新修改。仅回填确认受影响的字段，禁止用旧备份覆盖整个业务库。

历史资料见 [2026-12-16 原始基线](archive/seo/2026-12-16-audit-before.md)和[交付摘要与勘误](archive/seo/2026-12-16-optimization-report.md)。
