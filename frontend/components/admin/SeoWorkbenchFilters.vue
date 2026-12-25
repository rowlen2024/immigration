<template>
  <section aria-label="全局统计和筛选" class="workbench-filters">
    <template v-if="hasReviews">
      <div class="stats" role="group" aria-label="审查状态">
        <button v-for="item in states" :key="item.value" type="button" :aria-pressed="filters.state === item.value"
          :disabled="disabled" @click="setState(item.value)">
          <span>{{ item.label }}</span>
          <strong>{{ item.count }}</strong>
        </button>
      </div>
      <div class="completion">
        <span>审查进度</span>
        <progress :value="summary.approved" :max="summary.all || 1" aria-label="审查进度" />
        <strong>{{ percent }}%</strong>
      </div>
    </template>
    <div v-else class="count">
      {{ source ? '全部已发布' : '全站检查' }} <strong>{{ summary.all }}</strong> 条
      <span v-if="!source && canReview">在「页面与新闻」中查看审查进度和已通过文章。</span>
    </div>
    <form class="filters" @submit.prevent="update({})">
      <div class="search">
        <el-input v-model="keyword" placeholder="搜索 ID、标题、名称或路径" aria-label="站内搜索" :maxlength="256"
          :disabled="disabled" clearable @clear="update({ keyword: '' })" />
        <el-button native-type="submit" type="primary" :disabled="disabled">搜索</el-button>
      </div>
      <el-select v-if="!source || source === 'page'" :model-value="filters.kind" aria-label="页面类型" placeholder="全部类型"
        clearable :disabled="disabled" @change="update({ kind: $event || '' })">
        <el-option v-for="kind in kinds" :key="kind" :value="kind" :label="names[kind]" />
      </el-select>
      <el-select v-if="hasReviews" :model-value="filters.reasons" multiple
        aria-label="复查原因" placeholder="复查原因" :disabled="disabled || filters.state === 'approved'"
        @change="update({ reasons: $event })">
        <template #tag><span v-if="filters.reasons.length">复查原因 · {{ filters.reasons.length }}</span></template>
        <el-option v-for="(label, key) in reviewNames" :key="key" :value="key" :label="label">
          <span>{{ label }}</span><span class="quantity">{{ summary.reasons?.[key] || 0 }}</span>
        </el-option>
        <template #footer><small>未审查包含历史上没有留下完整记录的文章。</small></template>
      </el-select>
      <el-select :model-value="filters.issues" multiple :disabled="disabled"
        aria-label="SEO 检查结果" placeholder="SEO 检查结果" @change="update({ issues: $event })">
        <template #tag><span v-if="filters.issues.length">SEO 结果 · {{ filters.issues.length }}</span></template>
        <el-option-group v-for="(items, group) in checks" :key="group" :label="group">
          <el-option v-for="item in items" :key="item" :value="item" :label="item">
            <span>{{ item }}</span><span class="quantity">{{ summary.issues[item] || 0 }}</span>
          </el-option>
        </el-option-group>
        <template #footer><small>按来源统计，同篇可命中多项</small></template>
      </el-select>
      <el-select :model-value="filters.indexable" clearable aria-label="收录状态" placeholder="收录状态"
        :disabled="disabled" @change="update({ indexable: $event || '' })">
        <template v-for="(label, value) in indexing" :key="value">
          <el-option v-if="value !== 'unknown' || !source || source === 'category'" :value="value" :label="label" />
        </template>
      </el-select>
      <div class="results">
        <strong v-if="!loading" role="status">共匹配 {{ total }} 条 · 第 {{ page }} 页</strong>
        <el-tag v-if="scoped" :closable="!disabled" @close="emit('change', filters, true)">来自搜索表现</el-tag>
        <el-tag v-for="tag in tags" :key="tag.label" :closable="!disabled" @close="update(tag.clear)">
          {{ tag.label }}
        </el-tag>
        <el-button v-if="!loading && !total && filters.state && tags.length > 1" type="primary" link :disabled="disabled"
          @click="emit('change', { ...emptyFilters(), state: filters.state }, true)">清除其他筛选</el-button>
      </div>
      <el-button :disabled="disabled" @click="emit('change', emptyFilters(), true)">重置</el-button>
    </form>
    <p v-if="filters.issues.some(issue => issue.includes('回退'))">
      内容回退使用正文或名称补足字段。全站回退使用站点默认文案。
    </p>
  </section>
</template>

<script setup lang="ts">
import type { AuditPage, AuditRow } from '~/utils/seo-audit';
import { emptyFilters, reviewNames, type WorkbenchFilters, type WorkbenchSummary } from '~/utils/seo-review';

const props = defineProps<{
  source?: AuditPage['resource'];
  names: Record<AuditRow['kind'], string>;
  kinds: AuditRow['kind'][];
  canReview: boolean;
  summary: WorkbenchSummary;
  filters: WorkbenchFilters;
  disabled: boolean;
  loading: boolean;
  total: number;
  page: number;
  scoped: boolean;
}>();
const emit = defineEmits<{ change: [filters: WorkbenchFilters, clearScope?: boolean] }>();

