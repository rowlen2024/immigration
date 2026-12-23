# MySQL 测试隔离与版本演练

## 日常开发

在 `backend/` 运行 `go test -count=1 ./...`。未设置三个测试 DSN 时，MySQL 用例会明确跳过，其他测试继续执行。测试连接只读取显式环境变量，不解析根目录或后端的 `.env`，也不回退到应用的 `DB_*` 配置。

若当前终端曾配置测试库，可在单独的 PowerShell 会话内清空测试变量，再运行无库测试。

```powershell
$env:MIGRATION_TEST_DSN = ''
$env:PROJECT_CATEGORY_TEST_DSN = ''
$env:TESTIMONIAL_TEST_DSN = ''
$env:MYGO_REQUIRE_MYSQL = ''
go test -count=1 ./...
```

## 使用一次性实例

根目录运行[演练脚本](../scripts/test-mysql.mjs)，需要本地 Docker Linux 引擎、Node.js 与 Go。按目标选择命令，CI 可分别运行三个任务。

| 命令 | 覆盖范围 |
| --- | --- |
| `node scripts/test-mysql.mjs 8.0` | 在空的 MySQL 8.0 实例执行全量 Go 测试 |
| `node scripts/test-mysql.mjs 8.4` | 在空的 MySQL 8.4 实例执行相同用例 |
| `node scripts/test-mysql.mjs upgrade` | 在 8.0 建库并测试，插入含中文的媒体变体，逻辑导出仓储专库，在新的 8.4 恢复后重跑测试并验证数据 |

脚本只绑定 `127.0.0.1` 的动态端口，随机生成临时密码，给子进程传入三个独立的测试 DSN。它不加载 Compose 环境、不挂载业务卷，结束时只清理本轮创建的容器及匿名卷。恢复演练使用本轮产生的合成数据，不涵盖生产数据量、备份时长、业务账号或原地升级。正式升级须另行验证脱敏备份恢复及回退。

## 使用已有隔离实例

只使用可丢弃的专用测试实例。预先创建三个独立空库及仅能访问测试库的账号，使用 MySQL 驱动 DSN，例如 `user:password@tcp(127.0.0.1:3307)/repository_migration_test?parseTime=true&charset=utf8mb4`。不要把实际凭据写入仓库。

| 环境变量 | 示例库名 | 操作 |
| --- | --- | --- |
| `MIGRATION_TEST_DSN` | `ddl_migration_test` | 单文件迁移、重试和回滚。**会删除并重建表**，禁止与其他测试共用 |
| `PROJECT_CATEGORY_TEST_DSN` | `repository_migration_test` | 仓储层项目类目、关联文章、评价选项及启动迁移检查 |
| `TESTIMONIAL_TEST_DSN` | `service_migration_test` | 服务层项目可见范围、首页和导航、并发删除与回滚、临时文件与媒体引用复查、文章关联版本、用户与权限覆盖的事务回滚 |

[连接助手](../backend/internal/testdb/mysql.go)在连接前检查所有已设置的 DSN，要求库名以 `_migration_test` 结尾且互不相同。首次写入前再用 `SELECT DATABASE()` 核实实际库名。仓储与服务库会按当前应用初始化次序运行 SQL 迁移及 GORM AutoMigrate。测试账号需要相应建表、修改结构和读写权限。不得同时启动两个任务复用同一组三库。

分包后，Go 会并行运行不同模块的测试。[服务测试装配](../backend/internal/servicetest/database.go)在已核实的独立服务库上取得 MySQL 命名锁，覆盖迁移、用例和清理。各包可继续用同一服务测试 DSN，仓储与迁移仍分别使用自己的独立库。

已设置三个 DSN 后，在 `backend/` 运行以下命令，强制缺少任一 DSN 时失败。指定单个测试包做本地调试时，可省略强制模式并只配置对应 DSN。

```powershell
$env:MYGO_REQUIRE_MYSQL = '1'
go test -count=1 ./...
```

## 文案助手测试

[000051 迁移测试](../backend/internal/database/page_policy_digest_test.go)对照既有整稿摘要和待核标记，验证加列、重试、回退与再升级。[复核测试](../backend/internal/service/policy/review_scope_test.go)覆盖新旧记录、仅 SEO 变更、正文调整与撤回。[技能依赖回归](../backend/internal/service/ai/assistant/writing_skill_scope_test.go)逐项替换在途任务绑定的版本，核对政策提取、独立核验的请求数与实际日用量。

V3 使用隔离库验证 `000041` 至 `000047`。新装不建立旧核验表，`000047` 对已有的旧表执行一次清理，重复迁移保留当前政策、来源和维护任务。重复执行技能退役迁移时，四个旧键的所有版本和团队草稿应当清空，新六项和其他自定义键应保留。`000044` 的 down 不恢复任何旧内容。测试还覆盖[任务和采用事务](../backend/internal/service/ai/assistant/editor_test.go)、[发布、引用、撤回与影响查询](../backend/internal/service/policy/writing_evidence_test.go)和受控来源监测。[维护流程](../backend/internal/service/policy/automation_test.go)验证共享来源、暂停、响应竞争、替代公告与预算恢复。[全清单回放](../backend/internal/service/policy/maintenance_replay_test.go)用合成引文构造完整基线，无外网或真实模型访问。另可设置 `POLICY_TEST_SNAPSHOTS` 为本机新鲜原文文件绝对路径，运行独立的实采文件回放。另有 [30 篇合成短稿](../backend/internal/service/writing/acceptance_test.go)与 [现行清单的逐项政策结论校验](../backend/internal/service/writing/coverage_test.go)，在 `backend/` 执行 `go test ./internal/service/... -run TestWriting -count=1` 可运行离线部分。

