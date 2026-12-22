# A04 审校与写作兼容清单

2026-12-22 在 `cea1d70` 及第三阶段工作区核对。**保留两个独立匹配接口、现行写作任务、共用分句和表格处理。旧正文模型解析和逐处修订工具列为退役候选，本轮保留代码和测试。** 未读取线上访问日志，无法据仓内调用判断外部客户是否仍在使用。

## 生产入口

下列路径相对 `/api/v1/admin`。检索覆盖前后台源码、路由组、动态子路径、类型引用、Nuxt 自动导入、测试、模拟 HTTP、脚本及[接口契约](../../api-contracts.md#后台文案助手)。

| 入口 | 实际调用及保护 | 测试与决定 |
|---|---|---|
| [POST /pages/fact-matches](../../../backend/internal/router/admin.go) | [FactMatches](../../../backend/internal/handler/policy_handler.go) → [PolicyService.MatchFacts](../../../backend/internal/service/fact_match.go)。需有效账号及 `pages:write`、`ai:seo`、`ai:body`。省略模式、`guided`、`clause` 均保留。支持规则表格、事实范围与原材料复验。独立匹配不产生修订稿，不调用模型 | [请求字段](../../../backend/internal/handler/fact_handler_test.go)、[模式和表格](../../../backend/internal/service/guided_fact_test.go)、[分句](../../../backend/internal/service/clause_test.go)、[隔离与复验](../../../backend/internal/service/fact_match_test.go)。前端仅在旧工具 `fetchFacts` 中找到直接请求，保留公开契约 |
| [POST /ai-policy-matches](../../../backend/internal/router/admin_policy.go) | [PolicyMatches](../../../backend/internal/handler/policy_handler.go) → [PolicyService.Match](../../../backend/internal/service/policy_match.go)。需有效账号、`ai:seo` 和对应写权限。页面和新闻需 `pages:write`，正文另需 `ai:body`，类目需 `projects:write`。不调用模型。未发现现行前端发起此请求 | [路由权限](../../../backend/internal/router/admin_policy_test.go)、[场景权限](../../../backend/internal/handler/policy_handler_test.go)、[政策版本及事件日](../../../backend/internal/service/policy_test.go)。保留公开契约 |
| [POST /project-categories/seo-context](../../../backend/internal/router/admin_projects.go) | [useWritingMaterials](../../../frontend/composables/useWritingMaterials.ts) → [CategoryPreview](../../../backend/internal/service/ai_material.go)。只读已发布项目，权限为 `projects:read`、`projects:write`、`ai:seo`。任务重取资料核对 `context_revision` | [类目预览](../../../backend/internal/service/ai_editor_test.go)、[编辑抽屉](../../../scripts/test-ai-editor.mjs)。生产使用，保留 |
| [/ai-writing/tasks](../../../backend/internal/router/admin_writing.go) | [编辑器](../../../frontend/components/admin/WritingAssistant.vue)和[工作台](../../../frontend/composables/useSeoWorkbench.ts)使用 [useWritingTask](../../../frontend/composables/useWritingTask.ts) 拼接任务 ID、`parts`、`step`、`cancel`、`verify`。[StepWriting](../../../backend/internal/service/writing_task.go) 调用 [writeOnce](../../../backend/internal/service/writing_model.go)，按阶段处理策划、草拟、复审及 SEO。正文采用走[任务保存](../../../backend/internal/service/writing_save.go) | [阶段与重试](../../../backend/internal/service/writing/flow_test.go)、[正文覆盖](../../../backend/internal/service/writing_coverage_test.go)、[工作台浏览器](../../../scripts/test-seo-workbench.mjs)。生产使用，保留 |
| [模型试连与技能试跑](../../../backend/internal/router/admin_ai.go) | `/ai-settings/test` 使用正式 SEO 提示词和解析器。`/ai-writing/skills/:key/test` 由 [AIService.WritingTrial](../../../backend/internal/service/ai_trials.go) 分流，正文用 `writingTrialPrompt` 和 `parseWritingTrial`，SEO 用 `generate` | [试跑及发布凭证](../../../backend/internal/service/ai_writing_skills_test.go)、[管理端模拟](../../../scripts/test-ai-admin.mjs)。保留 |
| 已下线路径 | 旧 `/ai-skills` API 全族、`/pages/seo-suggestions`、`/pages/body-suggestions`、`/project-categories/seo-suggestions`。后台网页 `/admin/ai-skills` 仍是有效页面 | [TestRetiredAIRoutes](../../../backend/internal/router/admin_ai_test.go) 单独断言 404。继续下线，不补转发 |

`fact_revision` 与 `match_revision` 在服务端按账号和原请求校验，有效期五分钟，复验不延期。两种凭证不能互换，也不能替代写作任务的采用证明。前端当前流程不依赖旧预览凭证。

## 后端导出符号

从 `backend/` 执行 `go doc -all ./internal/seo`，结合 `rg` 查询导入、同包调用、测试和输入组装。下列 40 项按类型、顶层函数、方法计数，结构体字段随所属类型审查。

| 符号 | 生产调用或历史用途 | 证据与决定 |
|---|---|---|
| `Input`、`Input.UnmarshalJSON`、`Rules`、`Rules.UnmarshalJSON`、`Sensitive`、`Validate`、`Empty` | [请求与试跑材料](../../../backend/internal/dto/ai.go)、[技能持久化](../../../backend/internal/model/ai.go)、写作输入、政策校验。反序列化方法由 JSON 解码触发 | [输入与敏感信息用例](../../../backend/internal/seo/input_test.go)。保留 |
| `Prompt`、`Parse`、`Result`、`Suggestion`、`Basis`、`ContextBasis`、`Apply`、`Decision`、`Issue` | [AIService.generate](../../../backend/internal/service/ai_svc.go) 供正式任务和 SEO 试跑使用。[试连](../../../backend/internal/service/ai_settings.go)直接调用提示词和解析器。保留标题、描述和组合采用判断 | [输出及采用](../../../backend/internal/seo/result_test.go)、[证据绑定](../../../backend/internal/seo/seo_binding_test.go)。保留 |
| `Materials`、`ProjectMaterial`、`ProjectMaterial.Text`、`ProjectMaterial.Safe` | [写作材料](../../../backend/internal/service/writing_material.go)、类目预览和任务 SEO 输入使用项目、部分覆盖及政策材料 | [类目材料依据](../../../backend/internal/seo/body_test.go)与项目预览测试。保留 |
| `BodyInput`、`BodyBlock`、`BodyInput.Validate`、`BodyInput.MatchText`、`FactSentences`、`FactContextKind`、`WritingCalculation` | 独立事实请求校验、[原文事实抽取](../../../backend/internal/service/fact_extract.go)、[表格定位](../../../backend/internal/service/fact_table.go)、[整稿覆盖](../../../backend/internal/service/writing_coverage.go)、[原文保护](../../../backend/internal/service/writing_preserve.go)。`FactContextKind` 虽在旧审校命名的文件中，仍由 `readFacts` 直接调用 | [分句边界](../../../backend/internal/seo/body_segments_test.go)、[事实上下文](../../../backend/internal/seo/guided_body_test.go)、[原稿保护](../../../backend/internal/service/writing_preserve_test.go)、[位置及表格](../../../backend/internal/service/writing_location_test.go)。保留，不能按文件名整批删除 |
| `BodyPrompt`、`ParseBody`、`BodyResult.ReadyForSEO`、`BodyResult`、`BodyBasis`、`Finding`、`FactReview`、`RevisionSet`、`ReviewGroup`、`FactResult` | 旧正文审校协议。前三个调用点只见于测试，其他为这条链路的结果类型。现行 `writeOnce` 的正文阶段走 `prompt`、`parsePlan`、`parseDraft`、`parseReview` | [基础审校](../../../backend/internal/seo/body_test.go)、[事实分组和缺项](../../../backend/internal/seo/fact_review_test.go)、[上下文](../../../backend/internal/seo/guided_body_test.go)、[分句与修订组](../../../backend/internal/seo/clause_body_test.go)。列为退役候选，保留原用例 |
| `FactChecks`、`FieldFacts`、`Diagnostic` | 包内仍有引用。`FactChecks` 经 `factMaterials` 供旧正文及带 `ReviewRevision` 的提示词使用。后两项是 [Result](../../../backend/internal/seo/result.go) 可选字段。当前 `writingInput` 和 `seoInput` 未设置 `ReviewRevision`、`ReviewMode`、`Rebuild` 或 `Facts`，请求不能直接注入 `Input.Extra` | [事实引用](../../../backend/internal/seo/fact_seo_bounds_test.go)、[引导式 SEO](../../../backend/internal/seo/guided_seo_test.go)、[主体隔离](../../../backend/internal/seo/clause_seo_test.go)。保留返回类型与旧分支，后续单独评估 |

## 前端导出符号

逐个检索三个模块的 49 项导出名及文件名，覆盖 Vue 模板、组合函数、动态路径和浏览器脚本。核对生产构建生成的 `frontend/.nuxt/imports.d.ts` 及 `types/nitro-imports.d.ts`。Nuxt 声明说明符号可自动导入，实际调用以源码为准。服务端 [api-proxy](../../../frontend/server/middleware/api-proxy.ts) 的 `readBody(event)` 来自 H3。

| 模块与符号 | 生产调用、测试与决定 |
|---|---|
| [seo-writing-document](../../../frontend/utils/seo-writing-document.ts) 的 `emptyWritingDocument`、`insertWritingDocument`、`captureWritingDocument` | 编辑器校验空稿、新稿落笔、原稿快照和事务撤销。[工作台交接](../../../frontend/utils/seo-writing-handoff.ts)也用同一份快照。保留。[整稿文档测试](../../../scripts/test-seo-writing-document.mjs)覆盖六组正反例 |
| [seo-body](../../../frontend/utils/seo-body.ts) 的 `BodyKind`、`BodySource`、`BodySelection`、`readBody`、`bodyBatches`、`bodySelection`、`tableLayouts` | 整稿快照读取、分批、选择、跨批表头映射。任务也使用 `BodyKind`。保留，整稿测试覆盖重复上下文、只读节点、合并单元格与 FAQ |
| `seo-body` 的 `BodyFinding`、`BodyResult`、`splitReview`、`canReplace`、`findingAnchor`、`scrollToFinding`、`applyFindings` | 旧逐处修订、定位和替换。未找到现行页面调用。整稿采用走快照的 `apply`，不能据此认为旧替换逻辑已有同等测试。列为退役候选 |
| [seo-facts](../../../frontend/utils/seo-facts.ts) 的 `TableLayout` | `seo-body.tableLayouts` 的结果类型，整稿保留。若另行剥离旧模块，随表格处理迁往共用处 |
| `seo-facts` 的 `ReviewMode`、`FactSpan`、`RevisionSet`、`ReviewCoverage`、`FactGroup`、`FactResult`、`editLabels`、`validSpan` | 被 `seo-body` 的旧结果、位置及替换链路引用。当前只有 `validSpan` 是跨这两个文件的运行时导入。与旧逐处修订一起评估，不能先删被引用的定义 |
| `seo-facts` 的 `FactActor`、`FactScope`、`FactHint`、`Coverage`、`FactQuery`、`PolicyFact`、`FactMatch`、`FactReceipt`、`ReviewTicket`、`actorNames`、`actionNames`、`basisNames`、`contextLabels`、`coverageLabels`、`diagnosticStages`、`diagnosticFields` | 旧匹配、校验类型及文案。未见其他页面或脚本直接使用。列为旧工具退役候选。另有 [seo-policy](../../../frontend/utils/seo-policy.ts) 的 `PolicyQuery`、`PolicyMatch` 被此处类型引用，`PolicyCheck` 仍用于写作任务和证据展示 |
| `seo-facts` 的 `factReceipt`、`sameFacts`、`sameFactChecks`、`validFactReview`、`validGuidedSeo`、`fetchFacts`、`recheckFacts` | 旧工具内部仍有调用，如 `recheckFacts` → `fetchFacts` → `factReceipt`。未发现当前页面或脚本触发。列为退役候选，保留独立 HTTP 接口 |

## 验证与保留范围

本轮运行 `go test -count=1 ./internal/seo`，并在处理器、路由、服务、写作子包定向运行事实、分句、引导式审核、权限、工作流、原文保护和政策用例。另运行 `node --test scripts/test-seo-writing-document.mjs`，六项通过。定向回归未设置 MySQL 测试连接，数据库和全量结果见[验收台账](verification.md)。没有额外付费调用。

旧前端逐处替换和匹配复验没有独立页面回放证据，保留相关实现。若后续决定清理，需先把仍适用的正反例分别落到现行正文覆盖、证据校验及编辑器事务测试，核对 UTF-16 锚点、表格列、同类修订、撤回、错误绑定与重复引用。接口退役需另查外部依赖并确认，不能随内部移包一并下线。
