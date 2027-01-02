<template>
  <el-drawer
    v-model="visible"
    title="关联项目"
    size="min(640px, 100%)"
    :show-close="!saving"
    :close-on-click-modal="!saving"
    :close-on-press-escape="!saving"
    @closed="$emit('closed')"
  >
    <div class="news-title">{{ news.title }}</div>
    <PaginatedMultiSelect
      v-if="canWrite"
      :key="pickerVersion"
      v-model="selected"
      :load-options="loadOptions"
      :disabled="saving"
      class="admin-full-width"
      placeholder="搜索未关联的项目，可跨页多选"
      empty-text="没有匹配的未关联项目"
      aria-label="选择关联项目"
    >
      <template #label="{ label, value }">{{ names.get(value) || label }}</template>
    </PaginatedMultiSelect>

    <el-tabs v-model="tab" class="project-tabs">
      <el-tab-pane label="已关联项目" name="linked" :disabled="saving" />
      <el-tab-pane v-if="canWrite" label="可关联项目" name="available" :disabled="saving" />
    </el-tabs>
    <el-alert v-if="loadFailed" type="error" :closable="false">
      项目加载失败
      <el-button link type="primary" :disabled="saving" @click="loadList(page)">重试</el-button>
    </el-alert>
    <AdminTableShell v-else :loading="loading">
      <el-table
        :data="projects"
        row-key="id"
        :empty-text="isLinked ? '暂无关联项目' : '暂无可关联项目'"
      >
        <el-table-column v-if="!isLinked && canWrite" width="48">
          <template #header>
            <el-checkbox
              aria-label="全选本页未关联项目"
              :model-value="pageIds.length > 0 && pickedCount === pageIds.length"
              :indeterminate="pickedCount > 0 && pickedCount < pageIds.length"
              :disabled="loading || saving || !pageIds.length"
              @change="togglePage"
            />
          </template>
          <template #default="{ row }">
            <el-checkbox
              :aria-label="`选择 ${row.name}`"
              :model-value="selected.includes(row.id)"
              :disabled="saving"
              @change="toggle(row.id)"
            />
          </template>
        </el-table-column>
        <el-table-column label="项目名称" min-width="145">
          <template #default="{ row }">
            <div class="admin-row-title">{{ row.name }}</div>
            <div class="admin-row-meta">/projects/{{ row.slug }}</div>
          </template>
        </el-table-column>
        <el-table-column label="发布状态" width="100">
          <template #default="{ row }">
            <span :class="['status-pill', row.status === 1 ? 'published' : 'draft']">
              {{ row.status === 1 ? '已发布' : '草稿' }}
            </span>
          </template>
        </el-table-column>
        <el-table-column v-if="isLinked && canWrite" label="操作" width="80" fixed="right">
          <template #default="{ row }">
            <el-popconfirm
              :title="`确定解除与「${row.name}」的关联？`"
              width="240"
              confirm-button-text="移除"
              cancel-button-text="取消"
              @confirm="removeProject(row.id)"
            >
              <template #reference>
                <el-button
                  link
                  type="danger"
                  :loading="removingId === row.id"
                  :disabled="saving"
                >移除</el-button>
              </template>
            </el-popconfirm>
          </template>
        </el-table-column>
      </el-table>
    </AdminTableShell>
    <template #footer>
      <el-pagination
        v-if="total > pageSize"
        class="project-pagination"
        :current-page="page"
        :page-size="pageSize"
        :total="total"
        :pager-count="5"
        :disabled="loading || saving"
        layout="slot, prev, pager, next"
        size="small"
        @update:current-page="loadList"
      >
        <span>共 {{ total }} 项</span>
      </el-pagination>
      <div class="admin-drawer-footer">
        <span v-if="canWrite" class="selection-count" aria-live="polite">待关联 {{ selected.length }} 项</span>
        <el-button :disabled="saving" @click="visible = false">{{ selected.length ? '取消' : '关闭' }}</el-button>
        <el-button v-if="canWrite" type="primary" :loading="linking" :disabled="saving || !selected.length" @click="save">
          确认关联
        </el-button>
      </div>
    </template>
  </el-drawer>
</template>

<script setup lang="ts">
import PaginatedMultiSelect from '~/components/admin/PaginatedMultiSelect.vue';
import type { PaginatedSelectRequest, PaginatedSelectResult } from '~/types/paginated-select';

interface ProjectOption {
  id: number;
  name: string;
  slug: string;
  status: number;
}

