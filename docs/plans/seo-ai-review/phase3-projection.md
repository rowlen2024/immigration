# 第三阶段公开文章与请求时限验证

## S06 公开文章响应与查询

2026-12-22 以 `cea1d70` 为对照。第三阶段保留 [HTTP 契约](../../api-contracts.md#项目可见范围)，[页面服务](../../../backend/internal/service/page/service.go)仅在内部将公开列表和详情改为[专用响应类型](../../../backend/internal/dto/page_response.go)。[公开查询](../../../backend/internal/repository/page_repo.go)已有明确选列，未改 SQL、表结构、权限或缓存键。没有缩减列表正文或新增查询接口。

### 返回字段

| 入口 | 既有字段与处理 | 调用及边界 |
|---|---|---|
| `GET /pages` | `id, project_id, title, slug, content, cover_image, tags, meta_title, meta_description, template, page_type, status, sort_order, is_pinned, created_at, updated_at`。封面存在可用规格时增加 `cover_image_variants`。保留原正文，沿用展示标签整理 | [公开处理器](../../../backend/internal/handler/page_handler.go)全量返回已发布且未删除的页面，先置顶，按排序值升序、编号降序。仓内未见官网直接读取该全量列表，仍保留现行字段 |
| `GET /pages/*slug` | 同上，正文补图片尺寸和候选。有可见关联时增加 `projects`，每项仅含 `id, name, slug`，按编号升序。旧字段 `project_id` 与多项目关联分开处理，缺失或不可见时为 `null` | [官网文章](../../../frontend/pages/pages/[...slug].vue)按多段路径读取。保留缺参 400、不可见 404、主查询或关联查询失败 500 |
| `GET /related-pages`、`GET /search`、`GET /projects/:slug` 的文章卡片 | `id, title, slug, cover_image, created_at` 加可选的 `cover_image_variants`。搜索可按正文匹配，卡片不返回正文 | 继续使用 [RelatedPage](../../../backend/internal/dto/related_page.go)。推荐先按可见项目、再按标签、最后按其他资讯补至 4 条。项目详情仅关联已发布文章。搜索处理器使用 [SearchService](../../../backend/internal/service/search/service.go) |
| 后台 `/admin/pages` 和 `/admin/pages/preview` | 列表保留 `base_revision` 和原正文，预览允许草稿并补充正文图片属性。后台保留失效项目编号 | [页面编辑](../../../frontend/pages/admin/pages.vue)、[工作台](../../../frontend/utils/seo-audit.ts)、[草稿预览](../../../frontend/pages/preview/page/[...slug].vue)仍走独立查询，需要 `pages:read` |

公开列表和详情的主查询都取上述 16 列。旧项目编号通过仅匹配已发布且未删除项目的子查询返回，项目下架不影响文章本身。详情用文章主键关联 `project_news.page_id`，以 `project_news.project_id` 匹配可见项目。推荐种子仅读取 `id, tags`，同项目去重时额外选取排序所需的 `is_pinned`。图片变体由服务层生成。公开文章无显式 ID 列表参数，后台按 ID 追加项目和草稿查询仍使用原路径。

### 验证

- [TestPagePublicFields](../../../backend/internal/service/page/public_test.go) 在同一输入下对照原模型序列化值和字段白名单，覆盖带图正文、重复标签、空关联、列表、详情、卡片、后台和预览。[TestPublicPageQueries](../../../backend/internal/repository/page_order_test.go) 锁定主表和项目、搜索卡片的 SQL 选列与可见条件。两个用例在原实现和 DTO 实现上分别执行。
- [处理器](../../../backend/internal/handler/page_handler_test.go)核对全量与分页的后台底稿版本以及公开端不含版本。[详情失败用例](../../../backend/internal/handler/public_detail_test.go)核对主数据与关联读取故障。
- 在 `backend/` 执行 `go build ./...` 和 `go test ./internal/repository ./internal/handler ./internal/service/... ./internal/router -run 'Page|Search|PublicDetail|RichImages|Related|ProjectCard' -count=1` 通过。未连接业务库。
- 根目录用 `node scripts/test-mysql.mjs 8.0` 启动独立 MySQL 8.0.46 容器，按名称选择两项快照和六项集成用例，全部通过。覆盖[关联资讯](../../../backend/internal/repository/page_related_integration_test.go)、[导航投影](../../../backend/internal/repository/public_projection_integration_test.go)、[项目上下架](../../../backend/internal/service/integration/case_visibility_test.go)、[后台关联与分页](../../../backend/internal/service/integration/page_project_test.go)、[公开版本](../../../backend/internal/service/integration/page_version_test.go)和[状态更新](../../../backend/internal/service/integration/page_edit_test.go)。

本项可以单独回退页面服务和 DTO 改动，无数据库迁移或客户端切换。后续若裁剪列表正文，需另行核对外部调用者和确认契约。

## W05 五条请求的等待上限

2026-12-22 核对[模型调用契约](../../api-contracts.md#模型调用和错误处理)。试连、技能试跑和写作单步原设 130 秒，政策抽取为 135 秒，来源检查为 125 秒。写作单步原来已有独立定时器，其余四条原用 `ofetch` 的 `timeout`。在本机 `ofetch 1.5.1` 注入立即返回响应头、延迟返回正文的模拟响应，旧的三种 `timeout` 取值都能在虚拟时钟推进至 135001 毫秒后读到成功正文。该实现收到响应头就清除计时器。

五条路径现共用[单次请求时限](../../../frontend/utils/ai-timeout.ts)，持续到正文读取完成。每次独立计时，写作仍可主动停止，超时不自动重试。原有[后台请求封装](../../../frontend/composables/useApi.ts)、身份、权限、额度、请求体、路由和服务端错误码保持不变。若需回退，五个调用方与计时工具一起回退，旧客户端仍有上述等待偏差。

| 路径（相对 `/api/v1/admin/`） | 129999 毫秒 | 130000 毫秒 | 目标请求次数 | 超时后 |
|---|---|---|---|---|
| `ai-settings/test` | 等待 | 中止 | 1 | 可重新试连 |
| `ai-writing/skills/writing-seo/test` | 等待 | 中止 | 1 | 仍有 3 项待试跑，允许手动继续 |
| `ai-writing/tasks/slow/step` | 等待 | 中止 | 1 | 停止后续步骤，允许继续任务 |
| `ai-writing/policy-drafts/extract` | 等待 | 中止 | 1 | 可关闭提取窗口 |
| `ai-writing/sources/15/check` | 等待 | 中止 | 1 | 检查按钮恢复 |

- 生产构建配合本地 Chrome 执行 `node scripts/test-ai-admin.mjs` 通过。[慢响应体测试](../../../scripts/test-ai-timeout.mjs)使用虚拟时钟和合成数据逐条检查浏览器中止信号、可见错误及按钮状态。另用本地模拟确认超时后才成功的响应仍被拒绝，主动停止返回 `AbortError`，超时返回 `TimeoutError`。
- `node scripts/test-ai-editor.mjs` 通过。主动停止或手改时只推进一次，发一次取消，不采用迟到结果。取消复验不取消已完成任务。任务过期或服务重启导致的 404 提示保留本地稿件并重新创建任务。
- `TestAIWriteDeadline` 与 `TestAIConnectionTimeout` 通过。单次模型调用最大 120 秒，五个处理器均调用[延长写入时限](../../../backend/internal/handler/ai_handler.go)至 125 秒。测试将默认写入期限缩短至 100 毫秒，延迟 200 毫秒仍能完整返回 504。
- [Nginx 读取时限](../../../nginx/nginx.conf)为 128 秒。静态匹配覆盖上表五条路径，设置读取、采用复验、来源基线确认保持默认。未运行线上代理，未调用真实模型或官方来源，表中数字是浏览器虚拟时间。
