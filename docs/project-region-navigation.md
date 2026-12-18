# 项目地区、类目与导航

项目通过 `region_id` 关联一个地区，可通过 `category_ids` 归入多个类目。地区用于页眉分组，类目有独立的介绍和项目列表。导航管理单独维护栏目和快捷链接，调整项目归属不会自动增删导航项。

## 地区与筛选

- 后台 `GET /api/v1/admin/projects/regions` 返回地区字典，包含 `id`、`code`、`name`、`flag_emoji`。新建或改选地区时，后端按 `region_id` 写入标准地区名到 `country`。重复选择同一地区保留已有非空 `country`，项目的 `flag_emoji` 仍单独维护。
- 公开 `GET /api/v1/project-regions?ids=1,2` 按**项目 ID** 批量查询。一次最多 500 个逗号分隔的正整数，缺少或留空返回空数组，格式错误或超限返回 HTTP 400。`data` 仅包含已发布且未删除的项目，按项目 ID 升序返回。每项包含 `project_id` 和 `region`，后者为 `{code, name, flag_emoji}` 或 `null`。按 ID 对应结果，不能按请求位置取值。
- [项目总览](../frontend/pages/projects/index.vue) 分页取 `/api/v1/projects/options`，逐批查询地区生成筛选项。若缺少地区关联或请求失败，则回退到 `/api/v1/projects?status=1` 的 `country`。项目筛选使用 `country LIKE '%关键词%'`。旧值“中国（香港特别行政区）”显示为“中国香港”，选择“中国香港”时提交 `country=香港`。
- [页眉](../frontend/components/global/Header.vue) 读取 `/api/v1/navigation?position=header`，在各顶级栏目内把有链接、无子项的二级项目按地区 `code` 分组。未匹配地区的项目保留原入口。[页脚](../frontend/components/global/Footer.vue) 读取 `position=footer` 的分栏及直接子项，类目标题可链接到类目页。

## 类目发布与导航

1. 在「项目类目」中创建草稿。类目状态为 `draft` 或 `published`，slug 需唯一，只能用小写字母、数字及分隔它们的单个连字符。首次发布后，即使改回草稿也不能修改 slug。
2. 在「项目管理」中为项目选择类目。更新项目时，`category_ids` 传入完整归属列表，省略该字段会保留归属，传 `[]` 会清空。类目内排序单独在「项目类目」的「查看项目」中维护，`PUT /api/v1/admin/project-categories/:id/projects/:projectId` 提交 `sort_order`，仅更新已有归属。
3. 发布类目后核对 `/projects/category/<slug>`。公开详情 `GET /api/v1/project-categories/:slug` 仅展示已发布的类目和项目，项目按归属的 `sort_order`、项目 ID 升序排列。公开列表 `GET /api/v1/project-categories` 仅收录有已发布项目的已发布类目。已发布的空类目仍可访问详情。后台项目计数包含未发布项目。
4. 在「导航管理」中选择已发布的类目，保存 `link_type=category` 和 `category_id`。公开导航返回按 slug 生成的链接，保留独立的项目快捷入口。类目转回草稿后，存在可见子项时保留无链接标题，否则隐藏该节点。删除类目前先解除导航引用。

## 存量项目检查

后端默认以 `auto` 模式启动，执行尚未登记的 SQL 迁移。[生产配置](../docker-compose.deploy.yml)使用 `MIGRATION_MODE=check`，启动时只检查迁移记录和关键列。如有待执行的迁移，按[部署指南](../DEPLOY.md)备份并单独运行 `./server migrate`。

[000030 地区迁移](../backend/database/migrations/000030_add_project_regions.up.sql)仅回填明确匹配的地区。[000031 类目迁移](../backend/database/migrations/000031_add_project_categories.up.sql)创建类目、归属表和导航关联字段，不会导入[历史类目预演](archive/project-category-backfill-preview.md)中的业务数据。

用下列只读查询查找仍需确认的项目，包含已下架项。旧地区为“中国”的“中国香港高端人才”项目由运营确认归属。

```sql
SELECT id, slug, country, status
FROM projects
WHERE deleted_at IS NULL AND region_id IS NULL
ORDER BY status DESC, id;
```

## 旧地区导航迁移（按需）

只有仍使用“顶级栏目 → 地区节点 → 项目”旧树的环境才需要[折叠工具](../backend/cmd/server/navigation_regions_command.go)。已使用项目直链的环境跳过此步骤。

1. 确认目标库，备份导航数据并保存页眉、页脚的公开结果。逐个核对旧地区节点 ID。节点必须已启用、直属已启用的顶级栏目、包含子项且所有子项都是叶节点。这里使用**导航节点 ID**。
2. 在 `backend/` 下用 PowerShell 7 生成预演文件，保存在容器外或持久化目录。工具使用后端数据库配置，预演只读。

   ```powershell
   $regionNodeIds = Read-Host '请输入核对后的旧地区导航节点 ID，多个用英文逗号分隔'
   go run ./cmd/server flatten-navigation-regions --ids $regionNodeIds > navigation-region-plan.json
   ```

3. 检查 `wrapper_ids`、`header_targets`、`footer_targets` 和 `changes` 中每条记录的前后值。工具校验页眉和页脚的目标集合，未单独校验 `category_id`，有类目链接时需另行核对。审核后执行写入。预演与当前数据不一致时会拒绝应用。

   ```powershell
   go run ./cmd/server flatten-navigation-regions --apply navigation-region-plan.json
   ```

4. 如需回滚，使用同一份预演文件。若检测到受影响的导航项后来被编辑，工具会中止事务。其他手工修改、地区和类目数据需单独处理。

   ```powershell
   go run ./cmd/server flatten-navigation-regions --rollback navigation-region-plan.json
   ```

## 验收

在 `backend/` 运行不依赖业务数据库的测试。

```bash
go test ./cmd/server ./internal/service -run '^Test(PlanNavigationRegions|ApplyProjectRegion|ProjectCategorySlug|CategoryNav)' -count=1
```

在桌面和手机上核对页眉分组、同地区多个项目、无地区项目、页脚直链和类目内排序。下架项目时，公开导航会隐藏对应项目节点及其子树，后台仍保留配置。无可用导航时只使用通用入口，避免回退到写死的项目地址。

按 [Nuxt 配置](../frontend/nuxt.config.ts)，带导航的公开动态页面和站点地图不复用先前的整页结果。[站点地图数据源](../frontend/server/routes/sitemap-urls.ts) 取自公开列表，类目请求失败时会跳过这批地址。使用同一项目依次发布、下架、重新发布，核对公开接口、首屏 HTML、站内跳转、切回窗口和 `/sitemap.xml`。详情状态应为 200、404、200。
