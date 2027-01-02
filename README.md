# 北极星移民（MyGo 移民）

本仓库包含投资移民服务官网和内容管理后台。访客可以按类目或地区浏览项目、比较方案、阅读案例与资讯、提交咨询。运营人员可以管理项目、导航、首页、内容、媒体、咨询线索以及角色权限。

官网与后台共用一个 Nuxt 4 应用。官网使用服务端渲染，后台在浏览器中渲染。Go 服务通过 Gin 提供 `/api/v1` 接口，通过 GORM 访问 MySQL，并从 `/uploads/` 提供本地上传文件。

官网只展示已发布且未删除的项目。项目下架后，公开详情返回 404，列表、导航、首页推荐、对比和站点地图同步排除该项目。为避免返回旧导航或正文，公开动态页面不再复用整页缓存。后台保留未发布项目和关联配置，详见[项目可见范围](docs/接口契约.md#项目可见范围)。

## 本地开发

以下 PowerShell 命令从仓库根目录开始。推荐只用 Docker 运行 MySQL，在宿主机分别运行 Go 和 Nuxt，这样无需构建私有仓库的应用镜像或配置 HTTPS 证书。

工作区使用 [Go 1.27.5](go.work)，Go 模块保持最低版本 1.25。前端使用 Node.js 24.15.0 和 npm，其他版本见 [engines](frontend/package.json)。使用容器数据库时需要已启动的 Docker 和 Compose v2。本地开发和数据库集成测试统一使用 MySQL 8.4。

### 1. 准备数据库

**已有本地数据时先检查卷。** 本地 Compose 现在使用 `mysql84_data`，不再挂载旧卷 `mysql_data`。若只有旧卷，先停写并备份，再将数据迁移到独立的 8.4 卷。直接启动空卷将初始化新库。确认账号、业务数据和模型密钥可用之前保留原卷。

Git 忽略根目录的 `.env`。本地开发保留已有文件，缺失时才从 [.env.example](.env.example) 复制。线上使用服务器部署目录自己的 `.env`，首次部署参考 [.env.production.example](.env.production.example)。从仍跟踪 `.env` 的旧版本更新前，先将该文件备份到仓库外，更新后检查并按需恢复。

```powershell
if (-not (Test-Path .env)) { Copy-Item .env.example .env }
docker compose up -d --wait mysql
docker compose ps mysql
```

[本地源码版 Compose](docker-compose.yml) 把 MySQL 的容器端口 `3306` 映射到宿主机 `3307`。首次初始化读取 `MYSQL_DATABASE`、`MYSQL_USER` 和 `MYSQL_PASSWORD`。Go 连接用的 `DB_NAME`、`DB_USER`、`DB_PASSWORD` 需分别与之对应。复用已有数据卷时，以库内已有账号和密码为准。本地模板和 Compose 默认均使用 `mysql:8.4`，已有 `.env` 中的 `MYSQL_IMAGE` 也应指向 8.4。

**线上部署**使用仓库的 [docker-compose.deploy.yml](docker-compose.deploy.yml)，在服务器保存为 `/root/workspace/immigration/docker-compose.yml`。生产 MySQL 8.4.13 固定使用外部卷 `immigration_mysql84_data`。切勿把仓库的源码版 `docker-compose.yml` 复制到线上，生产环境必须保留镜像摘要、外部卷声明和只读迁移检查。发布前按[部署指南](DEPLOY.md)核对实际挂载。

### 2. 终端一启动后端

```powershell
Set-Location backend
$env:DB_HOST = '127.0.0.1'
$env:DB_PORT = '3307'
go run ./cmd/server
```

上面的端口覆盖了示例文件中的 `3306`。自备数据库时改用其实际地址。Go 优先使用非空的进程环境变量，启动时先找当前目录的 `.env`，打不开才尝试 `../.env`，两个文件不会合并。常用配置见 [config.go](backend/internal/config/config.go)。

**默认启动会写入数据库。** [服务入口](backend/cmd/server/root.go) 按完整文件名执行 [backend/database/migrations](backend/database/migrations) 下尚未登记的 `*.up.sql`，逐个登记到 `migrations` 表。数据库结构仅由 SQL 迁移维护。初始数据包含[示例账号与内容](backend/database/migrations/000012_seed_data.up.sql)。也可单独执行 `go run ./cmd/server migrate`，再执行 `go run ./cmd/server migrate --check` 只读校验。已完成迁移的环境可设置 `MIGRATION_MODE=check` 跳过启动写库。登记、关键结构或配置快照不符时启动失败，排查步骤见[数据库测试](docs/数据库测试.md#索引和外键核对)。上传文件保存在 `backend/uploads/`。迁移和文件路径都依赖工作目录。

### 3. 终端二检查接口并启动前端

```powershell
Invoke-RestMethod 'http://localhost:8080/api/v1/health' | ConvertTo-Json
Set-Location frontend
npm ci
npm run dev
```

健康检查应返回 `{"code":200,"message":"ok","data":{"status":"ok"}}`。打开 [本地官网](http://localhost:3000/) 或 [本地后台登录页](http://localhost:3000/admin/login)。线上后台使用独立主机，入口及镜像、证书配置见[部署指南](DEPLOY.md)。

- [Nuxt 开发代理](frontend/nuxt.config.ts) 将 `/api` 和 `/uploads` 转到 `localhost:8080`。若改动 Go 的 `SERVER_PORT`，同步调整开发代理和[SSR 代理](frontend/server/middleware/api-proxy.ts)的 `BACKEND_URL`。跨域访问时，`CORS_ORIGIN` 填前端来源。
- 只需本地前端、容器后端时，可以在根目录执行 `docker compose -f docker-compose.yml -f docker-compose.local.yml up -d --build backend`，代替前两步的启动命令。该方式需要基础镜像拉取权限，后端端口绑定到 `127.0.0.1:8080`。
- 本地进程用 `Ctrl+C` 停止。只启动了 MySQL 时，在根目录执行 `docker compose stop mysql` 即可保留数据。

## 后台操作日志

在「系统设置 → [操作日志](frontend/pages/admin/operation-logs.vue)」查询最近三个月的登录与业务操作。可按时间、操作人、模块、操作、结果及对象或 IP 筛选。管理员默认可查看，其他账号按需授予 `operation_logs:read`。升级前查看[日志保留与回退](DEPLOY.md#后台操作日志)，接口和采集范围见[操作日志](docs/接口契约.md#操作日志)。

## 政策纠错与 SEO 优化

「内容管理 → SEO 工作台」支持站内检查、联网政策纠错、SEO 标题和描述优化，以及授权 CSV 的搜索效果对比。AI 操作可以单篇处理或批量选择，每批最多 20 篇。政策纠错可在报告中对比并保存选中的修改。保存已发布页面会更新官网。参见[操作说明](docs/官网搜索优化与验收.md#使用文案助手)和[权限与接口](docs/接口契约.md#后台文案助手)。

- **政策纠错**面向已保存的普通页面和新闻。模型按绑定技能核查全文、按需联网并自行复核。程序逐项校验原句、来源网址的检索记录、短引格式和写回安全，报告分开展示处理状态和核查结果。无法核实的内容保留原文。纠错渠道需支持带联网工具的 Responses。后端不再次请求引用网页，报告中的 AI 短引可通过链接核对。详见[纠错操作](docs/官网搜索优化与验收.md#已保存文章的政策纠错)和[部署探测](DEPLOY.md#ai-政策纠错)。
- **SEO 优化**在编辑器使用当前表单，在工作台使用已保存版本。模型阅读完整脱敏正文或类目简介，忽略营销干扰，保留适用条件和例外。类目可以附带已发布的关联项目资料。
- **模型和技能**在「AI 管理 → AI 模型设置」选择 Sub2API 或 OpenAI，填写凭据、模型 ID、推理强度和限额。政策纠错和纠错技能试跑默认使用极高推理强度（`xhigh`），其他请求使用模型默认值。新装默认停用，测试连接后启用。全站只保存当前连接，可按需[配置内网基址或代理](DEPLOY.md#模型渠道与网络配置)。通用文案规范和 SEO 优化各有三项必测，政策纠错可用本人历史原稿或当前已保存稿测试，人工确认发布。规则见[技能与测试](docs/接口契约.md#技能版本与测试)。

## 政策知识库与自动监测

在「AI 政策知识库」维护政策草稿、版本和来源，核对变更及受影响的历史文章。知识库使用已核准的官方原件和独立的政策提示词，无需配置技能。文章纠错独立联网取证，SEO 优化只使用编辑确认的材料。

在「AI 管理 → [AI 政策监测](frontend/pages/admin/ai-policy-settings.vue)」填写允许采集的完整网址、栏目目录，调整定时监测、自动维护和每日自动模型请求上限，点击「保存监测设置」。此页需同时具备 `ai:policy`、`ai:policy-publish` 和 `ai:manage`，无需网站权限。首次保存前沿用五项 `AI_POLICY_*` 环境值，保存后以数据库为准，无需重启。再到「AI 政策知识库 → 监测来源」登记和启用具体来源。

定时监测默认关闭。开启后，同一文件合并页码，默认每周错峰检查，全库每五分钟最多自动发起一次。[自动维护](docs/政策清单/政策知识库与自动维护.md)默认开启，可在「AI 政策监测」中暂停。正文未变且依据完整时只刷新核验记录。新文件及已关联文件的正文变化可触发按事项发现，提取后逐项独立核对。每日自动模型请求上限默认 10 次，设为 0 后仅执行无需模型的核验。后台对受影响文章给出建议，公开正文仍由编辑保存。开发机解析文字版 PDF 需安装 Poppler 的 `pdftotext`，运行镜像已安装。参见[后台契约](docs/接口契约.md#后台文案助手)及[部署与回退](DEPLOY.md)。

在「AI 政策知识库 → 监测来源」查看关联政策。「检查一次」重新读取官网，「重新分析」对已取得的文件安排新增事项识别，「手动补充政策」生成待编辑草稿。点击「暂停引用」可查看触发记录、最新进度、证据和操作条件。原文仍支持原结论时可由有发布权限的人员核对并恢复，条款已改变时修订原政策。升级需先执行 `000053_policy_discovery.up.sql`。

参见[知识库与自动维护](docs/政策清单/政策知识库与自动维护.md)和[清单维护与切换](docs/政策清单/清单维护与切换.md)。

**升级前备份数据库、上传目录和模型密钥卷，前后台同步升级。** 请核对[000064、000065 推理强度与 SEO 技能升级](DEPLOY.md#推理强度与-seo-技能升级)、[000062、000063 政策纠错技能切换](DEPLOY.md#接入政策纠错技能)、[迁移 000058 的范围和回退要求](DEPLOY.md#切换政策纠错和-seo-优化)、[000059、000060 的结构切换](DEPLOY.md#索引和外键迁移)和 [000061 旧纠错报告迁移](DEPLOY.md#移除模型配置版本)。从旧版网站配置升级还需核对[配置迁移与回退](DEPLOY.md#配置迁移与回退)。

`000050` 将[网站设置](docs/接口契约.md#保存项目和网站配置)分为基础资料、SEO 和机构信息、规范域名、第三方集成、咨询通知五组。原 `settings:read` 和 `settings:write` 仅覆盖基础资料。新组默认授予管理员角色，个人拒绝按读写分别继承。其他角色和账号不会因原有网站权限自动获得新权限，需由管理员另行分配。升级后先保留未提交内容，再刷新已打开的后台页面。

## 构建与验证

[本地检查](scripts/check.mjs)与 [CI](.github/workflows/check.yml) 共用以下命令。日常检查不需要 Docker 或数据库。

| 执行目录 | 命令 | 用途 |
| --- | --- | --- |
| 根目录 | `node scripts/check.mjs` | 检查文档与迁移路径，后端编译、无库测试、前端类型检查 |
| 根目录 | `node scripts/check.mjs --install --build` | 重新安装前端依赖并完成上述检查，随后构建及独立 SSR 冒烟 |
| 根目录 | `node scripts/check.mjs --browser` | 基础校验、构建、SSR、文章跳转、咨询防重复提交、后台登录与项目管理、富文本编辑、资讯分页、桌面和手机对比回归 |
| 根目录 | `node scripts/test-ssr.mjs --browser` | 用已构建产物测试 SSR、站点地图、文章结构化数据、缓存、文章推荐和咨询表单 |
| 根目录 | `node scripts/measure-first-screen.mjs /projects/项目 /pages/文章 站点地址` | 对已启动的生产构建测量手机和桌面首屏，可传第二个地址交替对照。见[测量条件与记录](docs/官网首屏性能.md) |
| 根目录 | `python3 -B scripts/test-check-seo.py`、`node --test scripts/test-baidu-push.mjs` | 离线验证站点地图监测和百度增量推送。Windows 可用 `python` 代替 `python3` |
| 根目录 | `node scripts/test-nginx.mjs` | 用 Docker、OpenSSL 和模拟上游校验 Nginx 配置、安全头及上传缓存。CI 单独执行 |
| 根目录 | `node scripts/test-project-compare.mjs` | 用已构建产物测试项目资讯分页、详情内嵌表、对比栏、两种对比地址、刷新与重试 |
| 根目录 | `node scripts/test-rich-editor.mjs` | 用已构建产物测试正文标题、链接属性、源码编辑与保存 |
| 根目录 | `node scripts/test-ai-editor.mjs`、`node scripts/test-ai-admin.mjs`、`node scripts/test-seo-workbench.mjs` | 使用生产构建和模拟接口检查 SEO 采用、模型设置、技能测试和发布、政策纠错及工作台，均纳入 `--browser` |
| 根目录 | `node scripts/test-admin-projects.mjs` | 用本机 Chrome 和模拟接口验证登录页、后台表格与抽屉样式、权限、跨页选择及迟到响应。先构建前端 |
| 根目录 | `node scripts/test-mysql.mjs 8.4` | Docker 临时库集成测试，`restore` 可单独演练 8.4 备份恢复 |
| 根目录 | `node scripts/release-check.mjs --template` | 使用生产示例变量检查部署配置、镜像及外部卷声明，无需连接服务器 |
| `backend/` | `go build ./...`、`go test -count=1 ./...` | 构建并测试，未配置 DSN 时跳过数据库用例 |
| `backend/` | `go run ./cmd/server --help` | 查看迁移、图片变体及地区导航等子命令 |
| `frontend/` | `npx nuxi typecheck`、`npm run build` | 使用锁定的 vue-tsc 和 TypeScript 检查类型，单独构建生产包 |

浏览器回归用本机 Chrome 和模拟接口，默认调用系统 Chrome，也可用 `CHROME_PATH` 指定路径。执行 `node scripts/check.mjs --install --build --browser` 可复现 CI 的应用检查。SSR 与浏览器测试不连接业务服务，不会提交真实咨询。

[数据库测试](docs/数据库测试.md)使用三个独立的专库。显式传入测试 DSN 才会连接，迁移用例会重建表。集成任务设置 `MYGO_REQUIRE_MYSQL=1`，缺少任一 DSN 都会失败。不要使用业务数据库。

[Makefile](Makefile) 用于本地源码版，默认目标是构建镜像。`make dev` 启动 MySQL 并提示如何开两个终端，端口按上文设置。`make up` 启动全套服务，Nginx 会将 `./cert` 只读挂载到 `/etc/ssl/cert`，请先按[部署指南](DEPLOY.md)准备证书和私钥。`make migrate` 执行迁移，`make migrate-check` 只读检查。`make clean` 只清理前端构建缓存，保留数据卷。

## 代码与文档索引

| 任务 | 入口 |
| --- | --- |
| 核对请求、权限、分页和筛选 | [接口契约](docs/接口契约.md) · [路由](backend/internal/router) · [请求和响应 DTO](backend/internal/dto) |
| 定位业务逻辑和 SQL | [Handler](backend/internal/handler) → [Service 模块索引](backend/internal/service/README.md) → [Repository](backend/internal/repository) → [Model](backend/internal/model) |
| 维护官网与后台交互 | [页面](frontend/pages) · [公共逻辑](frontend/composables) · [官网组件](docs/官网组件规范.md) · [后台分页多选](docs/后台分页选择组件.md) |
| 管理项目分类与地区 | [地区、类目与导航](docs/项目地区类目与导航.md) · [类目回填历史预演](docs/归档/项目类目回填预演.md) |
| 维护媒体、通知和统计 | [图片变体](docs/媒体上传与图片变体.md) · [咨询邮件](docs/咨询邮件通知.md) · [网站统计](docs/网站统计配置.md) |
| 维护官网 SEO | [SEO 发布与验收](docs/官网搜索优化与验收.md) · [站点地图数据源](frontend/server/routes/sitemap-urls.ts) · [站点地图监测](docs/官网搜索优化与验收.md#站点地图监测) · [百度增量推送](docs/官网搜索优化与验收.md#百度增量推送) |
| 查阅项目文档 | [文档导航](docs/文档导航.md) · [历史验收](docs/归档/索引.md) |
| 发布与维护 | [部署与备份](DEPLOY.md) · [Nginx 配置](nginx/nginx.conf) |
| 协作开发 | [项目工作规则](AGENTS.md) · [Claude Code 入口](CLAUDE.md) |
