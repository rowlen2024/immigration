# 第三阶段政策调度与知识库列表验证

2026-12-22 在 Windows、Go 1.27.5 和 Docker 临时 MySQL 8.0.46 上验证。使用合成材料及模拟网关，未访问业务数据库、生产服务或付费模型。

## A01 写作、政策与组装

[根服务](../../../backend/internal/service/service.go)组装具名的写作和政策提取服务。[写作依赖](../../../backend/internal/service/ai/assistant/writing.go)只提供当前流程需要的账号、模型、材料和事务操作。任务、试跑、提示词、检索、审核与保存归 [writing](../../../backend/internal/service/writing/service.go)。[保存事务回归](../../../backend/internal/service/writing/save_test.go)覆盖锁内撤权、先锁政策再锁页面、失败重试及凭证一次性使用。页面和引用的真实事务回滚在 [MySQL 集成测试](../../../backend/internal/service/ai/assistant/editor_test.go)验证。

[草稿提取](../../../backend/internal/service/policy/extraction/service.go)在模型响应返回后再次检查来源授权及修订。[证据包](../../../backend/internal/service/policy/evidence/match.go)共享版本适用规则和引文定位。[维护流程](../../../backend/internal/service/policy/maintenance/verify.go)分别执行领取、事务外评估、重新加锁核对及提交。[政策服务](../../../backend/internal/service/policy/service.go)负责配置、监测循环和人工发布入口，[AI 服务](../../../backend/internal/service/ai/assistant/service.go)负责网关与计量。没有为已迁走的根服务方法保留兼容转发。


| 职责 | 移动后的实现与测试 | 保留的边界 |
|---|---|---|
| 来源检查计划 | [source](../../../backend/internal/service/policy/source/schedule.go) 及 [TestPolicySchedule](../../../backend/internal/service/policy/source/schedule_test.go) 负责首轮错峰、失败退避、手工与自动核验的时效。500 个合成地址覆盖全部 12 个时间段 | [保存入口与监测](../../../backend/internal/service/policy/sources.go) 保留周期校验、授权、采集和生命周期。[入口与数据库测试](../../../backend/internal/service/policy/schedule_test.go) 覆盖非法周期、重复领取与跨实例五分钟时隙 |
| 模型任务领取 | [maintenance](../../../backend/internal/service/policy/maintenance/run.go) 及 [TestPolicyAutomaticRetry](../../../backend/internal/service/policy/maintenance/run_test.go) 处理 15 分钟租约、同材料三次上限、变更重置、限额和暂停时的退避 | [新公告入库](../../../backend/internal/service/policy/maintenance/intake.go) 和[存量维护](../../../backend/internal/service/policy/maintenance/verify.go) 先查询候选，再在事务内核对并领取。模型调用在事务外执行，提交前复查授权、租约、版本与材料。配置开关及并发回放留在[政策模块测试](../../../backend/internal/service/policy/automation_test.go) |

子包不反向导入根服务。维护和知识库通过政策仓储读写，来源时效和证据匹配可直接单测。前后台 HTTP 契约及数据库结构保持不变。

`go build ./...`、政策离线测试和独立库专项通过。调度、重试、跨日、摘录与来源周期入口的 `-race` 回归通过。独立库覆盖共享来源、在途撤权、重试、未来生效、暂停及撤回后入库、四种模拟模型渠道和资料重建。[全清单维护回放](../../../backend/internal/service/policy/maintenance_replay_test.go) 对 113 条政策、94 份来源、165 处引用执行核验，109 条正常，1 条待生效，3 条历史排除，自动核验 110 次，模型调用和新增版本均为 0。

## A06 知识库分页

[后台列表](../../../frontend/components/admin/AiPolicyKnowledge.vue) 调用 [GET /admin/ai-writing/knowledge](../../../backend/internal/handler/policy_knowledge.go)，默认每页 20 条。保留 `ai:policy` 权限、筛选、字段、排序和分页行为。

- [证据定位](../../../backend/internal/service/policy/evidence/quote.go) 按段折叠排版空白，仍做全文唯一性和 PDF 物理页定位。命中后只解码前 95、后 110 个字符，摘录单独复制。每条引用的来源判定由状态与证据共用，目录仍逐级复查。
- [仓储层](../../../backend/internal/repository/policy_knowledge.go) 的缺证汇总只做一次计数，取消原来的首条明细查询。缺证列表复用同一筛选条件，展示时再关联来源。
- [短引回归](../../../backend/internal/service/policy/evidence/quote_test.go)及[知识库回归](../../../backend/internal/service/policy/knowledge_test.go)覆盖多字节字符、敏感上下文、短引缺失与歧义、北京时间跨日、授权撤回和恢复、公告待处理、当前版撤回、旧凭证与批量失败回滚。[缺证回归](../../../backend/internal/service/policy/research_test.go) 核对重复计数和解决后的汇总。

### 当前列表的读取与失效

