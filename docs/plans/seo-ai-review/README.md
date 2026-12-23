# 官网 SEO 与 AI 工具全局复盘

审查日为 2026 年 12 月 21 日，基准为 `main` 上的 `806b22f103e4063f52b1036ca9141741d2426040`。审查时工作区干净。本报告保留整改前的事实、推断和取舍。后续状态写入[验收台账](verification.md)，实施顺序见[分阶段方案](plan.md)，原始用例名称和执行参数见[离线基线](baseline-806b22f.json)。

**结论**　暂停继续扩展 AI 功能。第一件事是收紧首页配置的写入范围。其次修复模型调用、内容保存和官网错误状态，再逐步拆分配置与服务。技术 SEO 主体方向符合官网目标，AI 自动化的投入已经跑在编辑效率和获客收益的证据前面。

| 维度 | 基准判断 | 主要依据 |
|---|---|---|
| 可读性 | 一般 | 流程通过文件前缀区分，跨文件才能拼出任务的完整生命周期 |
| 可维护性 | 偏弱 | 写作编排直接访问多个服务和仓储，定时任务另行构造模型客户端 |
| 可扩展性 | 一般 | 已有网关、采集器和状态机，任务依赖单进程，知识库列表需全量计算 |
| 职责边界 | 较差 | 首页写入口、全站设置和政策运行参数没有得到同等隔离 |
| 权限 | 优先整改 | 首页写权限能越过两个专用入口的约束 |
| 数据一致性 | 一般 | 正文采用已有事务，普通页面及站点设置缺少并发保护 |
| 测试 | 良好，有缺口 | 规则和离线样例较多，跨入口授权、真实组装及多人操作缺少反证 |
| 官网基础 SEO | 良好 | 元数据、结构化数据、性能和巡检已具备基础，错误响应与收录规则待统一 |
| 目标契合度 | 部分偏移 | 工具链已覆盖生产、审核、维护，仓库内还不能独立验证有效咨询增量 |

## 证据范围和复核办法

本次围绕服务装配、权限、存储、任务、审核、编辑保存、公开渲染、巡检与咨询链路做静态审查，并运行定向离线测试。未逐行审核全部变更，未核对生产发布版本、实际账号权限、历史操作、业务库、外部统计平台或真实模型。本文中的风险不代表线上已经发生事故。

- **代码事实**可以在该提交的文件和调用路径中核对。每个编号指向一个可跟踪的整改或决策项。
- **条件风险**写明触发条件。需要数据、并发或运行环境才能判断的影响，保留为待验证。
- **工程取舍和经营假设**需要性能、样本或运营数据支持。规模增长本身不能证明缺陷或收益。
- 代码链接按审查时位置标注。后续改名或移动文件时，保留原始 SHA、相对路径和符号，在台账追加新位置。可在仓库根目录用以下方式取出当时的源码。

```powershell
git show 806b22f:backend/internal/service/home_config_svc.go
git diff --shortstat b78a27c..806b22f
git diff --shortstat f80fa77..806b22f
git log --oneline f80fa77..806b22f
```

| 统计范围 | 文件数 | 增加行 | 删除行 |
|---|---:|---:|---:|
| 官网 SEO 改造前 `b78a27c` 至审查版本 | 532 | 66,219 | 8,827 |
| AI 开发前 `f80fa77` 至审查版本 | 307 | 46,079 | 347 |

上表为区间两端全仓净差异，包含同期其他业务、测试、文档、资料和脚本。最近五次提交依次为 `ff7060b` 模型与技能、`ea57ef9` 新写作流程和工作台、`cd72b03` 政策自动监测接入、`7c20e48` 退役清理、`806b22f` 移除逐批授权与到期字段。后续方案不得重新引入已退役协议。

### 服务层规模

按 Git 中 `backend/internal/service/` 的 Go 文件统计。生产文件指不以 `_test.go` 结尾的 Go 文件。物理行含注释和空行，不计 HTML 模板。

