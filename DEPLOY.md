# 部署指南

**生产服务器的 `/root/workspace/immigration/docker-compose.yml` 对应仓库的 [docker-compose.deploy.yml](docker-compose.deploy.yml)。** 仓库中同名的 [docker-compose.yml](docker-compose.yml) 用于源码开发，复制到生产机可能让 MySQL 重新接入旧数据卷。

## 选择部署方式

| 场景 | 配置文件 | 数据库与文件 |
| --- | --- | --- |
| 生产镜像版 | 仓库 `docker-compose.deploy.yml` → 服务器 `docker-compose.yml` | MySQL 8.4.13，外部卷 `immigration_mysql84_data`，上传目录 `/root/workspace/immigration/uploads` |
| 本地源码版 | 仓库 `docker-compose.yml` | 本地卷 `mysql_data`，宿主机端口 3307，上传目录 `./backend/uploads` |
| 本地前端联调 | 源码版叠加 [docker-compose.local.yml](docker-compose.local.yml) | 额外映射后端至 `127.0.0.1:8080` |

两份主配置使用相同的容器名。生产机不要运行仓库的 `make up`、源码版 Compose 或本地联调配置。开发步骤见 [README](README.md)。

## 配置镜像、环境和入口

2026-12-18 已完成 MySQL 8.0.27 → 8.4.13 升级。生产 Compose 项目名为 `immigration`，只对外发布 Nginx 的 80 和 443 端口。

| 服务 | 生产配置 | 发布时核对 |
| --- | --- | --- |
| MySQL | `mysql:8.4.13` 及文件中的 SHA-256 镜像摘要 | `mysql84_data` 声明为 `external: true`，实际卷名 `immigration_mysql84_data`，容器目录 `/var/lib/mysql` |
| 后端 | `immigration/immgration:v2.1.0` | 上传目录和独立的 `/app/ai-secrets` 卷可写，`MIGRATION_MODE: check` |
| 前端 | `immigration/immigration_frontend:v2.1.0` | `BACKEND_URL=http://backend:8080` |
| Nginx | `immigration/immgration_nginx:v2.0.2` | `/etc/ssl/cert:/etc/ssl/cert`，当前为读写挂载 |

`v2.1.0` 同步发布文案助手的前后端，新增四项迁移与独立凭据卷。镜像摘要和对应提交记录在生产目录 `releases/v2.1.0-<短提交号>/images.txt`，同名备份位于 `release-backups/`。回退时可恢复上一版应用镜像和配置，保留新增表和凭据卷。

