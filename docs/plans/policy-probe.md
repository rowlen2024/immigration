# 政策原文采集实测

本机受限网络实测，时间均按 UTC+8。原清单、补充地址和现行清单分别核算。每个资源只发公开 HTTPS GET，同一份文件合并页码。对所有 DNS 结果逐个核验，直连已核准的公网 IP，校验证书和主机名，不带登录态，不走系统代理，不自动跳转，也不执行网页脚本。没有连接业务库、调用模型或部署服务。

## 原始 103 个引用地址

2026-12-20 23:41 起在 Windows、Go 1.27.5 上先独立试用 Colly v2.2.0 和 goquery v1.11.0，PDF 用本机隔离 Alpine 3.21 容器的 Poppler 24.02.0-r2。冻结旧清单后请求 45 个主机的 99 个不同资源。首轮 99 次请求，有 5 个资源因连接失败、超时或 HTTP 500 重试，两个慢文件另测较长超时，共 106 次。独立试验的超时为 30 秒，两个慢文件最后一次为 120 秒。拒绝访问的响应未做规避性重试。

- 首次响应头返回 HTTP 200 的有 88/99，最终一次有 87/99。按引用地址分别为 92/103 和 91/103。部分文件在收到响应头后仍未下载完。
- 完成下载和正文提取的有 **84/99 个资源、85/103 个地址**。其中网页 78 个，PDF 6 份共 93 页。31 份材料超过原来的 12000 字限制，最长 361741 字。
- 初版提取定位命中 147/174 处。将主栏外的公告和可展开的问答纳入后，用正式解析器在同批响应上复跑，命中 **148/174** 处。两处可读但未命中的希腊 PDF 引文分别写为第 2、3 页，按物理页码应为第 3、4 页。
- 签证申请和延期等不同章节可能复述同一条件。保留各章节，重复命中不视为唯一依据。按引用值折叠连续空白，保留大小写、字符和数值差异，带页码时只在指定物理页计数。唯一匹配只表示该范围内出现一次。正式核验还会检查全文重复、上下文和批准状态。

| 原始范围 | 地址 | 引用 | 原文可读的引用 | 命中 | 唯一命中 | 全部原文可读的政策 | 全部命中的政策 | 每处均唯一的政策 |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| 120 条模板 | 103 | 174 | 150 | 148 | 108 | 102 | 100 | 66 |
| 112 条历史发布记录 | 98 | 164 | 146 | 144 | 104 | 100 | 98 | 64 |

历史发布范围依据本地已有的核准结果，在 120 条中剔除 8 条并应用 6 条审核修订。此处仅对照短引和来源，不能据此判断政策现行有效或文章事实正确。

### 15 个原始资源失败

| 主机 | 资源数 | 诊断与处理 |
| --- | ---: | --- |
| ciu.gov.kn | 2 | 两次均 HTTP 500 |
| fam.state.gov | 1 | 两次均未能建立连接 |
| parliament.gov.vu | 1 | 收到 200，三次均未在时限内读完 |
| tak.immigration.go.th | 1 | HTTP 404 |
| travel.state.gov | 4 | HTTP 403，保留待复核 |
| uthaithani.immigration.go.th | 1 | 两次 200 后超时，延长时限的请求仍有网络错误 |
| www.gacetaoficial.gob.pa | 1 | 4 个页码共用的 PDF 实际返回 HTTP 200 HTML 错误页 |
| www.mas.gov.sg | 1 | HTTP 200 维护页 |
| www.uscis.gov | 3 | HTTP 301。核对新路径后另行批准并验证，旧地址仍计失败 |

<details>
<summary>逐地址诊断，含 103 个引用地址及重试顺序</summary>

定位值是完整引用地址 UTF-8 字节的 SHA-256 前 12 位，保留页码差异。正文长度按 Unicode 字符计，含表格和页码标记。箭头表示同一资源的连续尝试，依据定位仅列计数，不保存旧政策清单、原文、表单或响应头。

