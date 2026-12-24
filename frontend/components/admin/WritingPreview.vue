<template>
  <div class="candidate">
    <div v-if="!seoOnly" class="switches" role="group" aria-label="预览内容">
      <button v-for="item in tabs" :key="item" type="button" :aria-pressed="tab === item" @click="tab = item">{{ item }}</button>
    </div>
    <p v-if="!seoOnly && task.coverage" class="coverage">
      {{ statuses[task.coverage.status] || '核验未完成' }} · 已核验 {{ task.coverage.assessed }} / {{ task.coverage.total }}
    </p>
    <p v-if="seoOnly" class="muted">仅对本次 SEO 文案和发送材料进行核对，不代表全文通过审核。</p>
    <p v-if="partial && !original" class="muted">{{ task.blocks?.length ? '候选稿和修改对照仅显示已完成的批次，后续原文仍保留。' : '尚未生成候选正文，原文仍保留。' }}</p>
    <details v-if="task.state === 'failed' && task.issues?.length" class="previous">
      <summary>前序待核提示（{{ task.issues.length }} 条）</summary>
      <p class="muted">以下内容来自已完成的步骤，仍需人工核对。</p>
      <p v-for="(issue, i) in task.issues" :key="i">{{ issue }}</p>
    </details>
    <div v-else-if="task.issues?.length || task.seo?.issues?.length" class="issues">
      <p v-for="(issue, i) in task.issues" :key="'body' + i">{{ issue }}</p>
      <p v-for="(issue, i) in task.seo?.issues" :key="i">{{ issue.quote ? '「' + issue.quote + '」' : '' }}{{ issue.reason }}</p>
    </div>
    <div v-if="tab === '核验明细'" class="detail">
      <p v-if="!task.checks?.length && !task.issues?.length" class="muted">暂无可展示的核验记录。</p>
      <section v-for="(check, i) in task.checks" :key="i">
        <strong>{{ check.ref }} · {{ statuses[check.status] || check.status }}</strong>
        <p v-if="quote(check.ref)">「{{ quote(check.ref) }}」</p>
        <p>{{ check.reason }}</p>
        <p v-if="check.evidence_ids?.length" class="muted">依据 {{ check.evidence_ids.join('、') }}</p>
      </section>
      <SeoPolicyEvidence v-for="check in task.evidence" :key="check.id" :check="check" show-dates />
    </div>
    <div v-else-if="tab === '修改对照'">
      <div v-for="(pair, index) in changes" :key="index" class="pair">
        <del>{{ pair[0] || '未填写' }}</del>
        <ins>{{ pair[1] || '未填写' }}</ins>
      </div>
      <p v-if="!changes.length" class="muted">{{ partial ? '已完成的批次与原文一致。' : '原文和候选稿文字一致。' }}</p>
    </div>
    <div v-else class="grid" :class="{ single: seoOnly || savedOriginal || !showAside }">
      <article v-if="!seoOnly && !savedOriginal">
        <h3>{{ original || partial ? subject : task.article_title }}</h3>
        <component v-for="block in original ? blocks : task.blocks" :key="block.id"
          :is="block.kind === 'heading' ? 'h4' : 'p'" :class="{ item: block.kind === 'list_item' }">
          {{ block.text }}
        </component>
        <p class="muted">此处展示文本。图片、链接及原有样式留在编辑器中。</p>
      </article>
      <aside v-if="showAside">
        <template v-if="suggestion || original">
          <strong>搜索展示示意</strong>
          <p class="headline">{{ formatSeoTitle(pair.title || subject, site) }}</p>
          <p>{{ formatSeoDescription(pair.description, site) }}</p>
          <p v-if="!site" class="muted">站点信息暂不可用，未展示品牌后缀。</p>
        </template>
        <p v-else-if="task.body_approved && !savedOriginal" class="muted">尚无可用 SEO。单独采用正文后，请核对原 SEO。</p>
        <p v-if="task.seo?.reason">{{ task.seo.reason }}</p>
        <p v-for="warning in task.seo?.warnings" :key="warning" class="warning">{{ warning }}</p>
        <details v-if="task.seo?.basis?.length || task.seo?.context_basis?.length">
          <summary>查看依据</summary>
          <p v-for="(item, index) in task.seo.basis" :key="index">{{ item.quote }}</p>
          <p v-for="item in task.seo.context_basis" :key="item.ref + item.quote">{{ item.ref }} · {{ item.quote }}</p>
        </details>
        <template v-if="!original && task.changes?.length">
          <strong>修改摘要</strong>
          <p v-for="change in task.changes" :key="change">{{ change }}</p>
        </template>
      </aside>
    </div>
  </div>
</template>

<script setup lang="ts">
import type { WritingBlock, WritingTask } from '~/composables/useWritingTask';
import type { SeoFields } from '~/utils/seo-input';
import SeoPolicyEvidence from './SeoPolicyEvidence.vue';
import { formatSeoTitle, formatSeoDescription, pageMetadata, type SeoDisplayConfig } from '~/utils/seo-display';

