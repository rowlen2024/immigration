# 部署指南

本指南使用 Docker Compose v2 和 Bash，命令在服务器的部署目录执行。宿主机开发步骤见 [README](README.md)。

## 选择部署方式

| 文件 | 用途 | 宿主机端口 |
| --- | --- | --- |
| [docker-compose.deploy.yml](docker-compose.deploy.yml) | 拉取指定版本的 MySQL 和预构建的后端、前端、Nginx 镜像 | Nginx 80、443 |
| [docker-compose.yml](docker-compose.yml) | 从源码构建后端、前端和 Nginx，同时启动 MySQL | Nginx 80、443，MySQL 3307 |
| [docker-compose.local.yml](docker-compose.local.yml) | 本地开发时叠加在源码版上，允许宿主机访问容器里的后端 | 额外映射 127.0.0.1:8080 |

下文使用镜像版。两份主配置指定了相同的 `container_name`，不能在同一 Docker 主机上直接并行启动。升级已有环境时沿用原 Compose 项目名和部署目录，核实 `mysql_data` 卷及 `./backend/uploads` 路径，避免意外接入空库或空目录。

**已有站点先保留服务器的 `.env`。** 如果在服务器上用 Git 从仍跟踪 `.env` 的版本更新，先将该文件安全备份到仓库外。首次拉取移除跟踪的提交时，Git 可能删除工作区里的旧文件。更新后先核对 `.env`，必要时从备份恢复，再执行部署命令。停止跟踪不会清除 Git 历史，曾提交的真实凭据应单独轮换。

## 配置镜像、环境和入口

1. 在部署目录放入 `docker-compose.deploy.yml` 和 [scripts/release-check.mjs](scripts/release-check.mjs)，保留脚本相对路径。三个应用镜像使用同一个 `RELEASE_TAG`。每次构建都应使用唯一且禁止覆盖的标签，例如提交号，记录镜像摘要与旧版本号。兼容旧配置的默认值 `latest` 只用于本地调试。构建上下文分别为 `./backend`、`./frontend`、`./nginx`。Go 和 Node 构建镜像默认使用官方版本，可用构建参数 `GO_IMAGE`、`NODE_IMAGE` 指向同版本的私仓镜像。核对 [后端](backend/Dockerfile) 运行镜像与 [Nginx](nginx/Dockerfile) 基础镜像的私仓拉取权限。
2. 线上命令使用部署目录的 `.env`。首次部署时参考 [.env.production.example](.env.production.example) 创建 `.env`，替换占位值并设置文件权限为 `600`。已有站点只补充缺少的配置，避免用模板覆盖原文件。执行前检查当前 shell 中是否有同名变量覆盖配置。
3. 创建可写的 `backend/uploads/` 和证书目录 `cert/`。两份主 Compose 文件均将 `./cert` 只读挂载到 Nginx 容器的 `/etc/ssl/cert`。按 [nginx.conf](nginx/nginx.conf) 将证书链和私钥分别放入 `cert/northstarvisa.com.pem` 和 `cert/northstarvisa.com.key`。旧环境若从其他路径提供证书，重建 Nginx 前先核对新挂载目录，空目录会导致 Nginx 启动失败。

| 配置 | 说明 |
| --- | --- |
| `MYSQL_IMAGE` | 全新卷用 `mysql:8.4`。旧版省略时保持 `mysql:8.0`，已有卷先核实运行版本。禁止在未演练的原卷上直接切换大版本。 |
| `RELEASE_TAG`、`MIGRATION_MODE` | 镜像版指定唯一版本。默认 `auto` 在后端启动时执行迁移。设为 `check` 时服务启动只核对迁移记录及关键列，缺失就退出，需先单独运行迁移命令。 |
| `MYSQL_ROOT_PASSWORD`、`MYSQL_DATABASE`、`MYSQL_USER`、`MYSQL_PASSWORD` | 首次初始化 MySQL。后端通过 `mysql:3306` 连接，Compose 把应用账号和库名映射到 `DB_*`。已有卷的账号密码需在数据库中同步修改。 |
| `JWT_SECRET`、`JWT_ACCESS_EXPIRY`、`JWT_REFRESH_EXPIRY` | 设置独立随机密钥。两份主 Compose 文件的令牌有效期回退值为 `24h` 和 `168h`。 |
| `CORS_ORIGIN` | 填写一个允许的来源，包含协议和非默认端口。项目中间件直接将该值写入响应头。 |
| `SMTP_HOST`、`SMTP_PORT`、`SMTP_USERNAME`、`SMTP_PASSWORD` | 可选。两种部署方式均传入 SMTP 配置。发信还需在网站设置填写[通知邮箱](docs/contact-email-notification.md)。 |