| 主机和引用页 | 定位值 | 尝试结果 | 正文字数或失败 | 命中/引用 | 唯一 |
| --- | --- | --- | ---: | ---: | ---: |
| aima.gov.pt | `84fbe792d4b6` | 200 | 27909 | 1/1 | 0 |
| calendar.ar.hkbu.edu.hk | `64032cce0783` | 200 | 3198 | 2/2 | 2 |
| cip.gov.ag | `b493f26235ed` | 200 | 3415 | 1/1 | 1 |
| cip.gov.st | `bf5001c08ede` | 200 | 4324 | 1/1 | 1 |
| cip.gov.st | `a6d833b5fc91` | 200 | 8096 | 1/1 | 1 |
| ciu.gov.kn | `bc28ecbf4067` | 500 → 500 | 失败 | 0/2 | 0 |
| ciu.gov.kn | `151f96ccb77d` | 500 → 500 | 失败 | 0/1 | 0 |
| clerk.utahcounty.gov | `6d1d137aa72f` | 200 | 7571 | 1/1 | 1 |
| en.mitos.gov.gr | `64fabee67305` | 200 | 19103 | 2/2 | 2 |
| en.mitos.gov.gr | `7b43180f2fe7` | 200 | 23039 | 2/2 | 2 |
| fam.state.gov | `d2bd4f781769` | 连接失败 → 连接失败 | 失败 | 0/3 | 0 |
| icp.gov.ae | `3149eef011c7` | 200 | 14561 | 1/1 | 0 |
| imagrenada.gd | `2dbeac2024fc` | 200 | 9533 | 1/1 | 1 |
| imagrenada.gd | `5c0ee9b73952` | 200 | 1633 | 1/1 | 1 |
| internationalschools.edb.gov.hk | `bf3afda8acf3` | 200 | 424 | 1/1 | 1 |
| internationalschools.edb.gov.hk | `31bde2d0c3fd` | 200 | 447 | 1/1 | 1 |
| mici.gob.pa | `2968f683bb6c` | 200 | 2596 | 1/1 | 1 |
| mici.gob.pa | `77a811615e22` | 200 | 4747 | 1/1 | 1 |
| migration.gov.gr p.2 | `3d1d69926ff8` | 200 | 17359 | 2/3 | 1 |
| migration.gov.gr p.3 | `73f3ba394cbe` | 200 | 17359 | 0/1 | 0 |
| oif.gov.hu | `2dcc45de108a` | 200 | 15080 | 2/2 | 2 |
| parliament.gov.vu | `007387c7c1ca` | 200 超时 → 200 超时 → 200 超时 | 失败 | 0/1 | 0 |
| pmd.govt.lc | `c430d616dc6b` | 200 | 124279 | 2/2 | 2 |
| pressroomopm.gov.dm | `f45f1ca03313` | 200 | 27331 | 1/1 | 1 |
| residencymalta.gov.mt | `3a63e694c669` | 200 | 5255 | 2/2 | 2 |
| stegasi.gov.gr | `af14645192bd` | 200 | 1798 | 1/1 | 1 |
| stegasi.gov.gr | `312bf7516f25` | 200 | 2121 | 1/1 | 1 |
| tak.immigration.go.th p.8 | `68b020d3db07` | 404 | 失败 | 0/1 | 0 |
| travel.state.gov | `a783aceef7e2` | 403 | 失败 | 0/2 | 0 |
| travel.state.gov | `af7f84def03d` | 403 | 失败 | 0/2 | 0 |
| travel.state.gov | `c15957b76d00` | 403 | 失败 | 0/2 | 0 |
| travel.state.gov | `68a929da0d6f` | 403 | 失败 | 0/1 | 0 |
| uscode.house.gov | `862609eaff6a` | 200 | 361741 | 1/1 | 1 |
| uscode.house.gov | `455c6ada6336` | 200 | 160815 | 4/4 | 3 |
| uthaithani.immigration.go.th p.38 | `d656b9ea0190` | 200 超时 → 200 超时 → 网络错误 | 失败 | 0/1 | 0 |
| www.acra.gov.sg | `6bd8021b6363` | 200 | 3904 | 1/1 | 1 |
| www.arch.hku.hk | `e3c1e204f7e8` | 200 | 24032 | 1/1 | 1 |
| www.cbiu.gov.dm | `32a41fae806f` | 200 | 4948 | 1/1 | 1 |
| www.cbiu.gov.dm | `08943e7d7fbe` | 200 | 9047 | 1/1 | 1 |
| www.edb.gov.hk | `8f2902ec3697` | 200 | 2864 | 2/2 | 2 |
| www.gacetaoficial.gob.pa p.12 | `10e1f7027bb4` | 200 | 假 PDF | 0/1 | 0 |
| www.gacetaoficial.gob.pa p.13 | `648605663b70` | 200 | 假 PDF | 0/1 | 0 |
| www.gacetaoficial.gob.pa p.15 | `4be98f7fbbd0` | 200 | 假 PDF | 0/1 | 0 |
| www.gacetaoficial.gob.pa p.5 | `8bdcb8305faa` | 200 | 假 PDF | 0/1 | 0 |
| www.gov.uk | `b1c94eff562c` | 200 | 2196 | 1/1 | 1 |
| www.gov.uk | `974671ac28c7` | 200 | 4433 | 1/1 | 1 |
| www.hasil.gov.my | `88b88cd619c5` | 200 | 23703 | 1/1 | 0 |
| www.hasil.gov.my | `2c9098920440` | 200 | 2095 | 1/1 | 1 |
| www.hkma.gov.hk | `7bb521b16cff` | 200 | 3329 | 1/1 | 0 |
| www.hkma.gov.hk | `5464d3fc8074` | 200 | 830 | 1/1 | 1 |
| www.hmo.gov.cn | `d9141f648e26` | 200 | 616 | 1/1 | 1 |
| www.ica.gov.sg | `bdb129b2692f` | 200 | 7746 | 2/2 | 2 |
| www.immd.gov.hk | `575c005116b8` | 200 | 32975 | 2/2 | 0 |
| www.immd.gov.hk | `dcd75279ca3f` | 200 | 173599 | 5/5 | 1 |
| www.immd.gov.hk | `06b8c0095640` | 200 | 46024 | 2/2 | 0 |
| www.immd.gov.hk | `b85e5b8be78b` | 200 | 6358 | 2/2 | 2 |
| www.immd.gov.hk | `4268b3d361b1` | 200 | 6390 | 3/3 | 3 |
| www.immd.gov.hk | `a7c5d07620d8` | 200 | 5715 | 4/4 | 4 |
| www.immd.gov.hk | `238bc2532c0c` | 200 | 9803 | 1/1 | 0 |
| www.immd.gov.hk | `d01e7ce1ff0a` | 200 | 1199 | 1/1 | 1 |
| www.immd.gov.hk | `db1b1339e13e` | 200 | 9276 | 4/4 | 3 |
| www.immd.gov.hk | `7bd63d606a12` | 200 | 1824 | 1/1 | 1 |
| www.immd.gov.hk | `cd866ef236fa` | 200 | 1132 | 1/1 | 1 |
| www.immd.gov.hk | `c2bdc53e07f9` | 200 | 15377 | 1/1 | 1 |
| www.immd.gov.hk | `0a2dc6b42be5` | 200 | 9127 | 5/5 | 1 |
| www.immd.gov.hk | `2350db2b2501` | 200 | 47633 | 5/5 | 1 |
| www.immd.gov.hk | `fed15d369149` | 200 | 12488 | 4/4 | 2 |
| www.immd.gov.hk | `6ac174c0f411` | 200 | 8869 | 3/3 | 1 |
| www.immd.gov.hk | `9f5f6a368401` | 200 | 9131 | 3/3 | 0 |
| www.immd.gov.hk | `052e7f0a4618` | 200 | 12487 | 2/2 | 1 |
| www.immd.gov.hk | `f8dcf7df9516` | 200 | 12203 | 3/3 | 2 |
| www.inclusion.gob.es | `fd38d5b3fa6b` | 200 | 7614 | 2/2 | 2 |
| www.info.gov.hk | `f9623c4f0527` | 200 | 1613 | 2/2 | 2 |
| www.info.gov.hk | `a5fbcdb86ec0` | 200 | 1797 | 1/1 | 1 |
| www.info.gov.hk | `2c9109f789b0` | 200 | 7074 | 2/2 | 2 |
| www.info.gov.hk | `887ca4987069` | 200 | 1195 | 1/1 | 1 |
| www.info.gov.hk | `39ceb1cbe0ee` | 200 | 10407 | 3/3 | 3 |
| www.invest.gov.tr | `fd02da38805c` | 200 | 14989 | 2/2 | 2 |
| www.jupas.edu.hk | `dfdc20426446` | 200 | 10778 | 2/2 | 2 |
| www.mas.gov.sg | `1f6c2ccff909` | 200 | 维护页 | 0/1 | 0 |
| www.moj.go.jp | `07dbab3e8b9b` | 200 | 12669 | 2/2 | 2 |
| www.mom.gov.sg | `c376173a38d4` | 200 | 20837 | 2/2 | 2 |
| www.mom.gov.sg | `eff61d1a5dae` | 200 | 3410 | 1/1 | 1 |
| www.mpfa.org.hk | `65db01e821c7` | 200 | 4118 | 1/1 | 1 |
| www.newcies.gov.hk | `9ec142c454b4` | 200 | 686 | 1/1 | 1 |
| www.newcies.gov.hk | `2c2c82b10dcb` | 200 | 2655 | 2/2 | 1 |
| www.newcies.gov.hk | `f31fd83d357c` | 200 | 1567 | 2/2 | 2 |
| www.newcies.gov.hk | `9f1f69b71359` | 200 | 16940 | 2/2 | 2 |
| www.skncgtoronto.gov.kn | `4471fbaaa998` | 200 | 3787 | 1/1 | 1 |
| www.uscis.gov | `e1206e7cc00d` | 200 | 14070 | 3/3 | 3 |
| www.uscis.gov | `52045ff30afb` | 200 | 2741 | 3/3 | 3 |
| www.uscis.gov | `371e28c46b8a` | 200 | 15119 | 1/1 | 1 |
| www.uscis.gov | `179ce1081c24` | 200 | 64399 | 1/1 | 0 |
| www.uscis.gov | `2e05c3521186` | 200 | 33968 | 1/1 | 0 |
| www.uscis.gov | `bff860fba5d9` | 200 | 90625 | 1/1 | 0 |
| www.uscis.gov | `0423315193c9` | 200 | 120687 | 1/1 | 1 |
| www.uscis.gov | `7b14da17e598` | 200 | 101185 | 3/3 | 1 |
| www.uscis.gov p.2 | `9c36e06d8aee` | 200 | 8275 | 1/1 | 1 |
| www.uscis.gov | `c37f75bf884b` | 200 | 9676 | 1/1 | 1 |
| www.uscis.gov | `94c42b6fe3cd` | 200 | 6714 | 2/2 | 1 |
| www.uscis.gov | `81b5f132518b` | 301 | 失败 | 0/1 | 0 |
| www.uscis.gov | `d2cc3681e254` | 301 | 失败 | 0/1 | 0 |
| www.uscis.gov | `d52bd3b7cee9` | 301 | 失败 | 0/1 | 0 |

