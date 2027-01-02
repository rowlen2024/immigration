<template>
  <div>
    <AdminPageHeader title="操作日志" description="保留最近 3 个月的后台操作记录。" />
    <AdminEmptyState v-if="!loaded" title="正在核对权限" action-label="重新检查" @action="loadPermissions" />
    <AdminEmptyState v-else-if="!canRead" title="无权查看操作日志" />
    <template v-else>
      <AdminToolbar>
        <form class="log-filters" @submit.prevent="search">
          <el-date-picker v-model="start" type="date" placeholder="开始日期" aria-label="开始日期" />
          <el-date-picker v-model="end" type="date" placeholder="结束日期" aria-label="结束日期" />
          <el-input v-model.trim="filters.operator" placeholder="操作人账号或编号" maxlength="64" clearable />
          <el-input v-model.trim="filters.keyword" placeholder="操作对象、编号或 IP" maxlength="128" clearable />
          <el-select v-model="filters.module" placeholder="操作模块" clearable>
            <el-option v-for="(label, key) in modules" :key="key" :label="label" :value="key" />
          </el-select>
          <el-select v-model="filters.action" placeholder="操作类型" clearable>
            <el-option v-for="(label, key) in actions" :key="key" :label="label" :value="key" />
          </el-select>
          <el-select v-model="filters.result" placeholder="操作结果" clearable>
            <el-option v-for="(label, key) in results" :key="key" :label="label" :value="key" />
          </el-select>
          <div class="log-buttons">
            <el-button type="primary" native-type="submit" :loading="loading">查询</el-button>
            <el-button @click="reset">重置</el-button>
          </div>
        </form>
      </AdminToolbar>

      <AdminEmptyState v-if="failed" title="操作日志加载失败" action-label="重试" @action="loadList(page)" />
      <AdminTableShell v-else :loading="loading">
        <el-table :data="list" row-key="id" empty-text="暂无匹配的操作记录">
          <el-table-column label="操作时间" width="166">
            <template #default="{ row }">{{ formatDateTime(row.created_at) }}</template>
          </el-table-column>
          <el-table-column label="操作人" min-width="108" show-overflow-tooltip>
            <template #default="{ row }">{{ row.operator || (row.operator_id ? '#' + row.operator_id : '未认证') }}</template>
          </el-table-column>
          <el-table-column label="模块" width="126">
            <template #default="{ row }">{{ modules[row.module] || row.module }}</template>
          </el-table-column>
          <el-table-column label="操作" width="120">
            <template #default="{ row }">{{ actions[row.action] || row.action }}</template>
          </el-table-column>
          <el-table-column label="操作对象" min-width="190" show-overflow-tooltip>
            <template #default="{ row }">{{ targetLabel(row) }}</template>
          </el-table-column>
          <el-table-column label="结果" width="96">
            <template #default="{ row }">
              <span class="status-pill" :class="resultStyle[row.result]">{{ results[row.result] || '未知' }}</span>
            </template>
          </el-table-column>
          <el-table-column label="IP 地址" prop="ip" width="142" show-overflow-tooltip>
            <template #default="{ row }">{{ row.ip || '—' }}</template>
          </el-table-column>
          <el-table-column label="客户端" min-width="164" show-overflow-tooltip>
            <template #default="{ row }">{{ row.client || '—' }}</template>
          </el-table-column>
        </el-table>
      </AdminTableShell>
      <div v-if="total > pageSize" class="admin-pagination-wrap">
        <el-pagination :current-page="page" :page-size="pageSize" :total="total" :pager-count="5"
          layout="total, prev, pager, next" @current-change="loadList" />
      </div>
    </template>
  </div>
</template>

<script setup lang="ts">
import { formatDateTime } from '~/utils/date';

definePageMeta({ layout: 'admin', middleware: 'auth' });

interface OperationLog {
  id: number;
  created_at: string;
  operator_id?: number;
  operator: string;
  module: string;
  action: string;
  target_id?: number;
  object: string;
  result: string;
  ip: string;
  client: string;
}

