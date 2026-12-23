# 联系咨询邮件通知

[联系我们页面](../frontend/pages/contact.vue) 向 `POST /api/v1/leads` 提交 JSON。**HTTP 201 表示咨询已保存，邮件是否送达需单独确认。** 成功响应的 `code` 为 `200`，`data` 为咨询记录。

## 启用和停用

1. 为后端进程配置 SMTP。更改后重启进程，使用 Compose 时需以新环境变量重建后端容器。
2. 使用同时具备 `notification:read` 和 `notification:write` 的账号，在后台「系统设置 → 网站设置 → 咨询通知」填写「运营通知邮箱」，点击「保存设置」。该地址独立于客服邮箱 `contact_email`，仅支持一个有效邮箱，不自动去除首尾空格。
3. 清空「运营通知邮箱」并保存即可停用后续通知，已开始发送的邮件不会撤回。

| 后端环境变量 | 用途 | 代码默认值 |
| --- | --- | --- |
| `SMTP_HOST` | SMTP 服务器域名 | `smtp.exmail.qq.com` |
| `SMTP_PORT` | 隐式 TLS 端口 | `465` |
| `SMTP_USERNAME` | 发件邮箱兼认证账号 | 空 |
| `SMTP_PASSWORD` | 密码或 SMTP 授权码 | 空 |

[源码版](../docker-compose.yml)和[镜像部署配置](../docker-compose.deploy.yml)均已向后端传入以上四项。线上在 `/root/workspace/immigration/.env` 配置发件账号和授权码，凭据仅保存在服务器。按[部署指南](../DEPLOY.md)只更新受影响的应用服务，修改邮件配置无需重建 MySQL。

## 网站设置契约

- 后台 `GET /api/v1/admin/site-config` 仅向具备 `notification:read` 的账号返回 `notification_email`。修改需 `notification:write`，按[网站配置读写规则](api-contracts.md#保存项目和网站配置)向同一路径 PUT 当前 `revision` 和新地址即可。未提交的字段保持原值，清空时明确提交空字符串。
- 公开接口 `GET /api/v1/site-config` 返回对外联系方式，省略 `notification_email`。验收时单独检查公开联系邮箱和后台通知收件地址。SMTP 账号和密码不属于网站设置。
- [配置服务](../backend/internal/service/site/config.go)从 `site_settings` 读取当前收件地址。首次保存前或旧配置缺少该字段时，收件地址为空。记录丢失、查询失败或配置损坏时返回错误，通知器停止本次发送，已保存的咨询不受影响。

## 提交和发送流程

- [请求结构](../backend/internal/dto/request.go) 要求 `name` 和 `phone`，可选 `email`、`interested_project`（项目 slug）和 `message`。前端还会校验姓名长度、电话和邮箱格式。表单附带的 `source` 未写入咨询记录。
- [咨询服务](../backend/internal/service/lead/service.go) 净化姓名和留言后入库。保存成功才启动 goroutine，按值复制记录并异步读取最新通知邮箱。收件地址为空时直接结束。
- [通知器](../backend/internal/service/lead/notification.go) 按 slug 查询项目名称，未选择显示“未指定”，未匹配显示“未找到对应项目”。邮件主题为“北极星移民官网新咨询”，[HTML 模板](../backend/internal/service/lead/templates/lead_notification.html) 展示咨询编号、姓名、电话、邮箱、意向项目、留言和提交时间。时间沿用记录时区，格式为 `YYYY-MM-DD HH:mm:ss`。姓名和留言还原一层 HTML 实体再由模板转义，留言保留换行。
- [发送器](../backend/internal/mailer/smtp.go) 使用隐式 TLS、证书校验和 `AUTH PLAIN`。连接超时为 10 秒，建立连接后给后续 SMTP 交互共 10 秒。
- 每次成功保存仅触发一次进程内任务。配置解析、项目查询、模板渲染或发信失败时，后端记录 `failed to send lead notification`、`lead_id` 和错误，咨询记录保留。没有持久化队列或自动重试，进程退出时未完成的任务可能丢失。

## 验证

在 `backend/` 执行以下测试，使用本地 TLS SMTP 服务和测试替身，无需连接运营邮箱。

```bash
go test ./internal/config ./internal/mailer ./internal/service/... ./internal/handler -run '^Test(LoadSMTP|SMTPClient|Lead|SiteConfigNotificationEmail)' -count=1
```

联调时使用测试环境和专用收件地址。分别验证填写、清空和格式错误的邮箱，检查提交成功后后台能查到记录。若未收信，先核对通知地址和容器环境变量是否生效，再按咨询编号检查日志。
