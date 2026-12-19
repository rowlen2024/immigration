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

下表均为后台专用路径，方法、请求白名单、响应示例和错误码详见 [V1.0 接口清单](plans/seo-copy-assistant-impact.md#新接口)和 [Go DTO](../backend/internal/dto/ai.go)。每次请求取当前有效权限，同时要求用户和角色均启用。默认只给 `admin` 角色增授四个权限码。角色授权与个人覆盖沿用原接口，授予新码前应核对对外发送和计费范围。

| 调用方与路径 | 要求 | 关键行为 |
| --- | --- | --- |
| [模型设置](../frontend/pages/admin/ai-settings.vue)的 `GET/PUT /admin/ai-settings`、`POST /admin/ai-settings/test` | `ai:manage` | 返回 `has_token`，不回显凭据。测试用固定样例，连接变化或重新启用须带同账号、同连接、同版本的单次测试凭证，5 分钟过期 |
| [技能管理](../frontend/pages/admin/ai-skills.vue)的 `GET /admin/ai-skills`、`GET /admin/ai-skills/:key` | `ai:skills` | 固定四项，详情含生效版、草稿、依赖、试跑进度和内置材料 |
| 同一技能下的 `PUT /draft`、`POST /test`、`GET /versions`、`GET /versions/:version` | `ai:skills` | 草稿保存或丢弃均更新修订号。试跑一次只测一个版本的一份材料。历史始终分页，默认第 1 页、每页 20 条、上限 100，版本号倒序 |
| 同一技能下的 `POST /publish`、`POST /rollback` | `ai:skills` 且 `ai:publish` | 校验版本、说明及人工确认。发布校验必测试跑标识，历史回滚创建新版本，保留并标记现有草稿待复核 |
| [编辑抽屉](../frontend/components/admin/SeoAssistant.vue)的 `POST /admin/pages/seo-suggestions` | `pages:write` 且 `ai:seo` | 传 `page_type` 为 `default` 或 `news`，主题取当前页面标题 |
| 同一组件的 `POST /admin/project-categories/seo-suggestions` | `projects:write` 且 `ai:seo` | 不传页面类型，主题取类目名称，摘录只取简介 |

模型基址 `base_url` 接受公网 HTTP 和 HTTPS，可指定端口 1–65535。测试、技能试跑和正式生成均使用所选协议，后端追加 `/chat/completions`，不跟随重定向。读取时保留协议和非默认端口，省略 HTTP 的 80、HTTPS 的 443 及末尾斜杠。目标协议、主机、实际端口或路径变更后，须用 `token_action=replace` 重新输入 Token 并通过测试。字段 `protocol` 仍为 `chat_completions`。

`timeout_seconds` 表示单次模型调用的超时秒数，取整数 1–30，默认 10。连接测试使用提交值。技能试跑、页面及类目建议使用已保存的值。已启用时仅修改超时无需重新测试。上述四个调用模型的接口允许 35 秒写入响应，浏览器最多等待 40 秒，普通接口时限不变。

建议请求的其他字段为 `subject`、`title`、`description` 和可选的 `excerpt`。仅 `suggested` 带一对文案及三种采用组合的校验结果。`keep`、`needs_input`、`needs_review` 只作提示。无权返回 403，版本冲突 409，敏感内容或发布前置条件不符 422，限流 429，上游异常 502，停用或凭据不可用 503，超时 504。上游鉴权失败不会清理后台登录。所有生成和试跑均不自动重试，普通内容保存接口、公开数据和缓存逻辑不变。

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
| [项目列表](../backend/internal/handler/project_handler.go)与 [选项](../backend/internal/service/options.go) | 省略 `status`、传入 `0` 或重复传参都不能扩大范围。先筛选已发布项目，再计数、排序与分页 |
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

[ProjectService.Delete](../backend/internal/service/project_svc.go) 先检查导航引用。应用入口注入根仓储的实例事务，收集案例和评价 ID，清理子资源及项目。事务成功后才更新首页精选引用，清理失败记日志。独立构造的服务仍兼容包级事务及 `ErrTxNotReady` 回退，不能把事务失败当作未初始化重试。保留软删除字段，硬删除带 `gorm.DeletedAt` 的记录用 `Unscoped()`。同步检查[删除与回滚用例](../backend/internal/service/project_delete_integration_test.go)和[事务复用测试](../backend/internal/repository/tx_test.go)。

## 其他列表与搜索

| GET 路径 | 行为 |
| --- | --- |
| `/projects/options`、`/admin/projects/options`、`/admin/cases/options`、`/admin/pages/options`、`/admin/testimonials/options` | 始终分页，默认第 1 页，每页默认及上限均为 500。[选项 DTO](../backend/internal/dto/options.go) 各有独立筛选字段。后台[分页选择组件](admin-paginated-select.md)默认每次取 20 条 |
| `/admin/project-categories`、`/admin/project-categories/options`、`/admin/project-categories/:id/projects` | 始终分页，默认第 1 页、每页 10 条，上限 100。前两者支持 `name` 和 `status=draft` 或 `published`，最后一项按类目 ID 取成员 |
| `/pages`、`/lawyers` | 公开页面列表固定取 `published`，公开律师列表按空筛选条件查询，两者都不绑定分页查询参数 |
| `/admin/projects/:id/cases`、`/admin/projects/:id/testimonials` | 按路径中的项目 ID 查询，返回不分页的列表 |
| `/admin/pages/:id/projects` | 仅用于新闻，需同时具备 `pages:read` 和 `projects:read`。默认 `linked=true` 查已关联项目，`linked=false` 查可关联项目。支持 `name` 子串筛选，始终分页，默认第 1 页、每页 20 条，上限 100 条。包含草稿，排除已删除项目，每项仅含 `id`、`name`、`slug`、`status` |
| `/navigation`、`/admin/navigation` | 返回树。公开导航接受 `position=header`（默认）或 `footer` |
| `/project-categories`、`/project-categories/:slug`、`/project-regions` | 已发布类目列表、含项目卡片的详情、按项目 `ids` 批量查询地区。见[地区与类目](project-region-navigation.md) |
| [`/search?q=…`](../backend/internal/dto/search.go) | `q` 必填。按问题或答案匹配的 `data.faqs` 只含 `id`、`question`、`answer`、`project_id`、`is_global`。按标题或正文匹配的 `data.pages` 使用下方资讯卡片字段。两组均返回所有匹配项 |
| [`/sitemap-resources`](../backend/internal/repository/sitemap_repo.go) | 不分页，`data.projects`、`data.pages`、`data.cases` 按各自公开列表顺序返回 `slug`、`updated_at` 和 `created_at`。任一查询失败时接口返回错误。[站点地图](../frontend/server/routes/sitemap-urls.ts) 单独读取 `/project-categories`，该请求失败只跳过类目 |
| [`/projects/:slug`](../backend/internal/dto/project_detail.go) | `news` 包含全部已发布且未删除的关联资讯，按 `sort_order ASC, id DESC` 排序，空时省略。每项仅含 `id`、`title`、`slug`、`cover_image`、`created_at` 和可选的 `cover_image_variants`。官网每页显示 6 条，翻页无需请求。正文从 `/pages/*slug` 读取，后台项目资讯接口保持原有返回结构 |
| `/pages/*slug`、`/admin/pages/preview?slug=…` | 公开详情使用路径，支持多段 slug，仅查询已发布页面。后台预览使用查询参数，需 `pages:read`，可读取草稿 |
| `/related-pages?slug=…` | 当前页须为已发布资讯。[推荐查询](../backend/internal/repository/page_repo.go)先找关联同一项目的资讯，再用匹配标签和其他资讯依次补足，排除当前页和重复项，最多 4 条 |

## 保存项目和网站配置

| 路径 | 写入范围与注意事项 |
| --- | --- |
| `PUT /admin/projects/:id` | [项目更新](../backend/internal/service/project_svc.go)会覆盖名称、slug、状态等字段。提交完整编辑表单。类目归属 `category_ids` 单独处理，省略保留，传 `[]` 清空 |
| `PUT /admin/projects/:id/unpublish` | 需 `projects:write`，无请求体。仅将项目状态改为草稿并更新项目及所属类目的时间，保留其他字段和关联。重复下架成功，不存在或已删除返回 404 |
| `POST /admin/pages/:id/projects` | 需 `pages:write` 和 `projects:read`。向草稿或已发布新闻提交非空 `{ project_ids: [...] }`，在同一事务中去重并追加关联，保留原有关联和旧字段 `project_id`。无效项目使整批失败。两种新闻关联请求对不存在、已删除或非新闻页面均返回 404 |
| `PUT /admin/home-config` | [首页配置](../backend/internal/service/home_config_svc.go)按提交的顶层键逐个保存，保留未提交区块。每个已提交区块整体写入，多区块写入没有统一事务。展示区只提交标题、副标题和排序后的 ID 数组，详见[后台选择组件](admin-paginated-select.md) |
| `PUT /admin/site-config` | 先用 `GET /admin/site-config` 读取最新值（需 `settings:read`），修改后完整提交（需 `settings:write`）。[配置服务](../backend/internal/service/home_config_svc.go)整体替换 `home_configs` 中键为 `site` 的 JSON。保存时使用后台返回的完整配置，避免清空 `notification_email`。详见[咨询邮件](contact-email-notification.md)和[网站统计](statistics-setup.md) |

## 项目对比与公开数据刷新

- `GET /projects/compare?slugs=slug-a,slug-b&fields=country,investment_amount` 用逗号分隔参数。[服务](../backend/internal/service/project_svc.go)最多接收 5 个 slug，至少要查到两个项目。省略 `fields` 使用[默认字段](../backend/internal/config/compare_fields.go)，未知字段会跳过。
- `data.projects` 含 `title` 和 `slug`。每个 `data.rows` 元素含 `label`、`values` 和可选的 `items`。列索引对应响应中的项目顺序，按 slug 映射回界面选择顺序。两个页面入口与详情内嵌条件见[官网组件规范](public-ui.md)。
- [usePublicDataFreshness](../frontend/composables/usePublicDataFreshness.ts) 在同一次 SSR 结束时合并查询并记录版本，客户端挂载、切换路由或重新聚焦时合并检查 `GET /public-versions?keys=…`。接口返回版本键到字符串的映射。版本变化时按数据键调用 `refreshNuxtData`。数据缓存键与版本键不同时传 `{ versionKey, dataKey }`，并确认服务端已[注册对应前缀](../backend/internal/service/service.go)。`public:page:<slug>` 同时覆盖文章和关联项目的 ID、名称、slug。版本字符串仅用于相等比较。
