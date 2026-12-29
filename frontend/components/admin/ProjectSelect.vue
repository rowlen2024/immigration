<template>
  <PaginatedMultiSelect
    v-bind="$attrs"
    v-model="selected"
    :single="true"
    :disabled="!canRead"
    :load-options="loadOptions"
    empty-text="未找到匹配的项目"
  >
    <template #label="{ value, label }">{{ labels.get(value) ?? label }}</template>
  </PaginatedMultiSelect>
  <slot v-if="selected !== null && paths.has(selected)" :slug="paths.get(selected)" />
</template>

<script setup lang="ts" generic="K extends 'id' | 'slug'">
import PaginatedMultiSelect from '~/components/admin/PaginatedMultiSelect.vue';
import type { PaginatedSelectRequest, PaginatedSelectResult } from '~/types/paginated-select';

defineOptions({ inheritAttrs: false });

/** 后台项目选项，包含已下架但尚未删除的项目。 */
interface ProjectOption {
  /** 项目编号，供案例、问答和导航关联。 */
  id: number;
  /** 项目路径，供轮播关联和导航预览。 */
  slug: string;
  /** 项目展示名称。 */
  name: string;
}

/** 按使用场景保留原始关联键和回显内容。 */
const props = defineProps<{
  /** 保存时使用的项目字段。 */
  valueKey: K;
  /** 已由编辑行提供的项目名称。 */
  initialName?: string;
  /** 导航同时展示和检索项目路径。 */
  showPath?: boolean;
}>();

/** 当前表单选中的项目编号或路径。 */
const selected = defineModel<ProjectOption[K] | null>({ required: true });
/** 在当前选择器生命周期内保存已加载的名称，翻页不会清除已选项。 */
const labels = shallowReactive(new Map<ProjectOption[K], string>());
/** 导航预览按当前编号取路径，切换项目时不会沿用上一条。 */
const paths = shallowReactive(new Map<ProjectOption[K], string>());
/** 后台选项接口使用独立的项目读取权限。 */
const { hasPermission } = usePermissions();
/** 无读取权限时保留表单原值。 */
const canRead = computed(() => hasPermission('projects:read'));
/** 选项接口返回解包后的单页结果。 */
const api = useApi();
/** 回显加载失败时提示编辑人员，仍可展开重试。 */
const notify = useNotify();

/** 将本页项目映射为单选项，并保留跨页回显所需信息。 */
function option(item: ProjectOption) {
  const value = item[props.valueKey];
  const label = props.showPath ? `${item.name} (/${item.slug})` : item.name;
  labels.set(value, label);
  if (props.showPath) paths.set(value, item.slug);
  return {
    value,
    label,
  };
}

/** 展开、翻页或搜索时只读取目标页。 */
async function loadOptions(request: PaginatedSelectRequest): Promise<PaginatedSelectResult<ProjectOption[K]>> {
  const data = await api<{ items: ProjectOption[]; total: number }>('/admin/projects/options', {
    query: {
      page: request.page,
      per_page: request.perPage,
      [props.showPath ? 'keyword' : 'name']: request.keyword,
    },
  });
  return {
    items: data.items.map(option),
    total: data.total,
  };
}

// 案例和问答已有名称。导航和轮播只有关联键，按原值定位一项，不翻查前面的页。
if (selected.value !== null && props.initialName) labels.set(selected.value, props.initialName);
watch([selected, canRead], async ([value, allowed], _, onCleanup) => {
  if (!allowed || value === null || labels.has(value)) return;
  let current = true;
  onCleanup(() => { current = false; });
  try {
    const data = await api<{ items: ProjectOption[] }>('/admin/projects/options', {
      query: {
        page: 1,
        per_page: 1,
        [props.valueKey]: value,
      },
    });
    if (current && data.items.length) option(data.items[0]);
  } catch (error) {
    if (current) notify.error(error, '加载关联项目失败');
  }
}, { immediate: true });
</script>
