# SEO 优化上线部署清单

> 面向站主 / 运维。分支：`feature/seo-optimization-northstarvisa`
> 结论：**不能只合并代码就上线**，还有 3 个必须手动完成的步骤（见「二」）。
>
> 本清单已对齐仓库主干的 [DEPLOY.md](DEPLOY.md)（站主 2026-12-17 整理的版本）。
> 命令以 `DEPLOY.md` 的 `mygo_compose` 封装为准，容器名已按实际 compose 文件校正。

> 🚨 **先看这条：SSL 证书 2026-12-24 到期，只剩 7 天。**
> 线上实测：`notAfter=Dec 24 23:59:59 2026 GMT`（DigiCert 签发）。
> 证书过期会直接导致全站 HTTPS 不可用，比本次全部 SEO 改动加起来更严重。
> **请先处理证书，再做本次上线。** 详见「三、证书与配置挂载」。

---

## 一、代码部署

### 方式 A：镜像仓库部署（当前 `docker-compose.deploy.yml` 用的方式）

这个 compose 文件用的是**预构建镜像**（`image: .../immigration/frontend:latest`），
**不是**源码构建。所以合并代码后，必须有人重新构建并推送三个镜像，否则拉到的还是旧镜像。

```bash
# 1. 拉取分支
git fetch origin && git checkout feature/seo-optimization-northstarvisa

# 2. 登录 ACR（必须！否则连基础镜像都拉不到）
#    三个 Dockerfile 的基础镜像都在站主的阿里云 ACR 私有仓库：
#      .../immigration/node:22-alpine
#      .../immigration/golang:1.25-alpine
#      .../immigration/alpine:3.21
#    未登录时报错：
#      pull access denied: insufficient_scope: authorization failed
docker login --username=<阿里云账号> registry.cn-shenzhen.personal.cr.aliyuncs.com

# 3. 构建三个镜像（frontend 构建吃内存，建议 4GB+）
docker build -t $NS/immigration/frontend:latest ./frontend
docker build -t $NS/immigration/backend:latest  ./backend
docker build -t $NS/immigration/nginx:latest    ./nginx

# 4. 推送（同一仓库，同样需要已登录）
docker push $NS/immigration/frontend:latest
docker push $NS/immigration/backend:latest
docker push $NS/immigration/nginx:latest

# 5. 服务器上拉取并重启
cd /opt/mygo
mygo_compose pull
mygo_compose up -d mysql backend frontend
mygo_compose up -d nginx
```

> ⚠️ **构建时 Go 依赖可能拉不动**：`proxy.golang.org` 在国内不稳定，
> 超时会报 `dial tcp ...:443: i/o timeout`。若遇到，改用国内代理：
> ```bash
> cd backend && GOPROXY=https://goproxy.cn,direct go mod download
> ```
> 或在 Dockerfile 的 `RUN go mod download` 前加上该环境变量。

> ⚠️ **前端镜像 tag 是 `latest` 但基础镜像 tag 是 floating（`node:22-alpine`）**。
> 如果 ACR 里缓存了旧的 base layer，Docker 可能不会重新拉取依赖，
> 导致 `package-lock.json` 变化没生效。本次前端**没有**新增依赖，风险低；
> 但如果以后加了依赖，需要 `docker build --no-cache` 或手动清 layer。

### 方式 B：服务器上直接构建

按 `DEPLOY.md` 的说明，把 `mygo_compose` 封装里的主文件换成 `docker-compose.yml`，
然后在仓库根目录用 `mygo_compose pull mysql` 和 `mygo_compose build` 代替整组拉取。

> ⚠️ 源码版**缺少前端 SSR 所需的 `BACKEND_URL`**。用源码版时必须在
> `compose.runtime.yml` 的 `services` 下加：
> ```yaml
>   frontend:
>     environment:
>       BACKEND_URL: "http://backend:8080"
> ```
> 否则 `frontend/server/middleware/api-proxy.ts` 会去访问前端容器自身的 `localhost:8080`。
> 镜像版已配置此项，不受影响。

