# 媒体上传与图片变体

## 上传与存储

[后端镜像](../backend/Dockerfile)使用 `CGO_ENABLED=0` 和 `-tags nodynamic` 构建，内置 WebP 编码器。在其他环境交叉编译给 Alpine 使用时也需保留该标签，避免依赖目标镜像缺少的动态加载器。

`POST /api/v1/admin/media/upload` 需要 `media:write`。以 `multipart/form-data` 提交 `file`，用 `context` 指定用途。非空查询参数优先于同名表单字段，缺省为 `general`。[上传处理器](../backend/internal/handler/media_handler.go) 在写入上传目录前校验用途，未知用途返回 HTTP 400。

原文件按上传内容保存在后端工作目录的 `uploads/`，超过 5 MiB 也保留原件。大图可能比旧版多占用原图空间。[Nginx](../nginx/nginx.conf) 的请求体上限为 `50m`，包含表单开销。成功返回 HTTP 201，`data.url` 指向原文件，`size_bytes` 为原文件大小，可以读取图片尺寸时附带 `width`、`height`。

上传与回填共用[变体生成逻辑](../backend/internal/service/media/thumbnail.go)。每个规格从原图单独生成一份 WebP，不再生成 JPEG。普通图片编码质量为 85，`lg` 为 90，二维码和网站图标使用无损 WebP 编码。无损编码仍可能包含缩放或裁剪。GIF 沿用原件，避免动画丢帧。SVG、ICO 等格式不生成变体。生成失败时记录警告并保留原件，媒体登记失败时尝试清除该次上传的文件。

下表列出像素上限。小图不放大。`fill` 居中裁剪到目标比例，`fit` 等比缩放。未生成的规格标为“—”。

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

- [媒体记录](../backend/internal/model/media.go)的 `variants` 是规格名到 URL 字符串的映射，例如 `{"sm":"/uploads/123.jpg_sm.webp"}`。项目的 `cover_image_variants` 等业务字段包含实测的 `{ url, width, height }`。`original` 保存可读原图的信息，不产生额外文件。
- 仅解析 `/uploads/文件名` 和官网域名下的同路径地址，保留查询参数和片段。后端按文件状态缓存图片头信息，JPEG 宽高考虑 EXIF 旋转方向。找不到可读原图时省略变体。以 `123.jpg` 为例，优先返回 `123.jpg_sm.webp`，保留原扩展名以区分同名图片。缺少 WebP 时兼容旧 `123_sm.jpg`，发现同名前缀冲突时跳过旧图。外链、SVG 等沿用原地址。
- [ResponsiveImage](../frontend/components/ResponsiveImage.vue) 读取接口返回的地址和尺寸。缺少目标规格时使用主图，加载失败时移除 `srcset` 和 `sizes` 并回退原图一次。[图片工具](../frontend/utils/image.ts) 按宽度去重，默认排除裁剪比例不同的候选。项目头图使用固定画框，可以跨裁剪比例选图。原图不参与宽度选择。
- [文章和案例正文](../backend/internal/service/media/richtext_images.go)在返回详情或文章预览时为可识别图片补充尺寸，仅使用等比变体作为候选。保留原始 `src`、已有的尺寸、说明和加载设置，不回写正文。
- [后台 ImageInput](../frontend/components/admin/ImageInput.vue) 直接上传时传入用途，选择媒体后优先预览 `sm`，网站图标使用主图。主图也加载失败时隐藏预览。验收时在桌面与手机宽度核对实际请求、裁剪范围及回退。
- [正文编辑器](../frontend/components/RichEditor.vue) 插图时先填写替代文本，再上传。装饰图可勾选使用空文本。点选已插入的图片可以编辑说明。历史内容图的语义由编辑核实，不批量套用文章标题。

## 历史图片补生成

**转换与清理分两次执行**。先在 `backend/` 核对数据库连接目标和 `uploads/`，确认帮助中有 `--prune-jpeg`，再执行只读预演。预演会检查引用、文件状态和命名冲突，不执行迁移，不写数据库或图片。生成预演不解码待转换的原图，正式运行仍有可能遇到损坏的原图。

```bash
go run ./cmd/server generate-variants --help
go run ./cmd/server generate-variants --dry-run
```

使用[镜像版部署](../DEPLOY.md)时，确认 MySQL 挂载外部卷 `immigration_mysql84_data`，宿主机的 `/root/workspace/immigration/uploads` 对应后端容器内的 `/app/uploads`。在服务器上预演。

```bash
cd /root/workspace/immigration &&
  docker compose -f docker-compose.yml exec backend /app/server generate-variants --help &&
  docker compose -f docker-compose.yml exec backend /app/server generate-variants --dry-run
```

