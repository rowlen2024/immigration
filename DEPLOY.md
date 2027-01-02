# 部署指南

**生产服务器的 `/root/workspace/immigration/docker-compose.yml` 对应仓库的 [docker-compose.deploy.yml](docker-compose.deploy.yml)。** 仓库中同名的 [docker-compose.yml](docker-compose.yml) 用于源码开发，复制到生产机可能让 MySQL 重新接入旧数据卷。

## 选择部署方式

生产的 `release-backups/` 仅保留最近两次经验证的应用发布备份。[历史发布和备份指纹](docs/归档/发布与备份记录.md)仅供核对，历史文件可能已轮换。发布成功后先核对两套备份的校验和、SQL 完成标志、归档可读性、挂载及发布前后数据，再持有发布锁逐项清理更早的发布目录。共享上传归档可能通过硬链接复用，不得截断或覆盖。保留运行数据卷、凭据卷、独立密钥备份、证书、发布记录和锁文件。

| 场景 | 配置文件 | 数据库与文件 |
| --- | --- | --- |
| 生产镜像版 | 仓库 `docker-compose.deploy.yml` → 服务器 `docker-compose.yml` | MySQL 8.4.13，外部卷 `immigration_mysql84_data`，上传目录 `/root/workspace/immigration/uploads` |
| 本地源码版 | 仓库 `docker-compose.yml` | MySQL 8.4，本地卷 `mysql84_data`，宿主机端口 3307，上传目录 `./backend/uploads` |
| 本地前端联调 | 源码版叠加 [docker-compose.local.yml](docker-compose.local.yml) | 额外映射后端至 `127.0.0.1:8080` |

两份主配置使用相同的容器名。生产机不要运行仓库的 `make up`、源码版 Compose 或本地联调配置。开发步骤见 [README](README.md)。

## 配置镜像、环境和入口

生产 Compose 项目名为 `immigration`，只对外发布 Nginx 的 80 和 443 端口。

| 服务 | 仓库部署模板 | 发布时核对 |
| --- | --- | --- |
| MySQL | `mysql:8.4.13` 及文件中的 SHA-256 镜像摘要 | `mysql84_data` 声明为 `external: true`，实际卷名 `immigration_mysql84_data`，容器目录 `/var/lib/mysql` |
| 后端 | `immigration/immgration:v2.11.1` | 上传目录和独立的 `/app/ai-secrets` 卷可写，`MIGRATION_MODE: check` |
| 前端 | `immigration/immigration_frontend:v2.11.0` | `BACKEND_URL=http://backend:8080` |
| Nginx | `immigration/immgration_nginx:v2.4.1` | `/etc/ssl/cert:/etc/ssl/cert`，官网和后台各用一套证书 |

表中应用镜像省略了私仓域名，仓库名沿用线上拼写。发布新版本时只更新相应服务的 `image`，保留其他服务的版本，记录新旧镜像摘要。应用与 Nginx 可以独立发布。镜像、数据卷和后端迁移模式直接写在生产 Compose 文件中，修改 `.env` 里的 `RELEASE_TAG`、`MYSQL_IMAGE` 或 `MIGRATION_MODE` 不会改变它们。

服务器保留原有 `.env`，首次配置参考 [.env.production.example](.env.production.example)，建议文件权限为 `600`。Compose 默认读取当前目录的 `.env`，执行前检查 shell 中是否有同名变量覆盖。若从仍跟踪 `.env` 的 Git 版本更新，先将文件安全备份到仓库外，更新后检查并按需恢复。曾提交的真实凭据应单独轮换。

| 环境变量 | 说明 |
| --- | --- |
| `MYSQL_ROOT_PASSWORD`、`MYSQL_DATABASE`、`MYSQL_USER`、`MYSQL_PASSWORD` | 首次初始化 MySQL。后端通过 `mysql:3306` 连接，Compose 把应用账号和库名映射到 `DB_*`。已有卷的账号密码需在数据库中同步修改。 |
| `JWT_SECRET`、`JWT_ACCESS_EXPIRY`、`JWT_REFRESH_EXPIRY` | 设置独立随机密钥。两份主 Compose 文件的令牌有效期回退值为 `24h` 和 `168h`。 |
| `CORS_ORIGIN` | 填写一个允许的来源，包含协议和非默认端口。项目中间件直接将该值写入响应头。 |
| `SMTP_HOST`、`SMTP_PORT`、`SMTP_USERNAME`、`SMTP_PASSWORD` | 可选。两种部署方式均传入 SMTP 配置。发信还需在网站设置填写[通知邮箱](docs/咨询邮件通知.md)。 |

### 域名与代理

