# 媒体上传与图片变体

## 上传与存储

`POST /api/v1/admin/media/upload` 需要 `media:write`。以 `multipart/form-data` 提交 `file`，用 `context` 指定用途。非空查询参数优先于同名表单字段，缺省为 `general`。未知用途返回 HTTP 400。[上传处理器](../backend/internal/handler/media_handler.go) 在校验用途前已保存文件，失败时可能留下未登记的文件。

后端将文件写入工作目录的 `uploads/`，超过 5 MiB 时尝试将原图重编码为质量 80 的 JPEG，再按用途生成 JPEG 变体。5 MiB 是压缩阈值。[Nginx 配置](../nginx/nginx.conf) 的请求体上限为 `50m`，包含表单开销。变体生成失败会记录警告，仍可保存媒体记录。成功响应为 HTTP 201，`data.url` 指向保存后的主文件。

[变体规格](../backend/internal/service/media_thumbnail.go)以像素计。`fill` 居中裁剪到目标尺寸，`fit` 保持比例并限制在指定范围内。未生成的规格标为“—”。

| `context` | `thumb` | `sm` | `md` | `lg` | 处理方式 |
| --- | --- | --- | --- | --- | --- |
| `general` | 200×200 | 400×300 | 800×450 | 1920×800 | `thumb` 裁剪，其余 `fit` |
| `project` | 200×113 | 400×225 | 800×450 | 1920×800 | `fill` |
| `case` | 200×113 | 400×225 | 800×450 | — | `fill` |
| `lawyer` | 150×200 | 300×400 | 600×800 | — | `fill` |
| `testimonial` | 200×200 | 400×400 | 800×800 | — | `fill` |
| `homepage-slide` | 240×100 | 480×200 | 960×400 | 1920×800 | `fill` |
| `page-cover` | 200×133 | 360×240 | 720×480 | — | `fill` |
| `qr-code` | 150×150 | 300×300 | 500×500 | — | `fit` |
| `og-image` | — | 600×315 | 1200×630 | — | `fill` |
| `favicon` | 32×32 | — | — | — | `fill` |

## 前端取图

- [媒体记录](../backend/internal/model/media.go)的 `variants` 是规格名到 URL 字符串的映射，例如 `{"sm":"/uploads/123_sm.jpg"}`。项目的 `cover_image_variants` 等业务字段是规格名到 `{ url, width }` 的映射。后者根据文件名和用途推算，未检查文件是否存在，`width` 取规格宽度。
- [ResponsiveImage](../frontend/components/ResponsiveImage.vue) 接收主图 `src`、目标 `variant` 和可选的业务字段 `variants`、`sizes`。[图片工具](../frontend/utils/image.ts) 按宽度生成 `srcset`，缺少对应数据时尝试拼接 `_<规格>.jpg`。加载失败时组件移除 `srcset` 并回退到主图。
- [后台 ImageInput](../frontend/components/admin/ImageInput.vue) 直接上传时传入用途，预览通常使用 `sm`，网站图标使用主图。预览失败时隐藏图片。检查首页轮播和项目封面时，在桌面与手机宽度核对实际请求、裁剪范围及变体缺失时的回退。

## 历史图片补生成

先核对数据库和上传目录，备份数据。以下命令在 `backend/` 执行，第一条显示帮助，第二条会写文件并尝试更新对应的 `media.variants`。

```bash
go run ./cmd/server generate-variants --help
go run ./cmd/server generate-variants
```

使用容器时，在[部署指南](../DEPLOY.md)定义的 Bash 会话中执行 `mygo_compose exec backend /app/server generate-variants` 即可。

[命令](../backend/cmd/server/generate.go) 从项目、案例、页面、律师、评价的图片字段以及部分富文本和首页配置中查找引用。只处理本地存在的文件，按文件名去重。它不会遍历整个媒体库。首页配置里的引用依靠文本解析，需单独抽查轮播、二维码等图片。

默认跳过规格文件齐全的图片，缺任一规格时重新生成该用途的整套文件。`--force` 会覆盖已有变体。检查输出汇总、失败项和数据库更新结果，切勿根据历史图片数量判断是否完成。

## 删除与清理

`GET /api/v1/admin/media/unused` 需要 `media:read`，返回按已知引用位置扫描出的候选项。确认后用 `POST /api/v1/admin/media/cleanup` 提交非空 `ids` 数组，检查 `data.deleted` 和 `data.failed`。批量清理和单项 `DELETE /api/v1/admin/media/:id` 均需 `media:write`。

**删除前再次核对引用。** [清理逻辑](../backend/internal/service/media_svc.go) 按提交的 ID 操作，不会重新判断是否仍未使用。主文件、已登记的变体和数据库记录分步删除，发生错误时可能只完成部分操作。