| 版本 | 全部 Go 文件 | 生产文件 | 测试文件 | 生产行数 |
|---|---:|---:|---:|---:|
| `f80fa77` | 65 | 31 | 34 | 5,573 |
| `806b22f` | 153 | 80 | 73 | 16,410 |

| `806b22f` 文件名前缀 | 生产文件 | 测试文件 | 生产行数 |
|---|---:|---:|---:|
| `ai_` | 7 | 4 | 1,308 |
| `policy_` | 20 | 19 | 4,040 |
| `writing_` | 16 | 12 | 3,922 |
| `fact_` 和 `clause_` | 6 | 3 | 1,560 |
| 上述合计 | 49 | 38 | 10,830 |
| 其他文件 | 31 | 35 | 5,580 |

五类前缀占生产行数约 66.0%，另有 7,143 行测试。按前缀归类有边界，例如同期新增的 `guided_fact_test.go` 在“其他文件”中，组装文件也有变更。另有独立包 `internal/seo` 4,122 行、`internal/policy` 304 行、`internal/policyfetch` 541 行、`internal/aigateway` 443 行生产代码。以上未计入前端、处理器、仓储、模型和 DTO。

## 一、后端职责和代码质量

### A01 服务包与编排边界

**复查结果**　[写作任务](../../../backend/internal/service/writing/service.go)、[政策提取](../../../backend/internal/service/policy/extraction/service.go)、[维护](../../../backend/internal/service/policy/maintenance/workflow.go)与[知识库](../../../backend/internal/service/policy/knowledge/index.go)现已分包。完整目录见[服务模块索引](../../../backend/internal/service/README.md)。以下行数与问题描述对应原审查基准，链接指向迁移后的实现。详见[复验记录](phase3-knowledge.md)。

原 [service.New](../../../backend/internal/service/service.go) 负责组装官网原有项目、页面、案例、咨询等服务。写作任务却有 `StartWriting`、`GetWriting`、`StepWriting`、`VerifyWriting`、`SaveWritingPage` 等方法直接挂在根 `Service` 上。[任务代码](../../../backend/internal/service/writing/task.go)、[材料和权限检查](../../../backend/internal/service/writing/material.go)、[保存](../../../backend/internal/service/writing/save.go)跨越账号、AI、项目、页面和政策。文件前缀不能限制 Go 包内私有成员互访。

| 文件 | 行数 | 需要分离或明确的职责 |
|---|---:|---|
| [writing_model.go](../../../backend/internal/service/writing/model.go) | 558 | 上下文、提示词、解析、模型执行、检索、技能试跑 |
| [policy_maintenance.go](../../../backend/internal/service/policy/maintenance/verify.go) | 414 | 任务领取、重试、证据检查、版本发布与事务 |
| [writing_retrieval.go](../../../backend/internal/service/writing/retrieval.go) | 406 | 文本规范化、匹配、排序、证据选择 |
| [policy_sources.go](../../../backend/internal/service/policy/sources.go) | 380 | 来源管理、采集、队列与定时循环 |
| [seo/facts.go](../../../backend/internal/seo/facts.go) | 512 | 事实边界和语义规则，需要区分复用部分与旧流程依赖 |

应按业务变更原因拆分，保留现有单体部署。先提取稳定的纯规则和窄接口，再移动编排。成功标准是依赖和可独立验证的行为，文件行数只作观察。

### A02 定时政策核验和后台试连使用不同的网关配置