</details>

## 补充验证

2026-12-20 23:44 至 23:52，另外核准 13 个不同的候选资源，取得 7 份正文，单次时限为 95 秒。包括 3 个 USCIS 新地址、2 份香港入境处 PDF 和 2 篇圣基茨政府公告。泰国 Yala 的 PDF 虽能读出 249 页，但包含不可还原的字符，保守判失败。未把旧地址的失败改记为成功。

| 主机 | 定位值 | HTTP | 正文字数或失败 |
| --- | --- | ---: | ---: |
| www.gacetaoficial.gob.pa | `3755488de542` | 200 | 假 PDF |
| www.yalaimmigration.go.th | `216d194458c9` | 200 | 有缺字 |
| www.krabiimmigration.go.th | `ec9e69d62689` | 403 | 失败 |
| maehongson.immigration.go.th | `cb2e4db6962b` | 200 | 失败 |
| tak.immigration.go.th | `a82ed48f61e1` | 404 | 失败 |
| sknis.gov.kn | `c64ff362a12a` | 200 | 5153 |
| www.sknis.gov.kn | `90e8f2cb555f` | 200 | 5774 |
| www.uscis.gov | `7985e63665fe` | 200 | 10193 |
| www.uscis.gov | `215e93cd2cc7` | 200 | 10675 |
| www.uscis.gov | `ce3e2032d0ec` | 200 | 14350 |
| www.immd.gov.hk | `32843101458d` | 200 | 15970 |
| www.immd.gov.hk | `91f15ebcb099` | 404 | 失败 |
| www.immd.gov.hk | `cf140530d312` | 200 | 22780 |

