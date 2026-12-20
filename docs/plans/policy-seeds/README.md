# 官网政策知识库初始化资料

[首批目录](catalog.md) · [香港补充资料](v14-hk.json) · [政策依据与审核](../seo-copy-assistant.md#政策依据与审核) · [后台接口约束](../../api-contracts.md#后台文案助手)

本目录提供 120 条政策草稿模板，含首批 109 条和香港补充资料 11 条。导入后须逐项核实来源、适用范围和复核日。未经确认的事项保留草稿，不能以模板数量推断可用政策数量。

官网内容只用于确定选题和发现风险。各项目都有对应资料，深度不同，例如阿联酋创业者黄金居留目前只覆盖保险要求。没有据此核准全部项目文案、申请资格、费用或审理时长。安装、迁移、启动和离线预览均不会向业务库写入这些资料。

## 先审哪些内容

| 官网位置 | 需要核对的表述 | 审阅时分开判断 |
| --- | --- | --- |
| [日本经营管理签证](catalog.md#group-12) | 仍以 500 万日元起步、上调待定作介绍 | [日本出入国在留管理厅](https://www.moj.go.jp/isa/applications/resources/10_00237.html)已公布 2025 年 10 月 16 日实施的修订。按新标准申请须同时核对资本金等 3,000 万日元、至少一名合资格常勤职员及其他要求。原有持有人更新另看过渡安排。 |
| [匈牙利投资移民](catalog.md#group-8) | 以 30 万欧元国债宣传快速永居 | [匈牙利外国人事务主管机关](https://oif.gov.hu/en/residence-permit-for-guest-investor)列出的现行选择为合资格基金份额或指定捐赠。区分旧项目、现行居留许可与永久居留。 |
| [新加坡家族办公室](catalog.md#group-7)和[自雇 PIC](catalog.md#group-6) | 用基金规模、设立企业推导身份 | 分别核对[金管局的基金税务优惠](https://www.mas.gov.sg/schemes-and-initiatives/fund-tax-incentive-scheme-for-family-offices)、[就业准证](catalog.md#group-13)和[移民与关卡局的永久居留申请](https://www.ica.gov.sg/information-and-e-services/citizenship-and-permanent-residence/permanent-residence-application)。 |
| [希腊购房](catalog.md#group-9) | 25 万欧元起的适用范围 | 区分地区、用途转换和受保护建筑修复，核查转换或修复时点，保留附加条件。 |
| [美国远程结婚](catalog.md#group-30) | 将签发地效力延伸为各地一律认可 | 分别核对[犹他县主持规则](https://clerk.utahcounty.gov/marriage-license/officiant-responsibilities)、使用地法律和[美国移民法上的配偶定义](https://uscode.house.gov/us/usc/t8/s1101/)。 |
| [香港进修](catalog.md#group-26)、[受养人与教育](catalog.md#group-36) | 混用受养资格、就业、就学和资助学额条件 | 核对保证人身份、受养人关系和入学学年。[入境处的逗留条件](https://www.immd.gov.hk/eng/services/visas/residence_as_dependant.html)与[联招的资格及证明文件](https://www.jupas.edu.hk/en/eligibility/eligibility-requirements/cati-5-requirements-and-supporting-documents/)分别判断。 |
| [美国 EB-5](catalog.md#group-1)和[香港新资本投资者入境计划](catalog.md#group-2) | 将一个日期或表格套用于所有人 | 明确申请路径和事件。美国区分递件表、最终裁定表及儿童年龄计算，香港核对净资产审查申请提交日期。历史新闻保留当时适用的口径。 |

## 数据及复核

每份 JSON 为后台创建请求数组。每个 `policy_key` 对应一个可单独审核的事项。`draft` 内含地区、项目、事项、身份、事件、有效区间、结论、适用条件、例外、正反例及可定位的官方证据。审阅清单用于阅读，脚本只读本目录下的 JSON。调整资料时同步更新清单。

| 数据文件 | 条数 | 选题 |
| --- | ---: | --- |
| [hk-talent.json](hk-talent.json) | 28 | 香港专才、高才通、优才 |
| [hk-family-investment.json](hk-family-investment.json) | 18 | 香港进修、受养人、教育、新资本投资者入境计划及公司开户 |
| [us.json](us.json) | 18 | EB-5 投资、排期、儿童年龄保护、EB-1A、EB-1C、NIW、L-1、O-1 |
| [categories.json](categories.json) | 19 | 巴拿马、希腊、多米尼克、圣基茨和尼维斯、圣卢西亚、西班牙、泰国 |
| [islands.json](islands.json) | 5 | 格林纳达、安提瓜和巴布达、瓦努阿图、圣多美和普林西比 |
| [international.json](international.json) | 11 | 葡萄牙、英国、新加坡及美国远程结婚 |
| [investment-residency.json](investment-residency.json) | 10 | 日本、匈牙利、土耳其、马耳他、阿联酋、马来西亚 |
| [v14-hk.json](v14-hk.json) | 11 | 受养人、通常居住、父母投靠赴港定居、专才转职、人才续签和两所高校的课程资料 |

1. 打开原文定位到对应条款、表格或问答，复核短引和译义。部分美国移民局、美国国务院手册、日本和葡萄牙页面本次通过官方站点的检索索引核对，发布前应打开原文复查。无法看到条文、存在来源冲突或缺少适用条件时保留草稿。
2. 来源未注明发布日期时留空。`effective_on` 仅记录官方明示的生效日，适用起日不得早于该日。只有当前规则、无法确认起始日期时，以核验日作为保守的适用起点，不据此推断法律生效日。有效区间含起日、不含止日。早期排期和过渡规则仅供对应事件日期使用。
3. **2026 年 12 月 29 日前**先复核 `us-eb5-capital-2022`、`us-eb5-capital-indexation`、`us-eb5-bulletin-2026-12`、`sg-ep-salary-2027`。第二条记录法定调整机制，预留复核时间，不预估 2027 年金额。每月排期使用对应月份的新资料。
4. **2027 年 1 月 4 日前**复核港大两年制建筑学硕士招生说明。其余 115 条在 **2027 年 1 月 19 日前**复核。到复核日即停止匹配，遇到官方提前修订须及时撤回或更新。核验后重新保存、审核及发布，不能只把复核日后移。新旧规则需同时回溯时按事件划分互不重叠的区间。

## 新增官方主机核验

首批在[服务端来源校验](../../../backend/internal/service/policy_validation.go)中新增下列 10 个完整主机名。只接受 HTTPS，不连带放行子域名。浸大和港大只允许[补充资料](v14-hk.json)中的两个精确页面。表内其他链接用于确认机构身份，未因此增加信任范围。认可来源仍须逐条核对政策原文、权限范围和日期。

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

## 预览与导入

在项目根目录执行。默认仅读文件，未指定 `--apply` 不访问后台。

```powershell
node scripts/import-policy-seeds.mjs
node scripts/import-policy-seeds.mjs --key hk-asmtp-job --key hk-ttps-extension
node --test scripts/test-policy-seeds.mjs
```

如只预览香港补充资料，按模板编号筛选。

```powershell
$batch = Get-Content -LiteralPath docs/plans/policy-seeds/v14-hk.json -Encoding UTF8 -Raw | ConvertFrom-Json
$arguments = foreach ($row in $batch) { '--key'; $row.policy_key }
node scripts/import-policy-seeds.mjs @arguments
```

写入前确认目标后台已部署相应校验。使用具备 `ai:policy` 权限的后台用户，在当前进程安全提供短期登录凭据 `POLICY_ADMIN_TOKEN`，不要使用 Sub2API 的 Token 或将凭据写进仓库、命令和日志。下例域名仅作占位，地址只含协议、主机和可选端口。HTTP 会明文传输凭据和资料。

```powershell
node scripts/import-policy-seeds.mjs --origin https://admin.example.com --key hk-asmtp-job --apply
```

- 去掉 `--key` 会选中全部条目。任一选中条目已到复核日或核验日在未来时，整批拒绝写入。可单独选择已核验的编号。
- [导入脚本](../../../scripts/import-policy-seeds.mjs)逐条查重，仅创建新草稿。已有相同编号的任意状态均跳过，包括已撤回的条目。既有资料需在后台按版本更新。
- 遇错停止，先前成功创建的草稿仍保留。检查失败编号和后台状态，确认后可重跑。导入不自动送审、发布、改写官网或调用模型。
- 后台按「系统设置 → AI 政策知识库」逐条审阅，核对后送审。发布人还须具备 `ai:policy-publish` 权限。编辑时选对事项和事件日期，证据不足时保留原文并交由人工判断。

## 回归检查

[服务层测试](../../../backend/internal/service/policy_seeds_test.go)先校验草稿结构、编号、证据、日期和同一适用范围的冲突，再在[独立测试库](../../database-testing.md)内演练创建、重复提交、送审、发布和匹配，最后回滚。禁止用业务库运行集成测试。

匹配测试使用指定的事项和事件日期。通过测试只能说明检索和匹配符合预期，不能保证文章中的事实已经全部核实。