const props = defineProps<{
  task: WritingTask;
  blocks: WritingBlock[];
  subject: string;
  /** 原稿快照的富文本，只用于在本地展示原文摘要。 */
  content: string;
  fields: SeoFields;
  seoOnly: boolean;
  /** 已保存版本的审核只展示核验明细及 SEO 建议，没有改写稿。 */
  savedOriginal?: boolean;
}>();
const statuses: Record<string, string> = {
  supported: '已有依据', no_policy: '无需政策核验', missing_evidence: '缺少依据', incomplete: '核验未完成',
  context: '无需政策核验', unverified: '缺少依据', conflict: '依据冲突', missing_condition: '缺少适用条件',
};
const tabs = computed(() => props.savedOriginal
  ? ['核验明细', ...(props.task.seo ? ['SEO 建议'] : [])]
  : ['候选稿', ...(props.blocks.length ? ['原文', '修改对照'] : []), '核验明细']);
// 审核未通过时先展示原句、问题及依据，便于决定如何修订。
const tab = ref(props.savedOriginal || (props.task.state === 'needs_review' && !props.seoOnly) ? '核验明细' : '候选稿');
const original = computed(() => tab.value === '原文');
// 优化中断时，服务端只返回已完成的连续批次。未生成的原文不参与删除对照。
const partial = computed(() => props.task.stage === 'optimize' && !props.task.body_approved);
const suggestion = computed(() => props.task.seo?.suggestion);
const showAside = computed(() => original.value || props.task.seo || props.task.body_approved || props.task.changes?.length);
// 仅全文优化有原文对照。原 SEO 留空时，按官网规则展示原文标题和摘要。
const pair = computed(() => !original.value && suggestion.value ? suggestion.value : pageMetadata({
  title: props.subject,
  content: props.content,
  meta_title: props.fields.title,
  meta_description: props.fields.description,
}));
const quotes = computed(() => new Map((props.savedOriginal ? props.blocks : props.task.blocks)?.map(item => [item.id, item.text])));
const quote = (ref: string) => ref === 'H1'
  ? (props.savedOriginal ? props.subject : props.task.article_title) : quotes.value.get(ref.replace(/\.(?:S\d+|H)$/, ''));
const changes = computed(() => [
  [props.subject, partial.value ? undefined : props.task.article_title],
  // 手改可能新增或删除段落，差异对照同时覆盖两版长度。
  ...Array.from({ length: Math.max(partial.value ? 0 : props.blocks.length, props.task.blocks?.length || 0) },
    (_, i) => [props.blocks[i]?.text || '', props.task.blocks?.[i]?.text ?? (props.task.blocks ? '' : undefined)]),
  [props.fields.title, suggestion.value?.title],
  [props.fields.description, suggestion.value?.description],
].filter(([before, after]) => after != null && before !== after));
const site = shallowRef<SeoDisplayConfig>();
onMounted(async () => {
  try {
    site.value = (await $fetch<{ data: SeoDisplayConfig }>('/api/v1/site-config', { retry: 0 })).data;
  } catch { /* 搜索展示缺少品牌信息不影响人工编辑。 */ }
});
</script>

<style scoped>
.candidate { container-type: inline-size; }
.switches, .grid, .pair { display: flex; align-items: flex-start; gap: 8px; flex-wrap: wrap; }
.switches button { color: var(--muted); font-size: 13px; padding: 6px 10px; border: 1px solid var(--line); border-radius: 6px; background: white; cursor: pointer; }
.switches [aria-pressed=true] { color: var(--blue); background: #edf5ff; border-color: currentColor; }
.grid { display: grid; grid-template-columns: minmax(0, 1.6fr) minmax(225px, 1fr); gap: 20px; }
.grid.single { grid-template-columns: minmax(0, 1fr); }
.muted, .coverage { color: var(--muted); font-size: 13px; }
aside { padding: 14px; border-radius: 10px; background: #f5f8fc; }
aside strong { display: block; margin-top: 14px; }
aside strong:first-child { margin-top: 0; }
article { line-height: 1.85; }
article h3 { font-size: 18px; margin: 0; }
article h4 { margin: 12px 0 4px; font-size: 15px; }
p { margin: 6px 0; white-space: pre-wrap; }
p.coverage { margin: 12px 0; }
.item::before { content: '• '; }
.headline { font-weight: 600; font-size: 16px; color: var(--blue); }
.warning, .issues { color: #925008; }
.issues { padding: 8px 12px; background: #fff5e4; border-radius: 7px; margin: 12px 0; }
.previous { margin: 10px 0; }
.previous summary { color: var(--blue); cursor: pointer; padding: 4px 0; }
.detail section { border-top: 1px solid var(--line); padding: 12px 0; }
.pair { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); margin-top: 12px; }
del, ins { height: 100%; border-radius: 6px; padding: 8px; }
del { background: #fff0ef; color: #a53e46; }
ins { background: #e9f8f2; color: #067250; text-decoration: none; }
@container (max-width: 600px) { .grid, .pair { grid-template-columns: minmax(0, 1fr); } }
</style>