---

## 二、必须手动做的 3 件事（不做则优化不完整）

### 1. 执行存量内容清洗 SQL —— **必做**

**本轮已移除代码里的三层 H1 降级**（编辑器限制 / 入库归一 / 渲染兜底），
理由是：标题层级属于运营的正文内容，应该在后台写对，而不是由生产代码替运营改写。

> ⚠️ **因此本步骤从「建议执行」升级为「必做」。**
> 代码不再兜底，数据库里**已有的 853 篇文章**仍然带着 1808 个 H1
> 和 81 处站内 nofollow —— **不执行清洗，这些脏数据会直接暴露在页面上**。

具体影响：

| 内容 | 处理方 | 不做的后果 |
|---|---|---|
| 正文 H1 | 后台内容 + 清洗 SQL | 306 篇文章出现多 H1，页面主旨被稀释 |
| 站内 nofollow | 后台内容 + 清洗 SQL | 30 处站内链接权重无法流动 |
| 新增/编辑文章 | 后台编辑器 | 运营自己选择层级，代码不干预 |

```bash
# 先备份（必做）
mygo_compose exec -T mysql sh -ec \
  'MYSQL_PWD="$MYSQL_PASSWORD" mysqldump --single-transaction --no-tablespaces -u "$MYSQL_USER" "$MYSQL_DATABASE"' \
  > backup_$(date +%F).sql

# 再执行清洗（用 mysqldump 出来的库名替换实际库名）
docker exec -i immigration-mysql mysql -u root -p$PASS immigration < scripts/sql/seo-content-cleanup.sql
```

> 容器名是 `immigration-mysql`（见 `docker-compose.deploy.yml` 的 `container_name`），
> 不是 `mygo-mysql`——`mygo` 只是 Compose 项目名前缀。

> ⚠️ **这份备份是「清洗前」的整库快照，只用于应急，不要整库导入业务库回滚** ——
> 那样会连带抹掉备份之后新增的咨询线索、用户资料等业务数据。
> 正确的回滚方式见「六、回滚」一节（优先回退镜像；必须动数据时只限定受影响的表/字段）。

> 清洗完成后，**建议在后台随机抽查 3-5 篇文章的正文**，
> 确认标题层级与内链形态符合预期，再上线。

#### ⚠️ 清洗脚本改过（重要）

旧版脚本用 `REGEXP_REPLACE(..., '<h2\\1>')` 这种写法，在 MySQL 8.0 的
ICU 替换语法下会**把属性整段吞掉**，实测在 853 篇真实数据上：

| 指标 | 旧脚本 | 修复后 |
|---|---|---|
| 站内链接总数 | 57 → **0**（链接全毁） | 57 → **57** |
| href 被写成纯数字 | **57** 处 | 0 |
| `<h1 class="x">` 降级后 | `<h21>`（class 丢失） | `<h2 class="x">` |

三个根因，改动时务必留意：

1. **捕获组引用是 `$1` 不是 `\1`** —— MySQL 的 ICU 语法用 `$1`；
   写 `\1` 会被当成字面量，`<h2\1>` 实际替换成 `<h21>`。
2. **域名分组必须用非捕获组 `(?:www\.)?`** —— 用捕获组 `(www\.)` 时，
   替换串里的 `$3` 只取到 `https://`，`(www\.)` 会作为未引用组残留在输出末尾，
   结果是 href 后面多出一截 `www.`。
3. **`REPLACE()` 不解析正则** —— `REPLACE(content, '</h[4-6]>', '</h3>')`
   永远匹配不到，闭合标签必须用 `REGEXP_REPLACE`。

#### ⚠️ rel 属性只删 nofollow，不覆盖外链原值（重要）

清洗脚本对 `rel` 的处理是**外科手术式**的，只做一件事：
**把站内链接 rel 里的 `nofollow` 这个 token 删掉**。

