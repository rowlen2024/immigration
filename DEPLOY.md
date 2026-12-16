# 部署指南

本指南使用 Docker Compose v2 和 Bash，命令在服务器的部署目录执行。宿主机开发步骤见 [README](README.md)。

## 选择部署方式

| 文件 | 用途 | 宿主机端口 |
| --- | --- | --- |
| [docker-compose.deploy.yml](docker-compose.deploy.yml) | 拉取 MySQL 8.0 和预构建的后端、前端、Nginx 镜像 | Nginx 80、443 |
| [docker-compose.yml](docker-compose.yml) | 从源码构建后端、前端和 Nginx，同时启动 MySQL | Nginx 80、443，MySQL 3307 |
| [docker-compose.local.yml](docker-compose.local.yml) | 本地开发时叠加在源码版上，允许宿主机访问容器里的后端 | 额外映射 127.0.0.1:8080 |

下文使用镜像版。两份主配置指定了相同的 `container_name`，不能在同一 Docker 主机上直接并行启动。升级已有环境时沿用原 Compose 项目名和部署目录，核实 `mysql_data` 卷及 `./backend/uploads` 路径，避免意外接入空库或空目录。

## 配置镜像、环境和入口

1. 在部署目录放入 `docker-compose.deploy.yml`。三个应用镜像已指定私有仓库和 `latest` 标签。核对拉取权限，使用 `docker login` 登录对应仓库，发布时建议锁定可回滚的版本或摘要。自行构建时核对 [后端](backend/Dockerfile)、[前端](frontend/Dockerfile)、[Nginx](nginx/Dockerfile) 的私有基础镜像，分别用 `./backend`、`./frontend`、`./nginx` 作为构建上下文，推送的镜像名和标签需与部署文件一致。
2. 参照 [.env.production.example](.env.production.example) 在服务器创建权限为 `600` 的 `.env.production`。生产密钥不要写入受 Git 跟踪的根目录 `.env`。下方命令显式指定环境文件，执行前检查当前 shell 中是否有同名变量覆盖配置。
3. 创建可写的 `backend/uploads/` 和证书目录 `cert/`。按 [nginx.conf](nginx/nginx.conf) 内的 `ssl_certificate` 和 `ssl_certificate_key` 文件名放入证书链及私钥。镜像只复制 Nginx 配置，两个主 Compose 文件均未挂载证书。缺少证书时 Nginx 会启动失败。

| 配置 | 说明 |
| --- | --- |
| `MYSQL_ROOT_PASSWORD`、`MYSQL_DATABASE`、`MYSQL_USER`、`MYSQL_PASSWORD` | 首次初始化 MySQL。后端通过 `mysql:3306` 连接，Compose 把应用账号和库名映射到 `DB_*`。已有卷的账号密码需在数据库中同步修改。 |
| `JWT_SECRET`、`JWT_ACCESS_EXPIRY`、`JWT_REFRESH_EXPIRY` | 设置独立随机密钥。两份主 Compose 文件的令牌有效期回退值为 `24h` 和 `168h`。 |
| `CORS_ORIGIN` | 填写一个允许的来源，包含协议和非默认端口。项目中间件直接将该值写入响应头。 |
| `SMTP_HOST`、`SMTP_PORT`、`SMTP_USERNAME`、`SMTP_PASSWORD` | 可选。镜像版缺少这四个变量的传递，按下方示例补充后，还需在网站设置填写[通知邮箱](docs/contact-email-notification.md)。 |

### 域名与代理

- Nginx 将页面转发至 `frontend:3000`，将 `/api/` 与 `/uploads/` 转发至 `backend:8080`。官网 HTTPS 上的 `/admin` 和 `/admin/*` 返回 410。
- 独立后台主机的 `/` 跳转到 `/admin`，仓库配置只为该主机监听 HTTP 80。登录响应的刷新 Cookie 带 `Secure` 标记。上线前为后台配置 HTTPS 并保留正确的 `Host`，例如由上游代理终止 TLS 并限制回源端口。
- 更换域名时同步检查 Nginx 的主机名、跳转和证书，以及 [Nuxt 站点地址](frontend/nuxt.config.ts) 和 [robots.txt](frontend/public/robots.txt)。

在部署目录新建 `compose.runtime.yml`，供下面的命令叠加使用。无需发信时可省略 `backend` 部分。如需替换镜像内的站点配置，将已调整的配置文件只读挂载至 `/etc/nginx/nginx.conf`。