const modules: Record<string, string> = {
  auth: '登录认证', homepage: '首页配置', navigation: '导航管理', pages: '页面管理', media: '媒体库',
  projects: '项目管理', 'project-categories': '项目类目', requirements: '申请条件', 'cost-items': '费用明细',
  'timeline-phases': '办理流程', advantages: '项目优势', testimonials: '客户评价', faqs: 'FAQ 管理',
  cases: '案例管理', lawyers: '律师团队', leads: '咨询管理', users: '用户管理', roles: '角色权限',
  site_settings: '网站设置', ai_settings: 'AI 模型设置', ai_skills: 'AI 技能管理',
};
const actions: Record<string, string> = {
  login: '登录', create: '新增', update: '修改', delete: '删除', password: '修改密码', permissions: '权限调整',
  status: '切换发布状态', unpublish: '下架', seo: '保存 SEO', correction: '保存纠错', sort: '调整排序',
  link: '添加关联', unlink: '解除关联', compare: '修改对比配置', upload: '上传', cleanup: '批量清理',
  draft: '保存草稿', publish: '发布', rollback: '回滚',
};
const results: Record<string, string> = { success: '成功', failed: '失败', partial: '部分成功' };
const resultStyle: Record<string, string> = { success: 'published', failed: 'danger', partial: 'warning' };

function targetLabel(row: OperationLog) {
  const id = row.target_id ? '#' + row.target_id : '';
  if (row.action === 'unlink' || row.action === 'sort') {
    const parent = row.action === 'unlink' ? '项目' : '类目';
    return [(parent + ' ' + id).trim(), row.object].filter(Boolean).join(' · ');
  }
  return [row.object || modules[row.module] || row.module, id].filter(Boolean).join(' ');
}

const { loaded, loadPermissions, hasPermission } = usePermissions();
const canRead = computed(() => loaded.value && hasPermission('operation_logs:read'));
const start = ref<Date | null>(null);
const end = ref<Date | null>(null);
const emptyFilters = { operator: '', module: '', action: '', result: '', keyword: '' };
const filters = ref({ ...emptyFilters });
const list = ref<OperationLog[]>([]);
const total = ref(0);
const page = ref(1);
const pageSize = 20;
const loading = ref(false);
const failed = ref(false);
let query: Record<string, string> = {};
let request = 0;

function search() {
  if (start.value && end.value && start.value > end.value) {
    useNotify().error(null, '开始日期不能晚于结束日期');
    return;
  }
  query = { ...filters.value };
  if (start.value) query.from = start.value.toISOString();
  if (end.value) {
    const next = new Date(end.value);
    next.setDate(next.getDate() + 1);
    query.to = next.toISOString();
  }
  loadList(1);
}

function reset() {
  filters.value = { ...emptyFilters };
  start.value = end.value = null;
  search();
}

async function loadList(current: number) {
  if (!canRead.value) return;
  const id = ++request;
  loading.value = true;
  failed.value = false;
  page.value = current;
  try {
    const data = await useApi()<{ items: OperationLog[]; total: number }>('/admin/operation-logs', {
      query: { ...query, page: current, per_page: pageSize },
    });
    if (id !== request) return;
    list.value = data.items;
    total.value = data.total;
  } catch (err: any) {
    if (id !== request) return;
    list.value = [];
    total.value = 0;
    failed.value = true;
    if (err?.response?.status === 403) await loadPermissions();
  } finally {
    if (id === request) loading.value = false;
  }
}

watch(canRead, (allowed) => {
  if (allowed) reset();
  else {
    request++;
    list.value = [];
    total.value = 0;
  }
}, { immediate: true });
</script>

<style scoped>
:deep(.admin-toolbar-main) { width: 100%; min-width: 0; }
.log-filters {
  display: grid;
  width: 100%;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 12px;
}
.log-filters :deep(.el-date-editor) { width: 100%; }
.log-buttons { display: flex; justify-content: flex-end; }
@media (max-width: 1024px) {
  .log-filters { grid-template-columns: repeat(2, minmax(0, 1fr)); }
}
@media (max-width: 360px) {
  .log-filters { grid-template-columns: minmax(0, 1fr); }
}
@media (max-width: 520px) {
  .admin-pagination-wrap { overflow-x: auto; justify-content: flex-start; }
}
</style>
