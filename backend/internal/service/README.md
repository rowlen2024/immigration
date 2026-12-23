# 服务模块索引

从处理器里的 `h.svc.<字段>` 找到下表对应的目录。[service.go](service.go) 负责应用组装和启动配置核对。业务实现与单元测试同包，跨模块用例集中在 [integration](integration)。

## 官网和内容管理

| 服务字段 | 从哪里开始读 |
|---|---|
| `Project` | [项目读写](project/service.go)、[地区](project/region.go)、[项目类目关联](project/admin_category.go)、[级联删除](project/delete.go) |
| `ProjectCategory`、`CompareConfig` | [类目](project/category.go)、[对比配置](project/compare_config.go) |
| `Requirement`、`CostItem`、`TimelinePhase`、`Advantage` | [项目条件、费用、阶段及优势](project/components.go) |
| `Page` | [文章和页面](page/service.go)、[关联项目](page/projects.go) |
| `HomeConfig`、`Site` | [首页展示和精选清理](homepage/service.go)、[区块保存](homepage/update.go)、[网站设置](site/config.go)、[分组权限](site/permissions.go) |
| `Nav`、`Search` | [导航](navigation/service.go)、[站内搜索](search/service.go) |
| `Case`、`Testimonial`、`Lawyer`、`FAQ` | [案例](cases/service.go)、[客户评价](testimonial/service.go)、[律师](lawyer/service.go)、[常见问答](faq/service.go) |
| `Media` | [引用和清理](media/service.go)、[图片规格](media/dimensions.go)、[缩略图](media/thumbnail.go)、[富文本图片](media/richtext_images.go) |
| `PublicVersion`、`Sitemap` | [官网缓存版本注册和解析](publicversion/registry.go)、[站点地图](sitemap/service.go) |

各模块用 `RegisterPublicVersions` 登记自己负责的版本键。公开卡片复用 [internal/card](internal/card)，项目链接可见性见 [internal/projectlink](internal/projectlink)，后台关联选择器的分页见 [internal/option](internal/option)。

## 后台业务

| 服务字段 | 从哪里开始读 |
|---|---|
| `Auth`、`User`、`RBAC` | [登录认证](identity/auth.go)、[用户管理](identity/user.go)、[角色与权限](identity/rbac.go) |
| `Lead` | [咨询业务](lead/service.go)、[邮件通知](lead/notification.go)、[模板](lead/templates/lead_notification.html) |
| `Dashboard` | [概览和月度趋势](dashboard/stats.go) |

## AI、写作与政策

| 服务字段 | 从哪里开始读 |
|---|---|
| `AI` | [模型服务](ai/assistant/service.go)、[连接设置](ai/assistant/settings.go)、[技能发布](ai/assistant/skills.go)、[试跑](ai/assistant/trials.go)。执行和限额见 [ai](ai) |
| `Writing` | [任务入口](writing/task.go)、[阶段推进](writing/flow.go)、[材料](writing/material.go)、[检索](writing/retrieval.go)、[审核](writing/review.go)、[采用保存](writing/save.go)、[事务装配](writing/repositories.go) |
| `Policies` | [人工管理](policy/service.go)、[来源监测](policy/sources.go)、[自动维护](policy/maintenance/verify.go)、[知识库](policy/knowledge.go)、[变更索引](policy/knowledge/index.go)、[影响分析](policy/impact.go)、[重建](policy/rebuild.go) |
| `PolicyDrafts` | [草稿提取](policy/extraction/service.go)、[调用模型](ai/assistant/policy_extract.go) |

政策版本和证据的共用规则见 [policy/evidence](policy/evidence)。编辑底稿摘要见 [snapshot](snapshot)。写作接入 AI 和政策的依赖见 [ai/assistant/writing.go](ai/assistant/writing.go)。

## 验证

在 `backend/` 目录运行。数据库用例使用[隔离测试库](../../../docs/database-testing.md)，未设置连接时会跳过。

```powershell
go test -count=1 ./internal/service/...
go test -count=1 ./internal/service/project ./internal/service/integration
go test -count=1 ./internal/service/ai/... ./internal/service/policy/... ./internal/service/writing/...
```
