# MyGo 移民项目协作规范

## 每次任务

- 使用中文。先查看工作区状态，保留已有改动。阅读同类实现，沿用项目风格，新增功能须兼容已有功能。
- 项目方案统一保存在仓库的 `docs/plans/`，不放在用户目录。
- 未经用户明确要求，禁止 `git add`、`git commit`、`git push`。只读审查或设计确认阶段不改项目。
- **修改公共接口前**，用 Grep 或 `rg` 搜索全部引用点，列出调用方、请求或返回值变化、兼容性和验证范围，等待用户确认。覆盖前后台、动态路径、测试、模拟实现和文档。字段不变但权限、可见范围或分页语义变化也要报告。
- 若配置了 CodeGraph，先查 `codegraph_status`。按本次可用工具查符号、调用和影响，失效时退回文本搜索。公共接口的全量引用检查始终保留。

## 按任务查阅

- 环境、日常命令和测试库见 [README](README.md)。部署见 [DEPLOY](DEPLOY.md)。后端从 `backend/` 启动，默认执行迁移，`MIGRATION_MODE=check` 只读检查。新增 SQL 只放 `backend/database/migrations/`，已登记的迁移保留完整文件名。
- 后端遵循 Handler → Service → Repository → Model。查询、排序、计数和分页放在仓储层。改删除时核对软删除字段、硬删除、事务、回退路径、关联表及提交后的清理。跨服务依赖从 [service.New](backend/internal/service/service.go) 查起。
- 路由、权限和列表先读 [接口契约](docs/api-contracts.md)，对照路由、DTO 和实现。公开端和后台分开，新增业务接口分开编写处理器。后台由服务端校验有效权限。固定路由先于参数与通配路由。保留现有筛选字段、全量与分页行为、显式 ID 的顺序。
- 公开接口按调用方实际需要查询字段。仓储层对主表和关联预加载显式选列，保留主键、关联键及业务计算所需字段。服务层用专用响应 DTO 明确返回字段，禁止直接返回完整 GORM 模型或依赖前端裁剪。列表、卡片与详情分别核对，测试字段白名单、可见性、空关联、排序和分页，避免影响后台查询。
- 官网取原始响应，后台用 [useApi](frontend/composables/useApi.ts) 解包。公开页面核对 [路由缓存](frontend/nuxt.config.ts)、稳定数据键、[版本刷新](frontend/composables/usePublicDataFreshness.ts) 及关联变更。官网加载和交互遵循 [官网组件规范](docs/public-ui.md)。后台大数据量远程多选复用 [PaginatedMultiSelect](docs/admin-paginated-select.md)，默认每页 20 条，禁止取全量或固定首 500 条。
- 官网仅显示已发布且未删除的项目，关联数据遵循[项目可见范围](docs/api-contracts.md#项目可见范围)。下架时检查详情 404、首屏、导航、对比和站点地图。公开过滤不得改写后台配置或影响跨状态查重。
- [导航、地区和类目](docs/project-region-navigation.md) 保留三级约束、整树校验及旧 `country` 回退。对比改动覆盖 `/compare?a=…&b=…`、`/compare/[a]-vs-[b]`、列表对比栏和详情内嵌表。内嵌表至少有两个不同的已发布项目。

## 验证与交付

- 根目录运行 `node scripts/check.mjs` 可完成基础校验。有依赖变更时加 `--install`，发布前加 `--build` 做生产构建及 SSR 冒烟。
- 后端有改动时在 `backend/` 运行 `go build ./...` 并通过，再按改动运行测试。数据库测试前先核实连接与隔离。集成测试用[独立测试库](docs/database-testing.md)，禁止用业务库。
- 前端有改动时在 `frontend/` 运行 `npx nuxi typecheck`。构建用 `npm run build`。官网交互检查桌面、手机、键盘与减少动态效果。查询和缓存改动同时检查首屏 HTML 与客户端导航。
- 给出结论、改动范围、实际验证结果和剩余风险，区分已通过、失败、跳过及环境限制。发现文档与实现有冲突时指出差异，涉及公共契约时先走确认流程。
