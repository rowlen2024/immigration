<template>
  <section aria-label="全局统计和筛选" class="workbench-filters">
    <div class="count">
      全站检查 <strong>{{ summary.all }}</strong> 条
      <div v-if="progress" class="progress" role="group" aria-label="我的政策纠错进度">
        <span>我的纠错 · 今日已核查 <b>{{ progress.today }}</b> 篇</span>
        <el-button v-for="key in quick" :key="key" size="small" :disabled="disabled"
          :type="filters.correction === key ? 'primary' : 'default'" :aria-pressed="filters.correction === key"
          @click="update({ correction: filters.correction === key ? undefined : key })">
          {{ correctionFilters[key] }} {{ progress[key] ?? 0 }} 篇
        </el-button>
        <el-button link type="primary" :disabled="disabled" @click="emit('refresh')">刷新进度</el-button>
      </div>
    </div>
    <form class="filters" @submit.prevent="update({})">
      <div class="search">
        <el-input v-model="keyword" placeholder="搜索 ID、标题、名称或路径" aria-label="站内搜索" :maxlength="256"
          :disabled="disabled" clearable @clear="update({ keyword: '' })" />
        <el-button native-type="submit" type="primary" :disabled="disabled">搜索</el-button>
      </div>
      <el-select :model-value="filters.kind" aria-label="页面类型" placeholder="全部类型"
        clearable :disabled="disabled" @change="update({ kind: $event || '' })">
        <el-option v-for="kind in kinds" :key="kind" :value="kind" :label="names[kind]" />
      </el-select>
      <el-select :model-value="filters.issues" multiple :disabled="disabled"
        aria-label="SEO 检查结果" placeholder="SEO 检查结果" @change="update({ issues: $event })">
        <template #tag><span v-if="filters.issues.length">SEO 结果 · {{ filters.issues.length }}</span></template>
        <el-option-group v-for="(items, group) in checks" :key="group" :label="group">
          <el-option v-for="item in items" :key="item" :value="item" :label="item">
            <span>{{ item }}</span><span class="quantity">{{ summary.issues[item] || 0 }}</span>
          </el-option>
        </el-option-group>
        <template #footer><small>按全站统计，同篇可命中多项</small></template>
      </el-select>
      <el-select :model-value="filters.indexable" clearable aria-label="收录状态" placeholder="收录状态"
        :disabled="disabled" @change="update({ indexable: $event || '' })">
        <template v-for="(label, value) in indexing" :key="value">
          <el-option :value="value" :label="label" />
        </template>
      </el-select>
      <el-select v-if="progress" :model-value="filters.correction" clearable aria-label="政策核查结果" placeholder="政策核查结果"
        :disabled="disabled" @change="update({ correction: $event || undefined })">
        <el-option v-for="(label, value) in correctionFilters" :key="value" :value="value" :label="label" />
        <template #footer><small>按本人最新任务筛选已发布文章</small></template>
      </el-select>
      <el-select v-if="progress" :model-value="filters.handling" clearable aria-label="建议处理状态" placeholder="建议处理状态"
        :disabled="disabled" @change="update({ handling: $event || undefined })">
        <el-option v-for="(label, value) in handlingFilters" :key="value" :value="value" :label="label">
          {{ label }} <span class="quantity">{{ progress.handling?.[value] || 0 }}</span>
        </el-option>
        <template #footer><small>按本人最新报告统计，可与核查结果组合筛选</small></template>
      </el-select>
      <div class="results">
        <strong v-if="!loading" role="status">共匹配 {{ total }} 条 · 第 {{ page }} 页</strong>
        <el-tag v-if="scoped" :closable="!disabled" @close="emit('change', filters, true)">来自搜索表现</el-tag>
        <el-tag v-for="tag in tags" :key="tag.label" :closable="!disabled" @close="update(tag.clear)">
          {{ tag.label }}
        </el-tag>
      </div>
      <el-button :disabled="disabled" @click="emit('change', emptyFilters(), true)">重置</el-button>
    </form>
    <p v-if="filters.correction === 'recheck'">最新任务失败、已取消或已过期，未生成报告。</p>
    <p v-if="filters.correction === 'partial'">勾选需要重查的受限文章，每批最多 20 篇。重查将使用最新保存稿和生效技能。</p>
    <p v-if="filters.issues.some(issue => issue.includes('回退'))">
      内容回退使用正文或名称补足字段。全站回退使用站点默认文案。
    </p>
  </section>