## 现行清单的独立全量核验

以 `current.json` 的 `ad203b5481aa4ae2ddba1eabf6bc445b52c3455c14a54dbb6a4d4b16ec609b24` 版本为准，摘要算法为 SHA-256。清单有 113 条政策、165 处引用、103 个完整地址，按文件合并为 94 个资源。用 `--sources` 输出的 94 个地址仅在本次命令进程中授权。正式命令 `cmd/policy-probe` 以 `-tags nodynamic` 在本机编译并运行于 Alpine 3.21 和 Poppler 24.02.0-r2 的临时容器，单线程逐个请求。

| 阶段 | 通过的资源 | 通过的地址 | 唯一定位的引用 | 全部来源均确认的政策 |
| --- | ---: | ---: | ---: | ---: |
| 正式首轮，2026-12-20 23:58 至次日 00:01 | 78/94 | 82/103 | 139/165 | 91/113 |
| 失败项单次复核后，2026-12-21 00:03 至 00:04 | 82/94 | 86/103 | 143/165 | 95/113 |
| 合并同次验收尚有效的成功快照 | **88/94（93.6%）** | **94/103** | **153/165** | **104/113（92.0%）** |

首轮 HTTP 200 共 81 个资源，解析产生了 79 个快照。逐页检查发现巴拿马公报的 15 页只有重复页眉和页码能复制，4 处引用均未命中，因此只计 78 个通过。已补充检测，当多数页仅为重复的短页眉或没有正文时判为不可提取。复核时该文件已正确报错。保留首轮试验结果，未重写原始统计。

