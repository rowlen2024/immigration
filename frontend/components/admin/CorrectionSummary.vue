<template>
  <span v-if="summary" class="correction-summary">
    <span v-if="summary.suggestions" class="suggestions" :class="{ available: (article || task)?.count }">{{ summary.suggestions }}</span>
    <span class="check-state" :class="summary.state">
      <span>{{ summary.label }}</span><span v-if="article?.status === 'partial' && article.stage"> · {{ article.stage }}</span>
    </span>
  </span>
</template>

<script setup lang="ts">
import { correctionSummary, type ArticleCorrection, type CorrectionTask } from '~/utils/ai-corrections';

/** 工作台和编辑器共用的纠错摘要。 */
const props = defineProps<{
  /** 当前任务，文章尚未发起核查时为空。 */
  task?: CorrectionTask;
  article?: ArticleCorrection;
}>();

const summary = computed(() => {
  const item = props.article || props.task;
  return item && correctionSummary(item);
});
</script>

<style scoped>
.correction-summary { display: inline-flex; align-items: center; flex-wrap: wrap; gap: 5px 10px; vertical-align: middle; }
.suggestions { font-size: 14px; line-height: 1.5; color: #516b7b; }
.available { font-weight: 600; color: #174875; }
.check-state { padding: 2px 8px; border-radius: 4px; font-size: 12px; line-height: 1.5; color: #465d70; background: #edf2f6; }
.completed { color: #086350; background: #e5f6ef; }
.partial, .expired { color: #874318; background: #fff0d9; }
.failed { color: #9a352b; background: #ffebe8; }
.queued, .running, .active { color: #175883; background: #e6f2fc; }
</style>