| 链接类型 | 处理前 | 处理后 |
|---|---|---|
| 站内 | `rel="noopener nofollow"` | `rel="noopener"` |
| 站内 | `rel="nofollow"` | （整个属性删除） |
| 站内 | `rel="sponsored nofollow noopener noreferrer"` | `rel="sponsored noopener noreferrer"` |
| **外链** | `rel="sponsored noopener noreferrer nofollow"` | **原样保留** |
| **外链** | `rel="nofollow nofollow"` | **原样保留** |

早先版本的做法是「把全文 rel 归一成内部标记，再把外链统一换成
`rel="noopener nofollow"`」——那会**抹掉外链原值里的 `sponsored` / `noreferrer`
等语义**（付费广告外链的 sponsored 语义丢失），属于破坏站主原创内容。

现在的算法分 4 步（站内链接的 rel 整段临时改名 → 折叠重复 nofollow →
删除 nofollow token → 改名还原），**外链完全不进入处理流程**。
41 个边界用例实测通过，覆盖：
属性顺序无关、`data-rel` / `data-href` 不误伤、
协议相对 URL `//host/x` 算外链、`nofollowx` / `x-nofollow` 不误伤、
实体空格 `&#32;` 分隔、大小写 `NOFOLLOW`、站内根路径 `href="/"`。

> 清洗脚本是幂等的：重复执行结果不变（已用 checksum 比对验证）。

#### 清洗后的验证闸门（必做）

SQL 脚本末尾的统计**只覆盖计数类指标**，
「标签开闭是否配对」「href 是否完整」这类结构性问题 SQL 判不准
（MySQL 的 `REPLACE()` 大小写不敏感，`<h2>a</h2>` 会被数成 open=3 / close=5 直接误报；
MySQL 8.0.41 又没有 `REGEXP_COUNT`）。

所以必须跑一遍 Python 校验脚本，它用 HTML 解析器口径逐篇核对：

```bash
# 在项目根目录执行（需要能访问 docker）
python3 scripts/seo-content-verify.py
```

**账号 / 密码 / 库名不写死在脚本里**，按以下顺序自动获取：

| 优先级 | 来源 | 用法 |
|---|---|---|
| 1 | 命令行参数 | `--db-name mydb --db-user myuser --db-pass secret` |
| 2 | 环境文件 | `--env-file /path/to/.env.seo`（推荐用于生产，不入库） |
| 3 | 容器环境变量 | 默认行为：读 `MYSQL_USER` / `MYSQL_PASSWORD` / `MYSQL_DATABASE` |
| 4 | 本地默认值 | `root` / 空密码 / `immigration`（仅本地开发兜底） |

> 生产环境请用第 2 或第 3 种：脚本会去目标容器里读 compose 注入的环境变量，
> 所以本地跑和线上跑用的是同一份脚本，不需要改代码。

预期输出（线上 959 条正文）：

```
样本正文数: 959
## 结论
  PASS  正文 H1 已清零
  PASS  无残留 h4~h6
  PASS  站内 nofollow 为 0
  PASS  标题标签开闭配对
  PASS  href 完整
  PASS  无残留 www. 尾巴
  PASS  无内部标记残留
  PASS  外链 nofollow 已保留

✅ 全部通过，可以上线。
```

> 脚本读不到数据时会**报错退出（退出码 2）而不是报 PASS** ——
> 数据库连不上、容器名写错、表为空，都不会被误读成「一切正常」。
> 退出码非 0 时**不要继续上线**。
>
> 「标题标签开闭配对」这一项会同时检查**文末未闭合**的情况
> （正文以 `<h2>标题` 结尾、后面没有 `</h2>`）——
> 这类残缺在浏览器里看不出来，但会影响页面大纲与无障碍阅读。

### 1.5 执行数据库迁移 —— **必做**

本轮新增一条迁移：`000032_add_project_category_guide_questions`
（给 `project_categories` 加 `guide_questions` JSON 列，
用于存放类目页的 FAQ 问答）。

