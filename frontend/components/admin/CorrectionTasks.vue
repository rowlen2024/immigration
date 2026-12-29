<template>
  <section aria-label="我的纠错任务" class="corrections">
    <div class="line">
      <h3>我的纠错任务</h3>
      <span>今日完成 <b>{{ list?.today ?? '—' }}</b> 篇次</span>
      <span>排队与核查中 <b>{{ list?.active ?? '—' }}</b> 篇次</span>
      <el-button class="refresh" :loading="loading" @click="reload()">刷新任务</el-button>
    </div>
    <p>统计本人创建的任务。可在报告中对比并保存修改，核查不会自动更新文章。任务预算在发送前预占，实际请求次数可能更少。</p>
    <form class="line filters" @submit.prevent="search">
      <el-input v-model="query" placeholder="输入文章编号" aria-label="纠错文章编号" clearable @clear="search" />
      <el-select :model-value="status" clearable aria-label="纠错任务状态" placeholder="全部状态" @change="filter">
        <el-option v-for="(name, key) in correctionStates" :key="key" :value="key" :label="name" />
      </el-select>
      <el-button native-type="submit" type="primary">查询</el-button>
      <span v-if="list">共 {{ list.total }} 条任务</span>
    </form>
    <p v-if="error" role="alert" class="error">{{ error }}</p>
    <p v-else-if="loading && !list" role="status">正在查询…</p>
    <article v-for="task in list?.items" :key="task.id" class="line task">
      <div class="copy">
        <div class="meta">文章 #{{ task.page_id }}　任务 #{{ task.id }}　{{ reviewTime.format(new Date(task.created_at)) }}</div>
        <strong>{{ task.title }}</strong>
        <p v-if="task.error" class="error">{{ task.error }}</p>
        <p v-else-if="inProgress(task) && task.stage">{{ task.stage }}</p>
      </div>
      <div class="summary">
        <CorrectionSummary :task="task" />
        <small>任务预算已用 {{ task.calls }} 次</small>
      </div>
      <el-button type="primary" plain :disabled="disabled"
        @click="emit('open', { pageId: task.page_id, title: task.title, taskId: task.id })">
        {{ inProgress(task) ? '查看进度' : '查看详情' }}
      </el-button>
    </article>
    <AdminEmptyState v-if="list && !list.total" :title="status || pageId ? '没有符合条件的任务' : '还没有政策纠错任务'"
      description="在「站内检查」选择文章，支持单篇或批量纠错。" action-label="去选择文章" @action="emit('browse')" />
    <div v-if="list && list.total > 20" class="admin-pagination-wrap">
      <el-pagination v-model:current-page="page" :page-size="20" :total="list.total" :pager-count="5" layout="prev, pager, next" />
    </div>
  </section>
</template>

<script setup lang="ts">
import { correctionStates, inProgress, type CorrectionTarget, type CorrectionStatus } from '~/utils/ai-corrections';
import { reviewTime } from '~/utils/seo-review';
import CorrectionSummary from './CorrectionSummary.vue';

defineProps<{ disabled: boolean }>();
const emit = defineEmits<{ open: [target: CorrectionTarget]; browse: [] }>();
const api = useCorrections();
const notify = useNotify();
const page = ref(1);
const status = ref<CorrectionStatus>();
const query = ref('');
const pageId = ref<number>();
const { list, error, loading, reload } = useCorrectionList(
  () => api.allowed.value ? [page.value, status.value, pageId.value].join(':') : '',
  () => api.tasks(page.value, status.value, pageId.value), true,
);
function search() {
  const value = query.value.trim().replace(/^#/, '');
  const id = value ? Number(value) : undefined;
  if (value && (!Number.isSafeInteger(id) || !id || id < 1 || !/^\d+$/.test(value))) {
    notify.error(null, '请输入有效的文章编号。');
    return;
  }
  if (pageId.value === id && page.value === 1) void reload();
  pageId.value = id;
  page.value = 1;
}
function filter(next?: CorrectionStatus) {
  status.value = next || undefined;
  page.value = 1;
}
defineExpose({ reload });
</script>

<style scoped>
.corrections { background: #fff; color: #28485b; border-radius: 12px; padding: 18px; font-size: 14px; line-height: 1.6; }
.line { display: flex; flex-wrap: wrap; align-items: center; gap: 10px 16px; }
h3 { font-size: 18px; margin: 0; }
b { color: #086957; }
.refresh { margin-left: auto; }
p, small, .meta { margin: 4px 0; font-size: 13px; color: #516b7b; overflow-wrap: anywhere; }
.filters { margin: 16px 0; }
.filters .el-input, .filters .el-select { width: 172px; }
.task { border-top: 1px solid #dfe7ee; padding: 14px 0; }
.task .copy { flex: 1 1 280px; }
strong { color: #163c53; font-size: 16px; overflow-wrap: anywhere; }
.summary { min-width: 130px; }
.summary small { display: block; }
.error { color: #943f24; }
@media (max-width: 720px) {
  .corrections { padding: 12px; }
  h3, .copy { width: 100%; flex-basis: 100%; }
  .filters .el-input, .filters .el-select { flex: 1 1 112px; }
  .task { justify-content: space-between; }
}
</style>
