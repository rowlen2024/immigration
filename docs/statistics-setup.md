# 网站统计配置

在后台 **网站设置 → 第三方代码** 中填写统计 ID，点击 **保存设置**。两项可单独启用，也可同时启用。留空并保存即可停用对应的内置脚本。

| 后台字段 | 配置键 | 填写内容 |
| --- | --- | --- |
| Google Analytics ID | `ga_tracking_id` | [Google Analytics](https://analytics.google.com/) 中对应网站数据流的 GA4 衡量 ID，例如 `G-XXXXXXXXXX` |
| 百度统计 ID | `baidu_tongji_id` | [百度统计](https://tongji.baidu.com/) 提供的站点跟踪代码中，`https://hm.baidu.com/hm.js?` 后的站点 ID |

只填 ID，不要粘贴整段脚本、网址或密钥。若已在“自定义 Head”或“自定义 Body”中加入相同脚本，先检查是否会重复加载。

## 保存与验证

- 使用[网站设置页](../frontend/pages/admin/settings.vue)保存统计 ID。通过脚本修改时，按[网站配置读写规则](api-contracts.md#保存项目和网站配置)保留其他字段。
- [前台默认布局](../frontend/layouts/default.vue) 通过 [useMygoSiteConfig](../frontend/composables/useSiteConfig.ts) 读取公开的 `GET /api/v1/site-config`。重新打开官网页面，在浏览器开发者工具的“网络”中检查 `gtag/js?id=…` 或 `hm.js?…` 的请求及 ID。后台布局不负责加载这些脚本。
- 如果配置未生效，先核对公开响应 `data` 中的两个字段，再检查页面缓存、脚本拦截和网络错误。脚本加载成功后，还需到相应统计平台确认访问是否入账。