`000040` 的升级和重试测试检查旧配置默认直连、密文和版本保留、已选代理不被重置及回滚。服务测试覆盖 Sub2API 公网、内网和 OpenAI，验证切换代理后重测、密钥复用及预设失效时不外发、不占额度。[网关测试](../backend/internal/aigateway/targets_test.go)使用本地模拟代理校验 CONNECT 目标、认证和错误处理，并检查内网地址、渠道与请求参数限制。

运行上面的 `8.0`、`8.4` 或 `upgrade` 演练会同时执行 [AI 迁移与回滚](../backend/internal/database/ai_migration_test.go)和[模型设置与技能生命周期](../backend/internal/service/ai/assistant/integration_test.go)。网关由内存模拟，密钥写入测试临时目录。测试不读取业务模型配置、不会调用真实模型。另有 [20 份响应回放](../backend/internal/seo/acceptance_test.go)检查事实与组合规则，可独立运行 `go test ./internal/seo`。

隔离库用例还覆盖[正文与 SEO 共享额度、项目材料可见性](../backend/internal/service/ai/assistant/editor_test.go)、[政策版本、匹配、撤回与并发发布](../backend/internal/service/policy/policy_test.go)，以及 `000038`、`000039` 重试和回滚。[技能集成测试](../backend/internal/service/ai/assistant/integration_test.go)使用模拟模型，验证未知样例在调用前被拒绝，自定义试跑不会改写发布凭证。

在 `backend/` 执行 `go test ./internal/service/ai/assistant -run '^TestWritingSkill' -count=1` 可离线核对[必测组合、试跑输入和发布凭证](../backend/internal/service/ai/assistant/writing_skills_test.go)，无需模型或数据库。在后台点「试跑」会调用已配置模型并消耗额度。

## 迁移断言

在 `backend/` 运行 `go run ./cmd/server migrate` 和 `go run ./cmd/server migrate --check`。服务启动和迁移命令都会在连接前校验工作目录，若缺少后端基线或媒体补列脚本则退出。只读检查核对 SQL 文件登记、关键列以及政策监测和网站设置的单例快照。记录丢失或内容损坏会阻断启动。通过检查后仍需在隔离库对照实际配置、权限和回退结果。

[启动测试](../backend/internal/repository/schema_integration_test.go)检查重跑、完整文件名登记、媒体变体及类目问答列。两个编号相同的 `000023` 文件须分别登记。历史根目录脚本 `database/migrations/000024_add_media_variants.up.sql` 不在启动扫描路径内，不要手动重放。

[000033](../backend/database/migrations/000033_add_media_variants.up.sql)为缺列的库补充 `media.variants`，已有列保持原样。旧版本也会读取该列，且无法判断它是否早于本次迁移存在，故回滚脚本保留列及其数据。[专项用例](../backend/internal/database/media_variants_migration_test.go)覆盖旧行、已有 JSON、迁移记录缺失后的重试和兼容回滚。

[知识库重建演练](../backend/internal/service/policy/rebuild_mysql_test.go)验证权限、一次性替换、旧引用清理、中途失败回滚与重复执行保护。默认使用合成材料。要核对整库，先在本机[采集现行资料](plans/policy-seeds/README.md#预览和采集)，将 `POLICY_TEST_SNAPSHOTS` 指向未过期 JSONL 的绝对路径，再从根目录运行 `node scripts/test-mysql.mjs 8.4`。测试仍只连接临时容器，整库导入在回滚事务内完成。`GOFLAGS=-v` 可查看首次复查时间、滑动一小时峰值、标题检索及逐条覆盖数。测试完成后清除临时文件及进程变量。

### 政策监测与网站设置

| 迁移 | 隔离库检查 |
|---|---|
| `000048` 政策监测 | [迁移演练](../backend/internal/database/policy_settings_migration_test.go)覆盖未保存的环境初值、旧记录、登记中断、重试、反向同步和重新升级。核对 `ai_policy_settings` 的空清单、关闭开关、零预算、修订号、操作人和时间。旧端版本领先、同版本异值或新记录丢失时应阻止回退 |
| `000049` 网站设置 | 对照 `site_settings` 和旧键，确认旧记录无修订号时按 0 读取。[服务回归](../backend/internal/service/integration/site_config_test.go)检查并发写入、同秒版本、公开字段、图片引用、模拟邮件去向及审计失败回滚 |
| `000050` 网站分权 | [权限迁移](../backend/internal/database/site_permissions_migration_test.go)核对管理员角色、新组读写、个人拒绝和重试。普通角色与个人允许仅保留原基础权限。[路由测试](../backend/internal/service/integration/config_routes_test.go)检查各组可见字段、局部更新、越权混写整批拒绝和版本冲突 |

[政策监测配置测试](../backend/internal/service/policy/settings_test.go)验证监测与网站独立保存、显式清空、修订冲突、官网响应与缓存隔离、监测开关重读及抓取期间撤销授权。采集和模型调用均使用合成材料。回退演练的测试账号还需具备创建临时表的权限。
