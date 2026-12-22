# 政策知识库清单与一次性重建

[逐条审阅目录](catalog.md) · [唯一清单](current.json) · [采集、检索与复核方案](../policy-knowledge.md) · [后台契约](../../api-contracts.md#后台文案助手)

## 数据及复核

截至 2026 年 12 月 20 日，清单含 22 个地区的 113 条政策，165 处短引指向 103 个含定位的地址。去掉 PDF 页码后为 94 个资源。每个 `policy_key` 对应一个可单独审核、检索、修订和撤回的事项。`draft` 是后台审核用的规则结构，包含对象、触发事件、适用条件、例外、正反例和可定位的官方依据。

- 适用区间含起日、不含止日。资料仅能证明当日现行要求时，保守地从核验日开始使用。`effective_on` 仅填写明确的官方生效日，未注明的发布日期留空。历史公告按事件日期使用。
- 截至 **2026 年 12 月 29 日**，须重新核对美国 EB-5 本金与调整机制、12 月的签证公告、新加坡 EP 薪资调整分界这四条。港大建筑学硕士资料的复核日为 2027 年 1 月 4 日。其余 108 条为 2027 年 1 月 19 日。到复核日即停用，不能仅推迟日期。若官方提前修订，应立即复核受影响版本。
- 本批核对了三项人才计划的一般延期窗口和提前递交指引，更新了日本经营管理续签、美国 EB-5 两种递件路径的门槛和适用时间。选择[专才指南](https://www.immd.gov.hk/pdforms/ID%28C%29991.pdf#page=6)、[优才申请须知](https://www.immd.gov.hk/pdforms/id%28c%29982.pdf#page=13)、[高才通指南](https://www.immd.gov.hk/pdforms/ID%28C%291026.pdf#page=6)的具体条款，避免把同一网页中多个重复段落当成唯一依据。
- 已核对[圣基茨和尼维斯总理办公室公告](https://www.sknis.gov.kn/2026/11/26/saint-kitts-and-nevis-secures-2030-wind-down-of-its-citizenship-by-investment-programme/)与[政府新闻处公布的过渡安排](https://sknis.gov.kn/2026/11/26/prime-minister-drews-diplomatic-engagement-secures-over-three-years-for-responsible-cbi-transition/)。未核清的捐款分档、家属面试范围、圣卢西亚费用、阿联酋保险例外和美国领事程序锁龄等未作为可用结论。

## 自动采集实测

2026 年 12 月 20 日至 21 日本机使用清单实际采集。每个资源须完整提取正文，且全部短引在指定位置唯一命中，才计入下表。每条政策的所有来源均达到该条件才算完整。累计结果包含本轮 24 小时内的有效快照，不代表单次联网成功率。

| 核验阶段 | 可建立基线的资源 | 依据完整的政策 |
| --- | --- | --- |
| 首轮严格检查 | 78/94 | 91/113 |
| 重试后新增 4 个资源 | 82/94 | 95/113 |
| 合并本轮 24 小时内另 6 个已成功采集的资源 | 88/94 | 104/113 |

累计有 153/165 处短引可唯一定位，包括[瓦努阿图第 67 号命令所附政府公报](https://parliament.gov.vu/bills-laws/archive/3400/file#page=4)第 4 页。下表 6 个资源仍需人工核对，采集环境复核成功前保持未检查状态。原文基线只算一次成功检查，连续监测与到期复核另行判断。

| 资料 | 本次自动采集情况 | 人工核对位置 |
| --- | --- | --- |
| 美国国务院签证公告 3 份 | 返还 HTTP 403 | [10 月](https://travel.state.gov/content/travel/en/legal/visa-law0/visa-bulletin/2027/visa-bulletin-for-october-2026.html)、[11 月](https://travel.state.gov/content/travel/en/legal/visa-law0/visa-bulletin/2027/visa-bulletin-for-november-2026.html)、[12 月](https://travel.state.gov/content/travel/en/legal/visa-law0/visa-bulletin/2027/visa-bulletin-for-december-2026.html)表 A 的中国大陆出生栏及日期说明 |
| 巴拿马第 17 号行政令 | 已取得扫描版 PDF，仅能提取页眉，正文短引未命中 | [官方公报第 30613 号](https://www.gacetaoficial.gob.pa/storage/gacetas/2026/09/30613/105241.pdf#page=5)第 5、12、13、15 页，由官方文件索引逐页核对 |
| 泰国精英签证 | 整份 PDF 有解码缺失，拒绝用作基线 | [也拉府移民办公室手册](https://www.yalaimmigration.go.th/detail/doc_download/a_040324_142105.pdf#page=64)第 64 页的 SE 和 PE 两行 |
| 新加坡家族办公室 | 采集器取得维护页 | [金管局说明](https://www.mas.gov.sg/schemes-and-initiatives/fund-tax-incentive-scheme-for-family-offices)的 13O、13OA 指定投资要求 |

## 预览和采集

在仓库根目录离线查看。脚本不连接数据库或后台，不接受写入参数。`--key` 支持重复使用，仅筛选预览。来源清单供运维审阅，不自动启用。

```powershell
node scripts/import-policy-seeds.mjs
node scripts/import-policy-seeds.mjs --key hk-ttps-extension
node scripts/import-policy-seeds.mjs --sources
node --test scripts/test-policy-seeds.mjs
```

逐条核准后将允许访问的完整资源地址配置在 `AI_POLICY_SOURCE_URLS`，按空白分隔。需要采集时从 `backend/` 运行。临时文件必须是尚不存在的路径，存放在仓库之外，限制访问并在核对完毕后清理。不要把正文快照放入版本库。

```powershell
$snapshots = Join-Path $env:TEMP ("policy-" + [guid]::NewGuid() + ".jsonl")
go run ./cmd/policy-probe -retry -snapshots $snapshots
go run ./cmd/policy-rebuild -snapshots $snapshots
```

采集未全部成功时会返回非零状态。逐项复核失败和缺引情况，完整的成功记录可单独审阅。重建命令默认离线，仅核对清单、可选快照及确认摘要。可省略 `-snapshots`，此时所有来源均从未检查状态开始。提供快照时，要求来自清单资源、HTTP 200、24 小时内取得完整正文、内容摘要一致且覆盖该来源的所有短引。PDF 须匹配实际物理页。重复短引保留待确认状态。含模糊引文、无快照、抓取失败或缺引的来源均不作为已确认基线。

## 低频监测

离线采集和重建预览读取命令环境中的授权地址。实际执行重建时，清单中每个资源的授权状态须与后台一致，否则回滚并要求重新预览。自动检查须在「系统设置 → AI 政策监测」开启定时监测，且来源已启用、地址仍在授权范围。重建默认每 7 天检查一次，可按来源调整为 24 至 720 小时。首次自动检查按资源地址错峰，未检查的资源分散在首日，已有快照的资源分散在采集后第 24 至 168 小时。服务重启沿用数据库计划。自动任务全局每 5 分钟最多领取一个资源。403、404 等待下个周期，其他失败按 24、48、96 小时逐级延长，最长不超过该来源的检查周期。

重建不会改变监测和模型开关。已核基线原文未变且引文定位完整时，系统可直接记录核验。新材料与变化进入提取和独立核对，遇到冲突或连续失败才提示处理。[自动维护](../policy-knowledge.md)和每日自动模型请求上限在「AI 政策监测」中调整，点击「保存监测设置」生效。首次修改并保存监测配置前，沿用 `AI_POLICY_AUTO_REVIEW` 和 `AI_POLICY_MODEL_DAILY_LIMIT`。

## 显式执行一次替换

**本操作会永久删除目标库原有政策、版本、草稿、事件、监测来源、检查、链接、待补问题与复核记录。** 启动服务和执行迁移均不触发重建。仅在计划切换时执行，先停止政策编辑、采用及监测写入。日常维护在后台逐项审核发布。

1. 在 `backend/` 明确配置并核对 `DB_HOST`、`DB_PORT`、`DB_NAME`、`DB_USER`、`DB_PASSWORD`，注意项目会读取本目录或上级的 `.env`。先运行 `go run ./cmd/server migrate --check` 核实迁移。演练必须使用[独立测试库](../../database-testing.md)。
2. 逐项审核清单、来源出处与原文快照。在相同配置下先离线预览，审核人须为真实在用账号，角色有效且同时具备 `ai:policy`、`ai:policy-publish` 和 `ai:manage`。命令中的审核人同时记为编辑、发布人与来源负责人。
3. 将下例占位值替换为实际目标库名、审核人编号和预览给出的完整摘要。选择不带快照时，预览和执行都省略对应参数。清单、快照或监测授权变化后须重新审核摘要。

```powershell
go run ./cmd/policy-rebuild -apply -database "<目标库名>" -reviewer "<审核人ID>" -confirm "<确认摘要>" -snapshots $snapshots
```

重建在一个串行化事务中完成。失败时整体回滚。每条新记录使用新的自增 ID 并登记版本 1 和重建事件，政策内的 URL 按资源关联来源。未核准地址保持停用。曾使用旧政策的文章仅留下待复核标记，文章本身不变。重建完成后再次执行会被拒绝。切换后检查后台的政策列表、版本、来源覆盖、待复核文章，并核对监测配置和调度状态。

## 清单维护与测试

维护清单时核对每条短引、适用区间、证据和复核日期。更新 `current.json` 后，按 UTF-8 无 BOM、LF 换行计算 SHA-256，并更新[校验代码](../../../backend/internal/service/policy/evidence/manifest.go)中的 `policySeedSHA256`。目录可用 `node scripts/import-policy-seeds.mjs --catalog` 生成。仓库只维护一份有效清单。

[结构和审核流程测试](../../../backend/internal/service/policy_seeds_test.go)及[独立库重建测试](../../../backend/internal/service/policy_rebuild_mysql_test.go)覆盖编号、日期、权限、冲突、回滚、旧凭证失效、待复核和再执行保护。

另可在仓库根目录把 `POLICY_TEST_SNAPSHOTS` 设为已审核 JSONL 的绝对路径，再运行 `node scripts/test-mysql.mjs 8.4`。[整库验收](../../../backend/internal/service/policy_library_acceptance_test.go)在独立测试库事务中回放清单与快照，核对后台和写作标题检索、来源基线、首次检查时间分布及复核汇总，最后回滚。未设置该变量时跳过此项。

## 新增官方主机核验

[服务端来源校验](../../../backend/internal/service/policy/evidence/validation.go)只认可下列十个完整主机名，不扩大到下级域名。浸大、港大仅允许已核准的具体页面。展示来源和允许服务端联网是两项独立校验，机构身份核对链接不会自动加入抓取范围。

| 主机 | 机构与核验依据 |
| --- | --- |
| `www.moj.go.jp` | [日本政府机关目录](https://www.japan.go.jp/directory/index.html)列出法务省，[出入国在留管理厅](https://www.moj.go.jp/isa/)使用该站点。 |
| `oif.gov.hu` | [匈牙利驻外使馆居留指引](https://abuja.mfa.gov.hu/en/general-information-on-type-d-visa-and-residence-permit-applications)链接至国家外国人事务总局。 |
| `www.invest.gov.tr` | [土耳其电子政务目录](https://turkiye.gov.tr/cumhurbaskanligi-yatirim-ve-finans-ofisi)列明总统府投资与金融办公室。入籍事项另对照[人口与公民事务总局](https://www.nvi.gov.tr/sss-vatandaslik-hizmetleri/)。 |
| `residencymalta.gov.mt` | [马耳他内政部机构名录](https://homeaffairs.gov.mt/public-bodies/residency-malta-agency/)和[身份局答疑](https://identita.gov.mt/frequently-asked-questions/expatriates/non-eu-non-employment/general-queries/)交叉核对居留局。 |
| `icp.gov.ae` | [阿布扎比经济发展部黄金居留指引](https://www.added.gov.ae/en/live/long-term-residency/abu-dhabi-golden-visa/for-specialists/for-4th-industrial-revolution)指向阿联酋联邦身份、公民身份、海关及口岸安全管理局。 |
| `www.hasil.gov.my` | [马来西亚财政部机构名录](https://www.mof.gov.my/portal/en/profile/departments-agencies)列出内陆税收局。 |
| `imagrenada.gd` | [格林纳达驻华使馆更名公告](https://gndembassyprc.mofa.gov.gd/notices/grenada-cbi-unveils-its-new-name-and-brand/)说明原 CIU 更名为 IMA，公告所列网址转至[该机构站点](https://imagrenada.gd/)。 |
| `cip.gov.ag` | [安提瓜和巴布达政府财政部目录](https://ab.gov.ag/detail_template.php?page=government_info%2Fmin_finance)的投资入籍部门链接转到[该部门站点](https://cip.gov.ag/)。 |
| `parliament.gov.vu` | [瓦努阿图教育部资料第 54 页](https://moet.gov.vu/docs/conference-papers/Key%20Findings%20of%202013%20Annual%20Statistical%20Digest_2014.pdf#page=54)列明议会网站，另见[各国议会联盟](https://data.ipu.org/parliament/vu/VU-LC01/)。 |
| `cip.gov.st` | [圣多美和普林西比国家信息机构 INIC](https://inic.gov.st/)明确管理政府域及其子域，[项目主管机关介绍](https://cip.gov.st/about)列明 CIU 的政府职权。依据两者认定。未找到另一份单独列出该完整主机名的政府目录，发布前重点复核。 |