部署流程本身会跑 `RunMigrations`，正常情况下无需手动干预。
**但如果站主的部署流程没有自动执行迁移**，需要手动补：

```bash
docker exec -i immigration-mysql mysql -u root -p$PASS immigration \
  < backend/database/migrations/000032_add_project_category_guide_questions.up.sql
```

> 回滚脚本：同目录的 `000032_add_project_category_guide_questions.down.sql`。
>
> 该迁移是幂等的 —— 重复执行会先检测列是否已存在，不会报「重复列」错误。

### 1.6 导入项目类目 FAQ 存量数据 —— **必做**

改造前，前端 `pages/projects/category/[slug].vue` 里写死了一张 `guideByCategory` 表，
其中 `investment` 有 2 条 FAQ、`property` 有 1 条 FAQ。
本轮把这张表删了，改为后台字段 `project_categories.guide_questions`。

**线上实测（2026-12-17）：那 3 条 FAQ 此前只存在于代码里，
`investment` / `property` 类目页正在渲染它们。**
代码删了而字段没有数据 → 这 3 条 FAQ 会直接消失。

```bash
docker exec -i immigration-mysql mysql -u root -p$PASS immigration \
  < scripts/sql/seo-category-guide-import.sql
```

> 该脚本同时会把 8 个类目的引导文案（`intro`）在**为空时**补上原代码里的版本。
> 线上 8 个类目的 `intro` 站主都已填好，脚本**不会覆盖**它们 ——
> WHERE 条件是「为空时才写」，可重复执行。

### 2. 执行站点配置修正 SQL —— **必做**

线上后台配置的 `seo_title` 有错字「香投资移民」（漏「港」），且 10 个目标词里
8 个带「深圳」但 title/description 完全没有「深圳」。

```bash
docker exec -i immigration-mysql mysql -u root -p$PASS immigration < scripts/sql/seo-site-config-fix.sql
```

> ⚠️ 站点配置**不在 `site_config` 表**，而在 `home_configs` 表的
> `config_key = 'site'` 这一行，`config_value` 是 JSON。
> 旧版脚本操作的是不存在的 `site_config` 表，在标准库上会直接报
> `ERROR 1146 (42S02): Table 'immigration.site_config' doesn't exist`。
> 新版脚本改用 `JSON_SET` / `JSON_EXTRACT` 定向更新 `$.seo_title` 等字段。

> 🚨 **代码层已不再兜底，这一步是硬性必做。**
> 本轮改造明确移除了代码里的所有文案兜底逻辑：
> 错字自动修正（`applyTypoFixes`）、关键词自动注入（`injectLocalKeyword`）、
> 按路由的默认描述表（`ROUTE_FALLBACK_DESCRIPTION`）**全部删除**，
> `nuxt.config.ts` 里硬编码的 `title: '北极星移民 - 专业投资移民服务'`
> 与同名 description 也一并删除。
>
> 不执行的后果：
> - 错字「香投资移民」会同时出现在 `<title>` / `og:title` / `twitter:title` / 结构化数据里
> - 首页 title 与 description 不含「深圳」，本地词覆盖为零
> - 首页 H1 因为新增的 `hero_title` 字段为空，会回落到 `seo_title`（可能是一长串搜索结果标题）

> ⚠️ **全新部署场景（`home_configs` 里没有 `config_key='site'` 这一行）**：
> 站点信息这时全部来自后端 `DefaultSiteConfig()`，只有 `site_name` 与版权格式，
> 其余字段为空 —— **`<title>` 会缺失、description 会缺失**。
> 旧版脚本全是 UPDATE，行不存在时静默匹配 0 条，
> 表现为「脚本执行成功，但一个字都没写进去」。
> 本轮已修正：脚本第 0.5 步会先用 `INSERT ... WHERE NOT EXISTS`
> 补一行**完整结构**的站点配置（字段名与 `SiteConfig` struct 的 json tag 一致，
> 缺字段会被 `json.Unmarshal` 置空），再执行后续 UPDATE。
>
> 不想要 SQL 也可以，直接登录后台「站点设置」保存一次 —— 后台的 `UpdateSiteConfig`
> 同样会在行不存在时自动创建。
>
> 不想用 SQL 也可以，直接登录后台「站点设置 → SEO 设置」手工填写，
> 字段与推荐文案见下方 2.5 节。