四个 HTTP 403 地址未重试。其余 12 个未通过资源分别低频复核 1 次，4 个恢复。其余快照按相同地址、相同解析器择取，优先本轮通过的结果。6 个资源只在稍早的独立请求中成功，已对原始响应再次应用最终正文解析规则，摘要一致才纳入。合并统计不代表最后一次网络访问成功率。

| 主机 | 首轮未通过的资源数 | 首轮情况 | 后续结果 |
| --- | ---: | --- | --- |
| aima.gov.pt | 1 | 连接失败 | 复核连接失败，使用早前快照 |
| imagrenada.gd | 1 | HTTP 202 | 复核通过 |
| migration.gov.gr、pmd.govt.lc | 2 | 超时 | 复核超时，使用早前快照 |
| travel.state.gov | 3 | HTTP 403 | 未重试，缺 3 份月报 |
| www.cbiu.gov.dm | 2 | 超时 | 复核通过 |
| www.gacetaoficial.gob.pa | 1 | 仅有扫描件页眉 | 复核判不可提取，涉及 4 条政策 |
| www.gov.uk | 1 | 连接失败 | 复核通过 |
| www.hasil.gov.my | 2 | 超时 | 复核超时，使用早前快照 |
| www.inclusion.gob.es | 1 | HTTP 403 | 未重试，使用早前快照 |
| www.mas.gov.sg | 1 | 维护页 | 复核仍为维护页，涉及 1 条政策 |
| www.yalaimmigration.go.th | 1 | PDF 缺字 | 复核仍有字符损坏，涉及 1 条政策 |

使用 `policy-rebuild -snapshots` 仅做离线预览，另在本机临时测试中逐个检查内部确认标记。88 份快照均在 24 小时内且全文和目标页短引均唯一，104 条政策的全部来源均已确认。其余 6 个资源涉及 9 条政策，未计入完整覆盖。该结果衡量本次材料核对情况，长期目标仍需持续观察。

<details>
<summary>现行清单逐地址结果，含 103 个引用地址</summary>

短引列按首轮结果计数，最终依据列注明实际采用的快照。连接失败、维护页、超时、响应格式和解析失败均按失败处理。

