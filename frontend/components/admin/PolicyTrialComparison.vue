<template>
  <div class="comparison">
    <p v-if="trial.task_id" class="warning">仅核查历史提取文本，未验证原网页写回。隐藏内容和链接边界可能缺失。</p>
    <details v-if="trial.mode === 'both' && reference">
      <summary>原报告 #{{ reference.id }} 的范围与写回限制（{{ reference.limits.length }}）</summary>
      <p>{{ formatDateTime(reference.created_at) }} · {{ correctionVersion(reference) }} · {{ correctionStates[reference.status] }}</p>
      <p v-if="!reference.limits.length">原报告未记录限制。</p>
      <CorrectionLimits v-else :limits="reference.limits" />
    </details>
    <p class="admin-row-meta">{{ trial.mode === 'both' ? '两版独立核查、按需联网，差异也可能来自取得的证据。' :
      trial.task_id ? '历史报告仅代表当时的审核。对照包含已忽略的建议，两次的范围与限制分别显示。' : '左侧为当前原文，本次仅测试草稿。' }}</p>
    <div class="pair">
      <section v-for="col in columns" :key="col.name" class="side">
        <strong>{{ col.name }}</strong>
        <template v-if="col.status">
          <p>{{ correctionStates[col.status] }}<span v-if="col.result"> · {{ col.result.findings.length }} 条建议</span></p>
          <p v-if="col.side?.result?.proposed != null">模型提出 {{ col.side.result.proposed }} 条 · 最终可用 {{ col.side.result.findings.length }} 条</p>
          <p v-if="col.side" class="admin-row-meta">请求预算 {{ col.side.calls }} / 8 · 已登记 {{ col.side.charged }} 次 · {{ col.side.tokens }} tokens</p>
          <p v-if="col.side?.message">{{ col.side.message }}</p>
          <p v-if="col.history">{{ formatDateTime(col.history.created_at) }} · {{ correctionVersion(col.history) }}</p>
        </template>
        <template v-if="col.result">
          <p v-if="!col.result.findings.length">无最终修改建议</p>
          <details :open="!!col.result.limits.length && !col.result.findings.length">
            <summary>核查范围与限制（{{ col.result.limits.length }}）</summary>
            <p v-if="!col.result.limits.length">未记录限制。</p>
            <CorrectionLimits v-else :limits="col.result.limits" />
          </details>
          <details v-if="col.side?.result?.reviews?.length">
            <summary>进入终审的候选（{{ col.side.result.reviews.length }}）</summary>
            <article v-for="(review, i) in col.side.result.reviews" :key="i">
              <strong>{{ correctionLocation(review.line) }} · {{ actions[review.action] }}</strong>
              <p>{{ review.quote }} → {{ review.fix }}</p>
              <p v-if="review.reason">{{ review.reason }}</p>
            </article>
            <p class="admin-row-meta">终审保留的候选仍可能受替换检查限制，最终建议以段落对照为准。</p>
          </details>
        </template>
      </section>
    </div>
    <template v-if="trial.lines">
      <el-checkbox v-model="changesOnly">仅看任一侧有最终建议的段落</el-checkbox>
      <p v-if="!rows.length">当前没有符合筛选条件的段落。</p>
      <section v-for="row in rows" :key="row.line" class="passage">
        <strong>{{ correctionLocation(row.line) }}</strong>
        <p class="original">{{ row.text }}</p>
        <div class="pair">
          <div v-for="(col, index) in columns" :key="col.name">
            <div class="admin-row-meta">{{ col.name }}</div>
            <p v-if="!col.status && !trial.task_id">{{ row.text }}</p>
            <p v-else-if="!col.result">{{ col.status ? correctionStates[col.status] : '正在读取报告…' }}</p>
            <p v-else-if="!row.edits[index].length" class="admin-row-meta">此段无最终修改建议</p>
            <article v-for="(item, i) in row.edits[index]" :key="i">
              <strong v-if="item.priority">{{ item.priority }}</strong>
              <span v-if="'decision' in item"> · #{{ item.id }} · {{ decisions[item.decision] }}</span>
              <p><del>{{ item.quote }}</del> → <ins>{{ item.fix }}</ins></p>
              <p>{{ item.problem }}</p>
              <p>{{ item.basis }}</p>
              <p v-if="item.boundary"><b>保留原句的风险</b> {{ item.boundary }}</p>
              <blockquote v-for="(source, n) in item.sources" :key="n">
                {{ source.excerpt }}
                <a v-if="officialLink(source)" :href="officialLink(source)" target="_blank" rel="noopener noreferrer">{{ source.title }}</a>
              </blockquote>
            </article>
          </div>
        </div>
      </section>
    </template>
  </div>
