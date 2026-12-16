# MyGo 移民项目协作规范

适用于整个仓库。项目介绍、开发环境和常用命令见 [README](README.md)，发布、证书和备份见[部署指南](DEPLOY.md)。HTTP 请求和响应以[接口契约](docs/api-contracts.md)及对应的路由、DTO 和实现为准。

## 工作流

1. 使用中文沟通。动手前查看工作区状态，保留已有改动，先读同类文件再按现有风格编写代码。
2. 用户未明确要求时，禁止自动执行 `git add`、`git commit`、`git push`。
3. **修改公共接口前**，必须用 Grep 或 `rg` 搜索全部引用点，列出影响报告并等待用户确认。报告应说明调用方、请求或返回值的变化、兼容性和验证范围。
4. 新增功能不得破坏已有功能。同步核对前后台调用方、测试、模拟实现和相关文档。
5. 后端改动后必须在 `backend/` 运行 `go build ./...` 并通过。按改动运行相应测试，涉及数据库时先检查测试库配置。前端在 `frontend/` 运行 `npx nuxi typecheck`，构建用 `npm run build`。验证时区分已通过、跳过和受环境限制的项目。

如本机已配置 CodeGraph，先用 `codegraph_status` 核对索引。定位符号可用 `codegraph_search`、`codegraph_context`，追踪调用用 `codegraph_trace`，重构前优先用 `codegraph_impact` 和 `codegraph_callers` 辅助影响分析。索引过期时可用 `codegraph sync`。工具不可用时用文本搜索，公共接口仍须执行上面的引用检查。`.mcp.json` 和索引属于本地配置。

## 后端

- 遵循 `Handler → Service → Repository → Model (GORM)`。依赖由 [handler.New](backend/internal/handler/handler.go)、[repository.New](backend/internal/repository/repository.go) 和 [service.New](backend/internal/service/service.go) 组装。跨服务清理、通知和公开数据版本的依赖也在这里接入。
- 业务查询、排序、计数和分页放在仓储层。通用统计与上传路径提取复用 [repository/helpers.go](backend/internal/repository/helpers.go)，富文本净化参考 [service/sanitizer.go](backend/internal/service/sanitizer.go)。
- 在 `backend/` 下启动服务。新增 SQL 迁移放入 [backend/database/migrations](backend/database/migrations)，后端按完整文件名登记已执行迁移。根目录的 `database/migrations/` 不在正常启动的扫描路径内。
- 保留已有 `gorm.DeletedAt` 字段，对此类模型执行硬删除时使用 `Unscoped()`。无软删除字段的关系表可直接删除。不要假定删除只影响主表。
- [ProjectService.Delete](backend/internal/service/project_svc.go) 先检查导航引用并收集关联 ID，正常路径用 `repository.Tx` 删除子资源和项目，成功后再清理首页引用。`ErrTxNotReady` 时有非事务回退路径。变更级联逻辑要同步核对两条路径及事务外的清理。

### 路由与鉴权

- 在 [router](backend/internal/router) 中按公开、认证、后台分别注册。公开端用 `/api/v1/<resource>`，登录和刷新用 `/api/v1/auth/…`，后台资源用 `/api/v1/admin/…`。前后台禁止交叉调用业务接口，新增接口分开编写处理器。既有站点设置读取共用 `GetSiteConfig`，修改时需检查两端返回字段。
- 后台经 JWT 与有效权限加载，再按路由检查权限码。角色、角色授权和用户覆盖已存入数据库。JWT 声明复用 `model.JWTClaims`，前端按钮权限不能代替后端授权。
- 同一路径前缀下先写固定路由，再写参数和通配路由。例如 `/projects/options`、`/projects/compare` 放在 `/projects/:slug` 前。公开页面使用 `/pages/*slug`，相关页面用独立的 `/related-pages?slug=…`。改动路由时核对 [Gin 匹配测试](backend/internal/router/public_test.go)。

### 列表开发