| 主机和引用页 | 定位值 | 首轮 | 首轮字数 | 首轮命中/引用 | 单次复核 | 最终依据 |
| --- | --- | --- | ---: | ---: | --- | --- |
| aima.gov.pt | `84fbe792d4b6` | 连接错误 | 0 | 0/1 | 连接错误 | 早前快照通过 |
| calendar.ar.hkbu.edu.hk | `64032cce0783` | 200 | 3198 | 2/2 | — | 首轮通过 |
| cip.gov.ag | `b493f26235ed` | 200 | 3415 | 1/1 | — | 首轮通过 |
| cip.gov.st | `bf5001c08ede` | 200 | 4324 | 1/1 | — | 首轮通过 |
| cip.gov.st | `a6d833b5fc91` | 200 | 8096 | 1/1 | — | 首轮通过 |
| clerk.utahcounty.gov | `6d1d137aa72f` | 200 | 7571 | 1/1 | — | 首轮通过 |
| en.mitos.gov.gr | `64fabee67305` | 200 | 19103 | 2/2 | — | 首轮通过 |
| en.mitos.gov.gr | `7b43180f2fe7` | 200 | 23039 | 2/2 | — | 首轮通过 |
| imagrenada.gd | `2dbeac2024fc` | 202 | 0 | 0/1 | 200 | 复核通过 |
| imagrenada.gd p.1 | `956408b3f653` | 200 | 1633 | 1/1 | — | 首轮通过 |
| internationalschools.edb.gov.hk | `bf3afda8acf3` | 200 | 424 | 1/1 | — | 首轮通过 |
| internationalschools.edb.gov.hk | `31bde2d0c3fd` | 200 | 447 | 1/1 | — | 首轮通过 |
| mici.gob.pa | `2968f683bb6c` | 200 | 2596 | 1/1 | — | 首轮通过 |
| mici.gob.pa | `77a811615e22` | 200 | 4747 | 1/1 | — | 首轮通过 |
| migration.gov.gr p.2 | `3d1d69926ff8` | 超时 | 0 | 0/2 | 超时 | 早前快照通过 |
| migration.gov.gr p.3 | `73f3ba394cbe` | 超时 | 0 | 0/1 | 超时 | 早前快照通过 |
| migration.gov.gr p.4 | `20ddaa00afeb` | 超时 | 0 | 0/1 | 超时 | 早前快照通过 |
| oif.gov.hu | `2dcc45de108a` | 200 | 15080 | 2/2 | — | 首轮通过 |
| parliament.gov.vu | `007387c7c1ca` | 200 | 12181 | 1/1 | — | 首轮通过 |
| pmd.govt.lc p.11 | `eed1300300d8` | 超时 | 0 | 0/1 | 超时 | 早前快照通过 |
| pressroomopm.gov.dm | `f45f1ca03313` | 200 | 27331 | 1/1 | — | 首轮通过 |
| residencymalta.gov.mt | `3a63e694c669` | 200 | 5255 | 2/2 | — | 首轮通过 |
| sknis.gov.kn | `c64ff362a12a` | 200 | 5153 | 1/1 | — | 首轮通过 |
| stegasi.gov.gr | `af14645192bd` | 200 | 1798 | 1/1 | — | 首轮通过 |
| stegasi.gov.gr | `312bf7516f25` | 200 | 2121 | 1/1 | — | 首轮通过 |
| travel.state.gov | `a783aceef7e2` | 403 | 0 | 0/2 | — | 无可用快照 |
| travel.state.gov | `af7f84def03d` | 403 | 0 | 0/2 | — | 无可用快照 |
| travel.state.gov | `c15957b76d00` | 403 | 0 | 0/2 | — | 无可用快照 |
| uscode.house.gov | `862609eaff6a` | 200 | 361741 | 1/1 | — | 首轮通过 |
| uscode.house.gov | `455c6ada6336` | 200 | 160815 | 3/3 | — | 首轮通过 |
| www.acra.gov.sg | `6bd8021b6363` | 200 | 3904 | 1/1 | — | 首轮通过 |
| www.arch.hku.hk | `e3c1e204f7e8` | 200 | 24032 | 1/1 | — | 首轮通过 |
| www.cbiu.gov.dm | `32a41fae806f` | 超时 | 0 | 0/1 | 200 | 复核通过 |
| www.cbiu.gov.dm | `08943e7d7fbe` | 超时 | 0 | 0/1 | 200 | 复核通过 |
| www.edb.gov.hk | `8f2902ec3697` | 200 | 2864 | 2/2 | — | 首轮通过 |
| www.gacetaoficial.gob.pa p.12 | `10e1f7027bb4` | 200 | 1229 | 0/1 | 200 仅页眉 | 无可用快照 |
| www.gacetaoficial.gob.pa p.13 | `648605663b70` | 200 | 1229 | 0/1 | 200 仅页眉 | 无可用快照 |
| www.gacetaoficial.gob.pa p.15 | `4be98f7fbbd0` | 200 | 1229 | 0/1 | 200 仅页眉 | 无可用快照 |
| www.gacetaoficial.gob.pa p.5 | `8bdcb8305faa` | 200 | 1229 | 0/1 | 200 仅页眉 | 无可用快照 |
| www.gov.uk | `b1c94eff562c` | 连接错误 | 0 | 0/1 | 200 | 复核通过 |
| www.gov.uk | `974671ac28c7` | 200 | 4433 | 1/1 | — | 首轮通过 |
| www.hasil.gov.my | `88b88cd619c5` | 超时 | 0 | 0/1 | 超时 | 早前快照通过 |
| www.hasil.gov.my | `2c9098920440` | 超时 | 0 | 0/1 | 超时 | 早前快照通过 |
| www.hkma.gov.hk | `7bb521b16cff` | 200 | 3329 | 1/1 | — | 首轮通过 |
| www.hkma.gov.hk | `5464d3fc8074` | 200 | 830 | 1/1 | — | 首轮通过 |
| www.hmo.gov.cn | `d9141f648e26` | 200 | 616 | 1/1 | — | 首轮通过 |
| www.ica.gov.sg | `bdb129b2692f` | 200 | 7746 | 2/2 | — | 首轮通过 |
| www.immd.gov.hk | `dcd75279ca3f` | 200 | 173599 | 5/5 | — | 首轮通过 |
| www.immd.gov.hk | `4268b3d361b1` | 200 | 6390 | 3/3 | — | 首轮通过 |
| www.immd.gov.hk | `a7c5d07620d8` | 200 | 5715 | 4/4 | — | 首轮通过 |
| www.immd.gov.hk | `b85e5b8be78b` | 200 | 6358 | 2/2 | — | 首轮通过 |
| www.immd.gov.hk | `238bc2532c0c` | 200 | 9803 | 1/1 | — | 首轮通过 |
| www.immd.gov.hk | `d01e7ce1ff0a` | 200 | 1199 | 1/1 | — | 首轮通过 |
| www.immd.gov.hk | `db1b1339e13e` | 200 | 9276 | 3/3 | — | 首轮通过 |
| www.immd.gov.hk | `fed15d369149` | 200 | 12488 | 2/2 | — | 首轮通过 |
| www.immd.gov.hk | `7bd63d606a12` | 200 | 1824 | 1/1 | — | 首轮通过 |
| www.immd.gov.hk | `cd866ef236fa` | 200 | 1132 | 1/1 | — | 首轮通过 |
| www.immd.gov.hk | `c2bdc53e07f9` | 200 | 15377 | 1/1 | — | 首轮通过 |
| www.immd.gov.hk | `0a2dc6b42be5` | 200 | 9127 | 2/2 | — | 首轮通过 |
| www.immd.gov.hk | `2350db2b2501` | 200 | 47633 | 6/6 | — | 首轮通过 |
| www.immd.gov.hk | `6ac174c0f411` | 200 | 8869 | 1/1 | — | 首轮通过 |
| www.immd.gov.hk | `052e7f0a4618` | 200 | 12487 | 1/1 | — | 首轮通过 |
| www.immd.gov.hk | `9f5f6a368401` | 200 | 9131 | 2/2 | — | 首轮通过 |
| www.immd.gov.hk p.4 | `b1963b74c41b` | 200 | 12203 | 2/2 | — | 首轮通过 |
| www.immd.gov.hk p.6 | `4d95301fc514` | 200 | 12203 | 3/3 | — | 首轮通过 |
| www.immd.gov.hk p.7 | `6280a4f2816f` | 200 | 12203 | 3/3 | — | 首轮通过 |
| www.immd.gov.hk p.6 | `1455d1c584a6` | 200 | 15970 | 3/3 | — | 首轮通过 |
| www.immd.gov.hk p.7 | `5778ad725ef6` | 200 | 15970 | 2/2 | — | 首轮通过 |
| www.immd.gov.hk p.13 | `402a7a97dd92` | 200 | 22780 | 1/1 | — | 首轮通过 |
| www.immd.gov.hk p.14 | `6d17d11ae918` | 200 | 22780 | 2/2 | — | 首轮通过 |
| www.inclusion.gob.es | `fd38d5b3fa6b` | 403 | 0 | 0/2 | — | 早前快照通过 |
| www.info.gov.hk | `f9623c4f0527` | 200 | 1613 | 2/2 | — | 首轮通过 |
| www.info.gov.hk | `a5fbcdb86ec0` | 200 | 1797 | 1/1 | — | 首轮通过 |
| www.info.gov.hk | `2c9109f789b0` | 200 | 7074 | 2/2 | — | 首轮通过 |
| www.info.gov.hk | `887ca4987069` | 200 | 1195 | 1/1 | — | 首轮通过 |
| www.info.gov.hk | `39ceb1cbe0ee` | 200 | 10407 | 3/3 | — | 首轮通过 |
| www.invest.gov.tr | `fd02da38805c` | 200 | 14989 | 2/2 | — | 首轮通过 |
| www.jupas.edu.hk | `dfdc20426446` | 200 | 10778 | 2/2 | — | 首轮通过 |
| www.mas.gov.sg | `1f6c2ccff909` | 200 维护页 | 0 | 0/1 | 200 维护页 | 无可用快照 |
| www.moj.go.jp | `07dbab3e8b9b` | 200 | 12669 | 2/2 | — | 首轮通过 |
| www.mom.gov.sg | `c376173a38d4` | 200 | 20837 | 2/2 | — | 首轮通过 |
| www.mom.gov.sg | `eff61d1a5dae` | 200 | 3410 | 1/1 | — | 首轮通过 |
| www.mpfa.org.hk p.2 | `96e79d6e1375` | 200 | 4118 | 1/1 | — | 首轮通过 |
| www.newcies.gov.hk | `9ec142c454b4` | 200 | 686 | 1/1 | — | 首轮通过 |
| www.newcies.gov.hk | `2c2c82b10dcb` | 200 | 2655 | 2/2 | — | 首轮通过 |
| www.newcies.gov.hk | `f31fd83d357c` | 200 | 1567 | 2/2 | — | 首轮通过 |
| www.newcies.gov.hk | `9f1f69b71359` | 200 | 16940 | 2/2 | — | 首轮通过 |
| www.sknis.gov.kn | `90e8f2cb555f` | 200 | 5774 | 1/1 | — | 首轮通过 |
| www.uscis.gov | `e1206e7cc00d` | 200 | 14070 | 2/2 | — | 首轮通过 |
| www.uscis.gov | `52045ff30afb` | 200 | 2741 | 3/3 | — | 首轮通过 |
| www.uscis.gov | `371e28c46b8a` | 200 | 15119 | 1/1 | — | 首轮通过 |
| www.uscis.gov | `179ce1081c24` | 200 | 64399 | 1/1 | — | 首轮通过 |
| www.uscis.gov | `2e05c3521186` | 200 | 33968 | 1/1 | — | 首轮通过 |
| www.uscis.gov | `bff860fba5d9` | 200 | 90625 | 1/1 | — | 首轮通过 |
| www.uscis.gov | `0423315193c9` | 200 | 120687 | 2/2 | — | 首轮通过 |
| www.uscis.gov | `7b14da17e598` | 200 | 101185 | 3/3 | — | 首轮通过 |
| www.uscis.gov p.2 | `9c36e06d8aee` | 200 | 8275 | 1/1 | — | 首轮通过 |
| www.uscis.gov | `c37f75bf884b` | 200 | 9676 | 1/1 | — | 首轮通过 |
| www.uscis.gov | `94c42b6fe3cd` | 200 | 6714 | 2/2 | — | 首轮通过 |
| www.uscis.gov | `7985e63665fe` | 200 | 10193 | 1/1 | — | 首轮通过 |
| www.uscis.gov | `215e93cd2cc7` | 200 | 10675 | 1/1 | — | 首轮通过 |
| www.uscis.gov | `ce3e2032d0ec` | 200 | 14350 | 2/2 | — | 首轮通过 |
| www.yalaimmigration.go.th p.64 | `bf6e59b9681e` | 200 缺字 | 0 | 0/1 | 200 缺字 | 无可用快照 |