</template>

<script setup lang="ts">
import CorrectionLimits from './CorrectionLimits.vue';
import { correctionLocation, correctionStates, correctionVersion, officialLink,
  type CorrectionReport, type CorrectionFinding, type CorrectionStatus } from '~/utils/ai-corrections';
import { formatDateTime } from '~/utils/date';
import type { PolicyTrial, TrialFinding, TrialSide } from '~/utils/policy-trial';

/** 当前测试和按原权限加载的左侧报告。 */
const props = defineProps<{
  /** 新审核结果及脱敏底稿。 */
  trial: PolicyTrial;
  /** 历史原稿的原报告，单跑时用于左侧对照，双跑时仅展示范围与限制。 */
  reference?: CorrectionReport;
}>();
/** 对照界面中每一列可展示的只读内容。 */
interface Column {
  /** 标明版本或来源。 */
  name: string;
  /** 原文列没有核查状态。 */
  status?: CorrectionStatus;
  /** 仅新运行的审核含独立用量和候选数量。 */
  side?: TrialSide;
  /** 仅复用的报告保留当时的版本与选择标记。 */
  history?: CorrectionReport;
  /** 正式和测试审核共用按段对照。 */
  result?: NonNullable<TrialSide['result']> | CorrectionReport;
}
/** 两侧按本次提交时绑定的版本标注。 */
const columns = computed<Column[]>(() => {
  const { active, draft, active_version, draft_revision, task_id } = props.trial;
  const left: Column = active ? {
    name: '生效版 v' + active_version,
    side: active,
    status: active.status,
    result: active.result,
  } : task_id ? {
    name: '历史报告 #' + task_id,
    history: props.reference,
    status: props.reference?.status,
    result: props.reference,
  } : { name: '当前原文' };
  return [left, {
    name: '草稿修订 ' + draft_revision,
    side: draft,
    status: draft.status,
    result: draft.result,
  }];
});
/** 终审结论与最终采纳结果分开展示。 */
const actions = {
  keep: '保留',
  discard: '撤回',
  uncertain: '存疑',
};
/** 原报告的编辑决定不影响对照范围。 */
const decisions = {
  ignored: '已忽略',
  accepted: '已选用',
  pending: '未选择',
};
/** 筛选只影响当前展示。 */
const changesOnly = ref(false);
/** 以原始行号对齐，不猜测两边改句是否等价。 */
const rows = computed(() => (props.trial.lines || []).map((text, line) => {
  const edits = columns.value.map(col => {
    const items: (CorrectionFinding | TrialFinding)[] = col.result?.findings || [];
    return items.filter(item => item.line === line);
  });
  return {
    text,
    line,
    edits,
  };
}).filter(row => !changesOnly.value || row.edits.some(side => side.length)));
</script>

<style scoped>
.comparison { line-height: 1.7; overflow-wrap: anywhere; }
.pair { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 12px; margin: 10px 0; }
.side, .original { background: var(--color-bg-surface-muted); border-radius: var(--radius-md); padding: 12px 16px; }
.passage { padding: 14px 0; border-top: 1px solid var(--color-border); }
article { padding: 10px 0; }
article + article { border-top: 1px dashed var(--color-border); }
summary, a { color: var(--color-primary); cursor: pointer; }
p { margin: 6px 0; white-space: pre-wrap; }
blockquote { border-left: 3px solid var(--color-border); margin: 8px 0; padding-left: 10px; }
blockquote a { display: block; }
del { color: var(--color-danger); }
ins { color: var(--color-success); }
.warning { color: var(--color-warning); }
@media (max-width: 740px) { .pair { grid-template-columns: 1fr; } }
</style>
