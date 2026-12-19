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

上传后保留原件，按用途生成一套 WebP。插入正文图片时描述图片传达的信息，纯装饰图勾选装饰选项，保留 `alt=""`。编辑按原图核实历史说明。旧图先做[图片回填预演](media-variants.md#历史图片补生成)。更换首图后按[首屏性能记录](first-screen.md)复测，检查手机和桌面是否各自只下载一份适配的首图。

发布后在桌面和手机检查项目头图、轮播、文章及案例。对比 SSR 中的 `width`、`height`、`alt` 与实际图片，查看浏览器选择的 `currentSrc` 和请求大小。禁用缓存后阻止一个 WebP 请求，确认仅回退原图、无重复请求循环，检查图片加载前后布局和 CLS。

## 使用文案助手

1. 先由管理员按[部署要求](../DEPLOY.md#文案助手的部署与恢复)测试并启用模型。在「页面管理」或「项目类目」新建或编辑记录。使用者须同时具备对应写权限和 `ai:seo`。
2. 核对「查看发送内容」。默认从当前正文或类目简介挑选最多 1,200 字符的脱敏摘录，可关闭。源码未应用时不带正文。自动识别可能遗漏个人资料，不要发送客户个案、证件或密钥。只有点击生成或换一版才通过 Sub2API 调用模型。请求期间主按钮显示「生成中…」，可单独点击「取消生成」。取消后保留原稿，已发出的调用仍可能计费。
3. 先看「本页主要回答」和原文依据。核实人群、日期、金额、例外及办理阶段。可只采用标题、只采用描述或全部采用，使用撤销恢复本次编辑。遇到冲突时先核实原文。生成结果不能证明政策有效或保证收录排名。
4. 采用只会填入表单，仍要点击原保存按钮。已发布页面保存后会更新线上文案。已重定向的 `/pages/about` 记录不使用助手。模型停用、无权限或网关异常时可继续手填。

**运营调整规则**　在「系统设置 → AI 技能管理」编辑一份共享草稿。单项技能须通过本场景内置样例，共用规范须通过三类样例。临时材料只供排查，未进入版本库。比较规则文字不计费，对比一份样例的两版结果最多调用两次。三类完整对比共六次，超过每分钟限额后可手动继续。发布人确认差异、填写原因后生效。若改动导致误判，可在版本历史回滚，不会修改已保存的网页文案。参见[详细样例](plans/seo-copy-skills.md#新闻技能样例)。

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
- [监测回归](../scripts/test-check-seo.py)和[推送回归](../scripts/test-baidu-push.mjs)可单独运行，无需构建、登录或连接业务服务。CI 只运行离线用例。

```bash
python3 -B scripts/test-check-seo.py
node --test scripts/test-baidu-push.mjs
```

## 发布后验收

前端镜像包含站点地图规则，Nginx 镜像包含代理配置。两处都改动时需分别发布对应镜像，重载旧入口容器无法更新镜像内的文件。

### 站点地图监测

在仓库根目录运行[验收脚本](../scripts/check-seo.py)。使用 Python 3.9 以上版本的标准库，Windows 可将 `python3` 换成 `python -X utf8`，避免重定向日志时中文乱码。以下命令只发起公开 GET 请求，不写文件。

```bash
python3 scripts/check-seo.py https://www.northstarvisa.com
```

脚本检查首页六种安全头，再将七个静态入口、两个公开接口中的项目、内容页、案例及类目，逐条对照 `/sitemap-urls` 和 `/sitemap.xml`。动态时间按 UTC 比较，JSON 保留小数秒，XML 比到整秒。发布范围以公开接口为准，不读取后台草稿和业务库。

定期巡检时给同一站点保留一份本地基线。下例在首页之外，再按每类的返回顺序检查前 3 个页面。

```bash
python3 scripts/check-seo.py https://www.northstarvisa.com --baseline .seo/sitemap.json --drop-percent 20 --sample 3
```

- `--baseline` 首次通过时建档，以后与上一次通过时各类数量比较。任一类下降达到 `--drop-percent`（默认 20%）、接口失败、重复、漏项、多出、时间不符或抽查未直接返回 200，均以非零码退出并保留旧基线。确认是计划内批量下架后，可指定新文件重新建档。
- `--sample` 默认每类 1 页。`0` 只查首页和四个数据源，`all` 逐页请求全部公开地址，宜在低峰期使用。抽查范围不影响全量地址比对。
- 另按发布清单检查变更页面的首屏标题、canonical、robots、结构化数据和下架地址的 404。若发布期间内容仍在变化，待更新完成后重查。保留失败路径与镜像版本，按[部署指南](../DEPLOY.md)排障或回滚。

### 百度增量推送

先通过站点地图监测，再用 Node.js 预演。[推送脚本](../scripts/baidu-push.mjs)核对本站 Nuxt XML 与 JSON 中的地址，统一中文路径编码和尾斜杠，去重后跳过成功版本。预演不需要令牌，不联系百度，也不写入状态。

```bash
node scripts/baidu-push.mjs --dry-run --limit 10
node scripts/baidu-push.mjs --dry-run --url /projects
```

**首次运行没有历史回执，所有当前地址都视为待提交。** 核对目标站点、预演列表及平台当日剩余配额后，在可信环境注入 `BAIDU_TOKEN`。下例会实际提交最多 10 条。兼容旧的位置参数令牌，避免在命令行或日志中暴露令牌。

```bash
node scripts/baidu-push.mjs --limit 10 --batch-size 5
```

| 设置 | 行为 |
|---|---|
| `--site`、`--url` | 默认站点为 `https://www.northstarvisa.com`。单条可给本站绝对地址或以 `/` 开头的路径，须在当前站点地图内，同样跳过已成功的版本 |
| `--state` | 默认 `.seo/baidu.json`。每批按规范 URL 保存成功的 JSON `lastmod` 和当天剩余配额。静态入口没有内容时间，只在首次提交，忽略 XML 自动生成时间。每个站点使用独立、持久的文件，丢失记录可能重推 |
| `--limit`、`--batch-size` | 本次总量和单批数量默认各 2000，单批上限 2000。按[百度普通收录回执](https://ziyuan.baidu.com/college/courseinfo?id=267&page=2)的 `remain` 缩小后续批次，降至 0 当天停止，按北京时间跨日重算。首次请求前无法从本地获知平台实时配额 |
| `--retries` | 网络错误、HTTP 429 和 5xx 默认最多重试 2 次，可设 0 到 5。认证、业务错误或无法判定成功地址时非零退出。部分拒绝时仅保存能由成功数和拒绝清单确认的地址，核对后重跑。请求已送达但回执丢失时仍可能重复 |

脚本默认使用 HTTPS，证书异常时不会自动转用 HTTP。自定义 `--api` 联调使用测试令牌和独立状态，默认写 `.seo/baidu-mock.json`。提交成功后的收录情况需在平台另查。

### 生产定时巡检与推送

生产机统一在 `/root/workspace/immigration/seo/` 维护任务。目录中有 `check-seo.py`、`baidu-push.mjs`、`run-baidu`、`mygo-seo.service` 和 `mygo-seo.timer`。`state/sitemap.json` 保存监测基线，`state/baidu.json` 保存成功记录与剩余配额。更新脚本时保留 `state/`，回滚代码时避免把成功记录覆盖成旧版本。

生产机的 [mygo-seo.timer](../scripts/seo/mygo-seo.timer) 每天北京时间 **08:15** 启动[一次性服务](../scripts/seo/mygo-seo.service)，关机期间错过的任务会在开机后补跑。先核对全量地址、首页和每类前 3 页，任一类下降达到 20% 或其他检查失败时停止。通过后，[启动脚本](../scripts/seo/run-baidu)使用当前 `immigration-frontend` 的镜像启动独立容器，每次最多 10 条，每批最多 5 条。手动启动也可能消耗配额。

令牌取自[百度搜索资源平台](https://ziyuan.baidu.com/linksubmit/index)对应站点的「普通收录 → API 提交」。只在生产 `/root/workspace/immigration/.env` 中配置 `BAIDU_API_TOKEN`，更新后下次运行自动读取。未配置时仅预演。不要把令牌或完整调用地址写入仓库、命令行或日志。

**传输风险**　2026-12-19 从生产机验证时，`data.zz.baidu.com` 的 HTTPS 证书与域名不匹配。经确认，生产任务显式指定[百度公布的 HTTP 地址](https://ziyuan.baidu.com/college/articleinfo?id=3019) `http://data.zz.baidu.com/urls`，网络路径上的第三方可能读到令牌或篡改回执。HTTPS 可用后应切换、轮换令牌，并核对旧状态文件中的接口地址，避免重复推送。

在生产机可执行以下只读检查和预演。

```bash
cd /root/workspace/immigration/seo
systemctl list-timers --all mygo-seo.timer
journalctl -u mygo-seo.service -n 40 --no-pager
./run-baidu --dry-run
```

- `seo/` 和脚本由 root 管理，`run-baidu` 需可执行。只有 `state/` 归无登录权限的 `mygo-seo` 系统用户，目录权限 `700`，记录文件权限 `600`。巡检时 systemd 临时挂载脚本和状态目录到 `/run/mygo-seo/`，无需放宽 `/root` 权限。若遇遗留的 `state/baidu.json.lock`，先确认服务和 `mygo-seo-baidu` 容器都已退出。
- `/etc/systemd/system/` 下的两个同名文件是指向 `seo/` 的软链接。修改单元后执行 `systemctl daemon-reload`，改时间后再执行 `systemctl restart mygo-seo.timer`，用 `list-timers` 核对下次执行时间。迁入新主机时，先恢复账号、文件和权限，再从 `seo/` 执行 `systemctl link "$PWD/mygo-seo.service" "$PWD/mygo-seo.timer"` 和 `systemctl enable --now mygo-seo.timer`。
- 临时暂停用 `systemctl stop mygo-seo.timer`，恢复用 `systemctl start mygo-seo.timer`。只暂停百度提交时移除生产环境文件中的该令牌配置，巡检和预演继续运行。

## 历史数据修复

以下脚本只用于已确认的旧数据问题。优先在后台按条修订。批量变更前核实目标库和数据卷，暂停写入，按[备份与回滚](../DEPLOY.md#备份与回滚)完成备份和隔离恢复演练。逐行审核预演差异后再确定写入范围。

| 工具 | 影响和限制 |
|---|---|
| [正文清洗](../scripts/sql/seo-content-cleanup.sql) | 批量改写文章和案例，包括未发布记录。H1 改为 H2，H4 至 H6 改为 H3，还会改链接属性。无显式事务。比对正文、链接目标及完整 `rel` 值，[辅助检查](../scripts/seo-content-verify.py)的计数无法证明每个外链都保留 |
| [类目引导与 FAQ](../scripts/sql/seo-category-guide-import.sql) | 先确认迁移 `000032` 已完成。脚本会补八个指定类目的空简介，并为两个指定类目填入旧 FAQ。只写 SQL `NULL` 的问答字段，保留主动清空的 `[]` |
| [历史站点文案](../scripts/sql/seo-site-config-fix.sql) | 可能新建站点配置。描述不含“深圳”时，即使已有自定义内容也会整段覆盖。请逐项审核业务承诺和现有文案 |

需要还原时先在隔离实例恢复备份，按主键和字段比对，排除之后的新修改。仅回填确认受影响的字段，禁止用旧备份覆盖整个业务库。

历史资料见 [2026-12-16 原始基线](archive/seo/2026-12-16-audit-before.md)和[交付摘要与勘误](archive/seo/2026-12-16-optimization-report.md)。
