# HTTP 接口与前端取数

以下路径均相对于 `/api/v1`，上传文件直接使用 `/uploads/…`。路由入口见[公开资源](../backend/internal/router/public.go)、[认证](../backend/internal/router/auth.go)、[后台资源](../backend/internal/router/admin.go)和[后台项目及子资源](../backend/internal/router/admin_projects.go)。

## 响应与解包

[Go 响应结构](../backend/internal/dto/response.go)中的 `code` 是业务码。成功通常为 `200`，例如创建咨询的 HTTP 状态为 `201`，响应体仍为 `code: 200`。普通成功返回 `{ code, message, data }`，成功无内容时 `dto.Success(nil)` 省略 `data`。错误通常只有 `code` 和 `message`。

例如 `GET /api/v1/projects/options?page=1&per_page=20` 命中一项时，原始响应形如

```json
{
  "code": 200,
  "message": "ok",
  "data": [{ "id": 7, "slug": "example", "name": "示例项目" }],
  "pagination": { "page": 1, "per_page": 20, "total": 1 }
}
```

| 调用方式 | 路径示例 | 如何取值 |
| --- | --- | --- |
| 官网 `$fetch` | `/api/v1/projects/options` | 返回原始响应，取 `body.data` 和 `body.pagination.total` |
| 官网 `useFetch` | `/api/v1/projects/options` | 未配置 `transform` 时，取 `data.value?.data` 和 `data.value?.pagination` |
| 后台 [useApi()](../frontend/composables/useApi.ts) | `/admin/projects/options` | 自动加前缀和已有的 Bearer 令牌。分页返回 `{ items, total, page, perPage }`，普通有数据的响应直接返回业务数据，无 `data` 的响应保持原样 |

分页的 `total` 是筛选后总数。前端控件的 `perPage` 只用于本地参数和解包结果，发送查询时用 `per_page`。

## 登录与权限

- `POST /auth/login` 接收 JSON 字段 `username` 和 `password`，返回 `data.access_token`，通过 `Secure`、`HttpOnly` 的 `refresh_token` Cookie 传递刷新令牌。`POST /auth/refresh` 从该 Cookie 取值并返回新的访问令牌。参见[认证处理器](../backend/internal/handler/auth_handler.go)。
- `/admin/…` 经过 JWT 校验和 [LoadPermissions](../backend/internal/middleware/rbac.go)。[有效权限](../backend/internal/repository/rbac_repo.go)由数据库角色授权与用户级 `allow`、`deny` 覆盖共同决定。通过 `GET /admin/me/permissions` 查询，具体路由用 `RBAC` 或 `RBACAny` 检查权限码。不要从角色名推断所有操作权限。
- [useApi()](../frontend/composables/useApi.ts) 收到 401 会清理本地登录信息并引导重新登录，未自动重试原请求。403 时检查当前有效权限和路由所需权限。

## 后台文案助手