const props = defineProps<{
  news: { id: string | number; title: string };
  canWrite: boolean;
}>();
defineEmits<{ closed: [] }>();

const api = useApi();
const notify = useNotify();
const endpoint = `/admin/pages/${props.news.id}/projects`;
const visible = ref(true);
const loading = ref(false);
const loadFailed = ref(false);
const linking = ref(false);
const removingId = ref<number | null>(null);
const saving = computed(() => linking.value || removingId.value !== null);
const tab = ref('linked');
const isLinked = computed(() => tab.value === 'linked');
const pageSize = 20;
const page = ref(1);
const total = ref(0);
const projects = ref<ProjectOption[]>([]);
const names = reactive(new Map<number, string>());
const selected = ref<number[]>([]);
const pageIds = computed(() => projects.value.map(item => item.id));
const pickedCount = computed(() => pageIds.value.filter(id => selected.value.includes(id)).length);
const pickerVersion = ref(0);

const toggle = (id: number) => {
  selected.value = selected.value.includes(id)
    ? selected.value.filter(value => value !== id)
    : [...selected.value, id];
};

const togglePage = () => {
  const otherPages = selected.value.filter(id => !pageIds.value.includes(id));
  selected.value = pickedCount.value === pageIds.value.length ? otherPages : [...otherPages, ...pageIds.value];
};

const controller = new AbortController();
const fetchProjects = async (linked: boolean, page: number, perPage: number, name = '') => {
  const data = await api<{ items: ProjectOption[]; total: number }>(endpoint, {
    query: { linked, page, per_page: perPage, name },
    signal: controller.signal,
  });
  for (const item of data.items) names.set(item.id, item.name);
  return data;
};

const loadOptions = async ({ page, perPage, keyword }: PaginatedSelectRequest): Promise<PaginatedSelectResult<number>> => {
  const data = await fetchProjects(false, page, perPage, keyword);
  return { items: data.items.map(item => ({ value: item.id, label: item.name })), total: data.total };
};

let listRequest = 0;
const loadList = async (target: number) => {
  const request = ++listRequest;
  page.value = target;
  projects.value = [];
  loading.value = true;
  loadFailed.value = false;
  try {
    const data = await fetchProjects(isLinked.value, target, pageSize);
    if (request !== listRequest) return;
    projects.value = data.items;
    total.value = data.total;
  } catch {
    if (request === listRequest) loadFailed.value = true;
  } finally {
    if (request === listRequest) loading.value = false;
  }
};

const save = async () => {
  if (!props.canWrite || saving.value || !selected.value.length) return;
  linking.value = true;
  try {
    await api(endpoint, { method: 'POST', body: { project_ids: [...selected.value] } });
    if (!visible.value) return;
    notify.success(`已关联 ${selected.value.length} 个项目`);
    selected.value = [];
    // 已提交的项目不能继续出现在选择器缓存的候选页中。
    pickerVersion.value++;
    if (isLinked.value) await loadList(1);
    else tab.value = 'linked';
  } catch (err) {
    notify.error(err, '关联项目失败');
  } finally {
    linking.value = false;
  }
};

const removeProject = async (projectId: number) => {
  if (!props.canWrite || !isLinked.value || saving.value) return;
  removingId.value = projectId;
  try {
    await api(`/admin/projects/${projectId}/news/${props.news.id}`, { method: 'DELETE' });
    if (!visible.value) return;
    notify.success('已解除关联');
    // 刷新候选项，保留尚未提交的跨页选择。
    pickerVersion.value++;
    const target = projects.value.length === 1 && page.value > 1 ? page.value - 1 : page.value;
    await loadList(target);
  } catch (err) {
    notify.error(err, '解除关联失败');
  } finally {
    removingId.value = null;
  }
};

watch(tab, () => {
  total.value = 0;
  loadList(1);
});
onMounted(() => loadList(1));
onBeforeUnmount(() => {
  listRequest++;
  controller.abort();
});
</script>

<style scoped>
.news-title {
  margin-bottom: 16px;
  color: var(--color-text);
  font-weight: 600;
  overflow-wrap: anywhere;
}

.project-tabs {
  margin-top: 12px;
}

.project-pagination {
  justify-content: center;
  flex-wrap: wrap;
  margin-bottom: 16px;
}

.selection-count {
  margin-right: auto;
  align-self: center;
  color: var(--color-text-secondary);
  font-size: 14px;
}
</style>