1. 每种资源定义独立的 `XxxListRequest`。普通列表嵌入 `dto.PaginationRequest`，业务筛选放在具体请求中。优先用实际字段名，已有 FAQ 和媒体列表使用 `search`，综合搜索使用 `q`，不要擅自改名。
2. 前后台列表处理器分别绑定查询参数，复用服务的 `List(req)` 和仓储的 `FindAll(filter)`。项目下的案例、评价等子资源保留独立路由，按路径 ID 构造同一列表请求。轻量选项和公开专用查询单独维护。
3. 普通列表在 `page` 与 `per_page` 同时为正时做 SQL 分页，使用 `dto.SuccessPaginated`，否则用 `dto.Success`。两种模式均应用筛选，勿新增 `all=true`。默认分页的选项和类目接口、固定全量的公开列表见[接口契约](docs/api-contracts.md)。
4. 调整筛选或排序时检查 [repository/interfaces.go](backend/internal/repository/interfaces.go)、模拟仓储、选项查询及前端参数。验证分页与非分页、空结果、总数和同值排序。显式 ID 列表应保持配置顺序。
5. Handler 测试可使用 `httptest.NewRecorder`、`gin.CreateTestContext` 和模拟依赖。全量 `go test ./...` 会涉及真实 MySQL，数据库相关要求见 [README](README.md)。

## 前端

- [Nuxt 路由规则](frontend/nuxt.config.ts) 对首页、项目总览和部分详情等启用 300 秒 SWR，`/projects/category/**` 与 `/compare` 关闭缓存，`/admin/**` 关闭 SSR。修改查询参数相关页面时，检查首屏 HTML、缓存键和客户端导航后的数据。
- 公开页面使用 `useFetch`、`useAsyncData` 或 `$fetch`，按原始响应读取 `data` 和顶层 `pagination`。后台 [useApi()](frontend/composables/useApi.ts) 自动加 `/api/v1`，并将分页结果转换为 `{ items, total, page, perPage }`。
- 公开数据需要刷新时，使用稳定的数据键并接入 [usePublicDataFreshness](frontend/composables/usePublicDataFreshness.ts)。参考 [useNavigation](frontend/composables/useNavigation.ts) 和 [useMygoSiteConfig](frontend/composables/useSiteConfig.ts) 的版本检查和按键刷新，避免每次挂载重复请求。新增版本键时同步检查后端注册和关联数据变化。
- 公开页面使用 [PageSkeleton](frontend/components/PageSkeleton.vue) 的 `hero`、`cards`、`list`、`detail` 或 `content`，优先使用取数方法提供的加载状态。选择器、表单、弹层、动画和桌面及手机验收遵循[官网组件规范](docs/public-ui.md)。
- 后台大数据量远程多选统一复用 [PaginatedMultiSelect](frontend/components/admin/PaginatedMultiSelect.vue)，默认每页 20 条，禁止一次取全量或固定只取前 500 条。业务页用 `useApi()` 实现 `loadOptions({ page, perPage, keyword })`，返回 `{ items: [{ value, label }], total }`，负责权限、筛选和保存。组件负责防抖、翻页、跨页选择、加载、空结果、重试和过期请求隔离。不得写死业务逻辑、裁剪关键词或隐式转换标识。详见[组件契约](docs/admin-paginated-select.md)。

## 跨页面约束

- [导航](docs/project-region-navigation.md) 最多三级，禁止自引用和循环引用，移动时校验整棵子树。项目、页面、类目分别指向 `/projects/<slug>`、`/pages/<slug>`、`/projects/category/<slug>`。项目地区筛选使用 `country` 子串匹配，兼容缺少地区关联的旧数据。
- 对比变更同时验收 `/compare?a=…&b=…` 和兼容地址 `/compare/[a]-vs-[b]`，二者共用 [Comparison.vue](frontend/components/project/Comparison.vue)。列表对比栏和详情页内嵌表也要检查，内嵌表要求 `compare_config.compare_with` 至少两项。
