# 后台分页选择组件

[PaginatedMultiSelect.vue](../frontend/components/admin/PaginatedMultiSelect.vue) 支持远程多选和单选。组件负责防抖、翻页、加载、重试和过期响应隔离。调用方负责权限、筛选参数、选项映射、编辑回显和最终保存。每次只查一页，禁止循环拉取全量数据或固定取前 500 条代替分页。

## 组件契约

[类型定义](../frontend/types/paginated-select.ts) 中的标识 `T` 为字符串或数字。组件原样传递标识和关键词，不做类型转换或去空格处理。

| 属性或插槽 | 契约 |
| --- | --- |
| `v-model` | 必填。默认多选，类型为 `T[]`。跨页和搜索时保留选择 |
| `single` | 开启后 `v-model` 为单个标识 `T` 或 `null`，清空返回 `null` |
| `load-options` | 接收 `{ page, perPage, keyword }`，异步返回 `{ items: [{ value, label }], total }`。页码从 1 开始，`total` 为筛选后的总数 |
| `page-size` | 默认 20，须符合接口上限 |
| `placeholder`、`empty-text` | 默认“输入关键词搜索...”和“未找到匹配项” |
| `disabled` | 默认关闭。启用后禁止修改选择 |
| `#label` | 转发 Element Plus 的标签插槽，可用 `{ label, value }` 补充未加载的已选项标题 |

首次展开才请求，成功后再次展开保留当前页。更换关键词回到第 1 页。请求期间清空当前页选项并禁用分页，失败时可按原页码和关键词重试。新请求或组件卸载会使旧响应失效。跨页标题由 Element Plus 缓存，首次编辑时未加载过的标题需从业务数据回显。

## 接入示例

[useApi()](../frontend/composables/useApi.ts) 已设置 `/api/v1` 前缀并携带登录令牌。后端分页响应的 `data` 数组与 `pagination: { page, per_page, total }` 位于同一层。客户端会将其转成 `{ items, page, perPage, total }`。下面以添加已发布新闻为例。

```vue
<script setup lang="ts">
import PaginatedMultiSelect from '~/components/admin/PaginatedMultiSelect.vue';
import type { PaginatedSelectRequest, PaginatedSelectResult } from '~/types/paginated-select';

const selectedIds = ref<number[]>([]);

async function loadOptions({ page, perPage, keyword }: PaginatedSelectRequest): Promise<PaginatedSelectResult<number>> {
  const api = useApi();
  const data = await api<{ items: { id: number; title: string }[]; total: number }>('/admin/pages/options', {
    query: { page, per_page: perPage, title: keyword, page_type: 'news', status: 'published' },
  });
  return {
    items: data.items.map(item => ({ value: item.id, label: item.title })),
    total: data.total,
  };
}
</script>

<template>
  <PaginatedMultiSelect
    v-model="selectedIds"
    :load-options="loadOptions"
    placeholder="输入标题搜索新闻页面..."
    aria-label="选择新闻页面"
  />
</template>
```

## 已接入的场景

表中路径相对于 `/api/v1/admin`。所有选项请求均为 GET，显式传入 `page` 和 `per_page`。[类目选项](../backend/internal/handler/project_category_handler.go)默认每页 10 条，新闻关联项目默认每页 20 条，两者上限均为 100 条。[其余四类选项](../backend/internal/handler/options_handler.go)默认每页 500 条，上限 500 条。组件默认请求每页 20 条。

| 页面与场景 | 模式 | 选项路径 | 查询字段 | 保存字段 |
| --- | --- | --- | --- | --- |
| [项目管理](../frontend/pages/admin/projects.vue)添加资讯 | 多选 | `/pages/options` | `title`、`page_type=news`、`status=published` | `page_ids` |
| [页面管理](../frontend/pages/admin/pages.vue)新闻关联项目 | 多选 | `/pages/:id/projects` | `linked=false`、`name`，包含未发布项目 | `project_ids` |
| 项目管理关联类目 | 多选 | `/project-categories/options` | `name`，包含草稿 | `category_ids` |
| 项目管理配置对比 | 多选 | `/projects/options` | `name` | `compare_with`，按选择顺序保存 slug |
| [导航](../frontend/pages/admin/navigation.vue)关联页面 | 单选 | `/pages/options` | `title` | `page_id` |
| 导航关联类目 | 单选 | `/project-categories/options` | `name`、`status=published` | `category_id` |
| [首页配置](../frontend/pages/admin/homepage.vue)项目展示区 | 单选逐条添加 | `/projects/options` | `name` | `featured_project_ids` |
| 案例展示区 | 单选逐条添加 | `/cases/options` | `name` | `featured_case_ids` |
| 评价展示区 | 单选逐条添加 | `/testimonials/options` | `nickname` | `featured_testimonial_ids` |

