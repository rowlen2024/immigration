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
- 仅为 `/uploads/文件名` 或官网域名下同路径的受支持图片推算 `_<规格>.jpg`，保留查询参数和片段。外站图片、SVG 和其他目录沿用主图。地址推算不会生成文件。
- [ResponsiveImage](../frontend/components/ResponsiveImage.vue) 接收主图 `src`、目标 `variant` 和可选的业务字段 `variants`、`sizes`。[图片工具](../frontend/utils/image.ts) 按宽度生成 `srcset`，仅在未提供规格表时尝试推算地址。已提供规格表且缺少目标规格时，`src` 使用主图。加载失败时组件移除 `srcset` 并回退到主图。
- [后台 ImageInput](../frontend/components/admin/ImageInput.vue) 直接上传时传入用途，预览通常使用 `sm`，网站图标使用主图。预览失败时隐藏图片。检查首页轮播和项目封面时，在桌面与手机宽度核对实际请求、裁剪范围及变体缺失时的回退。

## 历史图片补生成

先在 `backend/` 执行只读预演，检查数据库连接目标和当前工作目录下的 `uploads/`。预演读取引用、文件状态和命名冲突，不执行迁移、不写入数据库或图片，也不解码原图。旧版本若没有 `--dry-run` 参数，先升级工具。

```bash
go run ./cmd/server generate-variants --help
go run ./cmd/server generate-variants --dry-run
```

使用[镜像版部署](../DEPLOY.md)时，确认 MySQL 挂载外部卷 `immigration_mysql84_data`，宿主机的 `/root/workspace/immigration/uploads` 对应后端容器内的 `/app/uploads`。在服务器上预演。

```bash
cd /root/workspace/immigration &&
  docker compose -f docker-compose.yml exec backend /app/server generate-variants --dry-run
```

[回填工具](../backend/cmd/server/generate.go)扫描项目、案例、页面、律师、评价的图片字段，解析案例和页面正文的 `img src` 及首页和站点配置 JSON。只处理 `/uploads/` 直接下的文件，支持官网 www 和裸域的同站地址。未引用的媒体原图仅用于防止覆盖。相同文件的兼容规格合并生成，同名规格的裁剪规则冲突或目标占用原图文件名时，该图报错并跳过。

预演中 `PLAN` 表示需要补图，`SKIP` 表示已有完整文件或格式不支持（如 SVG、ICO），`MISSING` 表示找不到原图。逐项核对缺失和冲突，备份数据库和上传目录后，去掉 `--dry-run` 才会写入。避免与上传、清理或其他回填并行执行。

默认仅补缺失或零字节变体，保留非空文件。需要重建整套变体时先用 `--dry-run --force` 预演。正式生成后更新已登记媒体的 `variants`，保留其他已登记规格。没有媒体记录的历史图片仅写文件。查询或处理失败返回非零状态，单图写入出错时尝试恢复原文件，已成功处理的其他图片会保留。检查 `FAIL`、`MISSING` 及可能遗留的 `.variants-*` 目录，抽查数据库记录和真实页面。

## 删除与清理

`GET /api/v1/admin/media/unused` 需要 `media:read`，返回按已知引用位置扫描出的候选项。确认后用 `POST /api/v1/admin/media/cleanup` 提交非空 `ids` 数组，检查 `data.deleted` 和 `data.failed`。批量清理和单项 `DELETE /api/v1/admin/media/:id` 均需 `media:write`。

**批量清理会重新扫描。** [媒体服务](../backend/internal/service/media_svc.go)在预览和提交时分别读取项目封面、案例照片与正文、页面封面与正文、律师照片、评价头像、首页与站点配置、导航链接。主文件和已登记变体只要有一项被引用，或多条媒体记录共用文件，该媒体就不会进入清理候选。任一来源查询失败会终止本次扫描，清理不会开始。提交时已被引用或已不存在的 ID 计入 `data.failed`。单项删除仍是显式删除，不做闲置判定。

[文件删除](../backend/internal/service/media_files.go)逐条处理。先将现有文件移入同一上传目录下的临时子目录 `.cleanup-*`，删除数据库记录成功后才移除暂存文件。暂存或数据库写入失败时尝试还原该条记录的文件。进程意外退出或文件系统故障可能遗留暂存文件，应结合服务日志和数据库记录核对后恢复或清理。

批量提交只在开始时复查一次，未锁定其他业务的内容编辑操作。清理期间避免同时编辑这些内容。站外引用、未写入数据库的编辑内容和模板中硬编码的路径不在扫描范围内。