[设计与流程](plans/seo-copy-assistant.md) · [编辑操作](seo.md#使用文案助手)

本节路径相对 `/api/v1`。后台每次请求校验有效权限、用户与角色状态。AI 模块的七个权限码初始仅授予 `admin`，沿用角色和个人授权。AI 专用接口接收单个 UTF-8 JSON 对象，最多 64 KiB，拒绝未知字段、重复键和 `null`，可选空字段应省略。页面保存沿用原页面接口及校验。

[编辑助手](../frontend/components/admin/WritingAssistant.vue)和[工作台](../frontend/composables/useSeoWorkbench.ts)统一使用[写作任务](../backend/internal/router/admin_writing.go)。[技能管理页](../frontend/pages/admin/ai-skills.vue)网址仍为 `/admin/ai-skills`，其 API 已迁到 `/admin/ai-writing/skills`。独立事实预览和政策匹配已下线，旧技能 API 全族、页面的 `seo-suggestions` 和 `body-suggestions`、类目的 `seo-suggestions` 已下线。前后端须同步升级。场景值 `seo-page,seo-news,seo-category` 继续区分普通页面、新闻与项目类目。

| 后台接口 | 所需权限 |
| --- | --- |
| [模型设置](../frontend/pages/admin/ai-settings.vue)的 `GET/PUT /admin/ai-settings`、`POST /admin/ai-settings/test` | `ai:manage`。凭据只显示 `has_token`，试连使用固定样例 |
| [技能管理](../backend/internal/router/admin_ai.go)的 `/admin/ai-writing/skills` 及子路径 | `ai:skills`，发布和回滚另需 `ai:publish` |
| `/admin/ai-writing/tasks` 及子路径 | `ai:seo` 加页面的 `pages:write` 或类目的 `projects:write`。创作、全文优化和手改稿复审另需 `ai:body`。带 `page_id` 另需 `pages:read`，带类目项目预览或关联项目另需 `projects:read` |
| `POST /admin/ai-writing/pages/:id/original-review`、`POST /admin/ai-writing/tasks/:id/record-review` | 启用账号，`pages:read`、`pages:write`、`ai:seo`、`ai:body`。指定参考项目另需 `projects:read`，推进、读取和记录时均复核 |
| `GET /admin/ai-writing/pages/:id/revision` | `ai:seo`、`pages:read`、`pages:write` |
| `POST /admin/project-categories/seo-context` | `projects:read`、`projects:write`、`ai:seo` |
| [政策管理](../backend/internal/router/admin_policy.go)的 `/admin/ai-policies` 及子路径 | `ai:policy`，退回、发布、撤回、恢复历史版本另需 `ai:policy-publish`，查看影响另需 `pages:read` |
| `POST /admin/ai-writing/reviews/:id/confirm-seo` | 启用账号，`pages:read`、`pages:write`、`ai:seo`、`ai:body` |
| `GET /admin/ai-writing/reviews` | `pages:read`、`ai:seo`、`ai:body` |
| `POST /admin/ai-writing/policy-drafts/extract`、`GET /admin/ai-writing/sources` | `ai:policy` |
| `GET /admin/ai-writing/knowledge`、`/knowledge/links`、`/knowledge/research` | `ai:policy` |
| 批量核验、关闭写作缺口 | 同时具备 `ai:policy`、`ai:policy-publish` |
| `GET/PUT /admin/ai-writing/knowledge/settings`、来源新增、修改、手动检查、基线确认、栏目链接处理、暂停或恢复自动维护 | 同时具备 `ai:policy`、`ai:policy-publish`、`ai:manage` |

### 模型调用和错误处理

[设置字段](../backend/internal/dto/ai.go)兼容原有的 Sub2API 设置请求。全站只启用一套连接。`protocol=chat_completions`，后端在规范化后的 `base_url` 追加 `/chat/completions`，不跟随重定向。读取时保留协议和非默认端口，省略默认端口和末尾斜杠。

| 渠道 | 连接测试及 `action=apply` | 请求限制 |
| --- | --- | --- |
| `provider=sub2api` | 公网 HTTP(S) 基址，端口 1–65535，或与[服务器预设](../DEPLOY.md#模型渠道与网络配置)完全一致的私网 IP 基址。省略 `use_proxy` 或传 `false` | 直连，公网 DNS 结果必须全部为允许的公网 IP。输出上限用 `max_tokens` |
| `provider=openai` | 固定 `https://api.openai.com/v1`。`use_proxy=true` 使用预设代理，`false` 直连。省略时沿用当前 OpenAI 设置，初次切入默认直连 | 需使用 OpenAI API Key。代理不可用时不回退，输出上限用 `max_completion_tokens` |

- GET 和 PUT 返回 `use_proxy`、`proxy_available`、`sub2api_internal_base_url`。后两项只读，分别表示已配置格式有效的代理、获准使用的内网基址（无有效预设时为空字符串）。不接受客户端提交代理地址，不回显代理 URL 或凭据。测试返回结构不变。停用和清除仍只传 `action`、`version`。
- 切换渠道、协议、主机、实际端口或路径须用 `token_action=replace` 重填凭据。仅切换代理可 `keep`。更换凭据、模型、代理或重新启用需提交同账号、同连接、同版本的单次 `test_ticket`，5 分钟过期。测试记录绑定代理选择。后台或网关使用 HTTP 时，对应链路可能明文传输凭据和材料。
- `timeout_seconds` 为单次模型调用超时秒数，整数 1–120，默认 10。试连使用提交值，其他调用使用已保存值。仅修改已启用配置的超时无需重测。试连、技能试跑、任务 `step`、政策抽取和单次来源检查五条路径的服务端写入时限为 125 秒，[反代读取时限](../nginx/nginx.conf)为 128 秒，[浏览器请求上限](../frontend/utils/ai-timeout.ts)为 130 秒，计时覆盖响应体读取，超时不自动重试。
- OpenAI 经服务器代理时，若 TLS 握手因连接提前关闭或重置而中断，且尚未取得可发送请求的连接，网关在原时限内通过同一代理再建连一次。该操作不追加额度，不切换渠道。证书校验失败、超时、已取得连接、收到 HTTP 响应或发送状态不明时均不自动重发模型请求。
- 正文、SEO、技能试跑和政策抽取共用账号并发、分钟和每日额度，每日按 UTC+8 计算。预占每日额度后即使上游超时、取消或解析失败也计次。正文阶段与政策抽取输出最多 6000 tokens，SEO 最多 1800 tokens。材料预览、任务查询、采用复验、来源检查均不调模型。
- 400 表示参数不合法，401 未登录，403 授权或账号状态不符，404 记录不存在、任务不属于本人或已过期，409 版本、材料或操作状态冲突，422 敏感内容、语义校验或操作前提不符，429 达到限制，502 上游或输出异常，503 模型停用或配置不可用，504 超时。任务推进还会在成功响应中用 `state,reason` 说明失败、等待和待核情况。

### 正文审校和联动

本节[请求](../backend/internal/handler/writing_handler.go)相对于 `/admin/ai-writing`。[任务](../backend/internal/service/writing/task.go)只保存在当前后端进程，同账号的同一 `client_request_id` 与相同创建材料返回原任务，材料变化返回 409。任务只对创建人可见，空闲 30 分钟或创建后 2 小时过期，进程重启后失效。每账号最多 32 项，进程最多 256 项。客户端应使用响应中的最新 `revision`，以不含前导零的正整数字符串回传。

| 方法与相对路径 | 请求与结果 |
| --- | --- |
| `GET /pages/:id/revision` | 返回 `base_revision,updated_at`。已有页面以 `page_id,base_revision` 成对绑定底稿 |
| `POST /pages/:id/original-review` | 按页面 ID 准备已保存原文。必传 `client_request_id`（36 位 UUID）、`base_revision`，可传 `reader,references,project_ids`。返回 `{task,base_revision,subject,blocks,part_count,seo}`。初始任务为 `ready`，预览不调用模型 |
| `POST /tasks` | 必传 `client_request_id`（36 位 UUID）、`mode,scene,subject,budget`。已有页面按上轮审核修订时可传 `source_review{task_id,revision}`。返回任务，未调用模型 |
| `GET /tasks/:id` | 读取当前任务。请求中断时先查状态，避免重复计费 |
| `POST /tasks/:id/parts` | 仅 `uploading` 可提交 `revision,part,blocks`。第一批随创建发送，从 2 起顺序追加，全部到齐转为 `ready` |
| `POST /tasks/:id/step` | 传 `revision,action`。就绪或等待结束用 `continue`，失败后明确重试用 `retry`。仅重试可传 `extra_budget`，一次增补 1–6 次，总预算不超过 128。一次推进至多一次模型调用 |
| `POST /tasks/:id/cancel` | 传 `revision`。可取消上传、就绪、运行、等待和失败任务。执行中也接受该步开始前客户端可见的版本。追加预算和领取重试合为一次版本推进，不能用更早的版本取消后续步骤。已发出的调用可能计费，迟到结果不能回填 |
| `POST /tasks/:id/verify` | 传 `revision,fields`。返回 `task_id,adoption_revision,base_revision,fields`。每次验证生成新凭证，前一份失效 |
| `POST /tasks/:id/record-review` | 按原文任务 ID 传 `{revision}`，成功返回 `{recorded:true}`。仅登记已审核的数据库原稿，重复请求复验后不重复写入。不接受手动复审、写作或优化任务 |

[材料和上限](../backend/internal/service/writing/material.go)按模式区分。文本只传脱敏纯文字，服务端复查页面版本、项目范围、模型与本次任务绑定的技能快照、适用政策和当前权限。操作冲突时重新核对输入，客户端不得用旧结果覆盖新稿。

[任务依赖](../backend/internal/service/ai/skills/dependencies.go)在创建时绑定，覆盖尚未执行的阶段。编辑器和工作台在读取、推进、复验和采用保存时沿用同一范围。更新无关技能不使任务失效，相关已发布版本变更返回 409，必要技能不可用则阻止模型调用。

| 场景 | 实际绑定 |
|---|---|
| 单独 SEO | 通用规范、SEO |
| 新写或优化正文 | 通用规范、本模式的创作或优化、审核、修订、SEO |
| 已保存原文审核、手动修订后复审 | 通用规范、优化（仅用于旧稿策划）、审核、SEO |
| 政策提取、自动提取与独立核验 | 固定政策提示词。通用规范和审核版本用于可用性检查和调用记录。独立核验前、结果返回时复查依赖，已发出的调用按实际次数计量 |

以下写作材料限制与技能试跑、发布凭证分别校验。

- `create` 从非空主题创作新稿，不传现有页面编号或正文块。`optimize` 优化现有正文，首批传 `blocks`，总批数 `part_count` 默认 1，最多 24。两者限普通页面和新闻，主题最多 255 字。可选 `reader,brief,references` 分别最多 255、2000、4000 字，可带当前 `seo.title,seo.description`。可传最多 12 个不同的 `project_ids`，按请求顺序读取已发布项目的安全摘要，合计最多 2400 字。
- 每批 1–24 个 `{id,kind,text,read_only?,table_header?}`，含块间换行最多 4000 字。块 ID 全任务唯一。支持 `heading,paragraph,list_item,faq,table_row`，后两类必须只读。表格行通过 `table_header` 关联已提供的表头行。优化和修订均须保留原块数量、顺序、编号、类型和只读文字。图片、链接和编辑器结构不随整篇 HTML 外发。
- 新写与优化初始预算按批数 n 取 `2+2n` 至 `2+4n`，单批 4–6 次。[流程](../backend/internal/service/writing/flow.go)为策划 `plan`、逐批 `create/optimize`、独立 `review`，有可修正问题时再做一轮 `revise,recheck`。正文通过后执行一次 `seo`。单独 `mode=seo` 预算固定 1，不传创作材料、正文块或项目 ID 列表。
- 手改稿复审使用 `mode=review`，场景、正文块、分页上传、底稿和可选材料沿用 `optimize`。初始预算固定为 `2+n`，依次策划检索、逐批审核，正文通过后才生成一次 SEO。候选标题及正文块沿用提交的 `subject,blocks`，不会进入生成正文或自动改写阶段。需要修改时返回 `needs_review`，可再修订或按手工稿保存。新建文章人工采用后可原样复审，不传 `page_id,base_revision,source_review`。AI 按意见修订使用 `mode=optimize`。两者均可用 `brief` 传意见，用 `references` 传参考资料，政策依据由任务独立检索核验。
- [任务响应](../backend/internal/dto/writing.go)包含 `task_id,revision,state,stage,part,calls,budget,expires_at,body_approved`，可带 `resume_at,reason,article_title,blocks,changes,issues,checks,evidence,coverage,seo`。状态有 `uploading,ready,running,waiting,failed,needs_review,done,cancelled`。限频等待按 `resume_at` 继续，失败后的重试须明确发起。正文已通过而 SEO 失败时可单独复验正文。
- `failed` 时按 `stage,part` 定位当前步骤，`reason` 是供编辑查看的脱敏原因，不能按提示文字判断是否重试。`issues` 保留已完成步骤的待核项。优化中断时 `blocks` 可能只有已完成的批次，不能把未返回的正文视为删除。模型调用日志的 `failure` 用于区分连接、限流、超时、输出截断和本地校验等原因，不记录请求正文或模型原文。

### 按上轮审核问题修订

- 已有页面的 `optimize` 和 `review` 可在创建任务时提交 `source_review`，只含 `task_id`（上轮任务 UUID）和 `revision`（无前导零的正整数字符串）。省略时保留原行为。使用引用时 `brief` 只填人工意见，可留空或填满 2000 字。自动审核明细和旧证据不占用 `brief` 或 `references`。
- [引用校验](../backend/internal/service/writing/source_review.go)要求本人未过期的 `needs_review` 任务，场景、页面和底稿版本一致。失效或非本人返回 404，状态、版本或内容不匹配返回 409。原任务涉及项目资料时，后续任务仍复查 `projects:read`。不允许以请求体传入核验结果或采用证明。
- AI 修订对照上轮输入的标题和全文，允许空白、编号和分批变化。多批正文在最后一次 `/parts` 收齐时核对，失败不推进该批。手改复审允许修改标题和正文，无法可靠定位的旧问题只作全文核对线索。任务创建后保留独立的问题快照，上轮过期不影响继续或重试已创建任务。
- 策划阶段只送去重后的问题摘要。优化、审核、自动修订和复审按批传递完整的相关位置及全篇问题。只读块仍须核验。任务编号和版本不发往模型，旧审核结果不能替代本轮证据、全文审核或保存复验。预算和采用流程不变。

### 已保存原文审核

- [准备原稿](../backend/internal/service/writing/original.go)从数据库读取未删除的普通页面或新闻，核对整页版本，按页面类型确定场景。请求不接受标题、正文、SEO、批次或预算。可选读者、公开资料及参考项目与手改复审采用相同限制。预览中的 `seo` 为脱敏后的现有搜索标题和描述。
- [提取正文](../backend/internal/service/writing/original_content.go)直接解析已保存的 HTML，按顺序提取只读文本块，保留表头引用，忽略图片及链接目标等属性。段首空格、旧版格式无需经编辑器重新序列化。遇到敏感文字、隐藏内容、无法完整读取的表格或超限正文时整篇拒绝，返回 422。每批最多 24 块、4000 字，最多 24 批。
- 工作台确认后使用预览任务的最新 `revision` 调用 `/step`。预算为批数加 2，覆盖检索策划、逐批审核及通过后的 SEO 建议。使用既有任务查询、取消和重试机制，不能追加正文或通过 `/verify` 取得改稿凭证。关闭或更新未调用的预览会取消并释放任务名额。
- [记录审核](../backend/internal/service/writing/original_record.go)要求全文通过且覆盖完整，任务已完成或仅最后的 SEO 建议生成失败。工作台自动提交记录请求，失败可单独重试。服务端复验当前授权、任务、版本和依据，事务内锁定页面并重新提取原文，逐批核对通过的标题和正文，只更新审核摘要和政策引用。版本或依据变化返回 409。正文、SEO、发布状态和页面更新时间保持不变。未通过时仅展示问题，选择修订后再交接给编辑器。

### 按事实核对与复审

[写作检索](plans/seo-copy-assistant.md#政策依据与审核)从选题、简报、标题、表格和各句拆分问题，按请求构建全文索引。已发布版本超过 4,096 时停止检索，禁止用截断的集合判断冲突。按问题分配最多 12 个候选，策划最多选 8 项依据。明确依据超限时阻断自动采用。审稿接收各依据所有短引。提纲、成稿和修订触发补查，结合原文、地区、计划、事项、对象、事件和日期重新核验版本。检索到的候选不直接算作证据。缺少适用依据、时点不明、已撤回或存在冲突时保留问题。仅对本次任务实际提供的证据编号核对引用，不接受前端直接指定审核结果。

[覆盖校验](../backend/internal/service/writing/coverage.go)按标题和正文位置核对 `checks[{ref,status,reason,evidence_ids?}]`，逐项状态可为 `context,supported,unverified,incomplete`。`coverage` 返回 `total,assessed,status`，区分 `no_policy`（无须政策依据）、`supported`（有适用依据）、`missing_evidence`（缺依据）、`incomplete`（未完整审核）。覆盖不完整或复审仍有未决事项时转入 `needs_review`，允许人工确认填入表单，不能作为已通过正文采用。

### SEO 建议与类目材料

- 单独 `seo` 使用 `subject` 和 `seo:{title,description,excerpt?,partial?}`。[校验](../backend/internal/seo/input.go)限制标题 128 字、描述 512 字，普通页面和新闻摘录最多 4000 字。类目仅支持单独 SEO，主题最多 128 字，简介最多 1200 字。正文联动使用审核通过的稿件与新标题，最多取 4000 字，超出时标记部分覆盖。
- 类目附带项目资料时，先传 `{category_id}` 到 `POST /admin/project-categories/seo-context`，返回 `{context_revision,items,partial}`。[预览服务](../backend/internal/service/ai/assistant/material.go)只读未软删除的已发布关联项目，按关联排序值和项目 ID 升序，最多 12 条、合计 2400 字。每项只有 `ref,name,country,tagline,target_crowd`。跳过不安全材料或达到上限时可能标记 `partial=true`。创建任务时成对提交 `category_id,context_revision`，由服务端重新读取、核对，不上传项目全文。
- [SEO 结果](../backend/internal/seo/result.go)包含 `request_id,status,reason,focus,warnings,basis`，可带 `context_basis,issues`。仅 `suggested` 返回 `suggestion{title,description}` 与 `apply{title,description,both}`，每种组合用 `allowed,reason` 指示能否采用。`keep,needs_input,needs_review` 只作提示。单独 SEO 不代表已审核全文。

### 采用、保存与工作台

#### 工作台全局列表

工作台的后台查询返回 `Cache-Control: no-store`。旧的政策影响、待复查和按编号定位原稿接口保留原有筛选及权限。

| 路径 | 参数及语义 |
|---|---|
| `GET /admin/seo-workbench/articles` | 需 `pages:read`。按置顶、排序值、编号倒序的后台顺序查询已发布且未删除的普通页面与新闻。`page` 从 1 开始，`per_page` 默认及上限 20。传 `q` 匹配 ID、标题、SEO 标题或路径，`kind=page/news` 区分类型，`indexable=true/false` 按收录筛选，`focus_id` 定位指定文章，`refresh=true` 强制重算 SEO。 |
| 同一列表的审查维度 | 另需 `ai:seo`、`ai:body` 和有效账号角色。可传 `state=pending/approved`，`reasons` 支持 `untracked,evidence,revise,review,seo`，最后一项专指仅 SEO 待核。无复查权限不返回审查汇总和行内结论，按状态或原因检索返回 403。 |
| 同一列表的 SEO 维度 | `issues` 支持标题缺失、描述缺失、标题重复、标题相似、描述重复、内容回退、全站回退、不收录、待核实、无异常。多值参数使用英文逗号分隔，组内取并集，各组取交集。查重和问题统计在任何筛选和分页之前完成，按文章去重。 |
| `GET /admin/seo-workbench/reviews?ids=5,8,2` | 权限同审查维度。全站检查中的文章按可见编号获取相同的审查结论，不重复传输正文。传 1–20 个正整数，按首次出现顺序去重，排除已删除、下架和非文章类型，返回 `items,total`。 |
| `GET /admin/seo-workbench/articles/:id/history` | 权限同审查维度。按 `page`、`per_page` 分页，按新到旧返回 `items,total`。文章未发布或不存在返回 404。`current` 说明当时的保存稿与当前保存稿摘要一致。候选稿只绑定起始底稿。 |
| `GET /admin/seo-workbench/metrics` | 权限同审查维度。`from`、`to` 必填，格式 YYYY-MM-DD。按北京时间含首尾日期，最多 366 天。返回区间 `total` 和按日期倒序的有记录日 `days`。仅统计查询时仍已发布的文章，区间文章数单独去重。 |

列表响应为 `summary,page,total,items`。`summary` 中 `all,issues,pending,approved,reasons` 统计整个来源，`total` 只计筛选后的文章，超出范围返回最后一个有效页，空列表返回第 1 页。每项的 `source` 沿用原稿定位接口的字段，`position` 保留筛选前的序号。`issues` 是问题列表，`related` 最多返回 20 个对照的路径、标题和描述。可见时 `review` 包含原因、状态、可选的 `approved_at` 和仅 SEO 待核时的 `seo_review`。按完整保存稿、关联政策和当前时点重算有效性。政策仍适用于历史事件且无需修改的文章计入通过。旧稿没有可靠通过时间时省略时间。

#### 审查历史

- 新增 [000052](../backend/database/migrations/000052_article_review_events.up.sql)。已通过的原文登记、采用整稿和仅 SEO 复核分别以 `original/adopt/seo` 与业务变更同事务提交。预览、没有采用的通过候选、手动填表及普通保存不产生通过事件。
- 绑定已保存页面的原文或候选任务最后一次审校进入 `needs_review` 且各批已完整核对时，锁内复核底稿、引用和有效期后追加 `original/candidate` 的 `evidence` 或 `revise` 记录。追加失败仍可读取本次结果，通过 `task.reason` 提醒。无完整记录的历史文章不能据此推断实际从未送审。
- 只存文章和操作人编号、底稿摘要、操作、结论、核对数量和时间。历史不保存模型原始回答、意见或可恢复的候选正文，不替代采用凭据。历史 `missing` 仅统计明确缺乏依据的核对条目，整篇缺证可能没有单条缺证。
- 各日及合计均返回全文审查次数 `attempts`、去重文章数 `articles`、通过次数 `approved`、待补证 `evidence`、待修订 `revise` 和单独 SEO 复核次数 `seo`。通过率为通过次数除以全文审查次数，零次显示横线。文章下架或删除会使该文章退出按日期查询的已发布范围。

#### 审核与采用

[采用复验和保存](../backend/internal/service/writing/save.go)使用 `fields` 指定不重复的 `body,title,description`。后两项指 SEO 标题和描述，须满足对应的 `apply`。正文任务必须含 `body` 且 `body_approved=true`，包括文章标题和正文。单独 SEO 不得含 `body`。复验仅适用于 `done` 或已有可采用正文的 `failed` 状态。任务不会自行写入或发布内容。

- [新增](../backend/internal/dto/page_request.go)或[修改页面](../backend/internal/dto/update_request.go)可将复验结果原样放入可选 `ai_adoption`。凭证有效 15 分钟，受任务期限限制，成功保存后不可复用。服务端检查当前用户、页面、底稿版本、证据和净化后保存内容，冲突回滚。采用正文时在同一事务记录已用政策版本、适用时点、原句和保存稿摘要，无政策主张也保留审核记录。普通保存无须凭证。类目仍走原保存接口。
- [人工采用](../frontend/utils/seo-writing-adoption.ts)适用于 `body_approved=false`。优化阶段失败时，返回块须完整对应第 1 至 `part-1` 批，按原块位置只填入变更文字。审核、修订或复审中断或转入待核时，完整候选可填入文章标题和正文。两者均保留 SEO。用户确认后通过 `GET /admin/ai-writing/tasks/:id` 复查权限、版本和展示的稿件，不调用 `/verify`。按手工稿保存不传 `ai_adoption`，编辑已有页面仍传 `base_revision`，不新增正文审核通过记录。
- [工作台](../frontend/pages/admin/seo-workbench.vue)一批最多选择 20 项，按预算逐项创建任务，不提供批量写入。整稿优化只接收材料覆盖完整的页面和新闻。失败会停止队列，已完成的批次或完整候选稿可通过[站内交接](../frontend/utils/seo-writing-handoff.ts)送回编辑器。交接仅在当前会话保留 30 秒，仍需由用户采用并保存。
- [单篇审核](../frontend/components/admin/SeoReviewPanel.vue)的补证、修订意见与未保存修改仅驻留当前浏览器会话内存，按审核范围和底稿版本隔离。退回补证、记录意见不更改服务端的复查状态。按意见修订与手动复审沿用 30 秒交接，进入编辑器后另行确认调用。单独 SEO 补证使用已有 `seo.excerpt` 和 `partial=true`，只传选定文字。选政策需 `ai:policy`，通过 `GET /admin/ai-policies` 分页搜索，读取详情的 `current.state=active` 快照，发送或交接前重读核对。材料不能替代全文审核凭证。
- 工作台的[单独 SEO 建议](../frontend/composables/useSeoHandoff.ts)在当前会话交接，30 秒内打开目标记录。填入前再核对权限、发布状态和材料。交接后失去 AI 权限会阻止继续采用和直接保存，保留手工修改。明确撤去建议后，仍有对应资源编辑权限时可手工保存。用户按手工编辑保存，不携带 `ai_adoption`，不会产生正文已审记录。编辑器内的单独 SEO 任务采用仍需复验与凭证。
- [搜索分析](../frontend/components/admin/SeoSearchData.vue)只在本机内存处理用户授权的 UTF-8 CSV，最多 4 MB、50,000 条，不向模型发送搜索词、咨询量或统计值。按词选题显示来源行号，同词仅取一个落地页。对比限同平台、同页面、同一统计维度，按词文件还限定同词。排除采用当天，前后各 1–365 天，点击率按合计点击除以合计曝光。仅按页数据支持另行授权的真实每日咨询量，咨询转化率按归因咨询量除以点击量。日期缺失不补零，窗口变化不证明改稿效果。

### 技能版本与试跑

[六项初版](../backend/internal/service/ai/assistant/writing_skills.go)各自从 v1 起版。通用规范依赖其余五项的生效版本，每项专项规则只依赖通用规范。当前发布必测套件版本为 1。每份样例只调用一个阶段，样例中的虚构事实不进入真实写作请求。

| 技能键 | 作用 | 必测材料 |
| --- | --- | --- |
| `writing-common` | 通用写作规范 | 普通页创作、新闻优化、三类 SEO，共 5 条 |
| `writing-create` | 新稿策划、创作 | 普通页和新闻各 2 条 |
| `writing-optimize` | 旧稿策划、全文优化 | 普通页和新闻各 2 条 |
| `writing-review` | 事实审核、复审 | 普通页和新闻各 2 条 |
| `writing-revise` | 自动修订 | 普通页和新闻各 1 条 |
| `writing-seo` | SEO 优化 | 普通页、新闻、类目各 1 条 |

以下路径相对 `/admin/ai-writing/skills`。[版本管理](../backend/internal/service/ai/assistant/skills.go)中草稿操作须传 `active_version,draft_revision`，试跑、发布、回滚还要回传 `dependencies,model_settings_version,suite_version`。变更规则、依赖或配置后旧凭证不能发布。

| 方法与相对路径 | 行为 |
| --- | --- |
| `GET` 根路径、`GET /:key` | 列表固定六项。详情含 `initial,active,draft`、版本信息、`can_test,samples,tests`。草稿变更、发布和回滚返回同型详情 |
| `PUT /:key/draft` | `action=save` 提交 `rules{steps,requirements,positive_example,negative_example}`，前两项必填，四项合计最多 4000 字。`discard` 不传规则。两者均递增草稿修订号并清空测试进度 |
| `POST /:key/test` | 传 `target=active/draft`、`stage,scene` 及 `sample_id` 或临时 `sample` 二选一。阶段和场景须与该技能提供的样例一致。临时材料含 `subject,title,description,excerpt`，页面或新闻附对应 `page_type=default/news`，类目省略 |
| `POST /:key/publish` | 传 `reviewed=true,note,test_ids`，说明 1–200 字，草稿必须与生效版不同，凭证须完整对应本轮全部必测的最新通过记录 |
| `POST /:key/rollback` | 传 `reviewed=true,note,target_version`。用历史规则创建新的生效版本，保留已有团队草稿。基准版本过期的草稿须重新保存后才能试跑和发布 |
| `GET /:key/versions`、`GET /:key/versions/:version` | 按版本倒序，`page,per_page` 默认 1、20，最多 100，分页信息在顶层 `pagination`。单版详情另含规则 |

[试跑](../backend/internal/service/ai/assistant/trials.go)使用技能详情中的 `samples`，每项包含 `id,name,stage,scene,input`。六项技能共 22 个必测组合。`sample_id` 必须属于当前技能，且阶段和场景与选项相符。未知或已移除的样例 ID 返回 400，不调用模型。

试跑响应包含版本信息、`target,stage,scene,test_id,passed,message,latency_ms,tests` 和 `sample_kind`。正文阶段读取纯文本 `preview`，SEO 阶段读取 `result`。`required` 表示必测样例，只有草稿的必测结果会更新发布凭证。`custom` 表示自定义临时材料，`passed=false` 仅表示不计入必测。对比生效版与草稿时，每份材料分别请求两次，可停止后续请求或手动继续。

[000041](../backend/database/migrations/000041_add_ai_writing_skills.up.sql)只补充缺失的六项规则和初版记录。[000044](../backend/database/migrations/000044_remove_legacy_ai_skills.up.sql)精确删除 `seo-common,seo-page,seo-news,seo-category` 四个旧键在 `ai_skills,ai_skill_versions` 的记录，包括历史、草稿和测试进度。升级前须备份，降级时从备份恢复自定义数据，down 脚本无法重建。

### 来源监测、政策提取和待复核文章

[接口](../backend/internal/handler/policy_sources.go)列表支持 `page,per_page`，默认 1、20，最多 100，返回 `data:{items,total}`。下列路径相对 `/admin`。

| 方法与相对路径 | 请求与结果 |
| --- | --- |
| `GET /ai-writing/knowledge/settings`、`PUT /ai-writing/knowledge/settings` | [监测配置](../backend/internal/service/policy/settings.go)读取和保存均返回 `source_urls,source_prefixes` 字符串数组、`monitor_enabled,auto_review` 布尔值、非负整数 `model_daily_limit`、模型名 `embed_model` 和修订号 `revision`。PUT 须完整提交这七项，空数组、空模型名、false、0 有效。请求体上限 64 KiB，字段缺失或格式不符返回 400，地址或模型不合规返回 422，修订号冲突返回 409 |
| `GET /ai-writing/sources` | 返回来源配置、`id,revision,trusted,monitoring,status,difference` 和可用的 `attempted_at,checked_at,changed_at,next_check_at`。另含 `directory,parent_id,confirmed,pending,confirmed_at,success_count,failure_count,last_error,intake`，列表提供 `intake_state,intake_reason,attempts,next_attempt_at` 等诊断，`next_check_at` 为最早可检查时间 |
| `POST /ai-writing/sources`、`PUT /ai-writing/sources/:id` | 必传 `title,url,interval_hours,enabled`。可选 `directory` 表示公告栏目，`intake` 表示独立原文可自动入库，两者互斥，默认关闭，更新时须保留原选择。标题 1–180 字，间隔 24–720 小时，表单默认 168。更新须带当前 `revision`。已有来源不能换 URL |
| `POST /ai-writing/sources/:id/check` | 传当前 `revision`，同一来源两次尝试间隔至少 5 分钟。读取一次来源并记录状态、时间和差异。状态有 `unchecked,baseline,unchanged,changed,failed` |
| `POST /ai-writing/sources/:id/confirm` | 传 `revision`，对最新成功材料确认比较基线，返回来源。不能借此延长政策复核日 |
| `GET /ai-writing/knowledge` | 支持 `status=normal/updated/waiting/attention/retrying/future/historical/paused` 及 `ready/due`。`updated` 表示近 30 天自动发布，和其他状态有交集。`ready` 为可直接核验，`due` 为七日内到期。汇总 `published,covered,ready,due,sources,healthy,failed,changed,discovered,missing,auto_enabled,normal,updated,attention,retrying,future,historical,paused,model_daily_limit`。条目附 `checked_on,paused,attempts,next_attempt_at,last_update_at`、依据、差异和原因，不再返回 `auto_until` |
| `POST /ai-writing/knowledge/:id/maintenance` | 按政策编号传 `version,revision,paused`，返回 `id,paused`。暂停时保留原核验时限，恢复时重新排队。版本或修订不符返回 409 |
| `POST /ai-writing/knowledge/verify` | 传 `reviewed=true` 和 1–20 项 `items[{policy_id,version,revision,token}]`。提交已移除的 `allow_auto` 字段返回 400。事务重查来源、政策、草稿与栏目，通过后只写核验记录，返回 `verified`。版本或依据变化不部分成功 |
| `GET /ai-writing/knowledge/links`、`POST /ai-writing/knowledge/links/:id` | 查询待核链接和已关联目标。`state` 为 `waiting/retrying/attention`，附 `reason,attempts,next_attempt_at`。`action=monitor` 和 `title` 登记新来源并允许入库，`action=ignore` 终止当前栏目分配的任务。返回 `id` |
| `GET /ai-writing/knowledge/research`、`POST /ai-writing/knowledge/research/:id/resolve` | 查询缺证检索词、出现次数及可用的公开原文片段。传 `occurrences` 确认当前次数，若期间又出现则返回 409。无匹配时仅累计匿名缺口，不保存客户原句。返回 `id` |
| `POST /ai-writing/policy-drafts/extract` | 传完整 `scope` 和 `budget=1`。提供已脱敏 `material` 或成对的 `source_id,source_revision`。使用来源时可带不超过 280 字的 `anchor`。校验定位唯一、检查成功、版本及授权有效，模型只接收最多 12,000 字的合格段落。PDF 由服务从新引文重新定位页码。返回 `draft,gaps,calls`，供编辑确认后走原草稿、送审与发布接口 |
| `GET /ai-writing/reviews` | 可按 `status=review/revise/untracked` 筛选普通页面和新闻，分别表示需要复核、建议修订和无完整记录。无完整记录时先审核原文，无需预填修订意见。传 `published=true` 只查已发布文章，传 `ids=5,8,2` 限定当前页的 1–20 个正整数编号。各条件取交集后统计和分页，先返回有待核引用的文章，再列出未建记录的文章。按 `page_id` 对应站内检查行。省略两个新条件仍含草稿且不限制编号。只有整页仅 SEO 待核时返回 `seo_review{base_revision,title,description}` |
| `POST /ai-writing/reviews/:id/confirm-seo` | 按页面 ID 人工确认当前搜索标题和描述，传 `{base_revision}`。事务重查整页底稿、正文及全部引用。成功仅更新审核摘要和审计记录，不改稿或调用模型。格式错误 400，缺权 403，页面不存在 404，过期、重复或另有待核原因 409 |
| `GET /ai-policies/:id/impact` | 可传正整数 `version`，只列引用相应政策或版本的文章。按保存摘要、范围和事件日评估影响，可另有 `historical,unchanged`，按更新时间和页面编号倒序 |

[AI 政策监测](../frontend/pages/admin/ai-policy-settings.vue)位于「系统设置 → AI 政策监测」，也可从政策知识库进入。菜单、直达页和后端读写均需 `ai:policy`、`ai:policy-publish`、`ai:manage`，无需网站权限。独立按钮「保存监测设置」只提交监测配置。首次保存前 `ai_policy_settings` 表的单例为 SQL NULL、版本 0，沿用六项 `AI_POLICY_*` 有效环境值。保存后以数据库快照为准。缺行、快照损坏或修订号不符都会报错并阻止启动，不得恢复环境授权。冲突保留编辑内容，重新加载前确认放弃。

[来源检查](../backend/internal/service/policy/fetch.go)要求 `source_urls` 精确核准完整地址，或 `source_prefixes` 核准以 `/` 结尾的具体子目录。只请求公网 HTTPS，拒绝重定向、内网和歧义路径。页码 `#page=N` 只作引文定位。网页和文本最多 4 MiB，PDF 最多 16 MiB，规范化正文最多 2 MiB。一般请求限 30 秒，PDF 或以 `/file` 结尾的请求限 95 秒，PDF 解析另限 15 秒。手动检查写响应期限 125 秒，Nginx 读取期限 128 秒。失败保留上次成功原文，记录原因，禁止用于新核验。栏目首次检查记录已有链接，后续变化进入待核。同站核准栏目下每次最多新增 10 个来源，超过 500 条链接的栏目须拆小。

[定期检查](../backend/internal/service/policy/sources.go)默认关闭，须配置 `monitor_enabled=true` 并启用对应来源。首次计划按资源错峰，数据库跨实例每五分钟最多放行一个自动任务。临时故障间隔从一天倍增至正常周期，403 和 404 按正常周期再查。手动操作冷却中返回 429。参数无效返回 400，地址未核准或材料不适合提取等业务校验返回 422。来源配置和手动操作使用相同修订号。

[自动维护](../backend/internal/service/policy/maintenance.go)跟随监测开关，显式 `auto_review=false` 停用。已核原件未变且全部短引定位正确时刷新核验，期限从最早的成功采集日计算，受适用期限制。新原文或事实变化需独立提取和验证。`model_daily_limit` 默认 10，按请求占额，设为 0 停用自动模型。独立入库成功状态包括 `published,linked,irrelevant`。`verify,auto_verify,auto_update,auto_create,auto_pause,auto_resume,auto_block` 分别记录人工核验、系统核验、系统发布变更、自动新增、暂停、恢复和阻断，系统操作 `actor_id=0`。

[政策列表](../backend/internal/repository/policy_repo.go)可返回 `blocked=true`。`state` 仍表示编辑流程。已出现实质疑点的依据暂停使用，查询不回退到已被替代的旧版。写作、采用及保存按有效版本和核验状态复查。仅刷新核验日期不使原有写作凭证失效。已结束或被取代的历史规则仅在明确过去事件日、处于当时适用区间且当时核验有效时可引用，撤回或阻断的资料不适用。

[政策抽取](../backend/internal/service/policy/extraction/service.go)按一次模型调用计量，手填材料同样最多 12000 字。抽取和检查均不直接改稿。[复核项](../backend/internal/dto/policy_source.go)含 `page_id,title,page_type,status,reason,updated_at`，可有 `event_date,version,suggestion`。建议依据真实引用及旧版与新版结论、条件、例外和日期生成，不自动更改页面。发起修订仍需编辑权限和写作任务预算。

[复核范围](../backend/internal/service/policy/impact.go)适用于普通页面和新闻。已审稿只改搜索标题或描述，且页面类型、文章标题和正文仍与审核依据一致时，保留原引用，`status=review` 并提示“仅 SEO 待核”。品牌、标点同样要核对。恢复已审原稿时不再仅因中间编辑挂起复核。原政策撤回、失效或结论更新时优先说明政策影响，同时提示核对 SEO。按政策或版本查询只判断该范围的引用。正文变化或旧记录无法确认范围时整稿待核，未跟踪的页面仍为 `untracked`。封面、排序及单独发布状态不改变正文审核依据。

### 政策知识库管理

[知识库列表](../backend/internal/service/policy/knowledge/index.go)按当前授权、栏目、来源时效、发布版本和维护状态刷新索引。全局汇总保持跨页一致的计算口径，`total` 是所选筛选条件下的条数。列表返回的凭证只用于提交比对，[批量核验](../backend/internal/service/policy/maintenance/verify.go)重新锁定并检查事实。

[管理接口](../backend/internal/handler/policy_handler.go)以下均相对于 `/admin/ai-policies`。创建和变更返回[政策详情](../backend/internal/dto/policy.go)。除创建外，写操作都须传详情中的 `base_version,draft_revision`，包括值为 0 的版本。每次成功修改递增修订号并记录事件。退回、发布、撤回、恢复还须给出 1–400 字的 `reason`。

| 方法与相对路径 | 请求与结果 |
| --- | --- |
| `GET` 根路径 | 支持 `jurisdiction,program,topic,state` 等值筛选，`keyword` 匹配编号或标题，`review_by` 查询不晚于指定日期的复核事项。状态可取 `draft,review,published,withdrawn,empty`，按更新时间和 ID 倒序 |
| `POST` 根路径 | 传 `policy_key,draft`。编号唯一，2–64 位，小写英文字母开头，可含小写字母、数字、短横线、下划线。初始修订号为 1 |
| `GET /:id` | 查看摘要、可选的 `draft`、最近发布的 `current` 快照、`conflicts` 冲突编号及最近 30 条 `events` |
| `PUT /:id/draft` | `action=save` 提交完整 `draft`，`discard` 不传草稿。无已发布版本时丢弃后保留空条目 |
| `POST /:id/review` | `action=submit` 完整校验后送审，`return` 退回待审稿，退回另需发布权限 |
| `POST /:id/publish` | 仅待审稿可发布，传 `reviewed=true`。与其他编号同范围、同事件且有效期重叠时拒绝发布。成功生成递增的不可变快照，清空草稿 |
| `POST /:id/withdraw` | 传 `target_version` 撤回指定版本，发布版本号不倒退，已被取代的旧版本不自动恢复 |
| `POST /:id/rollback` | 传 `target_version`，已有团队草稿时拒绝。历史快照恢复为新草稿，清空核验日和复核期限，重新核验、送审、发布后才能使用 |
| `GET /:id/versions`、`GET /:id/versions/:version` | 历史按版本号倒序，状态为 `active,future,historical,withdrawn,expired`。单版详情含 `snapshot` 和该版最近 30 条事件 |

政策列表与历史均以 `page,per_page` 分页，默认 1 页 20 条，每页最多 100 条。响应使用 `data: {items,total}`，后台直接读取这两个字段。发布、撤回和恢复路径不另传 `action`。

[草稿字段](../backend/internal/policy/rule.go)和[服务端校验](../backend/internal/service/policy/evidence/validation.go)如下。保存草稿须有标题，已填字段须符合格式。送审和发布还要求完整资料。

- `title` 最多 120 字。五个范围字段与匹配接口相同，依次最多 40、80、80、80、60 字。结论 `conclusion`、条件 `conditions`、例外 `exceptions`、正例 `example` 和反例 `counterexample` 各最多 500 字，无例外时明确填“无”。
- 政策草稿、单版快照及按事实匹配的适用证据可带 `effective_on`，仅填官方明确的生效日。旧草稿修改省略该字段保留原值，空串清除。适用起日不能早于该生效日。恢复历史为草稿时保留该字段。浸大和港大的来源仅允许[服务端校验规则](../backend/internal/service/policy/evidence/validation.go)列出的两个确切页面，不扩展院校域名。
- 适用期从 `valid_from` 当日起，至可选 `valid_until` 当日之前。`checked_at` 不晚于当日，`review_due_at` 必须晚于当日。到期停止匹配，即使事件日位于适用区间内。
- `sources` 应有 1–3 条来源。每项含 `authority,title,url,section,quote,language`，可选 `issued_on`，发布日期不晚于核验日或当日。短引最多 280 字。来源只允许受认可官方域名的 HTTPS 链接，不接受登录信息、端口或查询参数。该规则只适用于政策证据链接，模型基址仍支持 HTTP。

初始化资料另认可 10 个[逐一核验的官方主机](plans/policy-seeds/README.md#新增官方主机核验)。仅精确匹配 `www.moj.go.jp`、`oif.gov.hu`、`www.invest.gov.tr`、`residencymalta.gov.mt`、`icp.gov.ae`、`www.hasil.gov.my`、`imagrenada.gd`、`cip.gov.ag`、`parliament.gov.vu` 和 `cip.gov.st`，不扩展到下级域名。创建、保存、送审、发布和匹配复核沿用相同的来源限制，不自动抓取链接。字段、权限和官网接口不变。

## 普通列表

每种资源用独立的 `XxxListRequest` 表达筛选条件。前后台处理器分别绑定查询参数，共用服务与仓储查询。子资源按路径 ID 组装请求。调整时同步检查 [仓储接口与过滤器](../backend/internal/repository/interfaces.go)、模拟仓储、选项查询和两端参数。覆盖有无分页、空结果、总数、同值排序与显式 ID 顺序。

下表的 GET 接口使用 [PaginationRequest](../backend/internal/dto/request.go)。`page` 从 1 开始，`per_page` 上限 100。两项都大于 0 时执行 SQL 分页并返回顶层 `pagination`。省略任一项会返回全部匹配项，调用时应同时传入或同时省略。无需 `all=true`。

| 公开路径 | 后台路径 | 实际查询字段 |
| --- | --- | --- |
| `/projects` | `/admin/projects` | `name`、`country` 均为子串匹配。公开端固定 `status=1`，后台 `status` 精确匹配 |
| `/cases` | `/admin/cases` | `name` 子串匹配，`country_from`、`project_id` 精确匹配 |
| `/faqs` | `/admin/faqs` | `project_id`、`is_global`、`search`，关键词匹配问题或答案 |
| `/testimonials` | `/admin/testimonials` | `project_id`、`nickname`、`rating` |
| — | `/admin/pages` | `page_type`、`title`、`status` |
| — | `/admin/lawyers` | `name` |
| — | `/admin/leads` | `status`、`name`、`email`、`interested_project` |
| — | `/admin/media` | `search` 匹配文件名或原始文件名 |
| — | `/admin/users` | `role`、`status`、`username` |

### 项目可见范围

所有公开入口只提供 `status=1` 且未删除的项目。访问公开路径时，即使带登录令牌也应用相同规则。授权后台继续通过 `/admin/…` 访问未发布项目。

| 路径或场景 | 公开行为 |
| --- | --- |
| [项目列表](../backend/internal/handler/project_handler.go)与 [选项](../backend/internal/service/project/options.go) | 省略 `status`、传入 `0` 或重复传参都不能扩大范围。先筛选已发布项目，再计数、排序与分页 |
| [项目详情](../backend/internal/repository/project_repo.go) | 未发布、已删除和不存在均返回 404。关联资讯只含已发布文章。内嵌对比配置按保存顺序过滤并去重，不足两个可见项目时省略 `compare_config` |
| `/projects/compare` | 排除不可见项目和对应列。剩余不足两个项目时返回 400。原有最多五个 slug 的限制不变 |
| 首页和导航 | 隐藏下架项目的结构化链接、轮播、精选项及对应导航分支。公开读取不会写回过滤结果，重新发布后原配置可再次生效 |
| 案例、评价、FAQ、搜索 | 仅显示无项目关联或绑定到可见项目的记录。绑定到下架项目的案例详情返回 404。公开搜索只返回已发布文章 |
| 文章、相关资讯 | 已发布文章独立可见。失效项目从 `projects` 移除，旧字段 `project_id` 返回 `null`。相关资讯只按可见项目匹配，再按标签与其他资讯补足 |
| 公开版本与站点地图 | 下架项目的详情版本与不存在的项目一致。项目列表、关联文章、对比、首页和导航随发布状态刷新。站点地图排除下架项目及其关联案例 |

后台项目列表另附 `region_id`、`category_ids` 和 `categories`。后台选项、配置、编辑、跨状态 slug 查重、历史线索查询保持原范围。手工编写的正文和独立上传文件不随项目下架自动删除。

### 公开卡片与详情

`cover_image_variants`、`photo_variants`、`avatar_variants` 等[图片变体](media-variants.md#前端取图)字段按实际文件返回。规格值包含 `{ url, width, height }`，可含原图信息 `original`。未生成或无法读取的规格会省略。原有主图 URL 字段保持不变。文章、案例的公开详情和文章预览在展示时为正文图片补充尺寸和可用的等比候选，后台编辑仍读取原正文。

`POST /admin/media/upload` 的 `file` 和 `context` 用法不变，查询参数中的非空用途优先。成功响应的 `data.url` 指向未重新编码的原件，可识别时增加原图 `width`、`height`。媒体库 `variants` 保持 URL 字符串映射，新文件使用 WebP，转换期间可能出现 `legacy_` 前缀的旧 JPEG 登记。

| GET 路径 | 展示数据 |
| --- | --- |
| [`/projects`](../backend/internal/dto/project.go) | 列表与类目成员共用项目卡片，保留地区、封面、简介、投资额、办理周期和目标人群等展示字段。列表另含创建和更新时间。简介优先用 `tagline`，缺失时用 `overview_text`。政策正文和关联明细从 `/projects/:slug` 读取 |
| [`/cases`、`/cases/:slug`](../backend/internal/dto/case_response.go) | 列表返回最多 80 个字符的纯文本 `summary`。详情保留 `content`、投资额和办理周期。两者的可选 `project` 只含 `id`、`slug`、`name` |
| `/projects/:slug`、`/home-config` | 项目下的 `cases` 和首页的 `case_showcase.featured_cases` 使用同一份摘要规则，调用方从 `content` 改读 `summary`。首页保留 `project_name` 和配置顺序，后台精选案例仍返回正文。案例照片和项目评价头像可带[图片变体](media-variants.md#前端取图) |
| [`/site-config`](../backend/internal/dto/site_config.go) | 仅返回网站展示和功能配置，包括公开联系方式。咨询通知收件地址 `notification_email` 仅在后台设置读写 |

### 项目删除

[ProjectService.Delete](../backend/internal/service/project/service.go) 先检查导航引用。应用入口注入根仓储的实例事务，收集案例和评价 ID，清理子资源及项目。事务成功后才更新首页精选引用，项目、案例和评价在同一批快照上比对并写入。案例和评价单独删除也先完成删除再清理，清理失败记日志，后续后台读取可重试修复。独立构造的服务仍兼容包级事务及 `ErrTxNotReady` 回退，不能把事务失败当作未初始化重试。保留软删除字段，硬删除带 `gorm.DeletedAt` 的记录用 `Unscoped()`。同步检查[删除与回滚用例](../backend/internal/service/integration/project_delete_test.go)和[事务复用测试](../backend/internal/repository/tx_test.go)。

## 其他列表与搜索

| GET 路径 | 行为 |
| --- | --- |
| `/projects/options`、`/admin/projects/options`、`/admin/cases/options`、`/admin/pages/options`、`/admin/testimonials/options` | 始终分页，默认第 1 页，每页默认及上限均为 500。[选项 DTO](../backend/internal/dto/options.go) 各有独立筛选字段。后台[分页选择组件](admin-paginated-select.md)默认每次取 20 条 |
| `/admin/project-categories`、`/admin/project-categories/options`、`/admin/project-categories/:id/projects` | 始终分页，默认第 1 页、每页 10 条，上限 100。前两者支持 `name` 和 `status=draft` 或 `published`，最后一项按类目 ID 取成员 |
| `/pages`、`/lawyers` | [公开页面列表和详情](../backend/internal/dto/page_response.go)使用独立响应字段，保留正文。列表固定取 `published`，公开律师列表按空筛选条件查询，两者都不绑定分页查询参数 |
| `/admin/projects/:id/cases`、`/admin/projects/:id/testimonials` | 按路径中的项目 ID 查询，返回不分页的列表 |
| `/admin/pages/:id/projects` | 仅用于新闻，需同时具备 `pages:read` 和 `projects:read`。默认 `linked=true` 查已关联项目，`linked=false` 查可关联项目。支持 `name` 子串筛选，始终分页，默认第 1 页、每页 20 条，上限 100 条。包含草稿，排除已删除项目，每项仅含 `id`、`name`、`slug`、`status` |
| `/navigation`、`/admin/navigation` | 返回树。公开导航接受 `position=header`（默认）或 `footer` |
| `/project-categories`、`/project-categories/:slug`、`/project-regions` | 已发布类目列表、含项目卡片的详情、按项目 `ids` 批量查询地区。见[地区与类目](project-region-navigation.md) |
| [`/search?q=…`](../backend/internal/dto/search.go) | `q` 必填。按问题或答案匹配的 `data.faqs` 只含 `id`、`question`、`answer`、`project_id`、`is_global`。按标题或正文匹配的 `data.pages` 使用下方资讯卡片字段。两组均返回所有匹配项 |
| [`/sitemap-resources`](../backend/internal/repository/sitemap_repo.go) | 不分页，`data.projects`、`data.pages`、`data.cases` 按各自公开列表顺序返回 `slug`、`updated_at` 和 `created_at`。任一查询失败时接口返回错误。[站点地图](../frontend/server/routes/sitemap-urls.ts) 单独读取 `/project-categories`，该请求失败只跳过类目。资源接口保留已发布的旧 `about` 记录，`/sitemap-urls` 和 XML 排除跳转路径 `/pages/about`，只收录 `/about` |
| [`/projects/:slug`](../backend/internal/dto/project_detail.go) | `news` 包含全部已发布且未删除的关联资讯，按 `sort_order ASC, id DESC` 排序，空时省略。每项仅含 `id`、`title`、`slug`、`cover_image`、`created_at` 和可选的 `cover_image_variants`。官网每页显示 6 条，翻页无需请求。正文从 `/pages/*slug` 读取，后台项目资讯接口保持原有返回结构 |
| `/pages/*slug`、`/admin/pages/preview?slug=…` | 公开详情使用路径，支持多段 slug，仅查询已发布页面。后台预览使用查询参数，需 `pages:read`，可读取草稿 |
| `/pages/*slug`、`/projects/:slug`、`/cases/:slug` | 主记录不存在或不可见返回 404。主查询、构成详情的必要关联查询失败返回 500。官网首屏和站内跳转保留服务及网关错误，空详情兜底 502，错误页标记 `noindex`。独立的推荐请求失败仍展示正文 |
| `/admin/pages` | 需 `pages:read`。全量和分页的每行增加不透明字符串 `base_revision`，与 AI 写作底稿版本一致。公开端与选项列表不返回此字段。页面、工作台使用读取该稿时的版本，不通过更新时间推测 |
| `/admin/pages/audit-sources?ids=5,8,2` | 需 `pages:read`。待复查清单按当前页传入 1–20 个正整数编号，用逗号分隔。按首次出现顺序返回已发布且未删除的文章，跳过不存在的编号。响应 `data` 为数组，每项沿用后台页面列表字段，另含 `position`，表示仅筛选 `status=published` 时从 1 开始的序号。每页 20 条时序号 21 对应第 2 页。参数无效返回 400 |
| `/related-pages?slug=…` | 当前页须为已发布资讯。[推荐查询](../backend/internal/repository/page_repo.go)先找关联同一项目的资讯，再用匹配标签和其他资讯依次补足，排除当前页和重复项，最多 4 条 |

## 保存项目和网站配置

| 路径 | 写入范围与注意事项 |
| --- | --- |
| `PUT /admin/projects/:id` | [项目更新](../backend/internal/service/project/service.go)会覆盖名称、slug、状态等字段。提交完整编辑表单。类目归属 `category_ids` 单独处理，省略保留，传 `[]` 清空 |
| `PUT /admin/projects/:id/unpublish` | 需 `projects:write`，无请求体。仅将项目状态改为草稿并更新项目及所属类目的时间，保留其他字段和关联。重复下架成功，不存在或已删除返回 404 |
| `POST /admin/pages/:id/projects` | 需 `pages:write` 和 `projects:read`。向草稿或已发布新闻提交非空 `{ project_ids: [...] }`，在同一事务中去重并追加关联，保留原有关联和旧字段 `project_id`。无效项目使整批失败。两种新闻关联请求对不存在、已删除或非新闻页面均返回 404 |
| 新建、整稿保存与单独发布页面 | 状态使用原值 `draft` 或 `published`，创建时省略默认草稿。发布时要求非空标题及净化后含文字或有效媒体来源的正文。支持默认、`default`、`fullwidth` 和 `landing` 模板。无效发布返回 400，可保存草稿或下架旧稿。AI 采用同样检查 |
| `PUT /admin/pages/:id` | 需 `pages:write`。普通整稿保存必须带打开表单时的 `base_revision`。创建无此要求。AI 采用沿用 `ai_adoption` 绑定的版本及凭证校验。缺少版本 400，已删除或不存在 404，版本冲突 409。冲突时保留用户输入，重新核对底稿，禁止套用新版本重放旧稿 |
| `PUT /admin/pages/:id/seo` | 需 `pages:write`。提交 `base_revision,meta_title,meta_description`，三项必传。标题与描述上限为 128 和 512 字，显式空串保留官网回退行为。仅更新两个 SEO 字段，沿用页面编辑事务维护复查标记，不写入正文审核凭证。成功返回空数据，输入无效 400，页面不存在 404，锁内版本冲突 409。工作台保存成功后重新检查 |
| `PUT /admin/pages/:id/status` | 需 `pages:write`。仅接收 `status`（`draft` 或 `published`）与 `base_revision`，缺失、重复、额外字段或非法状态返回 400。在行锁内校验，过期返回 409，记录不存在返回 404。版本匹配且目标已生效时原样成功，否则仅更新状态和更新时间。成功后刷新列表 |
| `GET /home-config`、`GET /site-config` | 成功时以 `X-Public-Version` 返回同一快照的公开刷新版本。SSR 将其与内容一同序列化，JSON 白名单不变。首页七区块读取、结构或精选依赖查询错误返回 500，不附成功版本 |
| `GET /admin/home-config` | 需 `homepage:read`。未配置的区块允许缺失。区块查询、解码或精选依赖读取出错时返回 500，后台禁止以空配置覆盖。清理失效引用须等全部读取成功并比对原快照。官网 `public:home` 纳入七键实际内容，同毫秒写入也可识别 |
| `PUT /admin/home-config` | 需 `homepage:write`，后台读取仍需 `homepage:read`。按[首页区块](../backend/internal/service/homepage/sections.go)精确匹配七键，可只更新部分。空批次、越界键、重复顶层键、无效值或混合非法批次返回 400，缺权 403，存储故障 500。按稳定顺序在同一事务保存，失败整批回滚 |
| `GET /admin/site-config`、`PUT /admin/site-config` | [网站设置](../frontend/pages/admin/settings.vue)按下方[五组权限](#网站设置分组)读取与合并。GET 返回可读字段和 `revision`。PUT 提交 `revision` 及要修改的字段，成功只返回 `data.revision`。参见[咨询邮件](contact-email-notification.md)及[网站统计](statistics-setup.md) |

首页允许 `hero_slides`、`hero_trust`、`advantage_items`、`advantage_section`、`project_showcase`、`case_showcase`、`testimonial_showcase`。每个提交的区块整体替换，未提交区块不变。展示区只存标题、副标题与按顺序提交的 ID 数组，允许 `[]` 清空。ID 必须为已存在的正整数，不能重复。后台可保留下架项目。图片变体、精选对象均在读取时派生。见[后台选择组件](admin-paginated-select.md)。

### 网站设置分组

[路由](../backend/internal/router/admin.go)按操作检查是否具备任一对应权限，[服务](../backend/internal/service/site/permissions.go)按字段授权。每组的 `:read` 和 `:write` 相互独立，写权不授予读取能力。后台只显示可读组，编辑同一组还需写权限。图片浏览、上传仍使用媒体库原有权限。

| 权限前缀 | 可读写范围 |
|---|---|
| `settings` | `site_name`、`site_logo`、`site_favicon`、`hero_title`、所有 `contact_*` 公开联系方式、`copyright_text`、`icp_number`、`footer_tagline` |
| `seo` | `seo_title`、`seo_description`、`seo_keywords`、`og_image`、所有 `organization_*` 机构字段和 `same_as` |
| `integration` | `ga_tracking_id`、`baidu_tongji_id`、`custom_head_code`、`custom_body_code` |
| `notification` | `notification_email`，不进入官网响应 |
| `canonical` | `canonical_base` 留空使用部署地址，否则须为 HTTP 或 HTTPS 根地址。含凭据、路径、查询参数、片段或无效端口返回 400 |

- GET 省略不可读键。首次未设置时使用结构默认值，旧记录无版本时按 0 读取。官网 `GET /site-config` 维持原公开白名单，统计 ID 和自定义脚本仍用于官网加载。工作台扫描首页仍需 `settings:read`，定位网站 SEO 编辑还需 `seo:read` 和 `seo:write`。页面、项目与分页行为不变。
- PUT 示例 `{"revision":3,"seo_title":"新标题"}`。精确匹配键名，至少提供一个业务字段。未提交项保持原值，空字符串或空数组表示主动清空。兼容旧表单的 `same_as: null`。整表单也按全部出现的键判权，混入无权字段整批返回 403。缺版本、错误类型、重复或未知键、无效邮箱及统计 ID 返回 400。GA4 仅接受 `G-` 后接字母或数字，百度统计只填字母或数字，均可留空。
- 所有网站分组共用 `site_settings` 的一份修订号，独立于政策监测。冲突返回 409，保留本地输入。按字段核对最新值并合并后需要明确再次保存。存储异常、单例丢失或损坏返回 500。保存和 `operation_logs` 审计同事务，记录操作者、时间、修订号和实际变动的字段名，不记录字段内容。
- [权限迁移](../backend/database/migrations/000050_site_permissions.up.sql)仅为管理员角色初始化新增八项权限，旧站点个人拒绝按读写分别继承。普通角色及个人允许只保留基础范围，新组另授。前后台需同步升级，旧网站、角色和个人授权表单须先保留未提交内容再刷新。

## 项目对比与公开数据刷新

- `GET /projects/compare?slugs=slug-a,slug-b&fields=country,investment_amount` 用逗号分隔参数。[服务](../backend/internal/service/project/service.go)最多接收 5 个 slug，至少要查到两个项目。省略 `fields` 使用[默认字段](../backend/internal/config/compare_fields.go)，未知字段会跳过。
- `data.projects` 含 `title` 和 `slug`。每个 `data.rows` 元素含 `label`、`values` 和可选的 `items`。列索引对应响应中的项目顺序，按 slug 映射回界面选择顺序。两个页面入口与详情内嵌条件见[官网组件规范](public-ui.md)。
- [usePublicDataFreshness](../frontend/composables/usePublicDataFreshness.ts) 在同一次 SSR 结束时合并查询并记录版本，客户端挂载、切换路由或重新聚焦时合并检查 `GET /public-versions?keys=…`。接口返回版本键到字符串的映射。版本变化时按数据键调用 `refreshNuxtData`。数据缓存键与版本键不同时传 `{ versionKey, dataKey }`，并确认服务端已[注册对应前缀](../backend/internal/service/service.go)。`public:page:<slug>` 同时覆盖文章和关联项目的 ID、名称、slug。版本字符串仅用于相等比较。