### 域名与代理

- Nginx 将页面转发至 `frontend:3000`，将 `/api/` 与 `/uploads/` 转发至 `backend:8080`。官网 HTTPS 上的 `/admin` 和 `/admin/*` 返回 410。
- 独立后台主机的 `/` 跳转到 `/admin`，仓库配置只为该主机监听 HTTP 80。登录响应的刷新 Cookie 带 `Secure` 标记。上线前为后台配置 HTTPS 并保留正确的 `Host`，例如由上游代理终止 TLS 并限制回源端口。
- 更换域名时同步检查 Nginx 的主机名、跳转和证书，以及 [Nuxt 站点地址](frontend/nuxt.config.ts) 和 [robots.txt](frontend/public/robots.txt)。
- 升级项目可见范围规则时，先更新后端，再替换所有前端实例。清除旧版本在 CDN 或反向代理中的公开 HTML、项目相关接口和站点地图缓存，确认代理遵守 `Cache-Control`。项目下架后核对详情 404、首页、列表、导航、对比和站点地图。动态 HTML 逐次渲染，发布后观察后端负载和首屏耗时。上传文件仍使用独立的缓存策略。
- 源码和镜像版均将 `BACKEND_URL` 设为 `http://backend:8080`。

### 数据库版本升级

先在隔离实例执行[空库测试和 8.0 → 8.4 逻辑恢复演练](docs/database-testing.md)。升级现有站点时，先核对实际的 8.0 补丁、账号、字符集和排序规则。用脱敏备份在独立 8.4 卷恢复，核对表结构、行数、JSON、账号、图片及应用回归。切换前暂停写入、做最终备份并同步增量。保留可启动的原卷与原镜像，升级后的卷不能直接用旧版 MySQL 打开。参考 [MySQL 支持的升级路径](https://dev.mysql.com/doc/refman/8.4/en/upgrade-paths.html)。

## 发布与验收

### 检查配置并准备镜像

在包含 `.env` 和 `docker-compose.deploy.yml` 的部署目录中逐步执行，遇到错误先停止。Docker Compose 默认读取当前目录的 `.env`。文件缺失时仍可能使用默认值，因此先确认文件存在。`config --quiet` 不会打印展开后的密钥。

```bash
docker compose -f docker-compose.deploy.yml config --quiet
docker compose -f docker-compose.deploy.yml config --images
```

镜像版的发布检查脚本会先确认当前目录下有 `.env` 文件，缺失时立即退出。随后使用同一条 Compose 命令解析配置，检查标签、占位符、证书挂载配置与后端转发。脚本不读取证书内容，后续仍需执行 `nginx -t`。

```bash
node scripts/release-check.mjs
```

**镜像版**在联网服务器上拉取镜像。

```bash
docker compose -f docker-compose.deploy.yml pull
```

**离线镜像版**在与服务器架构一致的联网机器上，使用相同的镜像配置拉取并打包。

```bash
docker compose -f docker-compose.deploy.yml pull
docker image save -o images.tar $(docker compose -f docker-compose.deploy.yml config --images)
```

将 `images.tar` 传到目标机后执行 `docker image load -i images.tar`。目标机跳过拉取，后续 `up` 命令加上 `--pull never`。

**源码版**在仓库根目录执行以下命令。检查配置、启动、备份和停机时也将主文件 `docker-compose.deploy.yml` 换成 `docker-compose.yml`，跳过镜像版专用的 `release-check.mjs`。

```bash
docker compose -f docker-compose.yml pull mysql
docker compose -f docker-compose.yml build
```

### 迁移与启动

**首次启动新版本、执行迁移或清洗数据之前**，先[备份数据库和上传目录](#备份与回滚)，验证可恢复。后端启动时按文件名顺序执行 [backend/database/migrations](backend/database/migrations) 下尚未登记在 `migrations` 表的 `*.up.sql`，再执行 GORM `AutoMigrate`。首装迁移含示例内容和初始账号，开放外部访问前应逐一修改初始密码或停用不需要的账号。

```bash
docker compose -f docker-compose.deploy.yml up -d --wait mysql
docker compose -f docker-compose.deploy.yml run --rm --no-deps backend ./server migrate
docker compose -f docker-compose.deploy.yml run --rm --no-deps backend ./server migrate --check
```

迁移命令包含现有 SQL 和 GORM 模型同步。`--check` 只读取文件登记和关键列，不能替代结构比对。分别核对 `000032` 类目 FAQ 字段及运营数据回填、`000033` 媒体变体列。检查通过后启动前后端，查看日志并验证 Nginx 配置。

```bash
docker compose -f docker-compose.deploy.yml up -d backend frontend
docker compose -f docker-compose.deploy.yml ps
docker compose -f docker-compose.deploy.yml logs --tail 100 backend frontend
docker compose -f docker-compose.deploy.yml run --rm --no-deps nginx nginx -t
```

确认前端已启动，且配置和证书检查通过后再启动入口。

```bash
docker compose -f docker-compose.deploy.yml up -d nginx
docker compose -f docker-compose.deploy.yml ps
```

若沿用正在运行的 Nginx 容器，更新挂载的配置、证书或前后端容器 IP 后，重载 Nginx。

```bash
docker compose -f docker-compose.deploy.yml exec nginx nginx -s reload
```

### 验收与排障

将示例域名换成实际的官网 HTTPS 主机名。

```bash
curl -fsS https://www.example.com/api/v1/health
```

健康接口应返回 HTTP 200 和 `{"code":200,"message":"ok","data":{"status":"ok"}}`。该接口不查询数据库，还需检查 `/api/v1/projects?page=1&per_page=1`、项目页首屏 HTML、已上传图片及独立后台的登录和刷新。出现 502 时检查以下日志。

```bash
docker compose -f docker-compose.deploy.yml logs --tail 100 nginx frontend backend
```

## 备份与回滚

数据库使用命名卷 `mysql_data`，上传文件独立挂载在宿主机 `./backend/uploads`。在暂停业务写入后，将两者保存到同一批备份中，确认命令成功并将备份转存到受控位置。

```bash
(
  set -eu
  umask 077
  snapshot="backups/$(date +%Y%m%d_%H%M%S)"
  mkdir -p "$snapshot"
  docker compose -f docker-compose.deploy.yml exec -T mysql sh -ec \
    'MYSQL_PWD="$MYSQL_PASSWORD" mysqldump --single-transaction --no-tablespaces -u "$MYSQL_USER" "$MYSQL_DATABASE"' \
    > "$snapshot/database.sql"
  test -s "$snapshot/database.sql"
  tar -czf "$snapshot/uploads.tar.gz" -C backend uploads
)
```

- 定期在隔离环境导入 `database.sql` 并解压 `uploads.tar.gz` 至 `backend/`，核验迁移记录、业务数据和图片可读性。
- 回滚前检查旧镜像与新表结构是否兼容。兼容时恢复原镜像版本并重新发布。不兼容时先在隔离环境验证同一批数据库和文件备份，再安排恢复切换。切换前评估备份后新增的数据。

普通停机使用以下命令保留数据卷。`make clean` 只清前端缓存。`down -v` 会移除相应 Compose 项目的数据卷，勿用于常规升级或排障。

```bash
docker compose -f docker-compose.deploy.yml stop
```
