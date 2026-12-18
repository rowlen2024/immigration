# 官网 SEO 与公开接口待办

## SEO 后续工作

沿用诊断方案的编号。发布后按 [SEO 验收说明](seo.md)检查实际页面。

- [ ] **5. 图片格式、替代文本与尺寸**。在现有 [JPEG 变体](media-variants.md)基础上增加 WebP 和兼容回退。内容图提供有意义的 `alt`，装饰图使用空值。根据实际产物设置宽高，覆盖小原图、等比缩放、裁剪、变体缺失及移动端切换，验证布局稳定性。
- [ ] **6. 站点地图监测与百度增量推送**。按资源类型监测接口失败、条目突降、重复地址和异常状态码，核对已发布记录与最终 XML。按规范 URL 和有效更新时间记录成功提交的版本，只推送新增或变更项。支持预演、配额限制、失败重试和去重。
- [ ] **7. 字体、CSS 与首屏性能**。先在首页、项目详情和文章页记录手机与桌面的请求、传输量及 LCP、CLS。按测量结果减少阻塞样式、未使用字体和重复资源，用相同条件复测并检查中文字体、布局和交互。

## 公开接口排查

以下为[公开路由](../backend/internal/router/public.go)及仓库内调用方的静态排查结果。路径省略 `/api/v1`。这批接口仍维持[当前契约](api-contracts.md)，调整前按 [AGENTS.md](../AGENTS.md) 核对全部引用并确认影响。

| 优先级 | 接口和调用方 | 问题与建议 | 验证重点 |
| --- | --- | --- | --- |
| 高 | [`/site-config`](../backend/internal/handler/home_handler.go) · 官网布局、后台设置 | 共用读取处理器，匿名响应含 `notification_email`。拆分公开 DTO，仅保留展示与站点功能所需配置 | 公开响应及 SSR 不含通知邮箱。保留公开联系信息、后台完整读写及咨询通知 |
| 高 | [站点地图](../frontend/server/routes/sitemap-urls.ts) · `/pages`、`/cases`、`/projects` | 为生成 URL 和日期读取整个列表，包含正文、项目长文本等。单独查询 slug 和更新时间，保留创建时间回退 | 对比 XML 地址、日期、下架过滤及各类数量，模拟单类查询失败 |
| 中 | [`/projects/compare`](../backend/internal/repository/project_repo.go)、[`/related-pages`](../backend/internal/repository/page_repo.go)、[`/faqs/projects`](../backend/internal/repository/faq_repo.go) | 对比多载入关联，推荐和 FAQ 项目选项仍读取整行。可先精简 SQL，保持现有响应 | 对比两个入口和内嵌表，推荐的同项目、标签及补足顺序，FAQ 去重与排序 |
| 中 | [`/cases`、`/cases/:slug`](../backend/internal/repository/case_repo.go)、[`/home-config`](../backend/internal/service/home_config_svc.go) · 案例页及首页 | 列表和首页读取案例正文，关联项目字段过多。服务端生成摘要并使用项目简表，正文保留在详情 | 原摘要回退、封面、项目跳转、排序分页及下架联动 |
| 中 | [`/projects`](../backend/internal/repository/project_repo.go)、[`/search`](../backend/internal/service/search_svc.go) · 项目目录与搜索 | 列表带政策长文，搜索返回完整记录。分别定义卡片和搜索 DTO，核实外部搜索调用与结果上限 | 保留项目简介回退、目标人群推荐、地区筛选、关键词匹配和总数 |
| 中 | [图片变体地址](../backend/internal/service/media_thumbnail.go) · 项目、文章、案例、首页等 | 目前对完整 URL 做路径拼接，绝对地址和带点号的查询参数可能生成错误的变体 URL。区分域名、路径与查询串，并核对项目下案例和评价的可选变体字段 | 验证同站绝对地址、相对路径、查询参数、外链及无变体回退，与文件回填分开验收 |
| 低 | [`/navigation`](../backend/internal/service/nav_svc.go)、首页链接解析 | 部分链接解析只需标识和 slug，底层仍查询完整记录。按场景单独选列 | 保留层级、发布状态、显式顺序，避免影响后台跨状态查重与线索通知 |

项目选项和类目详情已使用轻量响应，可作为新接口的参考。健康检查、版本、地区等其余路由本轮未发现同等级的冗余问题。