[回填工具](../backend/cmd/server/generate.go)扫描项目、案例、页面、律师、评价的图片字段，解析案例和页面正文的 `img src` 及首页和站点配置 JSON。只处理 `/uploads/` 直接下的文件，支持官网 www 和裸域的同站地址。未引用的媒体原图仅用于防止覆盖。相同文件的兼容规格合并生成，同名规格的裁剪规则冲突或目标占用原图文件名时，该图报错并跳过。

预演中 `PLAN` 表示需要补图，`SKIP` 表示已有完整文件或格式不支持（如 GIF、SVG、ICO），`MISSING` 表示找不到原图。逐项核对缺失和冲突，备份数据库和上传目录后，去掉 `--dry-run` 才会写入。避免与上传、清理或其他回填并行执行。

工具从主文件生成 WebP，旧 JPEG 暂时保留。**先检查磁盘余量**，转换期间需要同时容纳旧变体、新变体和单图暂存文件。默认补缺失文件和已登记的零字节 WebP，检查已登记的非空 WebP 是否可读。确需重建时先用 `--dry-run --force` 预演。`--force` 仅重建归属明确的已登记变体。现存 WebP 未登记或大小写不符时输出 `KEEP`，不会覆盖或接管。

确认备份和预演结果后执行转换。

```bash
cd /root/workspace/immigration &&
  docker compose -f docker-compose.yml exec backend /app/server generate-variants
```

工具更新已有媒体的 `variants`，把该规格原来登记的 JPEG 保留在 `legacy_<规格>`，例如 `legacy_sm`。无媒体记录的历史图只生成文件。单张图处理失败时尝试恢复本次操作前的状态，已经成功的其他图片会保留。排查 `FAIL`、`MISSING` 和可能遗留的 `.variants-*` 目录，重跑预演并抽查页面。

### 释放旧 JPEG 占用

**仍有旧版应用或回滚需求时保留 JPEG。** 清理是可选操作，正常发布、上传和批量转换均不会自动清理旧文件。

先确认网页和后台均已切换到新地址，检查项目封面、首页轮播、文章和案例的桌面与手机展示。观察旧地址访问，保留回滚窗口。线上 [Nginx](../nginx/nginx.conf) 给上传文件设置了 30 天缓存，外部引用及历史缓存无法通过数据库扫描全部识别。

```bash
cd /root/workspace/immigration &&
  docker compose -f docker-compose.yml exec backend /app/server generate-variants --prune-jpeg --dry-run
```

清理只处理有 `legacy_` 标记、归属明确且有可读 WebP 替代的 JPEG。被引用、共享或无法核实的文件保留，检查 `KEEP` 的原因。未登记文件不按后缀猜测删除。再次确认备份和清单后，以下命令会删除通过检查的旧 JPEG 并移除对应标记，不能与 `--force` 同用。

```bash
cd /root/workspace/immigration &&
  docker compose -f docker-compose.yml exec backend /app/server generate-variants --prune-jpeg
```

清理后如果需要回到仅支持 JPEG 的旧版本，先恢复同一备份批次的图片和对应媒体登记。不要直接按文件名通配符删除上传目录中的 JPEG。

## 删除与清理

`GET /api/v1/admin/media/unused` 需要 `media:read`，返回按已知引用位置扫描出的候选项。确认后用 `POST /api/v1/admin/media/cleanup` 提交非空 `ids` 数组，检查 `data.deleted` 和 `data.failed`。批量清理和单项 `DELETE /api/v1/admin/media/:id` 均需 `media:write`。

**批量清理会重新扫描。** [媒体服务](../backend/internal/service/media/service.go)在预览和提交时分别读取项目封面、案例照片与正文、页面封面与正文、律师照片、评价头像、首页与站点配置、导航链接。主文件和已登记变体只要有一项被引用，或多条媒体记录共用文件，该媒体就不会进入清理候选。任一来源查询失败会终止本次扫描，清理不会开始。提交时已被引用或已不存在的 ID 计入 `data.failed`。单项删除仍是显式删除，不做闲置判定。

[文件删除](../backend/internal/service/media/files.go)逐条处理。先将现有文件移入同一上传目录下的临时子目录 `.cleanup-*`，删除数据库记录成功后才移除暂存文件。暂存或数据库写入失败时尝试还原该条记录的文件。进程意外退出或文件系统故障可能遗留暂存文件，应结合服务日志和数据库记录核对后恢复或清理。

批量提交只在开始时复查一次，未锁定其他业务的内容编辑操作。清理期间避免同时编辑这些内容。站外引用、未写入数据库的编辑内容和模板中硬编码的路径不在扫描范围内。
