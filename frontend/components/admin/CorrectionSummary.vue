<template>
  <span v-if="summary" class="correction-summary">
    <span v-if="summary.suggestions" class="suggestions" :class="{ available: (article || task)?.count }">{{ summary.suggestions }}</span>
    <span class="check-state" :class="summary.state">{{ summary.label }}</span>
  </span>
</template>

<script setup lang="ts">
import { correctionFilters, correctionStates, correctionSummary, type ArticleCorrection, type CorrectionTask } from '~/utils/ai-corrections';

/** 工作台和编辑器共用的纠错摘要。 */
const props = defineProps<{
  /** 当前任务，文章尚未发起核查时为空。 */
  task?: CorrectionTask;
  article?: ArticleCorrection;
  /** 编辑器或工作台打开的底稿版本。 */
  revision?: string;
}>();

/** 按正在查看的底稿计算可展示的建议和核查状态。 */
const summary = computed(() => {
  const item = props.article;
  if (!item) return props.task && correctionSummary(props.task, props.revision);
  const ready = item.state === 'completed' || item.state === 'partial';
  return {
    state: item.state,
    label: item.state === 'active' && item.status ? correctionStates[item.status] : correctionFilters[item.state],
    suggestions: ready ? (item.count ? item.count + ' 处修改建议' : '暂无修改建议') : '',
  };
});
</script>

<style scoped>
.correction-summary { display: inline-flex; align-items: center; flex-wrap: wrap; gap: 5px 10px; vertical-align: middle; }
.suggestions { font-size: 14px; line-height: 1.5; color: #516b7b; }
.available { font-weight: 600; color: #174875; }
.check-state { padding: 2px 8px; border-radius: 4px; font-size: 12px; line-height: 1.5; color: #465d70; background: #edf2f6; }
.completed { color: #086350; background: #e5f6ef; }
.partial, .outdated { color: #874318; background: #fff0d9; }
.failed, .recheck { color: #9a352b; background: #ffebe8; }
.queued, .running, .active { color: #175883; background: #e6f2fc; }
</style>