const indexing = { true: '可收录', false: '不收录', unknown: '待核实' };
const checks = {
  字段缺失: ['标题缺失', '描述缺失'],
  重复与相似: ['标题重复', '标题相似', '描述重复'],
  文案回退: ['内容回退', '全站回退'],
  其他: ['无异常'],
};
const keyword = ref(props.filters.keyword);
watch(() => props.filters, next => { keyword.value = next.keyword; });
const hasReviews = computed(() => props.source === 'page' && props.canReview
  && props.summary.approved !== undefined && props.summary.pending !== undefined);
const percent = computed(() => props.summary.all ? Number(((props.summary.approved || 0) * 100 / props.summary.all).toFixed(2)) : 0);
const states = computed(() => [
  { value: '', label: '全部已发布', count: props.summary.all },
  { value: 'pending', label: '待复查', count: props.summary.pending },
  { value: 'approved', label: '已审查通过', count: props.summary.approved },
] as const);
const tags = computed(() => {
  const f = props.filters;
  const items: { label: string; clear: Partial<WorkbenchFilters> }[] = [];
  if (f.focusId) items.push({ label: '政策影响清单 · 文章 #' + f.focusId, clear: { focusId: undefined } });
  if (f.state) items.push({ label: states.value.find(item => item.value === f.state)!.label, clear: { state: '' } });
  if (f.keyword) items.push({ label: '搜索「' + f.keyword + '」', clear: { keyword: '' } });
  if (f.kind) items.push({ label: props.names[f.kind], clear: { kind: '' } });
  for (const key of f.reasons) items.push({ label: reviewNames[key], clear: { reasons: f.reasons.filter(v => v !== key) } });
  for (const issue of f.issues) items.push({ label: issue, clear: { issues: f.issues.filter(v => v !== issue) } });
  if (f.indexable) items.push({ label: indexing[f.indexable], clear: { indexable: '' } });
  return items;
});

function update(patch: Partial<WorkbenchFilters>) {
  if (!props.disabled) emit('change', { ...props.filters, keyword: keyword.value.trim(), ...patch });
}

/** 切换状态解除指定文章定位，只有待办原因与已通过互斥。 */
function setState(state: WorkbenchFilters['state']) {
  update({ state, focusId: undefined, reasons: state === 'pending' ? props.filters.reasons : [] });
}
</script>

<style scoped>
.workbench-filters { container-type: inline-size; padding: 16px; margin-bottom: 12px; background: #fff; border: 1px solid #e0e7ef; border-radius: 12px; font-size: 14px; }
.stats { display: grid; grid-template-columns: repeat(3, minmax(0,1fr)); gap: 12px; }
.stats button { display: flex; align-items: center; justify-content: space-between; gap: 6px; padding: 12px 18px; font: inherit; color: #46596c; background: #f6f8fb; border: 1px solid transparent; border-radius: 8px; cursor: pointer; }
.stats button:hover:not(:disabled), .stats button[aria-pressed=true] { color: #115e57; background: #edf9f6; border-color: #339481; }
.stats button:disabled { cursor: wait; }
.stats strong, .count strong { font-size: 24px; color: #19394a; line-height: 1.25; font-variant-numeric: tabular-nums; }
.stats button[aria-pressed=true] strong { color: #126c60; }
.count { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
.completion { display: flex; align-items: center; gap: 12px; margin-top: 12px; }
.completion, .count span, p, small { font-size: 13px; color: #576d7e; }
.completion strong { color: #11675f; font-variant-numeric: tabular-nums; }
progress { flex: 1; min-width: 0; height: 8px; border: none; border-radius: 4px; overflow: hidden; accent-color: #148171; }
progress::-webkit-progress-bar { background: #e6edf1; }
progress::-webkit-progress-value { background: #148171; }
.filters, .results, .search { display: flex; align-items: center; gap: 10px; }
.filters, .results { flex-wrap: wrap; }
.filters { margin-top: 16px; }
.search { flex: 1 1 325px; min-width: 0; }
.filters .el-select { flex: 1 1 148px; min-width: 0; }
.quantity { float: right; color: #53677b; margin-left: 16px; font-variant-numeric: tabular-nums; }
.results { flex: 1 1 100%; order: 1; min-width: 0; min-height: 22px; gap: 6px; font-size: 13px; color: #41566a; }
.results strong { margin-right: 6px; }
.results .el-tag { max-width: 100%; }
.results :deep(.el-tag__content) { overflow: hidden; white-space: nowrap; text-overflow: ellipsis; }
@media (max-width: 760px) {
  .workbench-filters { padding: 10px; }
  .stats { gap: 6px; }
  .stats button { flex-direction: column; padding: 8px 1px; font-size: 12px; }
  .stats strong { font-size: 21px; }
}
@container (max-width: 1010px) {
  .search { flex-basis: 100%; }
}
@container (max-width: 710px) {
  .results { order: 0; flex: 1 1 0; }
  .filters .el-select { flex-basis: calc(50% - 6px); }
}
</style>