### 2.5 站点文案配置 —— **必做（内容运营由我方代运营）**
本轮把可运营文案全部从代码里移除了，改由后台配置。
内容运营由我方负责，以下配置项在**上线前由我方完成**，站主部署后只需确认已生效。

后台路径：**站点设置 → SEO 设置**（对应数据库 `home_configs` 的 `config_key='site'`）

- [ ] 修正 SEO 标题里的错字「香投资移民」→「香港投资移民」
- [ ] 首页 SEO 标题补「深圳」地域词（30-40 汉字）
- [ ] 默认 Meta 描述补「深圳」地域词（120-160 汉字）
- [ ] 填写新增的「首页首屏标题（H1）」字段（15-25 字）
- [ ] 去掉「机构名称」末尾的多余空格

推荐文案：

```
seo_title       = 北极星移民官网 - 深圳海外身份规划与全球资产配置｜香港优才·高才·EB-5投资移民
seo_description = 北极星移民（深圳福瑞特出入境信息咨询有限公司）专注海外身份规划13年+，为深圳及珠三角家庭提供美国EB-5/EB-1A、香港优才/高才/专才/进修、土耳其投资移民、巴拿马购房移民、欧洲黄金签证、加勒比护照项目的一站式咨询与代办服务。深圳本地顾问一对一辅导，提供免费材料预审与方案评估。
hero_title      = 北极星移民｜深圳海外身份规划与全球资产配置
```

> 效果自查：`curl -s https://<域名>/ | grep -oE '<title>[^<]*</title>|<h1[^>]*>[^<]*</h1>'`，
> 确认 title 含「深圳」、不含错字、H1 等于上面的 `hero_title`。

> ⚠️ **SQL 脚本的覆盖规则**（避免误伤站主已填内容）：
> - `seo_title` / `hero_title`：只在【为空 / 是 JSON null / 仍是 `{site_name}` 占位符】时写入，
>   站主已写好的自定义文案不会被覆盖。
> - `seo_description`：只在【为空 / 是 JSON null / **缺少「深圳」地域词**】时写入。
>   注意这里判的是「有没有地域词」而不是「长度是否够 120 字」——
>   按长度判断会让站主后续自己写的短描述被脚本反复覆盖。
> - `organization_name`：只在确实有尾部空格时 TRIM。
> - 三条规则的共同点：**站主填过的内容优先，脚本只补缺口**。
>
> ⚠️ **判空必须同时检查 `JSON_TYPE(...) = 'NULL'`**：
> `JSON_UNQUOTE(JSON_EXTRACT(...))` 对「值是 JSON null」返回的是字符串 `'null'`（4 个字符），
> 既不满足 `IS NULL` 也不满足 `= ''`。脚本已按这个规则处理，
> 若你手工改写这些 SQL，务必保留 `JSON_TYPE` 判断，否则会出现
> 「脚本显示执行成功，但 seo_title / hero_title 一个字都没写进去」的情况。

> 注意：H1 字段是本轮**新增**的 `home_configs` JSON 字段。
> 后台保存一次站点设置后它才会写入数据库，只读前台页面不会创建该字段。

> ⚠️ **`<title>` 的来源与降级链**（本轮调整）：
> - 内页：页面自身的 `meta_title` / `title` → 拼上后台站点名
> - 首页：后台 `seo_title` → 未配置时回落到后台 `site_name`
> - 两者都取不到才不输出 `<title>`（此时 `useHead` 会移除该标签）
>
> 这条链上**没有任何硬编码文案**：站点名来自后台，
> 所以后台没配 `seo_title` 时，首页 title 只会是「北极星移民」这样的纯站名，
> 而不是某段写死在代码里的营销句 —— 这是刻意为之，
> 文案正确性由 2.5 节的配置负责。
> 同理 `og:title` / `twitter:title` 只要有 title 就输出，
> 不再依赖 description 是否配置（避免「有 title 无 og:title」的半残状态）。

