# SEO 文案助手 V1.0 接口与权限影响报告

**V1.0 已确认并在项目实现，未部署到生产。** 对应[产品方案与路线](seo-copy-assistant.md)和[后台技能管理](seo-copy-skills.md#后台技能管理)。改动前以 `f80fa77` 为基线，通过 CodeGraph 与全仓 `rg` 核对了路由、配置、授权、动态请求、测试、脚本和文档。现有 [AI 管理路由](../../backend/internal/router/admin_ai.go)、[页面路由](../../backend/internal/router/admin.go)和[类目路由](../../backend/internal/router/admin_projects.go)共同提供以下接口。

## 变更摘要

**与上一版相比，增加 8 个技能管理接口、2 个权限码和 2 张技能表。V1.0 合计新增 13 个后台接口、4 个权限码和 4 张表。** 现有内容及公开接口不加字段。

1. **技能管理。** 「系统设置 → AI 技能管理」支持在线编辑、保存草稿、样例试跑、版本对比、发布和回滚。四项初始规则分别维护，发布只影响后续生成。
2. **模型设置。** 「系统设置 → AI 模型设置」提供读取、测试、保存三个接口。模型参数与 Token 全部由管理页维护，保存后新请求生效，不依赖模型环境变量或重启。
3. **编辑使用。** 保留两个后台建议 POST，增加页面理解摘要、依据和三种采用组合的校验结果。仍不读其他记录，不写内容，不自动发布。
4. **权限。** `ai:manage` 管模型，`ai:seo` 配合业务写权限使用，`ai:skills` 管规则草稿和试跑，发布与回滚另需 `ai:publish`。四项仅默认给 `admin`，沿用现有角色和个人授权机制。
5. **数据与部署。** 权限增量迁移，独立存储模型设置、每日用量、技能当前状态和已发布版本。Token 加密保存，保护密钥由后端专用持久卷保管。业务功能默认关闭。仅模型连接测试、技能试跑、主动生成可能产生模型费用。

## 新接口

接口路径均相对 `/api/v1`。13 个端点都只在后台注册，均检查当前账号和角色处于启用状态。

### 模型设置接口

新页面 `/admin/ai-settings` 挂在「系统设置」下，与「网站设置」同级。仅 `ai:manage` 可见和访问。通过 [useApi](../../frontend/composables/useApi.ts) 使用独立接口，三者都检查当前账号及所属角色状态。响应遵循 [项目契约](../api-contracts.md)，以下只列业务数据。

| 方法和路径 | 请求 | 返回或效果 |
| --- | --- | --- |
| `GET /admin/ai-settings` | 无请求体 | 返回当前版本、开关、渠道、协议、基址、模型 ID、超时、三项额度、`has_token`、修改时间和修改人。首次读取返回版本 0、停用和建议默认值，不访问上游 |
| `POST /admin/ai-settings/test` | 提交 `version`、候选连接参数、超时及凭据操作 | 使用固定虚构中文样例验证鉴权、可用模型和结构化结果。成功仅返回 `test_ticket`、`expires_at`、`latency_ms` 和简短结论。测试不保存、不启用、不返回原始响应。管理员须知可能计费 |
| `PUT /admin/ai-settings` | 提交 `version` 和 `action`，按动作传业务字段 | 比对当前版本后原子更新，返回新版本的脱敏配置，结构与 GET 一致。保存不调用上游，成功后下一次生成直接读取新配置 |

**配置字段。** `provider` 在 V1.0 固定为 `sub2api`，`protocol` 仅接受 `chat_completions`，实际分组能力需用测试连接验证。连接还包括 `base_url`、`model` 和 `token_action`。`base_url` 支持公网 HTTP 和 HTTPS，可指定端口 1–65535。读取时保留所选协议及非默认端口。更改协议、主机、实际端口或路径时，须重新输入 Token 并测试。只有 `replace` 能提交非空 `token`，`keep` 要求已有凭据且渠道、协议和目标基址不变。禁止提交掩码替代真实值。测试和保存只接受白名单字段。服务端不返回 Token、密文、密钥、凭据指纹、请求头或原始错误，管理响应禁用缓存。

| 保存动作 | 必需条件 | 数据变化 |
| --- | --- | --- |
| `apply` | 提交完整配置和 `enabled`。新配置、启用或改变渠道、协议、基址、模型、Token 时提交有效 `test_ticket`。仅修改额度、超时时不用重新测试 | 成功后一次写入配置，版本加一。读取后基址、协议或渠道有变化，测试和应用均须 `replace`，禁止用旧 Token 试连新目标 |
| `disable` | 只传版本与动作，不依赖网关在线，不发送未保存的编辑字段 | 保留原连接与加密凭据，停止新的业务请求，版本加一 |
| `clear_token` | 二次确认后只传版本与动作，无需模型测试 | 停用并删除已有凭据密文，版本加一。清空输入框不是删除动作 |

**测试凭证与并发。** 测试凭证有效 5 分钟，一次使用，仅供同一操作者、配置版本和完全一致的候选连接（含模型和凭据）应用。凭证不内嵌可恢复的 Token，前端在当前表单内存中保留待保存的 Token，不持久化。切换目标、凭据或模型、版本变化或凭证过期后必须重新测试。并发覆盖冲突返回 409，提示重新加载。测试失效返回 422，提示重新测试。失败不改生效配置。只修改超时或限额不重置用量。管理测试单独限频，每名管理员每分钟最多 3 次，不消耗编辑的每日次数。测试和应用均不自动重试。

**配置范围。** `timeout_seconds` 为 1–30 的整数，单位为秒，默认 10。已有设置保持原值。连接测试按候选值执行，试跑和生成按已保存值执行。正整数 `max_concurrent`、`per_minute`、`per_day` 分别默认 1、5、30，按账号在两个建议端点与技能试跑间共享，`per_minute` 不大于 `per_day`。开关、渠道、协议、地址、Token、模型、超时、额度全部由后台设置，数据库是唯一业务配置来源。没有模型环境变量或前端运行时参数作为第二套来源。

**适用示例。** 已启用版本 7 正在使用模型 A，管理员只改额度时提交下列完整表单。示例基址和模型均为占位内容。这里假设该实例已验证 Chat Completions 协议，上线协议以实际分组为准。

```json
{
  "action": "apply",
  "version": 7,
  "enabled": true,
  "provider": "sub2api",
  "protocol": "chat_completions",
  "base_url": "http://gateway.example:8080/v1",
  "model": "example-model-a",
  "token_action": "keep",
  "timeout_seconds": 10,
  "max_concurrent": 1,
  "per_minute": 5,
  "per_day": 40
}
```

若同一地址只更换模型，先对候选模型使用 `keep` 测试，再带凭证提交。改地址时必须同时更换 Token。测试失败的配置不允许覆盖线上版本。管理员可直接停用，无需先解决测试失败。

### 技能管理接口

调用方为「系统设置 → AI 技能管理」页面 `/admin/ai-skills`。使用 [useApi](../../frontend/composables/useApi.ts)，响应禁用缓存。以下八个接口均要求 `ai:skills`，最后两个还必须有 `ai:publish`。所有路径中的 `:key` 只接受 `seo-common`、`seo-page`、`seo-news`、`seo-category`。不提供新建、删除、改名、脚本执行或自定义模型入口。

| 方法和路径 | 请求 | 返回或效果 |
| --- | --- | --- |
| `GET /admin/ai-skills` | 无请求体 | 固定四项的标识、名称、影响范围、生效版本、草稿状态、更新人及时间 |
| `GET /admin/ai-skills/:key` | 无请求体 | 生效内容、共享草稿、版本信息、适用样例及其版本、最新有效的测试摘要和缺项，模型信息仅含配置版本及是否可试跑 |
| `PUT /admin/ai-skills/:key/draft` | 提交版本和 `action`。`save` 带完整规则，`discard` 只能丢弃草稿 | 返回更新后的详情。保存和丢弃都递增草稿修订号，清除旧测试资格 |
| `POST /admin/ai-skills/:key/test` | 提交版本、`target`、`scene` 和一份样例 | 返回试跑标识 `test_id`、脱敏结果、样例检查、所用版本、耗时及必测进度，不保存业务内容 |
| `GET /admin/ai-skills/:key/versions` | `page`、`per_page` | 按版本号倒序的发布和回滚摘要，默认第 1 页、每页 20 条，上限 100，使用顶层 `pagination` |
| `GET /admin/ai-skills/:key/versions/:version` | 同一项的正整数版本号 | 返回不可变的规则文本、变更原因、编辑人、发布人、时间、测试摘要及回滚来源。前端读取两版后展示文字差异 |
| `POST /admin/ai-skills/:key/publish` | 提交版本、核对过的必测试跑标识 `test_ids`、`note`、`reviewed=true` | 核对必测结果，写入新版本、切换生效指向、清除本次草稿并递增修订号，返回最新详情 |
| `POST /admin/ai-skills/:key/rollback` | 提交版本、`target_version`、`note`、`reviewed=true` | 仅从该项已发布的历史版本复制规则，生成更高版本并生效。保留草稿，作废旧测试并递增修订号，返回最新详情 |

**规则和版本字段**

- `rules` 只含纯文本 `steps`（判断步骤）、`requirements`（写作要求）、`positive_example` 和 `negative_example`。前两项必填，四项合计最多 4,000 字符。变更说明 `note` 为 1–200 字符。规则和说明都要检查疑似凭据、个人资料，拦截后不保存、不外发。禁止未知字段。规则不能修改后端权限、脱敏、事实检查、输出结构或调用目标。
- 详情返回 `active_version`、`draft_revision`、草稿起始版本 `base_version`、相关生效版本 `dependencies`、`model_settings_version` 和内置样例版本 `suite_version`。场景规则的依赖是共用规范，共用规范的依赖为三个场景技能。读取详情不返回模型连接参数或客户资料。
- 所有写入和试跑提交预期的 `active_version` 与 `draft_revision`。试跑、发布及回滚再提交读取时的依赖、模型配置和样例版本，服务端重新核对。草稿所基于的生效版已回滚时，保留文本、提示差异，经确认重新保存才能试跑发布。无草稿或内容与生效版相同不能发布。

**试跑与生效约束**

- `target` 只接受 `active` 或 `draft`，`scene` 只接受该项适用的 `seo-page`、`seo-news` 或 `seo-category`。传内置 `sample_id` 或临时 `sample`，二选一。临时材料沿用下方对应场景的字段白名单、长度、脱敏和检查，场景必须一致。不能传业务记录 ID、提示词、其他版本或模型参数。测试输出沿用建议结果字段，仅供检查，无采用按钮。不安全的候选只返回核实提示和依据。 试跑结果含 `test_id`、`target`、`scene`、请求中的版本快照、`result`、`passed`、`message`、`latency_ms` 及 `tests`。临时样例的 `passed` 固定为 `false`，只显示结果与状态，不计入发布检查。
- [双版对比](seo-copy-skills.md#试跑与发布)由前端按同一份输入和版本依次试跑，单次请求最多调用模型一次。每次实际外发均计入操作者与正式生成共享的额度，无自动重试。三场景完整对比共 6 次，默认每分钟 5 次，达到限制时保留已完成项，提示稍后手动继续。模型连接测试仍单独限频。
- 服务端只记录已保存草稿在内置必测样例上的最新检查结论，按样例编号与上述版本绑定。持久化摘要含试跑标识、通过与否、检查项、操作者及时间，不含输入或模型全文。发起新一轮必测时将对应项置为待完成，按试跑标识核对写回，超时、失败、旧响应不能替代新结果。跨网络请求不持有数据库事务。
- 发布时在同一事务内核对有效版本、测试摘要和操作者核对过的试跑标识，场景技能要求本场景通过，共用规范要求三个场景均通过。未启用模型时不能试跑或发布新草稿。回滚已发布版本可离线操作，须校验当前程序约束，展示依赖变化并记录来源，标明本次回滚未重新试跑。两种操作均不调用模型、不修改业务记录。
- 采用项目错误结构。400 为参数错误，403 为无权或账号、角色停用，404 为技能或版本不存在，409 为草稿、版本、试跑标识或依赖变化，422 为不安全内容、必测缺失或未确认。模型停用时试跑和发布新草稿返回 503，试跑沿用建议接口的 429、502、503、504 等错误语义。版本冲突保留本地编辑内容，不自动覆盖或重发。发布事务失败不改变当前生效版。

### 文案建议接口

两条建议接口共用结果 DTO 和服务，各自使用独立后台处理器。固定路径注册在 `/:id` 前。

**技能选择属于后端内部逻辑。** 按[文案技能方案](seo-copy-skills.md#如何选择技能)，页面请求用现有 `page_type` 选择普通页面或新闻技能，类目路由固定使用类目技能。每次生成只加载已发布的一项场景技能和共用规范，最多发起一次模型请求。客户端不能指定技能、版本或指令。技能管理不改变这两个建议接口的输入与输出，编辑无需技能管理权限。缺少生效规则时返回 503，不外发。

| 方法和路径 | 新调用方 | 服务端必须同时满足 |
| --- | --- | --- |
| `POST /admin/pages/seo-suggestions` | [页面管理](../../frontend/pages/admin/pages.vue)的新建和编辑抽屉，普通页面、新闻 | `pages:write` + `ai:seo` |
| `POST /admin/project-categories/seo-suggestions` | [项目类目](../../frontend/pages/admin/project-categories.vue)的新建和编辑抽屉 | `projects:write` + `ai:seo` |

#### 建议请求和返回

| 请求字段 | 页面管理 | 项目类目 |
| --- | --- | --- |
| `page_type` | 必传 `default` 或 `news`。历史非新闻值仅在本次请求映射为 `default` | 不接收。由路由确定为类目 |
| `subject` | 页面标题，最多 255 字符 | 类目名称，最多 128 字符 |
| `title` | 当前 `meta_title`，最多 128 字符 | 当前 `seo_title`，最多 128 字符 |
| `description` | 当前 `meta_description`，最多 512 字符 | 当前 `seo_description`，最多 512 字符 |
| `excerpt` | 正文提取的脱敏纯文本，最多 1,200 字符 | 简介提取的脱敏纯文本，最多 1,200 字符 |

文字字段为字符串，允许为空。关闭摘录时省略 `excerpt` 或传空字符串。没有有效材料时提示补充，不调用模型。仅对建议接口校验字段和长度，不截改原草稿。服务端拒绝未知字段，禁止传内容 ID、HTML、关联记录、模型地址、模型名、令牌和自定义指令。客户端不得直接展开完整表单作为请求体。内容编辑、预览和保存不会触发模型。

成功采用现有 `{ code: 200, message: "ok", data }` 结构，后台 [useApi](../../frontend/composables/useApi.ts) 自动解包。详见[方案中的请求与响应示例](seo-copy-assistant.md#生成示例)。

- `data` 始终包含 `request_id`、`status`、`reason` 和字符串数组 `warnings`。仅 `suggested` 带 `suggestion.title` 和 `suggestion.description`，上限分别为 128、512。只改一项时另一项沿用原值，未变项不可重复采用。
- 新增 `focus` 说明本页解决的问题，`basis[]` 只含服务端复核过的 `source`（`subject`、`title`、`description` 或 `excerpt`）与同一来源中的脱敏短引 `quote`。无依据可留空，不回传全文。仅 `suggested` 返回 `apply.title`、`apply.description`、`apply.both`，各含 `allowed` 与 `reason`。完整组合不安全时直接返回 `needs_review`。单项会丢限定时只禁用该组合，缺校验结果时禁止采用。
- `keep`、`needs_input`、`needs_review` 依次表示建议保留、缺少材料和需人工核实。只展示说明，不给出可回填值。全部成功状态均不保存内容。
- 失败按现有 `{ code, message }` 返回脱敏错误。400 为请求不合规，401 仅表示后台登录无效，403 表示无权或停用，422 表示材料存在不能安全外发的内容，429 为频率或额度限制，502 为上游错误或无效结果，503 为未启用、未配置或上游鉴权失败，504 为超时。内部异常返回 500。上游 401 不透传，防止 `useApi` 清理后台会话。

### 开关与调用行为

- 保持 `GET /admin/me/permissions` 的响应仅含原有权限数据。前端同时检查两个权限显示按钮，不能用 `hasAnyPermission`。据此，有权限用户在功能关闭时仍可能看到入口，首次请求返回 503 并提示不可用，不调用模型。服务端每次重新鉴权。撤权后遇 403 刷新本地权限，保留草稿。
- 前端单次请求禁用自动重试，取消、切换记录、保存和关闭后忽略迟到响应。用户主动「换一版」会再次计入调用。单用户的两个生成端点和技能试跑共用可配置配额，建议并发 1、每分钟 5 次、每日 30 次，模型超时 10 秒。先检查权限、开关、材料安全与配额，再联系网关。
- 不向前端或日志暴露上游凭据或原始错误，不记录业务原稿、临时样例或模型全文。技能草稿及历史规则仅在专用表中保存，日志只记版本与动作。生成不改 `updated_at`，不触发缓存失效、站点地图更新或收录推送。编辑采用后仍须点原保存按钮，已发布内容保存后会按原流程上线。

## 授权和迁移

[初始 RBAC 迁移](../../backend/database/migrations/000024_create_rbac.up.sql)只在执行时给 `admin` 关联当时已有权限。[角色服务](../../backend/internal/service/rbac_svc.go)禁止后台修改该角色的权限集合。增量迁移给 `admin` 明确补授四个新码，其他角色不自动增加权限。账号、所属角色均须启用，个人拒绝优先于相应角色授权。

| 典型情况 | 页面优化 | 类目优化 | 模型设置及连接测试 | 查看、编辑与试跑技能 | 发布与回滚技能 |
| --- | --- | --- | --- | --- | --- |
| 默认 `admin`，无个人拒绝，配置已启用 | 可用 | 可用 | 可用 | 可用 | 可用 |
| 默认 `editor`、`viewer` 或现有自定义角色，未授新码 | 不可用 | 不可用 | 不可用 | 不可用 | 不可用 |
| 默认 `editor` 只增加 `ai:seo` | 有 `pages:write`，可用 | 只有 `projects:read`，不可用 | 不可用 | 不可用 | 不可用 |
| 仅有 `ai:manage` | 不可用 | 不可用 | 可用，可用固定样例测试 | 不可用 | 不可用 |
| 仅有两项业务写权限及 `ai:seo` | 可用 | 可用 | 不可用 | 不可用 | 不可用 |
| 仅有 `ai:skills` | 不可用 | 不可用 | 不可用 | 可用 | 不可用 |
| 仅有 `ai:publish` | 不可用 | 不可用 | 不可用 | 不可用 | 不可用 |
| 仅有 `ai:skills` 和 `ai:publish` | 不可用 | 不可用 | 不可用 | 可用 | 可用 |
| 仅有 `settings:read` 或 `settings:write` | 不可用 | 不可用 | 不可用 | 不可用 | 不可用 |
| 账号或角色已停用，即使个人曾设 `allow` | 不可用 | 不可用 | 不可用 | 不可用 | 不可用 |

- **分配边界。** 维持现有授权机制。`roles:write` 可给可编辑角色分配新码，`users:write` 可给个人设置 `allow` 或 `deny`。这两类管理人员无需先持有新码就能授权。特别注意，`ai:manage` 能改变今后草稿的外发目标、替换 Token、调整额度并发起可能计费的测试，应只交给可信人员。仅授 `ai:seo` 不增加任何原业务写权限。`ai:skills` 可查看规则全文并消耗模型额度，同时拥有 `ai:skills` 和 `ai:publish` 的人员可以影响后续正式生成。首版允许同一人编辑并发布，授权界面提示组合条件。
- **执行边界。** [后台路由](../../backend/internal/router/admin.go)与[项目路由](../../backend/internal/router/admin_projects.go)沿用 JWT 和 [LoadPermissions](../../backend/internal/middleware/rbac.go)。建议接口串联两个 RBAC 检查，模型设置要求 `ai:manage`，技能管理要求 `ai:skills`，发布和回滚再串联 `ai:publish`。[有效权限查询](../../backend/internal/repository/rbac_repo.go)汇总角色权限后仍会应用个人覆盖，因此 13 个新接口都要核验当前账号及角色状态。对旧 JWT、跨场景调用和撤权后的请求均在外发前拒绝，不修改全局鉴权。
- **权限迁移。** `backend/database/migrations/000034_add_ai_permissions.up.sql` 及对应 down，登记 `ai:seo`（使用 SEO 文案助手）、`ai:manage`（管理 AI 模型设置）、`ai:skills`（编辑与试跑 AI 技能）和 `ai:publish`（发布与回滚 AI 技能），模块为 `ai`。只给 `admin` 补四条映射，不重放旧种子，不改其他授权。迁移前核对编号及同名码冲突。
- **配置迁移。** `000035_create_ai_model_settings.up.sql` 及对应 down。独立单行表 `ai_model_settings` 使用固定主键，保存版本、启用状态、渠道、协议、基址、模型 ID、凭据密文及必要元数据、超时、调用限制、更新人和时间。首次未配置默认关闭。版本匹配更新，防止并发覆盖。只保存生效配置，不存草稿、原始结果和历史 Token。
- **额度与审计。** 使用独立的 `000036_create_ai_daily_usage.up.sql` 和对应 down，在 `ai_daily_usage` 按账号与北京时间日期原子计数，避免重启或换模型重置每日额度。仅实际准备外发时预占一次，超时或发出后取消不返还。分钟与并发限制首版按单后端进程执行，多实例前须改为共享计数。配置变更通过已有服务端日志记录字段名、操作者、版本与结果，不记值或完整请求体。计费以网关实际用量为准。
- **技能迁移。** `000037_create_ai_skills.up.sql` 及对应 down。表 `ai_skills` 以固定标识为主键，保存当前生效版本、共享草稿、起始版本、递增修订号、测试摘要和最近修改人及时间。表 `ai_skill_versions` 以标识与版本号唯一，追加保存规则快照、编辑与发布人、时间、说明、依赖版本、测试摘要和回滚来源。首次写入四项 v1。服务启动及后续升级不覆盖已维护内容。内置样例及检查条件随项目维护，管理员不能修改验收答案。草稿保存、丢弃、试跑、发布和回滚操作记录操作者、时间、标识、版本和结果，日志不记规则全文。
- **发布与回退。** 生产 Compose 使用 `MIGRATION_MODE=check`。按[部署流程](../../DEPLOY.md)备份、核对迁移和凭据保护卷、执行迁移、发布后端与前端。核对后台和网关各自的传输方式，在设置页录入、测试及启用。回退优先停用，保留配置和授权。执行 down 会删除对应的用量、配置或技能历史，删除权限还会级联清除对应的角色映射及个人覆盖，不能用于日常停用或技能回滚。

## 现有接口与调用方

### 权限相关的兼容性变化

仅扩充权限取值范围，不增加响应字段，不改原鉴权条件。新码由数据库验证，角色和用户编辑器按模块动态分组，需要同时补充 `ai` 的中文显示名。

| 现有路径 | 调用方与数据影响 |
| --- | --- |
| `GET /admin/permissions` | [角色管理](../../frontend/pages/admin/roles.vue)与[用户管理](../../frontend/pages/admin/users.vue)的权限目录新增四项。仍要求 `roles:read` 或 `users:read` |
| `GET /admin/me/permissions` | [usePermissions](../../frontend/composables/usePermissions.ts) 的 `data.permissions` 可含四个 AI 权限码。[后台布局](../../frontend/layouts/admin.vue)仍按 `pages:read`、`projects:read` 展示原菜单。`ai:manage` 显示模型设置，`ai:skills` 显示技能管理，单独 `ai:publish` 不开菜单，`ai:seo` 不开放原业务列表和菜单 |
| `GET /admin/roles/:id`、`POST /admin/roles`、`PUT /admin/roles/:id`、`PUT /admin/roles/:id/permissions` | 详情或保存结果的 `permission_codes` 可含新码。角色编辑器用创建和更新接口提交整组权限码。单独替换权限的 PUT 也接受新码，仓库中未见前端直接调用。原受保护角色限制保持 |
| `GET /admin/users/:id`、`POST /admin/users`、`PUT /admin/users/:id` | 个人详情 `permission_overrides[].permission.code` 可含新码。创建或更新时用 `permission_overrides[].permission_code` 和 `effect` 传入。用户和角色列表不增加字段 |

**权限详情保护。** 两个权限编辑器先加载授权详情，失败时阻止打开空白编辑表单，避免误清空已有权限或个人拒绝项。更新角色或用户时省略相应授权字段会保留已有值，显式空数组会清空。保留服务端的整组替换语义。相关实现见[角色处理器](../../backend/internal/handler/rbac_handler.go)、[用户处理器](../../backend/internal/handler/user_handler.go)、[用户服务](../../backend/internal/service/user_svc.go)与[授权仓储](../../backend/internal/repository/rbac_repo.go)。

### 为什么新增独立设置页和数据表

- [后台布局](../../frontend/layouts/admin.vue)已有「系统设置」分组。现有[网站设置](../../frontend/pages/admin/settings.vue)用 `GET/PUT /admin/site-config` 整份读写，初始 `editor` 和 `viewer` 都有 `settings:read`。直接加字段会扩大配置可见面并增加旧表单覆盖风险。保留原设置路由和 `settings:read/write` 权限语义。
- [首页配置](../../frontend/pages/admin/homepage.vue)调用 `GET/PUT /admin/home-config`。[配置服务](../../backend/internal/service/home_config_svc.go)可按任意顶层键写入，且[媒体维护命令](../../backend/cmd/server/generate.go)和[媒体服务](../../backend/internal/service/media_svc.go)会扫描配置记录。只在 `home_configs` 另起键无法隔离权限。模型设置和技能管理各读独立表，原接口即使提交同名键也不能变更模型或技能。
- `GET /site-config`、`GET /home-config`、公开版本、[网站配置 DTO](../../backend/internal/dto/site_config.go)、[站点配置消费方](../../frontend/composables/useSiteConfig.ts)与[咨询邮件](../../backend/internal/service/lead_notification.go)均不接收模型和技能字段，不暴露地址、模型、使用情况或 Token。技能规则、试跑及历史版本不公开。修改模型或技能不触发公共数据刷新。

### 内容、动态路径和公开页面

| 范围 | 引用和兼容性结论 |
| --- | --- |
| 页面 | `GET/POST /admin/pages`、`PUT/DELETE /admin/pages/:id`、`GET /admin/pages/preview?slug=…` 均不改。现有新建、编辑、上下架、预览均不要求 `ai:seo`。采用只改本地 `meta_title` 和 `meta_description`。保留 [创建](../../backend/internal/dto/page_request.go)与[更新 DTO](../../backend/internal/dto/update_request.go) 现有约束 |
| 类目 | `GET/POST /admin/project-categories`、`PUT/DELETE /admin/project-categories/:id` 均不改。采用只改本地 `seo_title` 和 `seo_description`，沿用[类目 DTO](../../backend/internal/dto/project_category.go)。保留简介、FAQ、发布状态与 slug 锁定 |
| 选项、关联及分页 | [导航](../../frontend/pages/admin/navigation.vue)、[项目编辑](../../frontend/pages/admin/projects.vue)引用两组 `/options`。[新闻关联](../../frontend/components/admin/NewsProjectsDrawer.vue)动态拼接 `/admin/pages/:id/projects`。类目成员仍使用 `/admin/project-categories/:id/projects` 与 `…/projects/:projectId`。不增加 AI 调用，不改读写权限、排序、全量与分页语义。参见[后台多选](../admin-paginated-select.md)及[类目导航](../project-region-navigation.md) |
| 富文本公共组件 | 给 [RichEditor](../../frontend/components/RichEditor.vue) 的实例新增只读 `isSourceMode(): boolean`，由页面抽屉决定是否暂停附带正文。源码未应用时可仅发标题和描述。保留 `confirmSave()`、props、事件和原保存流程。同时回归[案例编辑](../../frontend/pages/admin/cases.vue)和[项目内案例](../../frontend/pages/admin/projects.vue) |
| 搜索展示示意 | 建议组件需要品牌时只读现有公开 `GET /site-config`，不需要 `settings:read`，不调用后台完整站点设置，不传站点配置给模型。抽取 [useSeo](../../frontend/composables/useSeo.ts) 的纯文本格式化逻辑供两端复用，保留原调用签名。预览不注册网页头部标签，不影响后台窗口标题。配置读取失败仍可手动编辑 |
| 官网详情 | `GET /pages/*slug` 与 `GET /project-categories/:slug` 不改。保存后核对[内容页](../../frontend/pages/pages/%5B...slug%5D.vue)的标题、描述、OG、Twitter 和文章结构化数据，以及[类目页](../../frontend/pages/projects/category/%5Bslug%5D.vue)的回退、可见成员和空类目 `noindex`。保留[草稿预览](../../frontend/pages/preview/page/%5B...slug%5D.vue)的读权限和禁止索引规则 |
| 已知重定向 | [初始数据](../../backend/database/migrations/000012_seed_data.up.sql)包含 slug 为 `about` 的记录。[Nuxt 路由](../../frontend/nuxt.config.ts)将 `/pages/about` 重定向到[独立关于页](../../frontend/pages/about.vue)。建议编辑器对此记录提示实际生效位置并停用 AI 操作，原保存仍可用 |
| 其他公开消费者 | 列表、搜索、相关新闻、首页、项目详情、导航、[版本刷新](../../frontend/composables/usePublicDataFreshness.ts)及[站点地图数据源](../../frontend/server/routes/sitemap-urls.ts)均不新增字段或调用。保存后仍走原发布、刷新及缓存路径。不直接调用百度推送 |

## 工程与验收范围

- **后端。** 沿用 [router.Setup](../../backend/internal/router/router.go) → [handler.New](../../backend/internal/handler/handler.go) → [service.New](../../backend/internal/service/service.go)。保留现有构造参数、[仓储接口](../../backend/internal/repository/interfaces.go)和 `PermissionResolver`，复用用户与角色查询。新增模型设置、技能版本和额度专用仓储，配置、技能与建议服务、模型适配器和独立请求响应 DTO。服务初始化不访问外部模型，无模型配置时现有启动、生成媒体命令、公开路由和测试仍可运行。
- **部署边界。** 两份环境变量示例和 Compose 环境变量清单均不新增模型参数。仅给后端准备受限的持久化密钥目录，检查开发、生产、备份和恢复时同一保护密钥可用，不放在上传目录，不交给前端。已有密文但缺密钥时禁止外发，普通功能照常。[Nginx](../../nginx/nginx.conf) 现有 `/api/` 转发包含新路由。后台和网关可分别使用 HTTP 或 HTTPS。设置页分别提示 HTTP 明文传输风险，允许录入、测试和保存。后台输入的目标须在测试及真实调用时都执行[凭据与目标保护规则](seo-copy-assistant.md#配置与凭据保护)。
- **文档。** 见[接口契约](../api-contracts.md#后台文案助手)、[SEO 维护](../seo.md#使用文案助手)、[README](../../README.md) 和[部署指南](../../DEPLOY.md#文案助手的部署与恢复)。

| 验收层次 | 现有测试和新增覆盖 |
| --- | --- |
| 技能选择及迭代 | 检查三种场景只加载各自的规则，拒绝客户端指定技能，测试材料不混入真实请求。对照[新闻反向样例](seo-copy-skills.md#用相反情形验证技能)检查事项与日期配对，记录共用规范与技能版本，确认更新新闻技能不改变其他场景的选择 |
| 技能管理 | 新增后台页、动态路径模拟及服务测试，覆盖四项初始化、双人编辑冲突、丢弃草稿、历史分页和文本差异、对比计次、模型停用、共享额度、测试过期、旧响应、发布冲突及失败事务。验证共用规范漏测一类不能发布，回滚保留草稿和历史，后续请求即时生效，旧业务数据不变 |
| 设置与测试 | 新增管理页浏览器模拟和模型设置服务测试。覆盖无权限直达、无配置初始态、超时上下限、等待超过 15 秒后接收结果、超时与取消后按钮恢复、仅用固定样例、HTTP 后台录入与保存、两段 HTTP 风险提示、默认与自定义端口、协议或端口切换后旧凭据与测试结果失效、目标地址校验、测试过期、冲突 409、保存即时生效、停用、清除、密钥丢失及容器重启。捕获测试和保存响应、日志与公开 SSR，断言无明文凭据 |
| 设置隔离 | 回归 `handler/site_config_binding_test.go`、`service/site_config_integration_test.go`、`service/home_config_svc_test.go`、`service/lead_notification_test.go`、`router/public_projection_test.go`、`scripts/test-ssr.mjs` 和 `scripts/test-project-compare.mjs`。模拟站点整份保存和首页同名键写入后，技能版本、模型版本与凭据均不变 |
| 权限及路由 | 在 `backend/internal/` 下核对 `middleware/rbac_test.go`、`router/admin_actions_test.go`、`service/rbac_svc_test.go`、`handler/user_handler_test.go` 和 `service/user_transaction_integration_test.go`。覆盖 13 个新接口的权限矩阵，补齐建议、发布、回滚路由缺任一权限、跨资源、个人 allow/deny、停用账号或角色持有效旧令牌、撤权、功能关闭及有效请求。拒绝时模型调用次数必须为零 |
| 迁移和模拟 | 现有 `rbacSvcMockRepo` 会为传入的任意码生成权限，不能证明迁移已生效。用[独立测试库](../database-testing.md)覆盖新装、升级、再次检查、回退及既有授权保留，检查 `repository/schema_integration_test.go`。核对 `cmd/server/migrate.go` 对迁移目录的完整性检查及 `migrate_test.go`，确保新文件随镜像交付 |
| 生成、输入及错误 | 模拟上游，覆盖链接误判主题、跨人群混用数据、单项采用丢失限定、脱敏、信息不足、错改政策条件、非 JSON、越界、提示注入、401、429、超时、取消、配额共享及并发。验证无原文日志、无自动重试、无内容写入、不误退出登录。回归 `handler/page_handler_test.go`、`handler/project_category_faq_binding_test.go` 和对应服务测试 |
| 后台浏览器 | [项目后台测试](../../scripts/test-admin-projects.mjs)和[富文本测试](../../scripts/test-rich-editor.mjs)会去掉 `/api/v1/admin/` 再匹配动态路径。覆盖新建议、技能管理的动态路径与权限、站点品牌模拟，确认缺 AI 权限的原用例仍能手填保存。补新建、编辑、分项采用、撤销、手动改稿、切记录、关闭抽屉和过期响应 |
| 官网与基础验证 | 检查 `router/public_projection_test.go`、`service/project_visibility_integration_test.go`、`repository/project_category_integration_test.go`、[SSR 测试](../../scripts/test-ssr.mjs)及[项目回归](../../scripts/test-project-compare.mjs)。核对已发布内容首屏 HTML、客户端导航、草稿隔离及未采用不变。实施后在 backend 运行 `go build ./...` 和相关测试，在 frontend 运行 `npx nuxi typecheck`，根目录运行 `node scripts/check.mjs --build --browser` |

以上列出回归范围。可用[独立 MySQL 测试](../database-testing.md#文案助手测试)和 [浏览器检查](../../scripts/check.mjs)复现。自动化回放使用虚构材料与模拟模型，不能代替实际分组的联调、费用及隐私留存验收。
