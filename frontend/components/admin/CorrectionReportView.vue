<template>
  <section ref="container" class="report">
    <div v-if="previewIds" ref="preview" tabindex="-1" class="bar preview" role="status">
      <strong>{{ saved ? '已保存' : '本次将保存' }} {{ previewIds.length }} 处修改</strong>
      <span>仅显示有改动的段落</span>
    </div>
    <div v-else class="bar">
      <div class="switcher" role="group" aria-label="纠错结果">
        <button v-for="item in views" :key="item.id" type="button" :aria-pressed="view === item.id"
          @click="view = item.id">{{ item.label }}</button>
      </div>
      <el-button v-if="comparisons" size="small" @click="copyDraft">复制优化稿</el-button>
    </div>
    <div v-if="retained.length" class="warning">
      <strong>保留以下原句时，仍需核对</strong>
      <p v-for="item in retained" :key="item.id">{{ correctionLocation(item.line) }} · {{ item.boundary }}</p>
    </div>
    <p v-if="!comparisons" class="warning" role="alert">段落与修改位置无法完整对应。以下仅展示原文和建议，无法采用。请重新核查。</p>
    <p v-else-if="!report.findings.length" class="notice">本次没有可采用的修改建议，已保留原文。</p>
    <template v-if="!previewIds && view === 'changes'">
      <div class="filters">
        <el-select v-if="report.findings.some(item => item.priority)" v-model="priority" aria-label="修改类型" placeholder="全部类型" clearable>
          <el-option v-for="item in priorities" :key="item" :value="item" :label="item" />
        </el-select>
        <el-select v-model="decision" aria-label="处理状态" placeholder="全部状态" clearable>
          <el-option v-for="(item, id) in decisions" :key="id" :value="id" :label="item" />
        </el-select>
        <span>共 {{ filtered.length }} 处</span>
      </div>
      <p v-if="!filtered.length" class="notice">没有符合筛选条件的修改。<el-button type="primary" link @click="resetFilters">清除筛选</el-button></p>
      <article v-for="item in filtered" :key="item.id" class="finding" tabindex="-1" :data-change="item.id">
        <div class="meta">
          <span v-if="item.priority" class="tag" :class="{ important: item.priority === '优先改' }">{{ item.priority }}</span>
          <button type="button" class="jump" @click="locate(item.line)">{{ correctionLocation(item.line) }} · 回到原文</button>
          <span class="state">{{ decisions[item.decision] }}</span>
        </div>
        <h4>{{ item.problem }}</h4>
        <div class="quote"><b>原文</b><span>{{ item.quote }}</span></div>
        <div class="fix"><b>建议</b><span>{{ item.fix }}</span></div>
        <div class="basis">
          <h5>AI 引用依据</h5>
          <p>{{ item.basis }}</p>
          <p v-if="item.boundary" class="warning"><b>保留原句的风险</b> {{ item.boundary }}</p>
          <div v-for="(source, n) in item.sources" :key="n" class="reference">
            <a v-if="officialLink(source)" :href="officialLink(source)" target="_blank" rel="noopener noreferrer" referrerpolicy="no-referrer">
              查看原文 · {{ source.title || source.url }}<template v-if="source.page"> · 第 {{ source.page }} 页</template> ↗
            </a>
            <span v-else>{{ source.title || '来源资料' }}（链接不可用）</span>
            <blockquote v-if="source.excerpt">{{ source.excerpt }}</blockquote>
          </div>
        </div>
        <div class="actions">
          <el-button v-if="item.fix" size="small" @click="copy(item.fix)">复制改句</el-button>
          <template v-if="editable && comparisons">
            <el-button v-if="item.decision !== 'pending'" size="small" :disabled="busy"
              @click="emit('decision', item, 'pending')">{{ item.decision === 'ignored' ? '撤销忽略' : '取消选用' }}</el-button>
            <el-button v-if="item.decision === 'pending'" size="small" :disabled="busy" @click="emit('decision', item, 'ignored')">忽略</el-button>
            <el-button v-if="item.decision === 'pending'" size="small" type="primary" plain :disabled="busy"
              @click="emit('decision', item, 'accepted')">选用</el-button>
          </template>
        </div>
      </article>
    </template>
    <template v-else-if="comparisons">
      <div v-if="!previewIds" class="reading-options">
        <div class="switcher" role="group" aria-label="阅读版本">
          <button v-for="(label, key) in versions" :key="key" type="button" :aria-pressed="side === key" @click="side = key">{{ label }}</button>
        </div>
        <el-checkbox v-if="changes" v-model="only">只看改动</el-checkbox>
        <button v-if="changes" type="button" class="jump" @click="jumpNext">定位改动 ↓</button>
        <span v-if="ignored">{{ ignored }} 处已忽略，保留原句</span>
      </div>
      <article v-for="row in visible" :key="row.line" class="passage" :class="{ changed: row.changed }"
        tabindex="-1" :data-line="row.line">
        <div class="meta"><span>{{ correctionLocation(row.line) }}</span>
          <template v-for="(part, index) in row.parts" :key="index">
            <button v-if="part.finding && !previewIds" type="button" class="jump"
              @click="showFinding(part.finding.id)">查看修改 {{ order.get(part.finding.id) }} 的依据 ↗</button>
          </template>
        </div>
        <div class="pair" :class="{ single: side !== 'both' || !row.changed, heading: !row.line }">
          <div v-if="side !== 'after'" class="before">
            <small v-if="row.changed">原文</small>
            <p><template v-for="(part, index) in row.parts" :key="index"><del v-if="part.finding">{{ part.before }}</del><template v-else>{{ part.before }}</template></template></p>
          </div>
          <div v-if="side === 'after' || (side === 'both' && row.changed)" class="after">
            <small v-if="row.changed">{{ previewIds ? (saved ? '已保存' : '修改后') : '优化稿' }}</small>
            <p><template v-for="(part, index) in row.parts" :key="index"><ins v-if="part.finding">{{ part.after }}</ins><template v-else>{{ part.after }}</template></template></p>
          </div>
        </div>
      </article>
    </template>
    <template v-else>
      <article v-for="(line, n) in report.lines" :key="n" class="passage" tabindex="-1" :data-line="n">
        <small>{{ correctionLocation(n) }}</small><p>{{ line }}</p>
      </article>
    </template>
  </section>