- [索引](../../../backend/internal/service/policy/knowledge/index.go)每个政策服务只保存一份当前条目、来源元数据、按筛选条件排列的位置和仍被引用的摘录。无论是否命中，都在可重复读事务中核对配置、当前政策与来源摘要、栏目待办和缺证汇总。失效等待在事务外完成。读库失败不会返回旧列表。
- [仓储](../../../backend/internal/repository/policy_knowledge_index.go)按复核日期和政策编号保持顺序。内容版只追加，撤回事件、维护记录、修订号和来源变化参与比较。没有变化时无需加载政策 JSON 或来源原文。来源变更后按编号刷新元数据，重新检查直接引用和祖先栏目。相同来源、原文摘要、完整网址及短引复用定位结果，保留 PDF 页码。新定位所需原文按来源去重，每批最多 32 份。
- [逐项对照](../../../backend/internal/service/policy/knowledge_refresh_test.go)使用完整原文和实时内容版复算，覆盖北京时间跨日、七天到期、三十天滑窗、来源时效起止、栏目与上级待办、撤权与恢复、响应对象隔离和并发读取。[提交核验](../../../backend/internal/service/policy/maintenance/verify.go)在锁内重查原文与版本，不接受仅来自列表索引的核验事实。
- [读取量测试](../../../backend/internal/service/policy/knowledge_scale_test.go)按 GORM 实际返回值计量。加一份无引用来源后，首次读取排除了它。更新一份共享原文后，实测重查 6 条引用政策，读取 1 份原文共 15,357 字节。仅修订号变化时不重读原文。

### 本轮同机对照

两次独立 MySQL 8.0.46 测量使用同一组合成数据。首轮完整读取用于校验，后续每次查询默认首屏 20 条，计时 5 次取平均。冷读耗时为一次完整读取样本，原文大小只统计传给应用的字节。两档样本各 11 个筛选的输出摘要与改动前逐项一致。

| 政策数 | 改动前每次耗时 | 首次建索引耗时 | 首次原文字节 | 命中后每次耗时 | 命中后政策投影数 / 原文字节 | 命中后累计分配字节 / 次 |
|---:|---:|---:|---:|---:|---:|---:|
| 113 | 56.47 ms | 65.88 ms | 1,393,894 | 4.98 ms | 0 / 0 | 37,904 |
| 1,130 | 748.61 ms | 716.18 ms | 13,938,940 | 15.77 ms | 0 / 0 | 36,798 |

首次建索引、服务重启后首读及全量重建仍有集中开销。热读仍在 MySQL 内聚合当前政策和来源的变更摘要，代价随库规模增长。保留的索引随当前条目和引文数增长，不缓存原文及历史索引。以上耗时只说明本机样本表现。

### 首轮优化历史测量

[基准测试](../../../backend/internal/service/policy/knowledge_scale_test.go) 从[现行清单](../policy-seeds/current.json)复制共享来源和 PDF 页码，使用合成网址与正文，每条政策保存两版，按相对日期与合成状态覆盖全部筛选。十倍组复制十份独立的政策、引用及来源。夹具准备及逐页对照不计入耗时。基线以 Go `-overlay` 读取 `cea1d70` 的服务层和仓储层两份 `policy_knowledge.go`，优化版对应首次降低临时分配后的实现。每次使用新建的临时库，读取默认首屏五次。

| 版本 | 返回给服务的当前政策行 | 来源行 | 原文字节 | 平均耗时 ns/op | 累计分配 B/op | 分配次数/次 |
|---|---:|---:|---:|---:|---:|---:|
| 原版 | 113 | 94 | 1,393,894 | 176,754,740 | 34,706,651 | 30,953 |
| 优化版 | 113 | 94 | 1,393,894 | 81,216,160 | 7,257,585 | 23,062 |
| 原版 | 1,130 | 940 | 13,938,940 | 2,193,437,120 | 344,072,766 | 306,700 |
| 优化版 | 1,130 | 940 | 13,938,940 | 747,827,000 | 71,493,008 | 230,340 |

每次请求累计分配量分别下降 79.1% 和 79.2%。本机同时有其他构建任务，耗时受负载影响。另一次逐请求采样的五次中位数分别从 85.15 ms 降到 57.79 ms、从 768.08 ms 降到 488.40 ms。上述耗时包含数据库与服务层处理，未测线上响应和浏览器渲染。行数记录服务实际获取的记录，不含数据库内部扫描行。分配量不代表峰值驻留内存。

### 逐页对照

每个版本先用全量结果独立筛选，再逐页比对 100 条分页及最后的空页，校验完整条目、顺序、总数、凭证与所有汇总。两种规模、11 个筛选均无差异。跨版本再按返回顺序对政策 ID、状态、核验资格和全部证据计算摘要，表中列出两版相同的 SHA-256 前 12 位。摘要包含自增编号，复验时应使用独立空库并单独运行基准。

| 筛选 | 现行条数 | 现行摘要 | 十倍条数 | 十倍摘要 |
|---|---:|---|---:|---|
| 全部 | 113 | d2f40446401d | 1130 | 830e9cf7e25b |
| ready | 83 | 22d9eeba365f | 830 | 50d6a7d5d5f2 |
| due | 10 | 3f5a853dee01 | 100 | 4ae05afe8dcf |
| normal | 45 | 93a219678d45 | 450 | a8720ff17f83 |
| waiting | 20 | 60453deb97e0 | 200 | 3d5ae8e43069 |
| future | 10 | 5d5400c7b199 | 100 | 9a5e0baf01f2 |
| historical | 10 | 1d6affdb69ff | 100 | f2dd5ada4f70 |
| retrying | 9 | 571471722852 | 90 | 58a26b0ea8d0 |
| attention | 9 | 936db60c8503 | 90 | 439f9a007f26 |
| paused | 10 | 676e6c005ff9 | 100 | 8da6eb68959f |
| updated | 9 | a26a89dcd5ce | 90 | 60a84bf9969d |

在仓库根目录执行，脚本只使用本轮创建的[一次性实例](../../database-testing.md#使用一次性实例)。

```powershell
$previousGoFlags = $env:GOFLAGS
try {
    $env:GOFLAGS = '-run=^$ -bench=^BenchmarkPolicyKnowledgeScaleMySQL$ -benchtime=5x -v'
    node scripts/test-mysql.mjs 8.0
} finally {
    $env:GOFLAGS = $previousGoFlags
}
```