</details>

## 复测命令与边界

在仓库根目录运行 `node scripts/import-policy-seeds.mjs --sources` 查看现行清单中的去页码地址。确认允许直接访问的资源后，给核验进程单独配置 `AI_POLICY_SOURCE_URLS`，按空白分隔完整地址。如需批准栏目，使用 `AI_POLICY_SOURCE_PREFIXES`，逐项填写以斜杠结尾的具体目录，不能批准整站。预览清单不会自动授予网络权限。无需启用后台调度。

在 `backend/` 运行下列 PowerShell 命令。快照路径需指向可安全保存原文的新文件。核验命令读取当前进程的环境变量，默认不读取数据库或环境文件。

```powershell
$snapshot = Join-Path $env:TEMP ("policy-" + [guid]::NewGuid().ToString("N") + ".jsonl")
go run ./cmd/policy-probe -manifest ../docs/plans/policy-seeds/current.json -snapshots $snapshot
```

- 不传 `-snapshots` 时仅向标准输出写逐引用地址的 JSONL 诊断。按 `url_sha256` 回查完整引用地址。包括首次与最终 HTTP 状态、安全错误类别、是否重试、时间、全文字符数、PDF 页数、引用总数、命中数和唯一命中数。状态 0 表示未收到可用的响应头。部分资源未读取时进程返回非零，成功写出的记录仍可逐个审核。正文可读但引文缺失时须检查命中数。
- 快照每个成功资源一行，含来源地址、时间、原文、页码与 SHA-256。经审核后才可交给 `policy-rebuild -snapshots`。正文可能包含官方联系方式，不得提交、直接输出到日志或整体送入模型。监测上限是 UTF-8 正文 2 MiB，模型材料上限仍为 12000 字。
- `-retry` 只对连接或读取故障、超时、5xx 等瞬时问题延迟两秒重试一次。监测走已有的独立调度与退避机制。导入前必须单独审阅来源、引用位置和内容。未提取到文字、错误页、重定向、响应不完整等故障不覆盖既有基线。
- 网页和纯文本只读 UTF-8，下载上限为 4 MiB。PDF 下载上限为 16 MiB，须通过 MIME、文件头、结束标记、提取进程和文字可读性检查。请求按网页 30 秒、PDF 与 `/file` 文件地址 95 秒、PDF 解析另 15 秒限制。仅允许无查询的 HTTPS、许可编码及 PDF 的正整数 `#page=N`。可见表单内容、标题、表格、脚注、折叠问答、公告和侧栏可进入正文，输入值、脚本、隐藏值、常规导航被剔除。主栏内抽取的同主机绝对链接仅供发现和审核。
- 本机需将 `pdftotext` 放到 PATH，运行镜像通过 `poppler-utils` 安装。使用运行环境相同的解析器和版本建立基线。Windows Git 附带的 Xpdf 4.00 与 Alpine Poppler 24.02 对同一份香港 15 页 PDF 都命中 3 处短引，输出分别为 12992 和 12203 字符，直接混用会产生额外差异。网页在两套环境输出一致。
- 同一 PDF 的重排、字体映射和无文字页仍需人工判断。本次未执行 JavaScript、OCR 或绕过访问限制。一次采集不能证明长期监测覆盖率或自动复核准确率。
