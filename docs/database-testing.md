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

已设置三个 DSN 后，在 `backend/` 运行以下命令，强制缺少任一 DSN 时失败。指定单个测试包做本地调试时，可省略强制模式并只配置对应 DSN。

```powershell
$env:MYGO_REQUIRE_MYSQL = '1'
go test -count=1 ./...
```

## 文案助手测试

运行上面的 `8.0`、`8.4` 或 `upgrade` 演练会同时执行 [AI 迁移与回滚](../backend/internal/database/ai_migration_test.go)和[模型设置与技能生命周期](../backend/internal/service/ai_integration_test.go)。网关由内存模拟，密钥写入测试临时目录。测试不读取业务模型配置、不会调用真实模型。另有 [20 份响应回放](../backend/internal/seo/acceptance_test.go)检查事实与组合规则，可独立运行 `go test ./internal/seo`。

## 迁移断言

在 `backend/` 运行 `go run ./cmd/server migrate` 和 `go run ./cmd/server migrate --check`。服务启动和迁移命令都会在连接前校验工作目录，若缺少后端基线或媒体补列脚本则退出。只读检查校验 SQL 文件登记与关键列，无法替代全部模型结构对照。

[启动测试](../backend/internal/repository/schema_integration_test.go)检查重跑、完整文件名登记、媒体变体及类目问答列。两个编号相同的 `000023` 文件须分别登记。历史根目录脚本 `database/migrations/000024_add_media_variants.up.sql` 不在启动扫描路径内，不要手动重放。

[000033](../backend/database/migrations/000033_add_media_variants.up.sql)为缺列的库补充 `media.variants`，已有列保持原样。旧版本也会读取该列，且无法判断它是否早于本次迁移存在，故回滚脚本保留列及其数据。[专项用例](../backend/internal/database/media_variants_migration_test.go)覆盖旧行、已有 JSON、迁移记录缺失后的重试和兼容回滚。