- 添加资讯时，查询页面选项需要 `pages:read`，保存关联需要 `pages:write`。确认后向 `POST /api/v1/admin/projects/:id/news` 提交 `{ page_ids: [...] }`。取消不保存，弹窗关闭时销毁组件，重开时页面清空临时选择。
- 三个展示区分别保存到 `PUT /api/v1/admin/home-config` 的 `project_showcase`、`case_showcase`、`testimonial_showcase`。每个区只提交标题、副标题和按展示顺序排列的 ID 数组。项目 ID 数组必填，清空传 `[]`，重复或不存在的项目 ID 会被拒绝。
- 首次回显取自后台首页配置。`featured_projects` 与项目 ID 数组按位置对应，`featured_cases`、`featured_testimonials` 按明细 `id` 匹配。评价显示“昵称 · 项目名称”，无关联项目时仅显示昵称。轮播编辑器仍单独加载项目第一页，未接入此组件。
- [首页](../frontend/pages/index.vue)没有精选明细时，项目、案例和评价区均显示空状态。后台的“展示全部”提示与当前实现不符。

## 新闻关联项目

[关联项目抽屉](../frontend/components/admin/NewsProjectsDrawer.vue)仅在新闻行提供入口。查看需要 `pages:read` 和 `projects:read`。打开时只查「已关联项目」第一页，每页 20 条，同时显示项目发布状态。有 `pages:write` 权限时可在「可关联项目」逐条勾选、全选本页，或使用顶部选择器搜索。翻页、搜索和切换页签保留待关联项，关闭后丢弃未提交的选择。

确认后向 `POST /api/v1/admin/pages/:id/projects` 一次提交 `{ project_ids: [...] }`。成功后重新加载已关联项目并清空候选缓存，失败时保留整批选择供重试。已有关系保持不变，解除关联仍在项目编辑抽屉的「资讯」页签操作。

## 项目编辑抽屉

项目列表需要 `projects:read`。有 `projects:write` 权限时可在列表确认下架已发布项目。下架调用 `PUT /api/v1/admin/projects/:id/unpublish`，无需提交编辑表单，保留项目内容和关联配置。

新建项目时仅显示基本信息。已有项目首次切换到各页签时，按[后台路由权限](../backend/internal/router/admin_projects.go)分别读取数据。申请条件、费用明细、申请流程、项目优势和对比需要 `projects:read`，案例、评价和资讯分别需要 `cases:read`、`testimonials:read` 和 `pages:read`。写操作使用相应的 `:write` 权限，后端仍独立鉴权。

同一次打开抽屉期间，成功读取的内容可复用。某页签失败时可单独重试，增删改子项后只刷新对应页签。关闭重开或切换项目后，旧请求不会更新新抽屉。

对比页签读取字段和配置，展开选择器才查询项目选项。配置中的 `compare_with` 仅含 slug，当前项目不在配置中时默认补在首位。已知选项优先显示名称，未加载且当前列表中也找不到的项目暂时显示 slug。保存需选择至少两个项目，通过 `PUT /api/v1/admin/projects/:id/compare-config` 提交 `project_id`、`compare_with` 和 `compare_fields`。

## 验收要点

在 `frontend/` 下运行 `npm ci`、`npx nuxi typecheck` 和 `npm run build`。回到仓库根目录运行 [`node scripts/test-admin-projects.mjs`](../scripts/test-admin-projects.mjs)。脚本使用系统 Chrome，也可通过 `CHROME_PATH` 指定 Chrome 或 Chromium 可执行文件。脚本在本机随机端口启动构建产物，模拟所有业务请求，验证抽屉权限、按需加载、重试、迟到响应和跨页选择第 501 个项目。

其他场景可使用模拟分页响应手工验收。

1. 用 ID 为 1～625 的已发布新闻测试。首次展开只请求第 1 页，每页 20 条，第 32 页有 5 条。
2. 前两页分别选择 1、21，再搜索并选择 620。清空关键词后标题保留，确认提交 `[1, 21, 620]`。空结果与请求失败应分别显示，重试保留条件。
3. 让旧请求晚于新请求返回，再在加载时关闭并重开弹窗。新结果不应被覆盖，取消不写入关联接口。
4. 编辑时验证首屏之外的已选标题。单选清空应返回 `null`，展示区重复添加应去重，上下移动、移除、保存后重新打开，顺序应一致。