2026-12-19 前端更新到 `v2.0.4`，基于 `f20233e` 和[官网自托管字体](docs/first-screen.md#官网自托管字体)改动单独构建。版本标识 `f20233e-fonts-29ed84cabf31` 包含前端文件清单摘要。镜像和源码清单摘要见 `releases/v2.0.4-f20233e-fonts-29ed84cabf31/images.txt`。本次只重建前端并重载 Nginx，原配置和容器信息见 `release-backups/v2.0.4-f20233e-fonts-29ed84cabf31/`。

同日前后端从 `v2.0.2` 更新到 `v2.0.3`，对应提交 `f20233e`。当时只读检查迁移，未重建 MySQL 和 Nginx。部署目录中的 `releases/v2.0.3-f20233e/images.txt` 记录镜像摘要，`release-backups/v2.0.3-f20233e/previous-ids.txt` 记录原镜像摘要。备份包含生产密钥和业务数据，仅限授权运维人员访问。

表中应用镜像省略了私仓域名，仓库名沿用线上拼写。发布新版本时只更新相应服务的 `image`，保留其他服务的版本，记录新旧镜像摘要。应用与 Nginx 可以独立发布。镜像、数据卷和后端迁移模式直接写在生产 Compose 文件中，修改 `.env` 里的 `RELEASE_TAG`、`MYSQL_IMAGE` 或 `MIGRATION_MODE` 不会改变它们。

服务器保留原有 `.env`，首次配置参考 [.env.production.example](.env.production.example)，建议文件权限为 `600`。Compose 默认读取当前目录的 `.env`，执行前检查 shell 中是否有同名变量覆盖。若从仍跟踪 `.env` 的 Git 版本更新，先将文件安全备份到仓库外，更新后检查并按需恢复。曾提交的真实凭据应单独轮换。

| 环境变量 | 说明 |
| --- | --- |
| `MYSQL_ROOT_PASSWORD`、`MYSQL_DATABASE`、`MYSQL_USER`、`MYSQL_PASSWORD` | 首次初始化 MySQL。后端通过 `mysql:3306` 连接，Compose 把应用账号和库名映射到 `DB_*`。已有卷的账号密码需在数据库中同步修改。 |
| `JWT_SECRET`、`JWT_ACCESS_EXPIRY`、`JWT_REFRESH_EXPIRY` | 设置独立随机密钥。两份主 Compose 文件的令牌有效期回退值为 `24h` 和 `168h`。 |
| `CORS_ORIGIN` | 填写一个允许的来源，包含协议和非默认端口。项目中间件直接将该值写入响应头。 |
| `SMTP_HOST`、`SMTP_PORT`、`SMTP_USERNAME`、`SMTP_PASSWORD` | 可选。两种部署方式均传入 SMTP 配置。发信还需在网站设置填写[通知邮箱](docs/contact-email-notification.md)。 |

### 域名与代理

- [Nginx 配置](nginx/nginx.conf)在容器内读取 `/etc/ssl/cert/northstarvisa.com.pem` 和 `/etc/ssl/cert/northstarvisa.com.key`。生产机使用宿主机同名目录，本地源码版使用 `./cert:/etc/ssl/cert:ro`。
- Nginx 将页面转发至 `frontend:3000`，将 `/api/` 与 `/uploads/` 转发至 `backend:8080`。官网 HTTPS 上的 `/admin` 和 `/admin/*` 返回 410。
- 独立后台主机的 `/` 跳转到 `/admin`，仓库配置只为该主机监听 HTTP 80。登录响应的刷新 Cookie 带 `Secure` 标记。检查登录和刷新时注意实际访问协议及代理传入的 `Host`。
- 更换域名时同步检查 Nginx 的主机名、跳转和证书，以及 [Nuxt 站点地址](frontend/nuxt.config.ts) 和 [robots.txt](frontend/public/robots.txt)。
- 升级项目可见范围规则时，先更新后端，再替换所有前端实例。清除旧版本在 CDN 或反向代理中的公开 HTML、项目相关接口和站点地图缓存，确认代理遵守 `Cache-Control`。项目下架后核对详情 404、首页、列表、导航、对比和站点地图。动态 HTML 逐次渲染，发布后观察后端负载和首屏耗时。上传文件仍使用独立的缓存策略。

### 文案助手的部署与恢复

- 部署包含本次改动的前后端镜像。迁移 `000034` 至 `000037` 分别增加四个权限码、模型设置、每日用量、技能及其版本。按下方流程先备份再迁移，检查四条完整迁移登记、四项初始技能和管理员权限。初始状态为停用，旧内容保存及官网访问不依赖网关。
- 两份 Compose 均将独立卷 `ai_secrets` 挂至后端 `/app/ai-secrets`。直接从 `backend/` 运行时使用 `backend/ai-secrets/`。第一次保存凭据时生成 `master.key`。数据库保存密文，密钥另行受限备份，不放入镜像、上传目录、仓库或前端。不要删除密钥卷或在没有对应密钥时恢复旧库后直接启用。镜像替换或跨主机恢复后核对卷、目录权限和密钥配对。
- 后台可通过 HTTP 或 HTTPS 录入 Token、测试、保存和启用。独立后台主机在仓库中默认监听 HTTP。后台使用 HTTP 时登录凭据和新录入的 Token 以明文传输。网关使用 HTTP 时，每次调用的 Token 和请求材料以明文传输。设置页会分别提示风险，不拦截操作。条件允许时建议两段都使用 HTTPS。
- Sub2API 基址支持公网 HTTP 和 HTTPS、自定义端口 1–65535。填写网关要求的版本前缀，例如 `http://gateway.example:8080/v1` 或 `https://gateway.example/v1`。后端追加 `/chat/completions`，拒绝内网、回环地址和重定向。更改协议、主机、实际端口或路径后，需重新输入 Token 并测试。核实分组支持 Chat Completions、中文单对象 JSON 和非流式输出，确认调用预算、转发目标及记录留存策略。模型配置无需环境变量。
- 在「系统设置 → AI 模型设置」用固定虚构材料测试后启用，先用虚构内容完成三个场景的验收。模型请求超时默认 10 秒，可设为 1–30 秒。升级保留原值。若另有反向代理，建议其读取超时长于后端模型接口的 35 秒响应写入时限。默认单账号并发 1、每分钟 5 次、每日 30 次，生成和技能试跑共享，按北京时间计日。连接测试单独每分钟最多 3 次。测试凭证、分钟及并发限制在单进程内维护，扩容到多副本前须改用共享状态。每天的用量保存在数据库。
- 故障时先立即停用。凭据卷缺失或不匹配会阻止使用旧凭据，可恢复对应密钥，或明确清除凭据后重新录入并测试。技能回滚用后台版本历史。回退应用镜像时保留表和卷，执行 down 会丢失授权、设置、用量或技能历史。

## 发布与验收

### 1. 核对配置和运行中的数据卷

在仓库根目录检查即将发布的文件。CI 使用同一命令，读取示例变量并核对 MySQL 镜像、外部卷、上传与证书挂载、应用标签和迁移模式。该检查不连接服务器。

```bash
node scripts/release-check.mjs --template
```

在服务器上先保留原配置和镜像信息。以下命令均使用 Bash，在 `/root/workspace/immigration` 执行。每个步骤成功后再继续。

```bash
cd /root/workspace/immigration
(
  set -eu
  umask 077
  test -s .env
  snapshot="release-backups/$(date +%Y%m%d-%H%M%S)-config"
  mkdir -p "$snapshot"
  cp docker-compose.yml .env "$snapshot/"
  docker compose -f docker-compose.yml images > "$snapshot/images.txt"
  echo "$snapshot"
)
```

如需替换配置，仅将已审核的仓库 `docker-compose.deploy.yml` 上传为服务器的 `docker-compose.yml`，不要覆盖 `.env`。在现有生产站执行下面的只读检查，确认镜像、外部卷声明和容器实际挂载一致。命令使用 Bash、Python 3 和 Docker Compose v2 或更高版本。

```bash
(
  set -euo pipefail
  test "$PWD" = /root/workspace/immigration
  test -s .env
  docker compose -f docker-compose.yml config --quiet
  docker compose -f docker-compose.yml config --images
  docker compose -f docker-compose.yml config --format json | python3 -c '
import json, sys
cfg = json.load(sys.stdin)
db = cfg["services"]["mysql"]
vol = cfg["volumes"].get("mysql84_data", {})
if vol.get("external") is not True or vol.get("name") != "immigration_mysql84_data":
    sys.exit("生产 MySQL 外部卷声明不符，停止发布")
data = next((v for v in db["volumes"] if v["target"] == "/var/lib/mysql"), {})
if data.get("type") != "volume" or data.get("source") != "mysql84_data" or data.get("read_only"):
    sys.exit("MySQL 数据目录挂载不符，停止发布")
'
  docker volume inspect immigration_mysql84_data --format '{{.Name}}'
  id=$(docker compose -f docker-compose.yml ps -q mysql)
  test -n "$id"
  image=$(docker compose -f docker-compose.yml config --images mysql)
  [[ "$image" == mysql:8.4.*@sha256:* ]]
  test "$(docker inspect --format '{{.Config.Image}}' "$id")" = "$image"
  mounted=$(docker inspect --format '{{range .Mounts}}{{if eq .Destination "/var/lib/mysql"}}{{.Name}}{{end}}{{end}}' "$id")
  test "$mounted" = immigration_mysql84_data
  docker compose -f docker-compose.yml exec -T mysql sh -ec \
    'MYSQL_PWD="$MYSQL_PASSWORD" mysql -N -u "$MYSQL_USER" "$MYSQL_DATABASE" -e "SELECT VERSION(), DATABASE(), COUNT(*) FROM migrations"'
)
```

**任何一步失败都要停止发布。** 卷缺失时先核对主机、Docker 上下文和备份。禁止在现网站点创建同名空卷、移除 `external: true` 或改用旧卷 `immigration_mysql_data`。正常输出的数据库版本应为 8.4.13，升级完成时有 34 条迁移记录，后续可随版本增加。

安装了 Node.js 且已复制[发布检查脚本](scripts/release-check.mjs)的部署目录，还可执行 `node scripts/release-check.mjs docker-compose.yml` 检查真实环境变量及配置。脚本默认检查 `docker-compose.deploy.yml`，两种常规用法均要求 `.env` 存在。

### 2. 准备应用镜像

日常发布只拉取变更的应用镜像。先确认私仓登录状态和标签，记录镜像摘要。

```bash
docker compose -f docker-compose.yml pull backend frontend
```

离线发布可在与服务器架构一致的联网机器上拉取指定镜像，用 `docker image save` 打包，目标机执行 `docker image load -i images.tar` 后跳过拉取。普通应用发布无需拉取或重建 MySQL。

### 3. 核对迁移并更新应用

先按[备份与回滚](#备份与回滚)保存可恢复的数据库和文件备份。用新后端镜像检查 [SQL 迁移](backend/database/migrations)的完整文件名登记及关键列。

```bash
docker compose -f docker-compose.yml run --rm -T --no-deps --pull never backend ./server migrate --check
```

检查通过时跳过写库步骤。检查失败时先查明原因。**只有确认有待执行迁移且已停写并备份**，才执行以下两条命令。第一条执行未登记的 SQL 和 GORM `AutoMigrate`。第二条只核对登记与关键列，另需检查结构变化及业务数据回填。

```bash
docker compose -f docker-compose.yml run --rm -T --no-deps --pull never backend ./server migrate
docker compose -f docker-compose.yml run --rm -T --no-deps --pull never backend ./server migrate --check
```

先更新后端，再更新前端。使用 `--no-deps` 避免重建依赖服务。检查已运行的 Nginx 并重载上游地址。

```bash
docker compose -f docker-compose.yml up -d --no-deps --no-build --pull never backend
docker compose -f docker-compose.yml up -d --no-deps --no-build --pull never frontend
docker compose -f docker-compose.yml ps
docker compose -f docker-compose.yml logs --tail 100 backend frontend
docker compose -f docker-compose.yml exec -T nginx nginx -t &&
  docker compose -f docker-compose.yml exec -T nginx nginx -s reload
```

若本次还发布了 Nginx 镜像，单独拉取、测试并更新入口。

```bash
docker compose -f docker-compose.yml pull nginx
docker compose -f docker-compose.yml run --rm -T --no-deps --pull never nginx nginx -t &&
  docker compose -f docker-compose.yml up -d --no-deps --no-build --pull never nginx
```

### 验收与排障

```bash
curl -fsS https://www.northstarvisa.com/api/v1/health
curl -fsS 'https://www.northstarvisa.com/api/v1/projects?page=1&per_page=1'
curl -fsS https://www.northstarvisa.com/projects -o /dev/null
```

健康接口不查询数据库。还要核对项目列表、详情首屏、导航、已上传图片及独立后台。按 [SEO 发布后验收](docs/seo.md#发布后验收)核对站点地图与安全响应头。日常发布无需执行 SEO 数据修复脚本。复查第 1 步的实际数据卷和数据库版本。出现 502 时检查服务日志。

新版后端只为新上传的图片生成 WebP。历史图片不会随发布自动转换，无需新增数据库迁移。前后端切换后按[历史图片补生成](docs/media-variants.md#历史图片补生成)核对磁盘余量、备份、预演和转换。旧 JPEG 在缓存及回滚窗口结束后单独评估清理。

```bash
docker compose -f docker-compose.yml logs --tail 100 nginx frontend backend
```

## 备份与回滚

暂停后台编辑、文件上传和咨询提交等写入，确认没有其他写入方。将业务库、生产配置、镜像清单与上传目录保存到同一批备份中。以下操作使用服务器部署目录下的 `uploads/`。

```bash
(
  set -euo pipefail
  umask 077
  test "$PWD" = /root/workspace/immigration
  snapshot="release-backups/$(date +%Y%m%d-%H%M%S)-data"
  mkdir -p "$snapshot"
  cp docker-compose.yml .env "$snapshot/"
  docker compose -f docker-compose.yml images > "$snapshot/images.txt"
  docker compose -f docker-compose.yml exec -T mysql sh -ec \
    'MYSQL_PWD="$MYSQL_PASSWORD" mysqldump --single-transaction --quick --no-tablespaces --set-gtid-purged=OFF --hex-blob -u "$MYSQL_USER" "$MYSQL_DATABASE"' \
    > "$snapshot/database.sql"
  test -s "$snapshot/database.sql"
  tar -czf "$snapshot/uploads.tar.gz" uploads
  (cd "$snapshot" && sha256sum database.sql uploads.tar.gz docker-compose.yml .env > SHA256SUMS)
  if test -d seo; then
    tar -czf "$snapshot/seo.tar.gz" --exclude='seo/.*.sw?' --exclude='seo/state/*.lock' --exclude='seo/state/*.tmp' seo
    (cd "$snapshot" && sha256sum seo.tar.gz >> SHA256SUMS)
  fi
  echo "$snapshot"
)
```

将备份转存到受控位置。定期在隔离环境中验证校验和、导入 SQL、解压上传目录，核对表结构、行数、迁移记录和图片。

- **[SEO 定时任务](docs/seo.md#生产定时巡检与推送)** 的脚本、定时配置和推送记录在网站工作目录的 `seo/` 下。迁移主机时恢复该目录与 systemd 链接，保留最新的 `seo/state/`，避免重复提交。
- **应用回滚**先检查旧应用与现有表结构的兼容性。只恢复相应应用镜像，保留 8.4 的镜像摘要和外部卷声明。不要直接恢复升级前的整份 Compose。
- **数据库回滚**需单独安排停写、核对升级后新增的咨询和后台修改、验证数据恢复。原卷 `immigration_mysql_data` 停留在切换前的 8.0.27，不能直接切回。不要让 8.0 打开 8.4 的卷。
- 普通停机使用 `docker compose -f docker-compose.yml stop`。保留两个数据库卷，不要用 `down -v` 或卷清理命令排障。

### 数据库版本升级

2026-12-18 的升级备份在服务器 `/root/workspace/immigration/release-backups/20261218-mysql84/`。原卷只用于回退准备。后续更换数据库版本前，先按[数据库测试指南](docs/database-testing.md)演练，在独立卷恢复并比对数据，验证真实应用镜像，再安排最终停写备份与切换。参考 [MySQL 支持的升级路径](https://dev.mysql.com/doc/refman/8.4/en/upgrade-paths.html)。

### 新主机与源码部署

- 生产配置引用已经存在的外部卷。迁移主机时先在隔离环境准备并恢复 8.4 数据、上传目录、证书和 `.env`。核对镜像与挂载后先启动 MySQL，再按上面的迁移和应用步骤启动。新空站点首次初始化会生成示例内容和账号，对外开放前需更改密码或停用不需要的账号。
- 本地源码版从仓库根目录构建 `backend/`、`frontend/` 和 `nginx/`。构建参数 `GO_IMAGE` 和 `NODE_IMAGE` 可指定同版本镜像，需有[后端](backend/Dockerfile)与 [Nginx](nginx/Dockerfile) 基础镜像的拉取权限。源码版使用本地 `MYSQL_IMAGE` 和 `MIGRATION_MODE`，详细命令见 [README](README.md)。