```yaml
services:
  nginx:
    volumes:
      - ./cert:/etc/ssl/cert:ro
  backend:
    environment:
      SMTP_HOST: "${SMTP_HOST:-smtp.exmail.qq.com}"
      SMTP_PORT: "${SMTP_PORT:-465}"
      SMTP_USERNAME: "${SMTP_USERNAME:-}"
      SMTP_PASSWORD: "${SMTP_PASSWORD:-}"
```

源码版已传递 SMTP 变量，但缺少前端 SSR 所需的 `BACKEND_URL`。使用源码版时，在覆盖文件的 `services` 下为 `frontend.environment` 添加 `BACKEND_URL: "http://backend:8080"`，否则 [SSR 代理](frontend/server/middleware/api-proxy.ts) 会访问前端容器自身的 `localhost:8080`。镜像版已配置此项。

## 发布与验收

在同一个 Bash 会话中定义命令，先检查配置和镜像。`config --quiet` 不会打印展开后的密钥。

```bash
mygo_compose() {
  docker compose --env-file .env.production \
    -f docker-compose.deploy.yml -f compose.runtime.yml "$@"
}
mygo_compose config --quiet
mygo_compose config --images
mygo_compose pull
```

使用源码版时将函数中的主文件替换为 `docker-compose.yml`，在仓库根目录用 `mygo_compose pull mysql` 和 `mygo_compose build` 代替整组拉取。离线部署镜像版时，在与服务器架构一致的联网机器上拉取后执行 `docker image save -o images.tar $(mygo_compose config --images)`，传输后在目标机执行 `docker image load -i images.tar`，跳过拉取并为后续 `up` 加上 `--pull never`。

升级前先备份数据库和上传目录。后端启动时按文件名顺序执行 [backend/database/migrations](backend/database/migrations) 下尚未登记在 `migrations` 表的 `*.up.sql`，再执行 GORM `AutoMigrate`。首装迁移含示例内容和初始账号，开放外部访问前应逐一修改初始密码或停用不需要的账号。

```bash
mygo_compose up -d mysql backend frontend
mygo_compose ps
mygo_compose logs --tail 100 backend frontend
mygo_compose run --rm --no-deps nginx nginx -t
```

确认后端已完成迁移、前端已启动，且配置和证书检查通过后再启动入口。若沿用正在运行的 Nginx 容器，更新挂载的配置、证书或前后端容器 IP 后，执行 `mygo_compose exec nginx nginx -s reload`。

```bash
mygo_compose up -d nginx
mygo_compose ps
curl -fsS https://www.example.com/api/v1/health
```

将示例域名换成实际的官网 HTTPS 主机名。健康接口应返回 HTTP 200 和 `{"code":200,"message":"ok","data":{"status":"ok"}}`。该接口不查询数据库，还需检查 `/api/v1/projects?page=1&per_page=1`、项目页首屏 HTML、已上传图片及独立后台的登录和刷新。出现 502 时检查 `mygo_compose logs --tail 100 nginx frontend backend`。

## 备份与回滚

数据库使用命名卷 `mysql_data`，上传文件独立挂载在宿主机 `./backend/uploads`。在暂停业务写入后，将两者保存到同一批备份中，确认命令成功并将备份转存到受控位置。

```bash
(
  set -eu
  umask 077
  snapshot="backups/$(date +%Y%m%d_%H%M%S)"
  mkdir -p "$snapshot"
  mygo_compose exec -T mysql sh -ec \
    'MYSQL_PWD="$MYSQL_PASSWORD" mysqldump --single-transaction --no-tablespaces -u "$MYSQL_USER" "$MYSQL_DATABASE"' \
    > "$snapshot/database.sql"
  test -s "$snapshot/database.sql"
  tar -czf "$snapshot/uploads.tar.gz" -C backend uploads
)
```

- 定期在隔离环境导入 `database.sql` 并解压 `uploads.tar.gz` 至 `backend/`，核验迁移记录、业务数据和图片可读性。
- 回滚前检查旧镜像与新表结构是否兼容。兼容时恢复原镜像版本并重新发布。不兼容时先在隔离环境验证同一批数据库和文件备份，再安排恢复切换。切换前评估备份后新增的数据。
- 普通停机使用 `mygo_compose stop`。`down -v` 和 `make clean` 会移除相应 Compose 项目的数据卷，勿用于常规升级或排障。
