# A04 审校与写作清理记录

`d123dae` 的兼容清单记录了原始调用与导出符号。本次重新按静态路由、动态拼接、Nuxt 导入、模拟接口、测试和文档核对。现行页面只使用写作任务和类目材料预览。仓库无法统计外部调用方。

| 范围 | 当前行为和验证 |
| --- | --- |
| 独立事实预览及政策匹配 | 移除 `POST /admin/pages/fact-matches` 和 `POST /admin/ai-policy-matches`。原路径不再注册，[路由测试](../../../backend/internal/router/admin_ai_test.go)断言 404。外部调用方需要改用[写作任务](../../api-contracts.md#正文审校和联动) |
| 旧审校与 SEO | 删除独立匹配请求、候选查询、旧凭证、`BodyPrompt`、`ParseBody` 及 guided、clause、fact 的解析与替换分支。保留[现行 SEO 结果](../../../backend/internal/seo/result.go)、[写作材料](../../../backend/internal/service/writing/material.go)和[证据核验](../../../backend/internal/service/policy/evidence/match.go) |
| 共享规则 | 写作直接读取 `dto.WritingBlock`。分句、重复、时点、例外、引用版本、撤回、覆盖和项目材料用[覆盖测试](../../../backend/internal/service/writing/coverage_test.go)、[政策写作测试](../../../backend/internal/service/policy/evidence/match_test.go)和[证据测试](../../../backend/internal/service/policy/writing_evidence_test.go)验证 |
| 编辑器 | 删除 `seo-facts.ts`、逐条替换、复验及旧类型。[正文读取与分批](../../../frontend/utils/seo-body.ts)直接返回表格行，[整稿快照](../../../frontend/utils/seo-writing-document.ts)使用统一块编号。[编辑器测试](../../../scripts/test-seo-writing-document.mjs)覆盖跨批表头、FAQ、只读节点、原稿变更、合并与撤销 |

前后端同步发布，发布前保存编辑器草稿。证据、正文复验及写作任务沿用现行协议，独立接口没有兼容别名。