代码事实。HTTP 入口经 [根服务组装](../../../backend/internal/service/service.go)注入 `OpenAIProxyURL` 和 `Sub2APIInternalBaseURL`。[启动入口](../../../backend/cmd/server/root.go#L57)另起 [RunPolicyMonitor](../../../backend/internal/service/policy/sources.go)，自行调用 [NewAIService](../../../backend/internal/service/ai/assistant/service.go)，默认客户端没有这两个预设。[目标校验](../../../backend/internal/aigateway/targets.go#L61)和[模型执行](../../../backend/internal/service/ai/assistant/service.go)会在占用额度前检查配置。

| 渠道 | 后台配置、试连和编辑器 | 自动维护中需要模型的步骤 |
|---|---|---|
| OpenAI 直连、Sub2API 公网 | 走公网策略 | 同类路径，未验证真实可用性 |
| OpenAI 使用服务器代理 | 可读取服务器预设 | 无代理预设时目标校验失败 |
| Sub2API 使用预设内网地址 | 可匹配获准目标 | 零值客户端无法匹配私网预设 |

可能表现为人工使用正常、自动评估反复等待配置恢复。单纯抓取、无变化时核对原文不等于模型调用。[自动模型测试](../../../backend/internal/service/ai/assistant/policy_official_ai_test.go)直接替换客户端，不能证明生产组装一致。修复时保留目标限制、预设失效停止、无隐式直连、系统身份与个人配额分离。

### A03 技能依赖范围过大

[activeWritingSkills](../../../backend/internal/service/ai/assistant/writing_skills.go)读取并校验六项技能。[writingRun](../../../backend/internal/service/writing/material.go)将全套技能、模型版本、项目材料计入任务摘要。[政策自动评估](../../../backend/internal/service/ai/assistant/policy_official_ai.go)也依赖技能集合。发布无关创作技能可能使仅优化 SEO 的在途任务失效。这是现行[快照契约](../../api-contracts.md#正文审校和联动)的保守选择，缩小依赖前须先确认哪些规则实际影响每个阶段。

### A04 新旧审校实现并存

`BodyPrompt 和 ParseBody` 在本仓库未发现非测试调用，后者仍有多组旧审校测试。新流程使用 [writeOnce](../../../backend/internal/service/writing/model.go)。前端 `seo-facts.ts` 仍含旧复验逻辑，[seo-writing-document.ts](../../../frontend/utils/seo-writing-document.ts#L5) 继续复用正文分块和表格处理。必须先分出生产复用、兼容契约、仅测试引用和可退役代码。仓库内搜索无法证明没有外部使用者，基准版本仍提供独立事实预览和政策匹配接口。后续下线范围见[清理记录](phase3-compatibility.md)。

### A05 单进程任务存储的运行边界

[writingStore](../../../backend/internal/service/writing/task.go)在内存保留含正文的任务，每账号最多 32 个、全局 256 个，闲置 30 分钟且总寿命不超过 2 小时。重启会丢失在途任务，多实例需要处理请求归属。当前可保留有界内存实现。先测重启行为和提示，再凭并发与恢复需求决定是否引入共享存储，避免无依据地延长正文留存。

### A06 政策知识库分页需要全量计算

原列表每次请求都读取全部当前政策和原文，先定位引文再统计与分页。直接对政策表先分页会漏掉依赖实时授权、时间和引文的状态。

**复查结果**　[后台入口](../../../backend/internal/service/policy/knowledge.go)现在使用[按变更刷新的索引](../../../backend/internal/service/policy/knowledge/index.go)。[仓储](../../../backend/internal/repository/policy_knowledge_index.go)先比较变更摘要，只加载受影响的政策和缺少定位结果的原文。首次构建仍需处理全部当前政策，热读仍有数据库聚合成本。[测量和失效测试](phase3-knowledge.md)区分了这两种开销。

### 拆分时必须保留的行为

- [AI 网关](../../../backend/internal/aigateway/targets.go)集中处理网络目标、预设、凭据和错误保护。试连、技能、写作和政策调用共享策略。
- [写作状态机](../../../backend/internal/service/writing/flow.go)限制每步至多一次模型请求，显式追加预算，允许取消并拒绝迟到响应。
- [官方原文采集](../../../backend/internal/policyfetch/fetch.go)与[PDF 处理](../../../backend/internal/policyfetch/pdf.go)独立，采集失败不能视为政策撤销或已核验。
- [采用保存事务](../../../backend/internal/service/writing/save.go)同时保护页面版本、净化后的内容和政策引用。模型等待不持有数据库事务。自动更新知识库版本不能直接覆盖或发布官网正文。

## 二、配置与权限

### C01 首页写入可以越过网站设置和政策监测权限

**P0，静态确认。** [后台路由](../../../backend/internal/router/admin.go#L61)对首页和网站设置分别授权。[政策路由](../../../backend/internal/router/admin_policy.go#L37)与[模型路由](../../../backend/internal/router/admin_ai.go#L10)另有检查。下表的权限是各自专用入口的设计要求，以每次请求的有效权限为准。政策三权指同时具备 `ai:policy`、`ai:policy-publish`、`ai:manage`。

| 配置 | 后台接口，省略 `/api/v1/admin` | 读 / 写 | 基准存储 |
|---|---|---|---|
| 首页展示 | `/home-config` | `homepage:read` / `homepage:write` | `home_configs` 中七个区块 |
| 全站信息 | `/site-config` | `settings:read` / `settings:write` | 同表 `site` 整体 JSON |
| 政策监测 | `/ai-writing/knowledge/settings` | 政策三权 / 政策三权 | 同表 `ai_policy_settings` 独立 JSON |
| 模型连接 | `GET/PUT /ai-settings` 和 `POST /ai-settings/test` | 管理、试连均需 `ai:manage` | `ai_model_settings` 独立表 |

[首页处理器](../../../backend/internal/handler/home_handler.go#L86)绑定通用 `map[string]json.RawMessage`，[HomeConfigService.Update](../../../backend/internal/service/homepage/update.go)只对 `project_showcase` 特判，未限制键名，其他键直接按提交名称保存。因此获准维护首页的账号实际上可覆盖 `site` 和 `ai_policy_settings`，绕开专用写权限、监测配置的修订号冲突检查及可信操作人记录。[默认 editor 授权](../../../backend/database/migrations/000024_create_rbac.up.sql#L92)有首页写和网站读、没有网站写。实际账号还受角色、自定义授权和个人覆盖影响。

| 受影响内容 | 证据和潜在后果 |
|---|---|
| SEO 与联系方式 | [站点字段](../../../backend/internal/dto/site_config.go#L4)包括标题、规范域名、联系电话和二维码，覆盖可改变全站显示或搜索信息 |
| 统计与自定义脚本 | [官网布局](../../../frontend/layouts/default.vue#L30)使用统计 ID 和自定义代码，影响全站脚本 |
| 咨询 | [邮件通知](../../../backend/internal/service/lead/notification.go)使用后台收件地址，可能改变后续咨询的接收方 |
| 政策自动化 | 来源授权、监测开关、自动维护、每日模型预算和本地嵌入模型可能被更改，损坏记录也可能导致加载失败 |

[基准接口契约第 294 行](../../api-contracts.md#L294)已记录任意键行为，[TestPolicySettingsMySQL](../../../backend/internal/service/policy/settings_test.go)明确依赖该行为构造损坏记录。修改时需要调整测试夹具，继续验证损坏数据不能恢复旧环境授权。历史对照显示 `b78a27c` 已有通用写入，`cd72b03` 将政策监测放入同表后扩大了影响。

**证据边界**　[首页读取及公开版本](../../../backend/internal/service/homepage/service.go)限定首页区块，公开站点 DTO 不含通知邮箱。政策加载仍有[字段完整性检查](../../../backend/internal/repository/policy_settings.go#L24)及[来源规则](../../../backend/internal/service/policy/settings.go)。没有证据表明通过该入口能读取全部配置、取得模型凭据或任意访问网络。上轮的防御建议可对照 OWASP [逐请求授权](https://cheatsheetseries.owasp.org/cheatsheets/Authorization_Cheat_Sheet.html)与[输入字段白名单](https://cheatsheetseries.owasp.org/cheatsheets/Mass_Assignment_Cheat_Sheet.html)。

### C02 首页多区块缺少原子性

[六处首页保存](../../../frontend/pages/admin/homepage.vue#L591)位于 591、683、762、807、873、931 行，使用 `hero_slides`、`case_showcase`、`testimonial_showcase`、`project_showcase`、`advantage_items`、`advantage_section`、`hero_trust` 七键。其中优势区一次提交两键。[服务层](../../../backend/internal/service/homepage/update.go)逐键读写，没有统一事务，后续写入失败可能留下半份修改。查询出错也按新增处理。应整批预校验、事务保存，保留未提交区块、排序及已有精选 ID。

### C03 网站设置读错回默认值，整份保存无版本保护

[GetSiteConfig 和 UpdateSiteConfig](../../../backend/internal/service/site/config.go)把任意查找错误视作未配置，读取可能显示默认值，写入可能错误尝试新增。站点记录整体替换。两个编辑同时打开旧表单，先改 SEO、后改联系方式，后者可能覆盖前者。可参考[监测配置的原子修订检查](../../../backend/internal/repository/policy_settings.go#L58)。另需验证[站点和首页版本](../../../backend/internal/service/publicversion/query.go)依赖最大更新时间和总行数，在短间隔连续写入下是否仍能正确刷新。

### C04 共享存储掩盖配置生命周期差异

[首页表](../../../backend/database/migrations/000011_create_media_and_config.up.sql#L16)适合可变展示区块。网站控制品牌、SEO、联系方式、H1、统计和通知。政策监测控制由环境初值切换到数据库、来源授权、撤销和任务预算。三者的操作者、验证、公开范围与撤回要求不同。即使拆表，仍须修正 C01 的入口授权。

[模型独立表](../../../backend/internal/model/ai.go#L10)已有版本、渠道、密文、限额、操作人和时间，[配置服务](../../../backend/internal/service/ai/assistant/settings.go)管理试连凭证。建议保留。未来统一配置的审计和冲突处理规范，政策监测和站点分别迁移。不得遗漏[媒体清理](../../../backend/internal/service/media/service.go)、[变体回填](../../../backend/cmd/server/generate.go#L109)、[历史站点修复 SQL](../../../scripts/sql/seo-site-config-fix.sql)、通知与公开版本等旧表使用方。

### C05 日常 SEO、脚本、通知授权粒度过粗

`settings:write` 对整份站点 JSON 生效。调整品牌文案、设置规范域名、改变统计脚本、改变收件地址的风险差异很大。仅在界面隐藏控件仍可能导致全量写回时覆盖不可编辑字段。需要同时定义可读与可写字段、服务端合并规则和审计要求。此项属于权限重设计，与 C01 已确认的跨域写问题分开处理。

### C06 政策设置入口附带网站读权限

[网站设置页](../../../frontend/pages/admin/settings.vue#L102)和[监测组件](../../../frontend/components/admin/AiPolicySettings.vue#L104)额外要求 `settings:read`。持有政策三权的账号在专用 API 已有权限，却无法单独进入该界面。[保存逻辑](../../../frontend/pages/admin/settings.vue#L289)先提交监测再提交网站并处理部分成功。两者有各自的保存生命周期，建议将监测移到知识库独立保存。首页只读用户还应看到符合权限的控件状态，服务端继续独立授权。

## 三、编辑工作流与数据一致性

### W01 旧列表切换状态可能覆盖新稿

[页面列表](../../../frontend/pages/admin/pages.vue#L450)通过 [buildPagePayload](../../../frontend/pages/admin/pages.vue#L338)把旧正文、标题、SEO、标签、封面等一起 PUT。[普通更新](../../../backend/internal/service/page/service.go)按整份输入赋值，[仓储](../../../backend/internal/repository/page_repo.go#L167)虽锁行却未校验客户端底稿。B 完成核验并保存新稿后，A 在未刷新的列表下架可能写回旧正文，并标记新引用过期。该路径早于 AI 功能，新增审核流程放大了后果。可借鉴[项目下架契约](../../api-contracts.md#L292)，分别处理状态命令和普通编辑并发保护。

### W02 已采用稿的保存和离开保护

[任务期限](../../../backend/internal/service/writing/task.go)与[采用凭证期限](../../../backend/internal/service/writing/save.go)不同。后者为 15 分钟且受任务寿命限制。[前端复验](../../../frontend/composables/useWritingTask.ts#L204)只取凭证 ID，[编辑器](../../../frontend/components/admin/WritingAssistant.vue#L198)主要按任务 `expires_at` 计时。立即采用后校对 16 分钟可能遇到凭证已过期、界面仍显示任务可用、保存被拒绝。[离开判断](../../../frontend/components/admin/WritingAssistant.vue#L399)还排除了已采用稿。需要保留人工改稿，支持无模型复验和明确的人工保存选择。

### W03 单独改 SEO 也可能要求全文复核

[审核摘要](../../../backend/internal/service/snapshot/revision.go)包含正文和 SEO 字段，[仓储更新](../../../backend/internal/repository/page_repo.go#L176)会将变化标旧，[采用保存](../../../backend/internal/service/writing/save.go)只在采用正文时替换引用。[影响分类](../../../backend/internal/service/policy/impact.go)将标旧记录归为待核。保守规则可防漏审，但纯品牌或标点修改也产生人工负担。应区分页面并发版本、正文证据状态和 SEO 事实审校，新增金额、日期、条件和否定关系仍需核对。

### W04 两个入口的 SEO 采用语义不同

补充记录。[工作台](../../../frontend/composables/useSeoWorkbench.ts#L225)单独 SEO 交接建议，[交接组件](../../../frontend/components/admin/SeoHandoffSuggestion.vue#L76)重查原记录和权限，[页面保存](../../../frontend/pages/admin/pages.vue#L422)只从写作助手取得 `ai_adoption`。同一普通页在[编辑器](../../../frontend/components/admin/WritingAssistant.vue#L342)直接采用时可带凭证。二者保证范围不同，需统一或清晰标记。类目继续走原保存契约，单独 SEO 均不能代表已审全文。

### W05 请求超时在配置和契约之间有差异

补充记录。[现行契约](../../api-contracts.md#L69)记载模型最长 120 秒、服务写 125 秒、反向代理读 128 秒、浏览器 130 秒。[通用计时器](../../../frontend/utils/ai-timeout.ts)为 130 秒，[政策提取](../../../frontend/components/admin/AiPolicyExtract.vue#L69)传入 135 秒，[来源检查](../../../frontend/components/admin/AiPolicySources.vue#L153)传入 125 秒。静态值不等于实际终止时间，需连同请求封装、取消信号、反代一起验证，按实际需求统一或分场景说明。

## 四、技术 SEO 与官网表现

建议继续维护页面独立标题、描述、规范网址、分享标签、结构化数据、内部链接、可见范围、站点地图、独立巡检、百度增量推送、图片变体、字体及首屏优化。保留工作台对“字段留空但有回退”和“实际缺失”的区分。工作台只覆盖可读记录，无法代替线上抓取与收录数据。

### S01 服务异常与页面不存在混淆

[文章](../../../backend/internal/handler/page_handler.go#L33)、[项目](../../../backend/internal/handler/project_handler.go#L45)、[案例](../../../backend/internal/handler/case_handler.go#L15)详情将服务错误统一返回 404。[文章关联查询失败](../../../backend/internal/service/page/service.go)、[项目对比配置检查失败](../../../backend/internal/service/project/service.go)也在此列。另一方向上，[文章 SSR](../../../frontend/pages/pages/[...slug].vue#L193)、[项目 SSR](../../../frontend/pages/projects/[slug].vue#L360)显式处理 404，其他主数据异常可能以正常状态渲染错误模板，[默认 robots](../../../frontend/composables/useSeo.ts#L123)允许索引。[巡检](../../../scripts/check-seo.py#L217)抽查状态可能漏掉空正文。可参考[类目页](../../../frontend/pages/projects/category/[slug].vue#L126)传递错误状态。区分不可见、主数据不可用和辅助推荐降级。

### S02 文章首屏无条件读取项目候选

[文章模板](../../../frontend/pages/pages/[...slug].vue#L115)的全宽和落地页不展示推荐，[候选请求](../../../frontend/pages/pages/[...slug].vue#L218)仍每页取 100 条直至全部已发布项目，等待结果后只留下打分字段。[最终关联](../../../frontend/pages/pages/[...slug].vue#L268)人工优先、按 slug 排重后最多展示四个。手动关联已足够时仍读取候选。可先按场景跳过，再测量是否值得新增轻量查询。

### S03 工作台和官网重复拼装元数据

[工作台](../../../frontend/utils/seo-audit.ts#L157)与[项目详情](../../../frontend/pages/projects/[slug].vue#L530)分别拼装项目名称、金额、周期、标语、首段和人群。[已有共用格式化](../../../frontend/utils/seo-display.ts)只解决部分流程。页面和类目也需要用相同回退规则。工作台全站检查分页读取后台记录，发送和交接前会重新检查材料，优化读取成本时须保留权限和过期检查。

### S04 重定向和收录口径分散

[工作台](../../../frontend/utils/seo-audit.ts#L197)排除 `/pages/about`，[路由](../../../frontend/nuxt.config.ts#L87)重定向到 `/about`。[仓储](../../../backend/internal/repository/sitemap_repo.go#L21)取所有已发布页面，[地图组装](../../../frontend/server/routes/sitemap-urls.ts#L62)直接映射。若存在已发布的旧记录，跳转地址可能进入地图与推送。未查线上是否存在该行。分类 API 失败时地图允许暂时省略类目，巡检仍须单独对照分类来源。

### S05 百度推送显式使用明文传输

[生产包装脚本](../../../scripts/seo/run-baidu#L41)指定 HTTP，普通脚本默认 HTTPS。[运维记录](../../seo.md#生产定时巡检与推送)说明了当时的证书异常、已知传输风险及选择原因。本轮未核验生产任务、证书现状或令牌使用。应单独评估 HTTPS 可用性、轮换和增量回执迁移。不能仅凭模拟推送通过判断真实传输已安全或网址已收录。

### S06 公开文章读取仍与存储模型耦合

补充记录。[公开仓储](../../../backend/internal/repository/page_repo.go#L18)已选列并过滤下架项目，但列表和详情复用含正文的查询，[页面服务](../../../backend/internal/service/page/service.go)仍直接返回 `model.Page`，与项目要求的专用公开 DTO 有差距。没有据此认定已泄露字段。先保护现有调用者需要的响应，分别核对列表、卡片、详情和后台，删字段或修改可见范围需要独立确认。

## 五、官网目标与后续投入

[官网定位](../../../README.md#L3)是帮助访客找到可信信息、按地区或类目了解方案、比较项目、阅读案例并提交咨询。SEO 服务于获客，写作助手服务于编辑质量和效率。判断链路为 **自然搜索落地 → 需求得到解答 → 了解或比较项目 → 成功咨询 → 有效线索**。不同用户可以直接进入其中任一环节。

### B01 有效咨询归因尚无闭环

[咨询表单](../../../frontend/pages/contact.vue#L339)提交意向项目和固定 `source`，[请求 DTO](../../../backend/internal/dto/request.go#L8)与[保存逻辑](../../../backend/internal/service/lead/service.go)没有保存来源或落地页。[工作台对比](../../../frontend/utils/seo-writing-opportunities.ts#L117)可使用经授权、同页面和同平台的每日归因咨询量，缺失不补零。仓库内数据无法独立证明某篇文章带来的有效咨询数。外部平台是否另有数据尚未核实。

### B02 自动化投入与实际收益需分开验证

已有多渠道模型、配额、六项技能试跑与回滚、分段写作、核验修订、版本证据、网页及 PDF 采集、新资料发现和自动维护、旧文影响分析、批量建议、选题和效果对照。项目已经承担了行业内容平台的部分复杂度。现有证据支持保留编辑辅助，尚不足以支持扩展无人值守写作、增加更多自动化环节或对外宣称收益。

| 投入判断 | 功能 | 建议 |
|---|---|---|
| 优先维护 | 技术 SEO、加载性能、项目资料、文章与项目关联、SEO 基础检查、搜索数据分析 | 优先确保可信、可访问、可找到下一步 |
| 保留并简化 | 标题描述建议、辅助写作、政策出处、过期文章复查 | 保留材料预览、人工采用、明确保存，跟踪修改时间与错误 |
| 控制复杂度 | 技能管理、版本发布和回滚 | 保留必要追溯和测试，避免无关技能影响任务 |
| 观察后决定 | 自动修订复审、发现与自动入库、本地嵌入排序 | 暂停能力扩张，保留现有开关和授权，不擅自改动已保存设置 |

后续分别统计自然曝光与点击、文章进入项目详情、项目对比、咨询提交成功、有效咨询、编辑耗时、事实错误、可采用率和每篇成本。具体分母和证据要求见[实施方案](plan.md#第四阶段)。

## 六、整改前验证基线

本次落盘重新在相同提交运行下表用例。按包或脚本统计唯一顶层测试，不重复计算子测试、筛选与全包重叠项。详细参数、实际工具版本、时间、逐项名称、跳过原因和回放摘要见[基线 JSON](baseline-806b22f.json)。复跑说明见[验收台账](verification.md#基线复跑)。

| 离线组别 | 通过 | 跳过 |
|---|---:|---:|
| 服务层写作、政策、模型精选 | 75 | 0 |
| 政策专用路由缺权拒绝 | 1 | 0 |
| AI 网关 | 12 | 0 |
| 后端 SEO 规则 | 59 | 0 |
| 政策基础规则 | 2 | 0 |
| 资料解析 | 3 | 1 |
| SEO 检查、搜索数据、富文本和选题 | 22 | 0 |
| 站点地图模拟巡检 | 10 | 0 |
| 百度推送本地模拟 | 11 | 0 |
| **合计** | **195** | **1** |

失败 0 项。缺少 Poppler 的 `pdftotext`，`TestPDFToText` 跳过。未运行隔离 MySQL、完整构建与全站 SSR、部署、真实模型、真实推送、线上流量或咨询核验。离线浏览器富文本测试不覆盖整个后台流程。路由单测只检查专用入口，无法排除 C01 的跨入口问题。

[检索回放](../../../backend/internal/service/writing/replay_test.go)对新写和旧文优化各得标题首位 113/113。同一组另拟问题在两入口各为候选及首位 20/20，按首位模拟选材、原句绑定、审核与引用复验各 20/20，模拟误引 0。问题已参与调试，样本重复使用，未调用模型。结果只支持该组检索和校验判断，不能外推真实成稿率、事实准确率、工时、咨询增长或因果关系。详见[原验证口径](../seo-copy-assistant.md#写作检索与审核回放)。

**以上是修复前的证据。** 通过既有回归不能证明下面的整改已完成。按[实施方案](plan.md)逐项建立能识别原问题的对照，再在[验收台账](verification.md)记录结果。
