# MyGo 移民开发指引

本仓库的协作规则、接口变更流程和编译要求统一维护在 [AGENTS.md](AGENTS.md)。请先阅读并遵守，使用中文沟通。未经用户明确要求，禁止自动执行 `git add`、`git commit` 或 `git push`。修改公共接口前必须用 Grep 搜索所有引用点，列出影响报告并等待用户确认。

@AGENTS.md

- [README](README.md) 包含本地开发、构建、测试和各专题文档入口。
- [接口契约](docs/api-contracts.md) 区分 Go 原始响应、前端解包、列表筛选与权限。
- [部署指南](DEPLOY.md) 说明镜像、环境变量、入口和备份。