</template>

<script setup lang="ts">
import { emptyFilters, type WorkbenchFilters, type WorkbenchSummary } from '~/utils/seo-review';
import { handlingFilters, correctionFilters, type CorrectionProgress } from '~/utils/ai-corrections';

const props = defineProps<{
  names: Record<Exclude<WorkbenchFilters['kind'], ''>, string>;
  kinds: Exclude<WorkbenchFilters['kind'], ''>[];
  summary: WorkbenchSummary;
  progress?: CorrectionProgress;
  filters: WorkbenchFilters;
  disabled: boolean;
  loading: boolean;
  total: number;
  page: number;
  scoped: boolean;
}>();
/** 提交 SEO 筛选，并可同时取消搜索表现的范围限制。 */
const emit = defineEmits<{ change: [filters: WorkbenchFilters, clearScope?: boolean]; refresh: [] }>();
const quick = ['active', 'partial', 'recheck'] as const;

const indexing = { true: '可收录', false: '不收录' };
const checks = {
  字段缺失: ['标题缺失', '描述缺失'],
  重复与相似: ['标题重复', '标题相似', '描述重复'],
  文案回退: ['内容回退', '全站回退'],
  其他: ['不收录', '无异常'],
};
const keyword = ref(props.filters.keyword);
watch(() => props.filters, next => { keyword.value = next.keyword; });
const tags = computed(() => {
  const f = props.filters;
  const items: { label: string; clear: Partial<WorkbenchFilters> }[] = [];
  if (f.focusId) items.push({ label: '政策影响清单 · 文章 #' + f.focusId, clear: { focusId: undefined } });
  if (f.keyword) items.push({ label: '搜索「' + f.keyword + '」', clear: { keyword: '' } });
  if (f.kind) items.push({ label: props.names[f.kind], clear: { kind: '' } });
  for (const issue of f.issues) items.push({ label: issue, clear: { issues: f.issues.filter(v => v !== issue) } });
  if (f.indexable) items.push({ label: indexing[f.indexable], clear: { indexable: '' } });
  if (f.handling) items.push({ label: '建议 · ' + handlingFilters[f.handling], clear: { handling: undefined } });
  if (f.correction) items.push({ label: '纠错 · ' + correctionFilters[f.correction], clear: { correction: undefined } });
  return items;
});

function update(patch: Partial<WorkbenchFilters>) {
  if (!props.disabled) emit('change', { ...props.filters, keyword: keyword.value.trim(), ...patch });
}
</script>

<style scoped>
.workbench-filters { container-type: inline-size; padding: 16px; margin-bottom: 12px; background: #fff; border: 1px solid #e0e7ef; border-radius: 12px; font-size: 14px; }
.count strong { font-size: 24px; color: #19394a; line-height: 1.25; font-variant-numeric: tabular-nums; }
.count { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
.progress { display: flex; align-items: center; gap: 6px 10px; flex-wrap: wrap; margin-left: auto; font-size: 13px; color: #41566a; }
.progress b { color: #086957; font-variant-numeric: tabular-nums; }
.progress .el-button { margin: 0; }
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
}
@container (max-width: 1010px) {
  .search { flex-basis: 100%; }
}
@container (max-width: 710px) {
  .progress { flex-basis: 100%; }
  .progress span { flex-basis: 100%; }
  .filters .el-select { flex-basis: calc(50% - 6px); }
}
</style>