- [Nginx 配置](nginx/nginx.conf)从 `/etc/ssl/cert/` 加载官网 `northstarvisa.com.pem`、`northstarvisa.com.key` 和后台 `admin.northstarvisa.com.pem`、`admin.northstarvisa.com.key`。生产机使用宿主机同名目录。本地源码版从 `./cert` 只读挂载，启动前需备齐两组本地证书和私钥。
- Nginx 将页面转发至 `frontend:3000`，将 `/api/` 与 `/uploads/` 转发至 `backend:8080`。官网 HTTPS 上的 `/admin` 和 `/admin/*` 返回 410。
- 独立后台登录地址为 [https://admin.northstarvisa.com/admin/login](https://admin.northstarvisa.com/admin/login)。HTTPS 根路径跳转到 `/admin`。80 端口只直接提供 HTTP-01 验证文件，其他请求以 308 跳到后台 HTTPS 并保留路径和查询参数。根域名启用 HSTS 并覆盖子域名，登录响应的刷新 Cookie 带 `Secure` 标记。
- 更换域名时同步检查 Nginx 的主机名、跳转和证书，以及 [Nuxt 站点地址](frontend/nuxt.config.ts) 和 [robots.txt](frontend/server/routes/robots.txt.ts)。
- 升级项目可见范围规则时，先更新后端，再替换所有前端实例。清除旧版本在 CDN 或反向代理中的公开 HTML、项目相关接口和站点地图缓存，确认代理遵守 `Cache-Control`。项目下架后核对详情 404、首页、列表、导航、对比和站点地图。动态 HTML 逐次渲染，发布后观察后端负载和首屏耗时。上传文件仍使用独立的缓存策略。

### 后台证书续期

首次签发、临时验证入口、安装部署脚本以及公网指纹核对见[后台免费 HTTPS 证书申请与续期](docs/后台证书申请与续期.md)。

生产宿主机的 Certbot 使用 [HTTP-01 验证](https://letsencrypt.org/zh-cn/docs/challenge-types/)和 `/etc/ssl/cert/acme-webroot`。保留公网 80 端口及 `/.well-known/acme-challenge/` 的静态文件路由。首次部署新主机时先用可用的 HTTP 入口提供该路径，签发并安装两组证书后再启动完整 HTTPS 配置。

`certbot.timer` 定期检查。续签成功后，`/etc/letsencrypt/renewal-hooks/deploy/immigration-admin` 执行[部署脚本](scripts/deploy-admin-cert.sh)，核对域名、证书链和密钥配对，复制后台完整证书链及私钥，检查并重载 Nginx。脚本由 root 管理，权限 `700`，只处理后台域名。迁机时受限备份并恢复 `/etc/letsencrypt/` 和 `/etc/ssl/cert/`，保留符号链接和权限。官网证书单独维护。

在宿主机用 root 执行下列检查。当前 Certbot 版本的续期演练不会调用部署脚本。需要单独验证部署脚本时，最后一条命令使用现有正式证书并重载入口。

```bash
systemctl list-timers certbot.timer
certbot certificates --cert-name admin.northstarvisa.com
certbot renew --cert-name admin.northstarvisa.com --dry-run --no-random-sleep-on-renew
RENEWED_LINEAGE=/etc/letsencrypt/live/admin.northstarvisa.com /etc/letsencrypt/renewal-hooks/deploy/immigration-admin
```

### 后台操作日志

- [000066](backend/database/migrations/000066_operation_logs_permission.up.sql) 复用现有 `operation_logs` 和时间索引，仅新增 `operation_logs:read` 权限及管理员默认授权。升级后刷新后台和旧授权表单，检查「系统设置 → 操作日志」及普通账号访问限制。四个 AI 入口已移到「AI 管理」，路由和权限不变。
- **首次启动新版 HTTP 服务前备份旧日志。** 启动时及之后每 24 小时按自然月回推三个月，每批删除最多 500 条过期记录，包括旧网站设置记录。失败时告警，下次重试。单独执行迁移或检查不会触发清理。政策知识库事件表不参与。
- 内网 Compose 由 Nginx 覆盖 `X-Real-IP`，后端启用 `TRUST_REAL_IP=true`，仅当直连地址为私网地址时采用该头。必须限制后端只接收可信代理请求。直连开发默认关闭，使用连接来源 IP。客户端系统和浏览器根据 User-Agent 识别，仅供参考。
- 只回退应用可保留新增权限及日志。需要撤销权限时，先备份相关授权，停写并执行[下行 SQL](backend/database/migrations/000066_operation_logs_permission.down.sql)，同步移除对应上行文件登记。角色和个人对此权限的授权会级联删除，再升级需重新核对。超期日志只能从备份恢复。

### 文案助手的部署与恢复

- 先备份并核实可恢复，再按下方流程迁移。新装核对 `000034` 至 `000065` 的迁移登记、两项 SEO 技能、政策纠错 v1 和未发布优化草稿、内置 SEO v2 及管理员的七个 AI 权限。新装模型和定时监测默认停用。
- `000045` 新增原文基线、栏目、队列及全局调度表，旧来源间隔不足 24 小时的提升到 24 小时。升级前暂停监测和内容写入，旧实例全部退出。如另行批准从清单重建，可按[知识库切换步骤](docs/政策清单/清单维护与切换.md)在受控环境用同一版代码和 Poppler 重新采集、预览并执行一次事务替换。只有明确执行 `policy-rebuild -apply` 才清除旧库及历史，旧文章保留并按需标记待核。下行迁移不恢复旧库。核对现行政策和来源数量、授权、复核队列与错峰时间后再开放写入。禁止将正文快照、旧清单、数据库或凭据复制进应用镜像。
- 「AI 管理 → [AI 政策监测](frontend/pages/admin/ai-policy-settings.vue)」独立保存，不需要网站读取权限。首次保存前采用下列五个环境变量。保存后按 `ai_policy_settings` 表完整快照运行，空列表、关闭开关和零额度均生效。请求与定时任务按次读取，服务启动即运行一次监测循环，之后通常每分钟检查。涉及 `000048` 至 `000050` 的发布先按[配置迁移与回退](#配置迁移与回退)操作。
- `AI_POLICY_SOURCE_URLS` 用空格分隔完整官方 HTTPS 资源，`AI_POLICY_SOURCE_PREFIXES` 可选具体栏目子目录，必须以 `/` 结束，禁止主机根目录。后台也支持每行一条。两者仍受认可的官方域名及公网请求限制。定时监测（初值 `AI_POLICY_MONITOR_ENABLED=false`）开启后，还需在「AI 政策知识库 → 监测来源」登记并启用来源。默认每周一次，跨实例至少间隔五分钟。手动检查保留同一来源五分钟冷却。不要另配定时批抓。
- `000047` 清理早期开发版本的逐批授权表 `ai_policy_verifications`。新版核验统一写入 `ai_policy_maintenance`。已应用早期版本的环境须先备份，回退脚本不还原旧记录。新装不创建该表。
- `000046` 增加版本核验、公告入库进度、暂停状态和来源入库选择。普通升级保留已发布政策和版本历史。启用新版本后，系统发布记录使用账号编号 0 及独立核验标记。降级前停用监测并备份新增的核验状态，旧程序不认识系统发布和阻断，禁止直接混跑。回退需恢复升级前一致的版本、引用及相关表。
- 自动维护（初值 `AI_POLICY_AUTO_REVIEW=true`）跟随定时监测生效。关闭自动维护时，仍按计划采集并停用存在实质疑点的旧依据，暂停自动核验与发布。每日自动模型请求上限（初值 `AI_POLICY_MODEL_DAILY_LIMIT=10`）设为 0 时只自动核验依据未变的政策。自动任务同时受站点限额约束。已核依据未变不收费，单项更新通常需 2 次请求。独立文件提取 1 次，每项独立核对 1 次，无新增也需独立确认。跨文件替代另需 2 次请求，失败请求也可能计费。上线前核对网关、额度、监测范围和历史配置。
- [000053](backend/database/migrations/000053_policy_discovery.up.sql) 为 `ai_policy_intakes` 增加单次分析修订号 `queued_revision` 与待核事项 `discovery_queue`。升级前备份并停止旧应用，迁移后执行只读检查，同步升级前后台。原有授权和用途不变，已关联普通原件在正文变化时也会分析新增事项。先在隔离环境验证队列、运营权限及模型用量，再核对线上诊断和状态。回退前关闭监测、停写并备份队列和已发布版本，避免新旧任务并行。旧应用不能续跑多事项进度，[回退脚本](backend/database/migrations/000053_policy_discovery.down.sql)删除两列前需确认已无待处理任务且有可恢复备份。
- 首页写权限仅支持七个展示区块。维护政策监测须同时具备 `ai:policy`、`ai:policy-publish`、`ai:manage`。配置迁移后缺行或损坏应从最近的有效快照恢复，不能通过删除记录或重置为初始状态恢复服务。
- 两份 Compose 均将独立卷 `ai_secrets` 挂至后端 `/app/ai-secrets`。直接从 `backend/` 运行时使用 `backend/ai-secrets/`。第一次保存凭据时生成 `master.key`。数据库保存密文，密钥另行受限备份，不放入镜像、上传目录、仓库或前端。不要删除密钥卷或在没有对应密钥时恢复旧库后直接启用。镜像替换或跨主机恢复后核对卷、目录权限和密钥配对。
- 线上后台通过 HTTPS 录入 Token、测试、保存和启用。模型网关的传输协议独立配置。网关使用 HTTP 时，每次调用的 Token 和请求材料以明文传输。设置页会分别提示后台和网关的 HTTP 风险。
- `000040_add_ai_use_proxy.up.sql` 为 `ai_model_settings` 增加 `use_proxy`，已有连接默认直连，并保留启用状态和密文。先迁移，再更新后端和后台，最后按需[选择渠道和网络](#模型渠道与网络配置)。回退镜像前先停用新渠道，保留该列。执行 down 会丢失代理选择，再升级后应重新选择并测试。
- 在「AI 管理 → AI 模型设置」用固定虚构材料测试后启用，先用虚构内容完成三个场景的验收。单次模型请求可设为 1–480 秒，新装默认 10 秒，升级保留原值。政策纠错和技能试跑现在与 SEO、政策提取、自动核验共用这项设置。如需等待 8 分钟，请在模型设置中保存 480 秒。核对模型网关及其上游的请求时限，正式任务异步执行，技能试跑使用下述事件流。
- 更新[后台 Nginx 配置](nginx/nginx.conf)时一并部署代理变更，检查配置并确认已生效。连接测试、同步 SEO 技能测试、SEO 任务单步、政策草稿提取和单次来源检查的后端响应写入时限均为 485 秒。后台 Nginx 对这五条路径设置 `proxy_read_timeout 488s`，[浏览器每次等待上限](frontend/utils/ai-timeout.ts)为 490 秒，包含响应体读取时间，超时不自动重试。若另有代理，核对这些路径的读取超时，避免在模型返回前被中断。政策纠错技能测试使用同一技能路径，以事件流持续返回进度，10 秒一次心跳，逐次刷新写入期限。反向代理需允许流式传输，保留服务端的 `X-Accel-Buffering: no` 行为。
- 默认单账号并发 1、每分钟 5 次、每日 30 次，纠错、SEO 优化、手动提取政策和技能测试共享，按北京时间计日。连接测试单独每分钟最多 3 次。SEO 任务、采用凭证、模型试连凭证、正在执行的技能测试请求号、分钟及并发限制在单进程内维护，扩容到多副本前须改用共享状态。每天的用量和 SEO 技能的必测凭证保存在数据库。政策纠错测试内容随请求释放。
- 故障时先停用模型。凭据卷缺失或不匹配会阻止使用旧凭据，可恢复对应密钥，或明确清除凭据后重新录入并测试。恢复旧纠错报告和运行断点需要原密钥。技能回滚用后台版本历史。

### 模型渠道与网络配置

全站共用一套生效连接。直接使用公网时可留空以下两项。需要代理或内网时，在部署目录已有的 `.env` 中设置相应变量。以下为同机 Docker 示例，实际值取决于后端网桥、宿主机发布端口和代理监听地址。

```dotenv
AI_OPENAI_PROXY_URL=http://172.20.0.1:7890
AI_SUB2API_INTERNAL_BASE_URL=http://172.18.0.1:18080/v1
```

两份 Compose 模板均只将模型渠道和政策监测环境变量传给后端。升级时同步新的 [Compose 部署模板](docker-compose.deploy.yml) 中的 `backend.environment`，保留服务器原有变量，按下方流程更新镜像和迁移。已使用新版镜像时，修改变量后运行 `docker compose -f docker-compose.yml up -d --no-deps --force-recreate backend`，按发布流程检查并重载 Nginx。仅重启旧容器不会更新环境变量。直接运行 Go 后端时，在启动环境或 `backend/.env` 设置后重启进程。

- **OpenAI（GPT）** 使用 [OpenAI API Key](https://developers.openai.com/api/docs/quickstart) 和支持 [Chat Completions](https://developers.openai.com/api/reference/resources/chat/subresources/completions/methods/create/) 的模型 ID。API 与 ChatGPT 订阅分别计费。基址固定为 `https://api.openai.com/v1`。在后台选择「直连」或「服务器代理」。代理须支持 HTTP CONNECT，地址可用 HTTP 或 HTTPS，可选用户名和密码，特殊字符须按 URL 编码。不要把 API Key 放入代理 URL。服务器配置有效只表示格式通过，需测试实际连通性。代理不可用时不会自动直连。
- **Sub2API** 使用网关签发的 Token。保留公网 HTTP(S) 基址及端口 1–65535，例如 `https://gateway.example/v1`。需要内网时点击「使用内网基址」。服务器仅接受一个使用私网 IP 和 `/v1` 路径的 HTTP(S) 基址，按规范化后的协议、IP、端口和路径精确匹配。容器内的 `127.0.0.1` 指向容器本身。示例通过后端所在 Docker 网桥的宿主机地址，访问已发布的 Sub2API 端口，不必修改服务所属网络。仅在可信网络内使用明文 HTTP。取消或更换预设后，旧内网地址会被拒绝。Sub2API 到上游模型的代理由该网关管理。
- **上线检查** 先确认两项地址在后端容器内可达。可用 `docker compose -f docker-compose.yml exec -T backend wget -T 5 -O /dev/null http://172.18.0.1:18080/health` 检查示例网关。网桥重建后要重新核对 IP。两条渠道都由后端追加 `/chat/completions`，不继承系统代理，不跟随重定向。核实模型支持非流式中文 JSON 和当前令牌授权，确认费用及材料留存策略。
- **切换** 在「AI 管理 → AI 模型设置」录入凭据，先「测试连接」，再保存。切换渠道或基址必须重新输入对应凭据，保存会替换原连接，切回时也须重新输入。仅切换推理强度或 OpenAI 代理可保留密钥，仍须重测。只改后台选项无需重启。切换推理强度、模型、渠道、代理、更换凭据或停用会使未完成的纠错任务过期，未完成的政策纠错测试也会停止，SEO 技能发布前需重新测试。只调整限额或超时不影响这些任务和凭证。

### 配置迁移与回退

从第一阶段升级时按以下顺序操作。线上已有数据只在维护窗口处理。

1. **准备。** 暂停网站设置、政策监测、角色与个人授权编辑，保存草稿并关闭旧表单。停止旧后端实例和其他写入方，等在途任务退出，按[备份与回滚](#备份与回滚)备份数据库、配置与上传文件并验证恢复。核对 `home_configs` 的 `ai_policy_settings` 和 `site` 是否存在，留存受控的旧版本、角色和个人覆盖清单。先核实缺记录是否确实从未保存。
2. **迁移。** 按[应用更新](#3-核对迁移并更新应用)使用新后端执行 `migrate` 和 `migrate --check`，此时不要启动 HTTP 服务。依次执行 [000048](backend/database/migrations/000048_create_ai_policy_settings.up.sql)、[000049](backend/database/migrations/000049_create_site_settings.up.sql)、[000050](backend/database/migrations/000050_site_permissions.up.sql)。前两份迁移保留旧键，分别建立单例。SQL NULL 表示从未设置，已保存的 JSON、版本、操作人及时间原样复制。建表或登记中断可以重试，较新的快照不会被旧版本覆盖。检查命令核对登记、关键列，并按运行时逻辑解析两份新配置。
3. **核对。** 在首次切换和反向同步后分别运行下方查询。两行 `matched` 均应为 1，检查时不要打印配置原文。若上次迁移已产生新写入，两端可能合理不同，须核实修订历史后决定保留哪份，禁止直接覆盖新端。受保护的 `admin` 角色新增八项网站权限。普通角色与个人允许只保留基础资料，原个人拒绝按读写分别继承到四个新组。对照升级前后的有效权限，核实所需的 [SEO、集成、通知和规范域名授权](docs/接口契约.md#网站设置分组)，缺少的逐项授权。
4. **切换。** 校验通过后在同一窗口更新前后台，要求旧网站、用户及角色表单重新加载。核对监测范围与额度、官网响应、图片引用、缓存和通知地址，再恢复编辑。未保存监测仍沿用环境值，切换前先核对实际运行环境。

```sql
SELECT 'policy' AS scope, s.revision,
       (s.id IS NOT NULL AND (s.config_value <=> h.config_value) AND
        (h.id IS NULL OR (s.created_at = h.created_at AND s.updated_at = h.updated_at))) AS matched
FROM (SELECT 1 AS id) b LEFT JOIN ai_policy_settings s ON s.id = b.id
LEFT JOIN home_configs h ON h.config_key = 'ai_policy_settings'
UNION ALL
SELECT 'site', s.revision,
       (s.id IS NOT NULL AND (s.config_value <=> h.config_value) AND
        (h.id IS NULL OR (s.created_at = h.created_at AND s.updated_at = h.updated_at)))
FROM (SELECT 1 AS id) b LEFT JOIN site_settings s ON s.id = b.id
LEFT JOIN home_configs h ON h.config_key = 'site';
```

**回退至第一阶段。** 先暂停后台网站读写、权限编辑及监测，停掉全部新旧写入方并备份最新数据，用新版本 `migrate --check` 核对快照。旧程序忽略分组授权，恢复旧版整站权限可能扩大访问范围。先保持相关入口关闭，确认每个旧站点读写授权均可接受后再开放。不得从新权限推算旧授权。

- [000050 down](backend/database/migrations/000050_site_permissions.down.sql)保留新码、角色授权和个人拒绝。随后依次执行 [000049 down](backend/database/migrations/000049_create_site_settings.down.sql) 和 [000048 down](backend/database/migrations/000048_create_ai_policy_settings.down.sql)。使用有临时表权限的账号，在同一数据库连接内完整执行每个文件。遇错停止并执行 `ROLLBACK`，禁止忽略错误继续。
- 两个脚本分别将新快照同步至旧键，保留新表，确认值和时间相同后移除相应的迁移登记。重新运行上方查询并核对两条登记均已移除。确认旧程序将读取最新的关闭状态、空来源、零额度、站点设置与收件人，才能启动旧实例。旧端版本领先、同版异值、丢行或任何结果无法核实时继续停写并向前修复。再次升级会按旧端更高的修订号同步。

跨越 `000061` 时须按[模型配置迁移](#移除模型配置版本)恢复升级前的数据库、密钥和应用。跨越 `000057` 或 `000058` 的整版回退，请按[版本切换说明](#切换政策纠错和-seo-优化)恢复配套备份。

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

先核对镜像来源。模板中的应用镜像曾通过文件导入，版本和摘要见[发布记录](docs/归档/发布与备份记录.md#v211-生产备份核对)。确认私仓已有目标镜像再拉取，离线镜像按下方步骤导入。

使用私仓时只拉取变更的应用镜像，并记录镜像摘要。

```bash
docker compose -f docker-compose.yml pull backend frontend
```

离线发布可在与服务器架构一致的联网机器上拉取指定镜像，用 `docker image save` 打包，目标机执行 `docker image load -i images.tar` 后跳过拉取。普通应用发布无需拉取或重建 MySQL。

### 3. 核对迁移并更新应用

#### AI 政策纠错

[000055](backend/database/migrations/000055_article_corrections.up.sql) 和 [000056](backend/database/migrations/000056_correction_page_scope.up.sql) 创建纠错任务、报告、建议、引文四张表并绑定项目读取权限和文章级联删除。只应用过 `000055` 的测试实例，已有任务按需要项目读取权限处理。如遇孤立任务，迁移停止，应先核对备份及来源。

保留 `/app/ai-secrets` 原卷，否则无法恢复渠道密钥、报告与任务断点。纠错模型渠道须支持带联网工具的 Responses，并返回检索来源。正常引用不要求后端复取。局部补查需要后端能直接通过公网 HTTPS 读取[指定政府资料路径](backend/internal/policyfetch/evidence.go)，不使用模型代理、不跟随跳转。无法访问时保留原有疑点。补查关闭联网工具，每篇最多额外请求一次，正式纠错和技能试跑共享进程内 4 个纠错名额。政策监测和知识库的来源授权、直连和 PDF 解析要求保持不变。仅测试普通聊天不能证明联网可用。需要实际探测时，在后端目录用 `go build -tags nodynamic -o correction-probe ./cmd/correction-probe` 构建对应主机架构的独立工具，在具备相同网络、配置及密钥挂载的临时后端容器运行 `./correction-probe -confirm-model=<当前模型ID>`。固定合成问题，要求一次请求中看到已完成的检索事件、对应来源链接和 AI 短引。最多 1 次真实请求，计入系统账号 0 的当日用量。工具不接收文章与用户输入，不写任务和报告。

**全文核查版本**　切换前让在途正式任务和临时试跑结束。新断点使用单独的协议标识。按下方[技能升级说明](#接入政策纠错技能)导入团队草稿，在「AI 技能管理 → 政策纠错」核对差异、同稿试跑后人工发布。保存草稿或发布版本均不会自动重查。上线前在隔离环境将模型请求超时设为 480 秒并复验曾超时的原稿，核对队列续租、取消和事件流。

建议表在现有 `decision` 列中区分 `selected` 与 `saved`，旧的 `accepted` 缺少保存凭据。前后端应配套切换。回退时同时恢复兼容的服务和技能版本，旧服务不识别新的内部决定值。保留新记录和实际已保存的稿件，不要通过覆盖文章或批量重置决定来回退。

生产切换时使用验证过的同一对应用镜像。若走离线导入，按部署标签核验文件和镜像 ID，使用 `--pull never`。同时保留当前服务器配置、网络、密钥、数据卷和 Nginx 标签。回退前先停新后端。只有表结构和数据都兼容时，才能单独恢复旧前后端镜像和配置。跨越 `000057` 或 `000058` 时，按[版本切换说明](#切换政策纠错和-seo-优化)核对新增数据并恢复升级前的数据库备份。不要在线执行纠错表的 down 文件，它们会丢失项目权限标记或纠错数据。任务入库后能在租约到期后恢复，SEO 建议仍是进程内任务。上线核对[政策纠错接口和权限](docs/接口契约.md#ai-政策纠错)、站内检查的个人纠错统计和筛选、文章历史记录、草稿纠错、文章编辑、未登录拒绝、官网和已有内容指纹。工作台合并纠错入口时先更新后端，再更新前端。旧前端仍可调用任务查询接口，新前端需要站内检查返回最新状态并支持提交前的任务编号校验。

#### 切换政策纠错和 SEO 优化

1. 提醒编辑保存草稿，结束在途操作，暂停监测并停止旧后端和其他写入方。完整备份数据库、上传目录及密钥卷，核实可恢复后按完整文件名顺序应用迁移。
2. 跨版本升级会执行 [000057](backend/database/migrations/000057_retire_article_rewriting.up.sql)，清除旧审核历史及改写技能，并升级内置 SEO 规则。[000058](backend/database/migrations/000058_retire_article_creation.up.sql) 删除创作、审核和修订技能的草稿、版本与依赖，清理旧测试凭证。`ai:body` 更新为「使用 AI 政策纠错」。保留政策知识库、来源、监测配置、历史文章引用以及全部角色和个人授权。监测设置移除仅供旧写作检索使用的 `embed_model`，旧快照中的该项会被忽略。
3. 同步切换前后台及 Nginx，刷新已打开的后台页面。核对管理员拥有 `ai:seo`、`ai:body`、`ai:manage`、`ai:skills`、`ai:publish`、`ai:policy` 和 `ai:policy-publish`。核对「通用文案规范」和「SEO 优化」的生效版本及草稿。自定义规则应要求通读全文、忽略营销干扰并保留适用条件。升级后发布草稿需重新完成三个场景的必测。
4. 核对已有文章、搜索字段、纠错报告与每日用量。对照原有授权范围、来源状态和自动维护额度，按升级前的开关恢复监测。验证工作台跨页查重、批量纠错和 SEO 建议，并确认单独保存 SEO 不修改正文。
5. **整版回退需要还原升级前的数据库备份和配套应用。** 切换前先保存新增数据。只执行降级脚本或只换旧镜像，都无法还原已删除的技能、草稿和测试凭证。

#### 推理强度与 SEO 技能升级

1. 停写前让在途任务和技能测试结束，备份数据库、密钥及应用。重新构建后端，升级前后台并运行 `migrate --check`，核对两项新列及迁移登记。
2. [000064](backend/database/migrations/000064_model_reasoning_effort.up.sql) 在模型设置增加 `reasoning_effort`。选择「按任务使用默认值」时，政策纠错和纠错技能试跑使用极高强度（`xhigh`），SEO 等其他请求沿用模型默认值。更换强度时进入「AI 管理 → AI 模型设置」，先测试连接再应用。试连使用 Chat Completions。若使用政策纠错，还应在技能管理中用一份测试材料验证 Responses 联网核查。较高强度可能增加等待时间和用量。
3. [000065](backend/database/migrations/000065_seo_skill_instructions.up.sql) 把以往由程序注入的编辑方法存到已有通用与 SEO 版本的 `legacy_instructions`。不切换生效版本、不替团队发布或覆盖已有草稿。核对两份生效文档与草稿的差异，尤其留意升级前的未发布稿。后续可直接在技能管理中编辑整份规则。新套件为 5，每项分别试跑普通页、新闻、类目并确认发布。任一项发布后，另一项需要按最新依赖重测。
4. 若仅调整文案，可在技能管理中回滚。应用回退前先停写并备份。已有套件 5 发布或回滚记录时，使用同一批升级前数据库、应用和密钥备份恢复。否则，在停写前将推理强度切回「按任务使用默认值」，再按 [000065 down](backend/database/migrations/000065_seo_skill_instructions.down.sql)、[000064 down](backend/database/migrations/000064_model_reasoning_effort.down.sql) 的顺序执行并切回旧应用。脚本会拒绝删除已被新发布使用的版本字段或非默认强度。

#### 接入政策纠错技能

1. 升级前暂停提交，确认旧纠错任务和活动断点已处理完毕。备份数据库、配套应用与模型密钥卷并验证恢复。重建后端以包含最新只读结构检查。先用新后端执行 `server migrate` 和 `server migrate --check`，再切换统一编辑页，刷新旧后台。
2. [000062](backend/database/migrations/000062_policy_correction_skill.up.sql) 新增正式任务的可空版本列，将默认权限名称更新为“编辑与测试 AI 技能”，不改写旧报告、SEO 版本、草稿与凭证。首次生成政策纠错 v1 和基于它的未发布优化草稿。v1 将原核查与终审的检索、判断、时效、统计口径及全文一致性要求合并为完整文档。当前版本一次提交完整技能与全文，原有阶段要求在同一答复中自校。提示词顺序和上下文发生变化，模型输出可能不同。
   [000063](backend/database/migrations/000063_policy_full_text_draft.up.sql) 仅更新 000062 生成且内容和修订号均未变的政策草稿，修订号由 1 变为 2。不改变表结构，不发布、不重查，不覆盖已保存、清空或发布过的草稿。如有团队改稿，可参考迁移中的 Markdown，在后台手动合并后试跑。撤回请先停写并备份，[000063 down](backend/database/migrations/000063_policy_full_text_draft.down.sql) 仅移除登记，保留兼容的技能数据。需要还原草稿原文时从升级前备份恢复。再升级不会重复覆盖已更新的草稿。
3. 复核旧报告显示接入前固定规则，新任务和合成探测均显示生效版。核对旧 SEO 规则和 Markdown 混用、原凭证、两种取稿权限及共享计量。政策纠错的“测试技能”仅在当前页面内对照，不存储结果。检查停止、断流和服务重启后不会自动重测。正式任务仍支持断点重领。
4. 审核效果需要调整时，优先用版本历史回滚技能。应用回退前停写、处理在途任务，保留新数据及密钥。有 Markdown 规则时只回到兼容应用。跨越格式边界须恢复已演练的同一批数据库、密钥和旧应用备份。[结构回退脚本](backend/database/migrations/000062_policy_correction_skill.down.sql) 仅用于尚无绑定任务的隔离演练，保留技能和版本数据，不能使旧应用读懂新文档。

#### 移除模型配置版本

[000061](backend/database/migrations/000061_remove_model_settings_version.up.sql) 删除模型设置、技能发布记录和纠错任务上的模型配置编号，清理测试凭证中的编号。保留当前连接和加密凭据、技能版本和草稿、纠错报告及每日用量。草稿的旧测试凭证失效，发布前需重新测试。

1. 停止旧后端和其他写入方，备份数据库及配套密钥卷。使用新后端按[迁移流程](#执行迁移)执行 `server migrate`。旧报告和运行断点需要原密钥卷，[迁移程序](backend/internal/database/correction_binding.go)会在删列前重新加密。不要单独执行 SQL。密钥不符、密文损坏或列定义异常时保持停写，核对错误和备份后重跑。
2. 运行 `server migrate --check`，同步切换前后台并刷新后台页面。核对已保存的连接、启用状态、限额、历史报告和技能草稿。旧连接上已过期的纠错任务需要重新发起。
3. **回退须恢复升级前的数据库、原密钥卷和配套应用。** 先保留升级后的新增数据。[降级脚本](backend/database/migrations/000061_remove_model_settings_version.down.sql)无法重建历史编号和旧加密绑定。

#### 索引和外键迁移

[000059](backend/database/migrations/000059_deduplicate_indexes_and_foreign_keys.up.sql) 清理旧模型重复建立的 16 个单列索引和 3 个外键，保留项目优势和关联资讯的级联删除。[000060](backend/database/migrations/000060_align_legacy_schema.up.sql) 将旧程序实际使用的列、索引和外键纳入 SQL 管理。已符合目标定义的表不改动。这两份迁移不增删业务记录。跨越 `000058` 时仍须执行上方的技能清理与验收步骤。

1. **停写和比对。** 确认备份能恢复，保留旧后端镜像，停止旧版自动迁移。按[结构核对](docs/数据库测试.md#索引和外键核对)保存目标库登记、索引和外键，与目标镜像及配套源码逐个比对完整文件名。保存[历史引用数量](docs/数据库测试.md#历史项目引用盘点)。迁移账号需要临时表和改表权限，给大表和元数据锁预留发布窗口。
2. **升级。** 按下方[执行迁移](#执行迁移)操作。若报 `ck_000059_expected_definition` 或 `ck_000060_known_definition`，对应文件在改表前发现未知定义。核对 `SHOW CREATE TABLE` 与脚本清单。补建外键遇到孤立记录会失败，按报错的表和约束核实来源，另行审核修复。MySQL 改表会隐式提交，失败时保持停写，核实已完成的表，排障后重跑未登记的迁移。不要手工补登记或关闭外键检查。
3. **验收。** 比较结构、迁移登记和业务记录。`project_news.page_id` 的支撑索引名为 `fk_project_news_page`，保留的级联外键名为 `fk_pn_page`。核对历史任务的项目权限、原稿可见范围和里程碑数量。删除级联及回滚测试仅在独立库做。已登记但只读检查仍有结构偏差时停止发布，核实异常对象并用经审核的增量 SQL 修复。
4. **仅适用于尚未执行 `000061` 且退回配套的 `000059` 或 `000058` 版本。** 停写并备份当前状态。执行 [000060 down](backend/database/migrations/000060_align_legacy_schema.down.sql) 撤销登记，保留旧程序需要的结构和时间精度。若退到 `000058`，再执行 [000059 down](backend/database/migrations/000059_deduplicate_indexes_and_foreign_keys.down.sql)。只用目标旧版后端运行 `server migrate` 和 `server migrate --check`，退到 `000058` 时旧模型会重建其重复索引与外键。比对回退前留存的旧版结构和数据。跨越 `000058` 或 `000057` 回退，必须恢复对应备份和配套应用。

#### 历史引用升级

[000051](backend/database/migrations/000051_page_policy_body_digest.up.sql) 为 `page_policy_refs` 增加 `body_digest`。先提醒编辑保存本地草稿、结束在途任务。SEO 任务和采用凭证仅保存在单个进程，重启后失效。按下述步骤先迁移、后切换后端和前端，同步更新[巡检和推送脚本](docs/官网搜索优化与验收.md#生产定时巡检与推送)。检查仅改 SEO 的待复核提示、旧记录和政策撤回，确认两种站点地图只保留 `/about`。原有记录默认空摘要，首次仅改 SEO 时按锁定的整稿摘要确认是否可补录，无需全表重算。

#### 执行迁移

仅运行后端迁移命令。[三份 SEO 一次性修复 SQL](docs/官网搜索优化与验收.md#历史数据修复)会改写已有内容或网站配置，不随应用发布执行。旧媒体 SQL 只供[历史核对](docs/归档/发布与备份记录.md#旧媒体-sql)。

先按[备份与回滚](#备份与回滚)保存可恢复的数据库和文件备份。用新后端镜像检查 [SQL 迁移](backend/database/migrations)的完整文件名登记及关键列。

```bash
docker compose -f docker-compose.yml run --rm -T --no-deps --pull never backend ./server migrate --check
```

检查通过时跳过写库步骤。检查失败时先查明原因。**只有确认有待执行迁移且已停写并备份**，才执行以下两条命令。第一条只按完整文件名应用未登记的升级 SQL。第二条只读核对登记、关键列、索引、外键和配置快照，另需检查结构变化、回填对照及有效授权。登记表定义与结构检查 SQL 在构建时嵌入二进制，必须使用同一版本的程序和迁移目录。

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

健康接口不查询数据库。还要核对项目列表、详情首屏、导航、已上传图片及独立后台。按 [SEO 发布后验收](docs/官网搜索优化与验收.md#发布后验收)核对站点地图与安全响应头。日常发布无需执行 SEO 数据修复脚本。复查第 1 步的实际数据卷和数据库版本。出现 502 时检查服务日志。

新版后端只为新上传的图片生成 WebP。历史图片不会随发布自动转换，无需新增数据库迁移。前后端切换后按[历史图片补生成](docs/媒体上传与图片变体.md#历史图片补生成)核对磁盘余量、备份、预演和转换。旧 JPEG 在缓存及回滚窗口结束后单独评估清理。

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

- **[SEO 定时任务](docs/官网搜索优化与验收.md#生产定时巡检与推送)** 的脚本、定时配置和推送记录在网站工作目录的 `seo/` 下。迁移主机时恢复该目录与 systemd 链接，保留最新的 `seo/state/`，避免重复提交。
- **应用回滚**先检查旧应用与现有表结构和数据的兼容性。跨越 `000064` 或 `000065` 时先核对[推理强度与 SEO 技能升级](#推理强度与-seo-技能升级)。跨越 `000062` 时遵循[技能切换与回退](#接入政策纠错技能)。跨越 `000061` 时先按[模型配置迁移](#移除模型配置版本)恢复配套备份。跨越 `000057` 或 `000058` 时按[版本切换说明](#切换政策纠错和-seo-优化)一并恢复数据库。尚未执行 `000061` 且仅退回 `000059` 或 `000058` 时按[索引和外键迁移](#索引和外键迁移)处理登记和旧模型，其他兼容版本可以只恢复应用镜像。保留 MySQL 8.4 的镜像摘要和外部卷声明。不要直接恢复升级前的整份 Compose。
- **数据库回滚**需单独安排停写、核对升级后新增的咨询和后台修改、验证数据恢复。原卷 `immigration_mysql_data` 停留在切换前的 8.0.27，不能直接切回。不要让 8.0 打开 8.4 的卷。
- 普通停机使用 `docker compose -f docker-compose.yml stop`。保留两个数据库卷，不要用 `down -v` 或卷清理命令排障。

### 数据库版本升级

更换数据库版本前，先按[数据库测试指南](docs/数据库测试.md)演练，在独立卷恢复并比对数据，验证真实应用镜像，再安排最终停写备份与切换。参考 [MySQL 支持的升级路径](https://dev.mysql.com/doc/refman/8.4/en/upgrade-paths.html)。

### 新主机与源码部署

- 生产配置引用已经存在的外部卷。迁移主机时先在隔离环境准备并恢复 8.4 数据、上传目录、证书和 `.env`。核对镜像与挂载后先启动 MySQL，再按上面的迁移和应用步骤启动。新空站点首次初始化会生成示例内容和账号，对外开放前需更改密码或停用不需要的账号。
- 本地源码版从仓库根目录构建 `backend/`、`frontend/` 和 `nginx/`。构建参数 `GO_IMAGE` 和 `NODE_IMAGE` 可指定同版本镜像，需有[后端](backend/Dockerfile)与 [Nginx](nginx/Dockerfile) 基础镜像的拉取权限。源码版使用本地 `MYSQL_IMAGE` 和 `MIGRATION_MODE`，详细命令见 [README](README.md)。