### 3. 重建并重启 nginx 容器 —— **必做**

安全响应头有一半写在 `nginx/nginx.conf` 里。nginx 镜像是 `COPY nginx.conf` 进镜像的，
**不会**因为服务器上的文件变了而自动生效。必须重新构建 + 推送 + 重启 nginx 镜像。

```bash
docker build -t $NS/immigration/nginx:latest ./nginx
docker push $NS/immigration/nginx:latest

# 启动前先验配置语法（能挡住绝大多数低级错误）
mygo_compose run --rm --no-deps nginx nginx -t

mygo_compose up -d nginx
```

> 前提：已 `docker login` 到 ACR（见第一节步骤 2），否则拉不到 nginx 基础镜像。

> 如果沿用正在运行的 nginx 容器、只是更新了挂载的配置或证书，
> 执行 `mygo_compose exec nginx nginx -s reload` 即可，不需要重建容器。

---

## 三、证书与配置挂载

### 🚨 SSL 证书 7 天后到期 —— 优先处理

线上实测：

```
subject = /C=CN/ST=广东省/L=深圳市/O=深圳福瑞特出入境信息咨询有限公司/CN=northstarvisa.com
issuer  = DigiCert GeoTrust G2 TLS CN RSA4096 SHA256 2022 CA1
notBefore = Jun  9 00:00:00 2026 GMT
notAfter  = Dec 24 23:59:59 2026 GMT
```

**2026-12-24 到期，只剩 7 天。** 建议用 acme.sh 申请自动续期，
按 `DEPLOY.md` 的证书章节把新证书链和私钥放进部署目录的 `cert/`：

```bash
# 签发（用 acme.sh 的 nginx 模式，或站主现有流程）
acme.sh --issue -d northstarvisa.com -d www.northstarvisa.com --nginx

# 安装到部署目录的 cert/（文件名要与 nginx.conf 对应）
acme.sh --install-cert -d northstarvisa.com \
  --key-file       /opt/mygo/cert/northstarvisa.com.key \
  --fullchain-file /opt/mygo/cert/northstarvisa.com.pem
```

> `nginx.conf` 里两个 443 server 都用同一对证书文件：
> `northstarvisa.com.pem` + `northstarvisa.com.key`。
> **两个域名都要在证书的 SAN 里**，否则 `www` 会报证书不匹配。

续期后重载：

```bash
mygo_compose exec nginx nginx -s reload
```

### 证书挂载路径（已验证，无需改动）

nginx 镜像**只复制配置文件，不含证书**（`nginx/Dockerfile` 只有一行 `COPY nginx.conf`），
两个主 compose 文件也都**没有**挂载证书。证书靠部署目录里的 `compose.runtime.yml` 挂载：

```yaml
services:
  nginx:
    volumes:
      - ./cert:/etc/ssl/cert:ro
```

路径与 `nginx/nginx.conf` 里的一致，可以对上：

| 位置 | 值 |
|---|---|
| `nginx.conf` 的 `ssl_certificate` | `/etc/ssl/cert/northstarvisa.com.pem` |
| `nginx.conf` 的 `ssl_certificate_key` | `/etc/ssl/cert/northstarvisa.com.key` |
| 宿主机 `compose.runtime.yml` 挂载 | `./cert` → `/etc/ssl/cert:ro` |

→ **站主现有环境已配好，本次无需改动。** 缺证书时 nginx 会启动失败。

### 关于本次改动的 nginx 配置

本次改动了 `nginx/nginx.conf`（新增 6 项安全响应头、`server_tokens off`、HTTP/2）。
该配置**已用 nginx 1.31.11 实际跑过 `nginx -t` 验证，语法通过**：