</template>

<script setup lang="ts">
import { compareCorrections, officialLink, correctionLocation, type CorrectionFinding, type CorrectionReport } from '~/utils/ai-corrections';

const props = defineProps<{
  report: CorrectionReport;
  editable: boolean;
  busy: boolean;
  previewIds?: number[];
  saved?: boolean;
}>();
const emit = defineEmits<{
  decision: [item: CorrectionFinding, decision: CorrectionFinding['decision']];
}>();
const notify = useNotify();
const decisions = computed(() => ({
  pending: '待处理', accepted: props.report.saved_count ? '已采纳' : '已选用', ignored: '已忽略',
}));
const priorities = ['优先改', '时效更新', '补限定'] as const;
const priority = ref('');
const decision = ref('');
const resetFilters = () => { priority.value = ''; decision.value = ''; };
const filtered = computed(() => props.report.findings.filter(item => (!priority.value || item.priority === priority.value)
  && (!decision.value || item.decision === decision.value)));
const order = computed(() => new Map(props.report.findings.map((f, n) => [f.id, n + 1])));
const comparisons = computed(() => compareCorrections(props.report, true, props.previewIds));
const ignored = computed(() => props.report.findings.filter(item => item.decision === 'ignored').length);
const changes = computed(() => props.report.findings.length - ignored.value);
const views = computed(() => [
  { id: 'text', label: '全文对比' },
  { id: 'changes', label: '问题与依据 ' + props.report.findings.length },
] as const);
const view = ref<'text' | 'changes'>(props.report.findings.length ? 'changes' : 'text');
const retained = computed(() => {
  const selected = props.previewIds && new Set(props.previewIds);
  return props.report.findings.filter(item => item.boundary && (selected
    ? !selected.has(item.id)
    : view.value === 'text' && item.decision === 'ignored'));
});
const versions = { both: '对照', before: '原文', after: '优化稿' };
const side = ref<keyof typeof versions>('both');
const only = ref(false);
const visible = computed(() => comparisons.value?.filter(item => item.changed || (!props.previewIds && (!only.value || !changes.value))));
const container = ref<HTMLElement>();
const preview = ref<HTMLElement>();
watch(() => props.previewIds, ids => {
  if (!ids) return;
  side.value = 'both';
  preview.value?.focus({ preventScroll: true });
  container.value?.scrollIntoView({ block: 'start' });
}, { flush: 'post' });

