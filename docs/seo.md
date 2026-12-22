# 官网 SEO 维护与验收

日常发布按[部署指南](../DEPLOY.md)操作。**发布前端和 Nginx 均无需执行 SEO 清洗 SQL。** 旧版数据修复的适用范围见文末。

## 编辑和保存内容

在后台[网站设置](../frontend/pages/admin/settings.vue)的「SEO 设置」中维护站点默认值。编辑 SEO、分享图和机构结构化数据需 `seo:read`、`seo:write`。站名与首页 H1 属于基础资料，首选域名单独授权，分别使用 `settings` 和 `canonical` 的读写权限。保存时表单只提交修订号和改过的字段，服务端[按权限合并](api-contracts.md#保存项目和网站配置)。服务地域、经营年限和服务承诺由业务负责人核实后再发布。

| 位置 | 字段 | 发布前核对 |
|---|---|---|
| 首页搜索标题 | `seo_title`、`site_name` | 支持 `{site_name}`，检查品牌名是否重复。标题留空时回落到站点名 |
| 首页首屏 | `hero_title` | 作为首页 H1。留空时依次尝试 SEO 标题中的业务描述和站点名 |
| 页面摘要 | `seo_description` | 优先使用页面自身描述，缺失时取站点默认值。两者都为空时不输出描述 |
| 分享图 | `og_image` | 页面图片优先。检查实际图片可访问、裁剪和替代文本，单看宽高声明无法验证图片 |
| 首选域名 | `canonical_base` | 填写 HTTP 或 HTTPS 根地址，留空使用部署域名。规范链接、XML 和 robots.txt 动态共用。巡检与推送的目标站点须同时核对，域名不一致会阻止提交 |
| 项目类目 | `intro`、`guide_questions` | 在类目编辑页维护。核对已发布的关联项目及问答展示 |

文章和案例由模板提供页面主标题。[正文编辑器](../frontend/components/RichEditor.vue)提供 H2 和 H3，粘贴的 H1 自动转成 H2，应用源码时会阻止增加 H1 数量。历史正文中的 H1 保留并提示，保存时需要确认。源码修改先应用或取消，再保存表单。此限制仅在编辑器生效，不会批量修改历史内容。

[站内链接](../frontend/utils/internal-link.ts)包括相对地址、锚点、官网主域名和 www 地址。编辑器不再为内链默认添加 `nofollow`，作者明确填写的属性会保留。保存后核对页面主标题数量、链接目标和 `rel`。标题与描述的长度提示供编辑参考，验收时以准确描述该页内容为准。参见 Google 的[标题建议](https://developers.google.com/search/docs/appearance/title-link)和[摘要说明](https://developers.google.com/search/docs/appearance/snippet)。

上传后保留原件，按用途生成一套 WebP。插入正文图片时描述图片传达的信息，纯装饰图勾选装饰选项，保留 `alt=""`。编辑按原图核实历史说明。旧图先做[图片回填预演](media-variants.md#历史图片补生成)。更换首图后按[首屏性能记录](first-screen.md)复测，检查手机和桌面是否各自只下载一份适配的首图。

发布后在桌面和手机检查项目头图、轮播、文章及案例。对比 SSR 中的 `width`、`height`、`alt` 与实际图片，查看浏览器选择的 `currentSrc` 和请求大小。禁用缓存后阻止一个 WebP 请求，确认仅回退原图、无重复请求循环，检查图片加载前后布局和 CLS。

## 使用文案助手

[现行设计](plans/seo-copy-assistant.md)说明各入口、审核与保存边界。遇到待核稿时，根据原句、原因和缺少的资料处理未决问题。

**文章与新闻**

1. 在页面管理中新建文章，填写主题，可补充目标读者、要求、脱敏资料及最多 12 个已发布项目。打开现有稿件时选择「优化全文」。先检查外发材料、结构是否完整及预计调用上限。不要提交身份证件、联系方式、账号密钥或真实客户资料。
2. 启动后自动策划、检索已审核的政策资料、创作或优化、按原句审核。必要时自动修订和复审一次。单批正文初始预算为 4 至 6 次，提前停止时可能更少。长文最多 24 批，初始预算上限为 `2 + 4 × 批数`。遇分钟上限等待下一窗口，达到日额度则停止。取消不能撤回已发请求。
3. 查看候选稿与原文差异、覆盖统计和证据。遇到过期、冲突、对象或关键事实不明确时，先补全资料或请政策管理员核实。遗漏或超限不能采用整稿。没有实质性政策结论的文章仍须完成全文审核。模型结果不保证收录、排名或事实绝对准确。
4. 采用会更新当前编辑表单，可在继续改动前撤销。SEO 调用失败时可单独重试，或只采用已通过的正文。页面的采用凭证最长有效 15 分钟，且不能超过任务期限。校对较久且表单未改时，保存前会用原任务复验，成功后更新凭证，无需再调用模型。复验失败会保留表单并停止保存。先保留手头修改，再核对权限、最新原稿或政策依据。手工改动后可重新审核，或明确放弃证明并按手工稿保存。关闭未保存的已采用稿会提示确认。保存已发布页面会更新官网。
5. 只需标题和描述时选择「仅优化 SEO」。类目只提供此入口，可选附带关联项目预览。每个任务预算为一次模型调用，按校验结果单项或一起采用。此操作不授予正文审核证明。

**技能与政策资料**

六项技能各有独立生效版本和团队草稿。编辑规则后，完成当前技能的全部必测，确认并填写原因后发布。也可选择「临时材料」，用自定义内容对比生效版与草稿，结果不计入必测。共用规范变动会影响各阶段，切换模型或依赖版本后需重新试跑。回滚通过版本历史执行，不改已保存的文章。

在政策知识库维护地区、计划、事项、适用对象、事件和办理日期。定时监测默认关闭。具备政策维护、发布和 AI 管理三项权限的账号可在「系统设置 → AI 政策监测」核准官方 HTTPS 地址和栏目，调整开关与预算，点击「保存监测设置」。再到「AI 政策知识库 → 监测来源」登记并启用来源。同时开启定时监测和[自动维护](plans/policy-knowledge.md)后，原文未变可更新核验记录，变化或新公告经提取和独立核对后可发布政策版本。已发布文章仍需编辑确认并保存。

需要更新资料时，可从检查成功的受控来源记录或脱敏文本提取建议草稿，每次提取消耗一次模型调用。对照官方原文、短引位置、条件、例外、生效区间和复核日后提交审核。发布、退回和撤回需要单独权限。

**工作台**

站内检查按账号的可读范围列出内容。检查首页需 `settings:read`，从检查结果定位到网站设置还需 `seo:read` 和 `seo:write`。只有网站 SEO 权限时可直接进入「系统设置 → 网站设置」维护 SEO。

勾选最多 20 条预览 SEO 材料，或仅选择可编辑的文章和新闻预览全文优化。在「待复查文章」按需筛选需修订、依据待核或尚未建立引用的存量文章。可从政策版本的影响清单定位文章。任务按预算依次执行，返回编辑器后再采用并保存。任务空闲 30 分钟、最长 2 小时后失效。刷新页面或重启服务可能失去未保存内容。

仅 SEO 待核时，可核对标题和描述再单独确认。若原文或政策变化，重新读取待复查文章。工作台建议交接后失去 AI 权限时须撤去建议，保留手改，有编辑权限才可手工保存。

在「搜索表现」导入有权使用的 CSV，按页面和搜索词查看选题与同平台等长窗口对比。排除采用当日。咨询量需独立授权并提供相应日期的记录。缺少记录时不推算转化。CSV、搜索词和指标只在当前浏览器处理，变化不能单独归因于改稿。

参见[API 和权限](api-contracts.md#后台文案助手)和[后续优化方向](plans/seo-copy-assistant.md#后续优化方向)。

## 页面和收录范围

- [useSeo](../frontend/composables/useSeo.ts) 生成标题、描述、分享标签和 canonical。首页、项目、类目、普通页和新闻与工作台共用[文案组合及回退规则](../frontend/utils/seo-display.ts)。文章预览在加载原稿后更新文案，仍为 `noindex, nofollow`。默认使用当前路径，去掉非根路径末尾的斜杠，页面可以显式指定规范路径。检查服务端返回的 HTML，尤其注意带查询参数的地址。
- [结构化数据](../frontend/utils/jsonld.ts) 需要与可见内容一致。文章核对 `BlogPosting`、`WebPage` 和面包屑，机构数据核对 `organization_name`。搜索平台的收录、排名、点击和流量需另行查看平台数据。
- [站点地图数据源](../frontend/server/routes/sitemap-urls.ts) 合并七个静态入口、`/api/v1/sitemap-resources` 中的公开项目、内容页和案例，以及 `/api/v1/project-categories` 中的类目。逐个核对类目详情，汇总尚未更新而详情已空时一并排除。日期优先取 `updated_at`，缺失时用 `created_at`。首次切换时先确认新版后端资源接口可用，再发布前端。
- [Nuxt 配置](../frontend/nuxt.config.ts) 读取 `/sitemap-urls` 的 JSON，最终 `/sitemap.xml` 不应列出数据接口、后台、预览或重定向地址。资源接口仍可返回旧记录 `slug=about`。[旧页](../frontend/utils/seo-indexing.ts) `/pages/about` 跳转至 `/about`，两张地图只列一次静态 `/about`，不继承旧内容页时间。嵌套路径如 `/pages/nested/about` 仍按独立内容页处理。
- 已发布的空类目可访问详情，使用 `noindex, follow`，不进入公开列表或 sitemap。下架项目要检查详情 404、关联页面和 sitemap 同步消失，重发后重新出现。详见[类目与导航](project-region-navigation.md)。
- 在页面管理中发布或下架只提交目标状态和列表底稿版本。遇到版本冲突时，核对最新稿件后再决定是否发布。编辑中若收到冲突或页面已删除的提示，表单仍会保留。请先复制未保存的修改，重新打开最新稿再合并。
- 网站设置五组字段共用一个修订号。保存遇到冲突时，点击「核对最新设置」，逐项选择双方都改过的字段，点击「合并到表单」后再保存。政策监测独立保存，遇到冲突时先复制要保留的修改，再点击「重新加载监测配置」。
- 分类请求失败时数据源可能省略整个分类集合。即使 XML 与数据源相符，也要按当次公开内容核对各类数量和代表性页面。检查 [robots.txt](../frontend/server/routes/robots.txt.ts) 的站点地图地址和页面 robots 指令。按[站点地图指南](https://developers.google.com/search/docs/crawling-indexing/sitemaps/build-sitemap)核实规范 URL 和有效更新时间，不按历史总数验收。

## 本地回归

在仓库根目录执行。第一条会构建前端并启动临时 Nitro 与模拟后端，不导入线上数据。第二条需要 Docker 和 OpenSSL，使用临时证书与模拟上游。

```bash
node scripts/check.mjs --build
node scripts/test-nginx.mjs
```

- [SSR 检查](../scripts/test-ssr.mjs) 核对文章首屏、项目上下架、JSON 数据源与 XML 成品。全宽和落地模板不查推荐候选。默认模板按 slug 去重，优先展示人工关联，未满四项时从已发布项目中按原评分规则补位。源接口可用和最终 XML 正确需分别验证。
- 本机有 Chrome 时加上 `--browser` 运行 `node scripts/check.mjs --build --browser`，覆盖[项目资讯分页](../scripts/test-project-compare.mjs)和[编辑器保存内容](../scripts/test-rich-editor.mjs)。
- [Nginx 检查](../scripts/test-nginx.mjs) 验证代理响应头。直连前端时由 [Nitro](../frontend/server/middleware/security-headers.ts) 提供保护。经 [Nginx](../nginx/nginx.conf) 时，由入口统一输出同名安全头。上传路径还要保留图片缓存头。
- [监测回归](../scripts/test-check-seo.py)、[启动器参数检查](../scripts/test-run-baidu.py)和[推送回归](../scripts/test-baidu-push.mjs)可单独运行，无需构建、登录或连接业务服务。CI 只运行离线用例。

```bash
python3 -B scripts/test-check-seo.py
python3 -B scripts/test-run-baidu.py
node --test scripts/test-baidu-push.mjs
```

## 发布后验收

前端镜像包含站点地图规则，Nginx 镜像包含代理配置。两处都改动时需分别发布对应镜像，重载旧入口容器无法更新镜像内的文件。

### 站点地图监测

在仓库根目录运行[验收脚本](../scripts/check-seo.py)。使用 Python 3.9 以上版本的标准库，Windows 可将 `python3` 换成 `python -X utf8`，避免重定向日志时中文乱码。以下命令只发起公开 GET 请求，不写文件。

```bash
python3 scripts/check-seo.py https://www.northstarvisa.com
```

脚本检查首页六种安全头，再将七个静态入口、两个公开接口中的项目、内容页、案例及类目，逐条对照 `/sitemap-urls` 和 `/sitemap.xml`。预期内容页排除重定向 `/pages/about`，任何一张地图仍列出它都会报警。动态时间按 UTC 比较，JSON 保留小数秒，XML 比到整秒。发布范围以公开接口为准，不读取后台草稿和业务库。

定期巡检时给同一站点保留一份本地基线。下例在首页之外，再按每类的返回顺序检查前 3 个页面。

```bash
python3 scripts/check-seo.py https://www.northstarvisa.com --baseline .seo/sitemap.json --drop-percent 20 --sample 3
```

- `--baseline` 首次通过时建档，以后与上一次通过时各类数量比较。任一类下降达到 `--drop-percent`（默认 20%）、接口失败、重复、漏项、多出、时间不符或抽查未直接返回 200，均以非零码退出并保留旧基线。确认是计划内批量下架后，可指定新文件重新建档。
- `--sample` 默认每类 1 页。`0` 只查首页和四个数据源，`all` 逐页请求全部公开地址，宜在低峰期使用。抽查范围不影响全量地址比对。
- 首页和每个抽样页面都核对唯一 canonical、robots 及 X-Robots-Tag。抽到文章、案例或项目详情时，脚本同时检查首屏 H1、文章或案例正文（含媒体）或项目概览，以及 robots 中是否出现 `noindex`。主请求故障应返回 5xx。若只收到空壳或错误页，即便状态为 200 也不推进基线。若改动正文容器或项目概览标记，同步更新[巡检规则](../scripts/check-seo.py)和[测试](../scripts/test-check-seo.py)。
- 另按发布清单检查变更页面的首屏标题、canonical、robots、结构化数据和下架地址的 404。若发布期间内容仍在变化，待更新完成后重查。保留失败路径与镜像版本，按[部署指南](../DEPLOY.md)排障或回滚。

### 百度增量推送

先通过站点地图监测，再用 Node.js 预演。[推送脚本](../scripts/baidu-push.mjs)核对本站 Nuxt XML 与 JSON 中的地址，统一中文路径编码和尾斜杠，去重后跳过成功版本。即使两张地图都误列 `/pages/about`，本次推送也会停止，旧回执仍可读取。切换地图规则时先暂停真实推送，同步升级前端、巡检和推送脚本，待巡检与预演通过后再恢复。预演与真实提交都逐页复查所选地址的直接 200、唯一 canonical 与禁止收录指令。任一失败停止整批。预演不需要令牌，不联系百度，也不写入状态。

```bash
node scripts/baidu-push.mjs --dry-run --limit 10
node scripts/baidu-push.mjs --dry-run --url /projects
```

**首次运行没有历史回执，所有当前地址都视为待提交。** 核对目标站点、预演列表及平台当日剩余配额后，在可信环境注入 `BAIDU_TOKEN`。下例会通过官方 HTTP 明文发送令牌和最多 10 个地址。兼容旧的位置参数令牌，避免在命令行或日志中暴露令牌。

```bash
node scripts/baidu-push.mjs --api http://data.zz.baidu.com/urls --limit 10 --batch-size 5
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

**传输风险**　[百度官方公告](https://ziyuan.baidu.com/college/articleinfo?id=3019)提供 `http://data.zz.baidu.com/urls`。本次无令牌检查中，该地址返回缺少令牌，HTTPS 返回证书主机名不匹配。定时器和首页验证显式指定官方 HTTP。**令牌、地址和回执均以明文传输，存在泄露和篡改风险。** 手工 CLI 未指定端点时仍使用 HTTPS，证书错误不会自动降级。仅预演不会请求百度。

1. 暂停调度并检查有无在途推送，备份 `state/baidu.json`，核对 `site`、`target`、`sent`、`quota`、文件属主与权限。同一站点的官方 HTTP 历史回执可沿用。预演和提交均拒绝其他站点、HTTPS 或模拟接口的回执。不要删除记录或只改端点后复用。
2. 在生产目录执行 `./run-baidu --dry-run`。核对待提交范围，若回执不匹配，先在独立副本逐条核实历史成功版本和当日剩余配额，再为实际端点建立去重基线。核对不清时保留巡检，暂停真实提交。
3. 真实提交后仅按平台回执核对成功项和配额。预演和接口可达性不能证明已提交或已收录。未来切换 HTTPS 前，在执行环境复测域名及证书链，不关闭证书校验。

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
| [历史站点文案](../scripts/sql/seo-site-config-fix.sql) | 完成 `000049` 迁移、`migrate --check`、备份及停写后，在同一连接将 `@operator_id` 设为实际后台操作人编号。脚本仅在内容有改动时于同一事务写入 `site_settings`、修订号及审计记录，遇错立即停止并回滚。描述不含“深圳”时，即使已有自定义内容也会整段覆盖。请逐项审核业务承诺和现有文案 |

需要还原时先在隔离实例恢复备份，按主键和字段比对，排除之后的新修改。仅回填确认受影响的字段，禁止用旧备份覆盖整个业务库。