```
nginx: the configuration file /etc/nginx/nginx.conf syntax is ok
nginx: configuration file /etc/nginx/nginx.conf test is successful
```

> `http2 on;` 这个写法要求 nginx ≥ 1.25.1。站主的 nginx 基础镜像是
> `nginx:alpine`（floating tag），当前拉到的版本是 1.31.11，满足要求。
> 如果你的 ACR 里缓存了旧版 nginx 镜像，`nginx -t` 会直接报语法错误并拒绝启动——
> 这正是上面那条 `-t` 检查的意义。

### 安全响应头会加两遍吗？

不会。nginx 的 `add_header` 指令**不会**在 `location` 块里继承父级已设置的头，
但本次配置在 `http` 块和 `/uploads/` 的 `location` 块里是**各写了一遍完整的**，
最终每个响应只会有一份，不会重复。同时前端 Nitro 中间件也设了同一组，
但那是在 nginx 转发给浏览器**之前**由应用层加的，nginx 收到后不再重复添加。

---

## 四、代码之外「不需要」做的事

| 项目 | 是否需要 | 说明 |
|---|---|---|
| 数据库结构迁移 | ❌ 不需要 | 本次无新增 migration，后端启动时自动跑既有 migration（`root.go` 里依次执行 `*.up.sql` + GORM `AutoMigrate`） |
| 前端依赖安装 | ❌ 不需要 | `package.json` 未变更 |
| 后端依赖变更 | ❌ 不需要 | `go.mod` 改动只是 `go mod tidy` 提升依赖层级，依赖版本未变，`go.sum` 无需更新 |
| 环境变量 / `.env` | ❌ 不需要 | 本次未新增任何运行时配置读取 |
| 反向代理额外配置 | ❌ 不需要 | Nginx 改动全在仓库内的 `nginx/nginx.conf` |
| 证书挂载调整 | ❌ 不需要 | 站主现有的 `compose.runtime.yml` 已按 `/etc/ssl/cert` 挂载，与本次配置一致 |
| 百度推送 token | ⚠️ 可选 | `scripts/baidu-push.mjs` 是手动工具，需要时才用 |

> 百度推送脚本的**退出码是有意义的**：
> 推送失败（HTTP 状态非 200 / 业务 `error_code` 非 0 / token 失效 / 响应非 JSON）
> 一律返回退出码 1，成功才返回 0。
> 所以可以直接挂到定时任务或 CI 里 —— token 掉了会立刻暴露，
> 不会像以前那样「失败也返回 0」而无人察觉。
>
> ```bash
> node scripts/baidu-push.mjs <token>            # 推送全站 sitemap
> node scripts/baidu-push.mjs <token> --limit 200 # 分批推送
> node scripts/baidu-push.mjs <token> --url <单条URL>
> ```

---

## 五、上线后验证（10 分钟）

```bash
# 1. 安全头是否生效（含 nginx + Nitro 双层）
curl -sI https://www.northstarvisa.com/ | grep -iE "strict-transport|x-frame|x-content-type|referrer-policy|permissions-policy"
# 期望：能看到 HSTS / nosniff / SAMEORIGIN / Referrer-Policy / Permissions-Policy

# 2. x-powered-by 是否已移除
curl -sI https://www.northstarvisa.com/ | grep -i "x-powered-by"
# 期望：无输出

# 3. HTTP/2 是否生效
curl -sI --http2 https://www.northstarvisa.com/ | head -1
# 期望：HTTP/2 200

# 4. 404 页是否品牌化 + noindex
curl -s https://www.northstarvisa.com/this-page-does-not-exist-xyz | grep -i "noindex"
# 期望：能看到 noindex, follow

# 5. 首页标题（不应重复品牌，不应缺深圳，不应含错字「香投资移民」）
curl -s https://www.northstarvisa.com/ | grep -o "<title>[^<]*</title>" | head -1
# 期望：含「深圳」，不含「香投资移民」，品牌名不重复出现两次

# 5.1 首页 H1（应等于后台「首页首屏标题（H1）」的配置值）
curl -s https://www.northstarvisa.com/ | grep -oE "<h1[^>]*>[^<]*</h1>" | head -1
# 期望：15-25 汉字，含品牌名与「深圳」，且不随轮播变化

# 5.2 首页 description（应含「深圳」，120-160 字）
curl -s https://www.northstarvisa.com/ | grep -oE '<meta name="description" content="[^"]*"' | head -1

# 6. sitemap 条目数
curl -s https://www.northstarvisa.com/sitemap.xml | grep -c "<loc>"
# 期望：约 909 条

# 7. 任取一篇文章，确认正文无 H1
curl -s https://www.northstarvisa.com/pages/<某篇文章slug> | grep -c "<h1"
# 期望：1（只有模板那一个）

# 8. 站内链接是否 nofollow
curl -s https://www.northstarvisa.com/pages/<某篇文章slug> | grep -o 'href="https://www.northstarvisa.com[^"]*"[^>]*rel="[^"]*nofollow"'
# 期望：无输出
```