async function focus(selector: string) {
  await nextTick();
  const item = container.value?.querySelector<HTMLElement>(selector);
  item?.focus({ preventScroll: true });
  item?.scrollIntoView({ block: 'start' });
}
const lastJump = ref(-1);
function jumpNext() {
  const rows = visible.value?.filter(item => item.changed) || [];
  const next = rows.find(item => item.line > lastJump.value) || rows[0];
  if (!next) return;
  lastJump.value = next.line;
  void focus('[data-line="' + next.line + '"]');
}
function locate(line: number) {
  lastJump.value = line;
  view.value = 'text';
  side.value = 'both';
  only.value = false;
  void focus('[data-line="' + line + '"]');
}
function showFinding(id: number) {
  view.value = 'changes';
  resetFilters();
  void focus('[data-change="' + id + '"]');
}
async function copy(text: string) {
  try {
    if (navigator.clipboard?.writeText) await navigator.clipboard.writeText(text);
    else {
      const area = document.createElement('textarea');
      area.value = text;
      area.style.cssText = 'position:fixed;opacity:0;top:0;left:0';
      container.value!.append(area);
      try {
        area.select();
        if (!document.execCommand('copy')) throw new Error();
      } finally { area.remove(); }
    }
    notify.success('已复制到剪贴板');
  } catch {
    notify.error(null, '浏览器无法复制。请选中文字后手动复制。');
  }
}
function copyDraft() {
  if (comparisons.value) void copy(comparisons.value.map(row => row.parts.map(part => part.after).join('')).join('\n\n'));
}
</script>

<style scoped>
.report { color: #1f384d; font-size: 14px; line-height: 1.7; overflow-wrap: anywhere; }
.bar, .filters, .reading-options, .actions, .meta, .switcher { display: flex; flex-wrap: wrap; align-items: center; gap: 8px 12px; }
.bar { position: sticky; top: -20px; background: white; z-index: 1; border-bottom: 1px solid #dce5ed; padding: 10px 0; justify-content: space-between; }
.preview { color: #126054; }
.preview span { color: #536a7a; font-size: 13px; }
.switcher { border-radius: 8px; padding: 3px; background: #eef3f6; gap: 2px; }
.switcher button, .jump { font: inherit; font-size: 13px; line-height: 1.6; background: none; color: #395368; border: 0; cursor: pointer; }
.switcher button { padding: 4px 10px; border-radius: 6px; }
.switcher button[aria-pressed=true] { background: #fff; color: #07604f; font-weight: 600; box-shadow: 0 1px 4px #0f22321a; }
.jump { color: #056658; padding: 2px; text-decoration: underline; text-underline-offset: 3px; }
.filters, .reading-options { margin: 13px 0; color: #536a7a; font-size: 13px; }
.filters .el-select { width: 136px; max-width: 100%; }
.finding, .passage { scroll-margin-top: 88px; }
.finding:focus, .passage:focus { outline: 2px solid #198472; outline-offset: 1px; }
.finding { border-radius: 10px; border: 1px solid #dbe4eb; padding: 16px; margin: 14px 0; }
.meta { color: #536a7a; font-size: 13px; }
.state { margin-left: auto; }
.tag { background: #e6f5f0; color: #135e50; border-radius: 5px; padding: 2px 8px; }
.important { background: #fff1de; color: #884113; }
h4 { font-size: 16px; margin: 10px 0; }
h5 { font-size: 14px; color: #375068; margin: 0 0 4px; }
p, blockquote { margin: 0; white-space: pre-wrap; }
.quote, .fix { display: grid; grid-template-columns: 2.4em 1fr; gap: 10px; padding: 10px 14px; border-radius: 6px; white-space: pre-wrap; }
.quote { background: #fff3ed; color: #73331d; }
.fix { background: #eaf7f2; color: #124f40; margin-top: 6px; }
.basis { margin: 16px 0; }
.reference { margin-top: 8px; }
a { color: #0a6183; text-decoration: underline; text-underline-offset: 3px; }
blockquote { margin-top: 4px; color: #536a7a; padding-left: 10px; border-left: 3px solid #c1d2de; font-size: 13px; }
.actions { justify-content: flex-end; }
.actions .el-button { margin: 0; }
.notice, .warning { padding: 10px 12px; margin-top: 12px; background: #f3f7f9; border-radius: 8px; }
.warning { color: #915213; background: #fff5e9; }
.passage { border-bottom: 1px solid #e1e9ee; padding: 12px 0; }
.pair { display: grid; grid-template-columns: repeat(2, minmax(0,1fr)); gap: 14px; font-size: 15px; }
.single { grid-template-columns: minmax(0,1fr); }
.heading p { font-size: 19px; font-weight: 600; }
.changed .before, .changed .after { background: #fff7f2; padding: 10px; border-radius: 6px; }
.changed .after { background: #eef9f6; }
del { color: #922f17; background: #ffddd0; }
ins { color: #075848; background: #c8f2e4; text-decoration: none; }
@media (max-width: 720px) {
  .pair { grid-template-columns: minmax(0,1fr); }
  .bar { top: -12px; gap: 6px; }
  .switcher button { font-size: 12px; padding: 4px 6px; }
  .finding { padding: 12px; }
  .quote, .fix { padding: 8px; gap: 6px; }
  .finding, .passage { scroll-margin-top: 108px; }
  .filters .el-select { width: 115px; }
}
</style>
