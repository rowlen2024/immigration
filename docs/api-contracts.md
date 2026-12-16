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

## 普通列表

下表的 GET 接口使用 [PaginationRequest](../backend/internal/dto/request.go)。`page` 从 1 开始，`per_page` 上限 100。两项都大于 0 时执行 SQL 分页并返回顶层 `pagination`。省略任一项会返回全部匹配项，调用时应同时传入或同时省略。无需 `all=true`。

| 公开路径 | 后台路径 | 实际查询字段 |
| --- | --- | --- |
| `/projects` | `/admin/projects` | `name`、`country` 均为子串匹配，`status` 精确匹配 |
| `/cases` | `/admin/cases` | `name` 子串匹配，`country_from`、`project_id` 精确匹配 |
| `/faqs` | `/admin/faqs` | `project_id`、`is_global`、`search`，关键词匹配问题或答案 |
| `/testimonials` | `/admin/testimonials` | `project_id`、`nickname`、`rating` |
| — | `/admin/pages` | `page_type`、`title`、`status` |
| — | `/admin/lawyers` | `name` |
| — | `/admin/leads` | `status`、`name`、`email`、`interested_project` |
| — | `/admin/media` | `search` 匹配文件名或原始文件名 |
| — | `/admin/users` | `role`、`status`、`username` |

**项目发布状态要显式区分。** 官网列表按 `/projects?status=1` 请求已发布项目。[普通项目列表](../backend/internal/handler/project_handler.go)会转交调用方传入的状态，[按 slug 查询](../backend/internal/repository/project_repo.go)也没有自动追加发布条件。公开的 `/projects/options` 则由[选项服务](../backend/internal/service/options.go)固定筛选 `status=1`。后台项目列表另附 `region_id`、`category_ids` 和 `categories`。

## 其他列表与搜索

| GET 路径 | 行为 |
| --- | --- |
| `/projects/options`、`/admin/projects/options`、`/admin/cases/options`、`/admin/pages/options`、`/admin/testimonials/options` | 始终分页，默认第 1 页，每页默认及上限均为 500。[选项 DTO](../backend/internal/dto/options.go) 各有独立筛选字段。后台[分页选择组件](admin-paginated-select.md)默认每次取 20 条 |
| `/admin/project-categories`、`/admin/project-categories/options`、`/admin/project-categories/:id/projects` | 始终分页，默认第 1 页、每页 10 条，上限 100。前两者支持 `name` 和 `status=draft` 或 `published`，最后一项按类目 ID 取成员 |
| `/pages`、`/lawyers` | 公开页面列表固定取 `published`，公开律师列表按空筛选条件查询，两者都不绑定分页查询参数 |
| `/admin/projects/:id/cases`、`/admin/projects/:id/testimonials` | 按路径中的项目 ID 查询，返回不分页的列表 |
| `/navigation`、`/admin/navigation` | 返回树。公开导航接受 `position=header`（默认）或 `footer` |
| `/project-categories`、`/project-categories/:slug`、`/project-regions` | 已发布类目列表、含项目卡片的详情、按项目 `ids` 批量查询地区。见[地区与类目](project-region-navigation.md) |
| `/search?q=…` | `q` 必填，返回 `data.faqs` 与 `data.pages` |
| `/pages/*slug`、`/admin/pages/preview?slug=…` | 公开详情使用路径，支持多段 slug，仅查询已发布页面。后台预览使用查询参数，需 `pages:read`，可读取草稿 |
| `/related-pages?slug=…` | 当前页须为已发布资讯。[推荐查询](../backend/internal/repository/page_repo.go)先找关联同一项目的资讯，再用匹配标签和其他资讯依次补足，排除当前页和重复项，最多 4 条 |

## 保存项目和网站配置

| 路径 | 写入范围与注意事项 |
| --- | --- |
| `PUT /admin/projects/:id` | [项目更新](../backend/internal/service/project_svc.go)会覆盖名称、slug、状态等字段。提交完整编辑表单。类目归属 `category_ids` 单独处理，省略保留，传 `[]` 清空 |
| `PUT /admin/home-config` | [首页配置](../backend/internal/service/home_config_svc.go)按提交的顶层键逐个保存，保留未提交区块。每个已提交区块整体写入，多区块写入没有统一事务。展示区只提交标题、副标题和排序后的 ID 数组，详见[后台选择组件](admin-paginated-select.md) |
| `PUT /admin/site-config` | 整体替换站点配置。先用 `GET /admin/site-config` 读取最新值，修改后完整提交。公开的 `GET /site-config` 共用 [GetSiteConfig](../backend/internal/handler/home_handler.go)，也返回 `notification_email`。详见[咨询邮件](contact-email-notification.md) |

## 项目对比与公开数据刷新

- `GET /projects/compare?slugs=slug-a,slug-b&fields=country,investment_amount` 用逗号分隔参数。[服务](../backend/internal/service/project_svc.go)最多接收 5 个 slug，至少要查到两个项目。省略 `fields` 使用[默认字段](../backend/internal/config/compare_fields.go)，未知字段会跳过。
- `data.projects` 含 `title` 和 `slug`。每个 `data.rows` 元素含 `label`、`values` 和可选的 `items`。列索引对应响应中的项目顺序，按 slug 映射回界面选择顺序。两个页面入口与详情内嵌条件见[官网组件规范](public-ui.md)。
- [usePublicDataFreshness](../frontend/composables/usePublicDataFreshness.ts) 在 SSR 期间记录版本，客户端挂载、切换路由或重新聚焦时合并检查 `GET /public-versions?keys=…`。接口返回版本键到字符串的映射。版本变化时按数据键调用 `refreshNuxtData`。数据缓存键与版本键不同时传 `{ versionKey, dataKey }`，并确认服务端已[注册对应前缀](../backend/internal/service/public_version_svc.go)。
