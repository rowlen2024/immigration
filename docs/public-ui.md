# 官网前台基础组件规范

## 选择与表单

| 场景 | 组件或基础样式 | 使用约定 |
| --- | --- | --- |
| 地区、目录、对比维度等直接选择 | [PublicSelect](../frontend/components/PublicSelect.vue) | 传 `v-model`、`options`。底层为原生 `select`，由外部标签或 `aria-label` 提供可访问名称 |
| 可搜索的单选列表 | [PublicSearchSelect](../frontend/components/PublicSearchSelect.vue) | 传 `v-model`、`options` 和 `label`。加载中、出错或 `disabled` 时禁用选择，失败时页面监听 `@retry` 重新请求 |
| 输入框和文本域 | [PublicFormField](../frontend/components/PublicFormField.vue) | 传 `id` 和 `label`，通过 `v-slot="{ control }"` 取得属性，在输入控件上使用 `v-bind="control"`。`error` 优先于 `hint`，`reserve-feedback` 可预留反馈高度 |
| 独立按钮和链接 | `.public-button` | 主操作可加 `.public-button--dark` 或 `.public-button--gold` |
| 搜索面板和咨询弹窗 | [PublicDialog](../frontend/components/PublicDialog.vue) | 传 `id`、`title` 和 `v-model:open`。传入 `anchor` 元素时桌面贴近入口、宽度不超过 767px 时从底部打开。省略 `anchor` 时居中 |

两类选择器都使用 `{ value, label }`，`value` 保持字符串或数字类型。`PublicSearchSelect` 只在给定列表中按标签和值做本地匹配，重新打开时清空搜索词。模型值为 `''` 时显示占位提示。业务请求、筛选条件和校验由页面负责，参考[咨询表单](../frontend/pages/contact.vue)。

`.public-control` 使用 1px 边框，聚焦或展开时向内加粗。字段出错时保留红色边框和错误说明。`PublicFormField` 提供的 `control` 已包含样式、必填状态和无障碍属性。

## 项目对比

- 列表和类目页通过 [ProjectComparisonTray](../frontend/components/ProjectComparisonTray.vue) 展示选择。[useProjectComparison](../frontend/composables/useProjectComparison.ts) 按 slug 维护最多两个项目，选满后给出“去对比”链接。
- `/compare?a=slug-a&b=slug-b` 与旧地址 `/compare/[a]-vs-[b]` 共用 [ProjectComparison](../frontend/components/project/Comparison.vue)。两个项目不同且均已选定时才请求对比。交换和复制链接使用查询参数，列顺序跟随当前选择。
- 详情页内嵌对比由 `compare_config.compare_with` 驱动，至少配置两个项目才显示。改动对比表或选择器后，同时验收两种对比页入口和详情页的移动端维度切换。

## 交互和过渡

沿用 [variables.css](../frontend/assets/css/variables.css) 的 `--public-motion-fast`、`--public-motion-medium`、`--public-motion-slow` 和 [global.css](../frontend/assets/css/global.css) 中的共享样式。进入用 `ease-out`，退出用 `ease-in`。原生选项菜单沿用浏览器交互。

| 交互 | 时长 | 过渡 |
| --- | --- | --- |
| 聚焦、按下、选中、校验 | 即时 | 立即显示状态 |
| 悬停 | 150ms | 颜色、边框或阴影 |
| 桌面锚定弹层、导航下拉、桌面对比栏 | 进入 200ms，退出 150ms | 淡入淡出与小幅位移 |
| 居中弹窗、移动底部弹层、移动导航和移动对比栏 | 进入 250ms，退出 200ms | 面板沿打开方向运动，有遮罩时同步过渡 |
| FAQ、项目类型目录和移动导航子菜单 | 200ms | `.public-disclosure` 切换 `.is-expanded`，内容放在 `.public-disclosure__body` 内 |
| 前台页面切换 | 150ms | 新页面淡入，筛选和分页局部更新 |

[默认布局](../frontend/layouts/default.vue) 负责背景滚动锁和移动底栏空间。验收时在桌面和手机宽度实际触发交互，检查打开、过渡中和关闭状态。用键盘验证方向键选择、Esc 关闭和焦点恢复，确认收起或退出中的控件不会继续获得焦点。再检查固定页头、底栏遮挡、快速开关及减少动态效果模式。