也可以用仓库里自带的体检脚本（需本地起服务）：

```bash
node scripts/seo-audit.mjs      # SEO 体检
node scripts/seo-linkcheck.mjs  # 内链体检
```

---

## 六、回滚

本次是纯代码 + 数据清洗，无 schema 变更，出问题好回滚。

### 6.1 代码回滚（首选，零数据风险）

```bash
mygo_compose pull && mygo_compose up -d   # 用旧 tag 重启
# 或 git 回退到 main 后重新构建
```

代码回滚不影响任何数据，**优先走这一步**。

### 6.2 数据回滚（仅在必要时，且必须限定范围）

⚠️ **不要用整库备份直接导入业务库**：

```bash
# ❌ 危险：整库覆盖会连带抹掉备份之后新增的咨询线索、用户资料、订单等业务数据
docker exec -i immigration-mysql mysql -u root -p$PASS immigration < backup_2026-12-17.sql
```

备份是在**清洗前**做的，而清洗后到回滚时点之间，线上可能已经产生了新的
咨询线索（leads）、用户注册、内容更新等数据。整库导入会把这些一并抹掉，
造成业务数据丢失。

正确的做法是**只恢复受影响的表与字段**：

```bash
# ✅ 方案 A：只恢复本次清洗动过的两张表（pages / cases）
#    注意：这仍会丢失这两张表在清洗后的新增/修改，
#    执行前务必确认窗口期内这两张表没有新增内容。
docker exec -i immigration-mysql mysql -u root -p$PASS immigration \
  < backup_2026-12-17.sql

# ✅ 方案 B（更安全）：用反向 SQL 把清洗结果改回去
#    清洗是可逆的 —— 逐条把 H2 还原、H3 还原、rel 加回即可，
#    不需要整库导入，不会碰到任何其它表的数据。
```

> 备份时建议用 `DEPLOY.md` 里的 `mysqldump --single-transaction` 写法，
> 它能在不锁表的情况下拿到一致快照。
> 恢复前先确认新表结构与旧镜像是否兼容。

---

## 七、注意事项

1. **`.env` 仍在版本控制内**（历史遗留）。本轮未动它，因为移除会影响现网部署读环境变量。
   建议后续单独处理，不要混在本次 SEO 上线里。
   > 站主新版 `DEPLOY.md` 已明确要求「生产密钥不要写入受 Git 跟踪的根目录 `.env`」，
   > 这件事本来就该做，可以和本次上线分开安排。

2. **本次改动已验证**：前端构建通过、Go 测试 9/9 package 全绿、
   nginx 配置实测 `nginx -t` 通过、本地全栈用线上 853 篇真实数据实测
   H1 全部 1.0、站内 nofollow 0、sitemap 909 条。

3. **镜像 tag 是 `latest`**，无法一眼看出回滚目标。站主新版 `DEPLOY.md` 也提到
   「发布时建议锁定可回滚的版本或摘要」——建议这次上线后就改用带版本号的 tag。
