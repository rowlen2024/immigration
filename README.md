# 北极星移民（MyGo 移民）

本仓库包含投资移民服务官网和内容管理后台。访客可以按类目或地区浏览项目、比较方案、阅读案例与资讯、提交咨询。运营人员可以管理项目、导航、首页、内容、媒体、咨询线索以及角色权限。

官网与后台共用一个 Nuxt 3 应用。官网使用服务端渲染，部分页面缓存 300 秒，后台在浏览器中渲染。Go 服务通过 Gin 提供 `/api/v1` 接口，通过 GORM 访问 MySQL 8.0，并从 `/uploads/` 提供本地上传文件。

## 本地开发

以下 PowerShell 命令从仓库根目录开始。推荐只用 Docker 运行 MySQL，在宿主机分别运行 Go 和 Nuxt，这样无需构建私有仓库的应用镜像或配置 HTTPS 证书。

准备 [Go 1.25](backend/go.mod)、Node.js 22.12+ 和 npm。使用容器数据库时需要已启动的 Docker 和 Compose v2。已有 MySQL 8.0 实例时，先为开发创建独立的库和账号，跳过下方 Docker 命令。

### 1. 准备数据库

根目录 `.env` 已受 Git 跟踪。保留已有文件，缺失时才从 [.env.example](.env.example) 复制。不要向受版本控制的文件写入生产密钥。

```powershell
if (-not (Test-Path .env)) { Copy-Item .env.example .env }
docker compose up -d --wait mysql
docker compose ps mysql
```

[默认 Compose](docker-compose.yml) 把 MySQL 的容器端口 `3306` 映射到宿主机 `3307`。首次初始化读取 `MYSQL_DATABASE`、`MYSQL_USER` 和 `MYSQL_PASSWORD`。Go 连接用的 `DB_NAME`、`DB_USER`、`DB_PASSWORD` 需分别与之对应。复用已有数据卷时，以库内已有账号和密码为准。

### 2. 终端一启动后端

```powershell
Set-Location backend
$env:DB_HOST = '127.0.0.1'
$env:DB_PORT = '3307'
go run ./cmd/server
```

上面的端口覆盖了示例文件中的 `3306`。自备数据库时改用其实际地址。Go 优先使用非空的进程环境变量，启动时先找当前目录的 `.env`，打不开才尝试 `../.env`，两个文件不会合并。常用配置见 [config.go](backend/internal/config/config.go)。

**启动会写入数据库。** [服务入口](backend/cmd/server/root.go) 按文件名执行 [backend/database/migrations](backend/database/migrations) 下尚未登记的 `*.up.sql`，写入 `migrations` 表后再执行 GORM `AutoMigrate`。初始数据包含[示例账号与内容](backend/database/migrations/000012_seed_data.up.sql)。上传文件保存在 `backend/uploads/`。迁移和文件路径都依赖工作目录。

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

## 构建与验证

| 执行目录 | 命令 | 用途 |
| --- | --- | --- |
| `backend/` | `go build ./...` | 编译全部 Go 包 |
| `backend/` | `go test ./internal/handler ./internal/router` | 检查请求处理和路由匹配 |
| `backend/` | `go test ./... -skip 'MySQL$'` | 跳过名称以 MySQL 结尾的测试。未设置 `MIGRATION_TEST_DSN` 时可脱离数据库运行 |
| `backend/` | `go test ./...` | 运行全套测试，先准备隔离测试库 |
| `backend/` | `go run ./cmd/server --help` | 查看图片变体和地区导航等子命令 |
| `frontend/` | `npx nuxi typecheck` | Nuxt 类型检查，未安装 `vue-tsc` 时 CLI 会通过 npx 获取 |
| `frontend/` | `npm run build` | 构建 Nuxt 应用到 `.output/` |

运行完整测试前请确认数据库指向。

- [关联页面](backend/internal/repository/page_related_integration_test.go)和[评价选项](backend/internal/repository/testimonial_options_test.go)测试直接解析根目录 `.env`，忽略终端中对 `DB_PORT` 等变量的覆盖。两者在已迁移的库中写入测试数据，结束时回滚事务。
- 迁移、类目归属和首页评价集成用例分别读取 `MIGRATION_TEST_DSN`、`PROJECT_CATEGORY_TEST_DSN` 和 `TESTIMONIAL_TEST_DSN`，未设置时跳过。迁移用例会重建表，类目归属用例会执行迁移，两者应各用独立的专用库，库名均须以 `_migration_test` 结尾。首页评价用例需要已迁移的库。

[Makefile](Makefile) 的容器目标调用 `docker-compose`。`make up` 启动整套服务，`make build` 构建容器镜像，`make dev` 仅打印提示。`make migrate` 引用的 `backend/cmd/migrate` 当前不存在，正常启动后端即可执行迁移。`make clean` 会删除数据卷。

## 代码与文档索引

| 任务 | 入口 |
| --- | --- |
| 核对请求、权限、分页和筛选 | [接口契约](docs/api-contracts.md) · [路由](backend/internal/router) · [请求和响应 DTO](backend/internal/dto) |
| 定位业务逻辑和 SQL | [Handler](backend/internal/handler) → [Service](backend/internal/service) → [Repository](backend/internal/repository) → [Model](backend/internal/model) |
| 维护官网与后台交互 | [页面](frontend/pages) · [公共逻辑](frontend/composables) · [官网组件](docs/public-ui.md) · [后台分页多选](docs/admin-paginated-select.md) |
| 管理项目分类与地区 | [地区、类目与导航](docs/project-region-navigation.md) · [类目回填历史预演](docs/project-category-backfill-preview.md) |
| 维护媒体、通知和统计 | [图片变体](docs/media-variants.md) · [咨询邮件](docs/contact-email-notification.md) · [网站统计](docs/statistics-setup.md) |
| 发布与维护 | [部署与备份](DEPLOY.md) · [Nginx 配置](nginx/nginx.conf) · [站点地图数据源](frontend/server/routes/sitemap-urls.ts) |
| 协作开发 | [项目工作规则](AGENTS.md) · [Claude Code 入口](CLAUDE.md) |
