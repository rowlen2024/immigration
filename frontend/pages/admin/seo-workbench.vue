<template>
  <div class="workbench">
    <AdminPageHeader title="SEO 工作台" description="自动检查已发布页面的搜索标题和描述。检查只读取站内内容，不调用 AI。">
      <template #actions>
        <el-button v-if="busy" @click="stop">{{ busy === 'generate' ? '停止生成' : '停止' }}</el-button>
        <el-button v-if="allowed" type="primary" :disabled="!!busy" :loading="busy === 'scan'" @click="refresh">
          重新检查
        </el-button>
      </template>
    </AdminPageHeader>
    <AdminEmptyState v-if="!loaded" title="正在核对权限" action-label="重新检查" @action="enterWorkbench" />
    <AdminEmptyState v-else-if="!allowed" title="没有可查看的内容" />
    <template v-else>
      <p v-if="message" class="warning" role="alert">{{ message }}</p>
      <p v-if="busy === 'scan'" role="status">正在按权限逐页检查，已读取 {{ progress }} 条…</p>
      <el-tabs v-model="tab" :before-leave="() => !busy || busy === 'scan'">
        <el-tab-pane label="站内检查" name="audit">
          <template v-if="scanned">
            <div class="stats">
              <button v-for="stat in stats" :key="stat.label" type="button" :aria-pressed="group === stat.group"
                @click="filterGroup(stat.group)"><span>{{ stat.label }}</span><strong>{{ stat.n }}</strong></button>
            </div>
            <div class="filters">
              <el-input v-model="keyword" clearable placeholder="搜索标题、页面名称或路径" aria-label="站内搜索" />
              <el-select v-model="kind" clearable placeholder="全部类型" aria-label="页面类型">
                <el-option v-for="(label, value) in names" :key="value" :value="value" :label="label" />
              </el-select>
              <el-select v-model="issue" clearable placeholder="全部检查结果" aria-label="检查结果" @change="group = ''">
                <el-option v-for="item in issueTypes" :key="item" :value="item" :label="item" />
              </el-select>
              <el-tag v-if="scope" closable @close="scope = null">来自搜索表现</el-tag>
              <span class="muted">共 {{ filtered.length }} 条</span>
            </div>
            <div v-if="rows.some(canGenerate)" class="selection">
              <el-checkbox :model-value="pageSelected" :disabled="!selectable.length || !!queue || !!busy" @change="togglePage">选择本页可生成项</el-checkbox>
              <span>已选 {{ chosen.length }} / 20</span>
              <el-button v-if="chosen.length" link :disabled="!!busy" @click="chosen = []">清空选择</el-button>
              <el-button v-if="queue" :disabled="!!busy" @click="tab = 'review'">继续当前批次</el-button>
              <template v-else>
                <el-button type="primary" plain :disabled="!chosen.length || !!busy" :loading="busy === 'preview'" @click="preview(false)">预览发送材料</el-button>
                <el-button v-if="canReview" type="primary" :disabled="!!busy || !canBatchWrite" @click="preview(true)">预览全文优化</el-button>
              </template>
            </div>
            <p class="muted">内容回退表示官网已使用正文或名称补足字段。全站回退会使用站点默认描述。项目、首页和不收录内容不参与批量生成。</p>
            <AdminTableShell v-if="current.length">
              <article v-for="row in current" :key="row.key" class="audit-row">
                <el-checkbox v-if="canGenerate(row)" :aria-label="'选择 '+row.subject" :disabled="!!queue || !!busy || (chosen.length >= 20 && !chosen.includes(row.key))"
                  :model-value="chosen.includes(row.key)" @change="toggle(row.key)" />
                <span v-else></span>
                <div class="copy">
                  <div class="meta"><span>{{ names[row.kind] }}</span> {{ row.path }}</div>
                  <h3>{{ row.title || '标题缺失' }}</h3>
                  <p>{{ row.description || '描述缺失' }}</p>
                  <small>标题取自{{ row.titleSource }} · 描述取自{{ row.descriptionSource }}</small>
                  <details v-if="row.similar.length">
                    <summary>对照其他页面的搜索标题和描述（{{ row.similar.length }}）</summary>
                    <p class="muted">检查未比对正文。请先核对原文，确认需要分别保留这些页面后，再调整搜索标题和描述。</p>
                    <div v-for="other in related(row)" :key="other.key" class="source">
                      <strong>{{ other.title }}</strong>　{{ other.path }}
                      <p>{{ other.description }}</p>
                    </div>
                  </details>
                </div>
                <div class="issues">
                  <el-tag v-for="item in row.issues" :key="item" size="small" :type="badge(item)">{{ item }}</el-tag>
                  <span v-if="!row.issues.length" class="muted">未发现问题</span>
                </div>
                <div class="row-actions">
                  <el-button v-if="canGenerate(row)" link type="primary" :disabled="!!busy" @click="openReview(row)">{{ reviewLabel(row, false) }}</el-button>
                  <el-button v-if="canWrite(row)" link type="primary" :disabled="!!busy" @click="openReview(row, true)">{{ reviewLabel(row, true) }}</el-button>
                  <el-button v-if="canEdit(row)" link :disabled="!!busy" @click="openEditor(row)">回到编辑</el-button>
                </div>
              </article>
            </AdminTableShell>
            <AdminEmptyState v-else title="没有符合条件的记录" />
            <div v-if="filtered.length > 20" class="admin-pagination-wrap">
              <el-pagination v-model:current-page="page" :page-size="20" :total="filtered.length" layout="prev, pager, next" />
            </div>
          </template>
        </el-tab-pane>
        <el-tab-pane label="搜索表现" name="search">
          <SeoSearchData v-if="scanned" :rows="rows" :site-url="siteUrl" @select="selectOpportunities" />
          <AdminEmptyState v-else title="先检查站内内容，再导入搜索数据" description="支持百度、Google 和必应的授权 CSV 文件。文件和搜索词只在当前工作台处理。" />
        </el-tab-pane>
        <el-tab-pane v-if="canReview" label="待复查文章" name="pending" lazy>
          <WritingReviews ref="reviews" :rows="rows" :scanned="scanned" :busy="!!busy || !!queue" :can-write="canWrite"
            :focus-id="reviewID" :review-label="reviewLabel" @prepare="reviewArticles" @inspect="openReview" />
        </el-tab-pane>
        <el-tab-pane :label="'批量审核' + (queue ? '（'+queue.entries.length+'）' : '')" name="review">
          <AdminEmptyState v-if="!queue" title="尚未选择待审核内容" description="在站内检查中勾选页面、新闻或类目，然后预览发送材料。" action-label="去选择" @action="tab = 'audit'" />
          <template v-else>
            <div class="batch">
              <div>
                <h3>待生成 {{ ready.length }} 条 · 本批已确认调用 {{ queue.sent }} 次</h3>
                <p v-if="queue.full">逐篇发送下方完整分段和原 SEO。每篇先策划、优化和独立审核，必要时修订一次再复审，最后生成 SEO。不会自动保存或发布。</p>
                <p v-else>只发送下方预览的主题、原 SEO 和脱敏摘录。仅生成标题和描述，不修改正文。</p>
                <p>搜索词、指标和其他记录不会发送。</p>
                <p>按列表顺序逐条请求，失败不自动重试。预算按请求次数计算，停止时已发出的请求可能计费。刷新浏览器将清空批次。</p>
              </div>
              <div class="controls">
                <span>本轮最多</span>
                <input v-model.number="budget" class="budget" type="number" aria-label="本轮请求预算" min="1" :max="maximum" step="1" :disabled="!!busy || !ready.length" />
                <span>次</span>
                <el-button type="primary" :disabled="!!busy || !planned.length || !Number.isInteger(budget) || budget < 1 || budget > maximum" :loading="busy === 'generate'" @click="start">确认生成 {{ planned.length }} 条</el-button>
                <el-button v-if="busy === 'generate'" @click="stop">停止本轮</el-button>
                <el-button v-else :disabled="!!busy" @click="discard">清空批次</el-button>
              </div>
            </div>
            <article v-for="e in queue.entries" :key="e.row.key" class="entry">
              <div class="entry-header">
                <el-tag :type="e.phase === 'error' || e.phase === 'stale' ? 'warning' : 'info'">
                  {{ e.phase === 'done' && e.task ? (e.task.body_approved ? '正文通过审核' : '有待核项') : e.phase === 'done' && e.result ? outcomes[e.result.status] : phases[e.phase] }}
                </el-tag>
                <h3>{{ e.row.subject }}</h3>
                <small>{{ e.row.path }}</small>
              </div>
              <details v-if="e.input">
                <summary>发送材料{{ e.parts ? '（全文 ' + e.parts.length + ' 批，最多 ' + (2 + 4 * e.parts.length) + ' 次）' : e.partial ? '（仅部分摘录）' : '' }}</summary>
                <div class="source">
                  <strong>{{ e.input.subject }}</strong>
                  <p>标题　{{ e.input.title || '空' }}</p><p>描述　{{ e.input.description || '空' }}</p>
                  <template v-if="e.parts"><p v-for="block in e.parts.flat()" :key="block.id">{{ block.read_only ? '〔只读〕' : '' }}{{ block.text }}</p></template>
                  <p v-else>{{ e.input.excerpt || '没有正文摘录' }}</p>
                </div>
              </details>
              <p v-if="e.message" class="warning" role="alert">{{ e.message }}</p>
              <p v-if="e.phase === 'sending' && activeTask" role="status">{{ activeTask.reason || '正在处理第 ' + activeTask.part + ' 批' }} · 已调用 {{ activeTask.calls }} 次</p>
              <template v-if="e.task">
                <p>已审核 {{ e.task.coverage?.assessed ?? 0 }} / {{ e.task.coverage?.total ?? 0 }} 处 · 本篇调用 {{ e.task.calls }} 次</p>
                <p v-for="(item, i) in e.task.issues" :key="i" class="warning">{{ item }}</p>
                <details><summary>查看候选正文</summary><h3>{{ e.task.article_title }}</h3><p v-for="b in e.task.blocks" :key="b.id">{{ b.text }}</p></details>
              </template>
              <template v-if="e.result">
                <p>{{ e.result.reason }}</p>
                <p v-for="warning in e.result.warnings" :key="warning" class="warning">{{ warning }}</p>
                <div v-if="e.result.suggestion && e.original" class="diff">
                  <div v-for="key in (['title','description'] as const)" :key="key">
                    <small>原{{ key === 'title' ? '标题' : '描述' }}</small><p>{{ e.original[key] || '未填写' }}</p>
                    <small>{{ e.original[key] === e.result.suggestion[key] ? '保留原文' : '建议改为' }}</small>
                    <p class="new">{{ e.result.suggestion[key] }}</p>
                  </div>
                </div>
                <details v-if="e.result.basis?.length"><summary>查看生成依据</summary>
                  <p v-for="(b,i) in e.result.basis" :key="i">{{ b.quote }}</p>
                </details>
              </template>
              <div class="controls">
                <small v-if="e.phase === 'done' && !e.task && e.result?.suggestion">仅提供 SEO 建议，未审核正文。请核对后手工保存。</small>
                <el-button v-if="e.phase === 'done' && !e.task" :disabled="!!busy" type="primary" plain
                  @click="openReview(e.row)">{{ reviewLabel(e.row, false, e.result?.status === 'needs_input' ? '补充依据' : '人工审核') }}</el-button>
                <el-button v-if="e.phase === 'done' && e.task?.state === 'needs_review'" :disabled="!!busy"
                  type="primary" @click="openReview(e.row, true)">{{ reviewLabel(e.row, true, '人工审核') }}</el-button>
                <el-button v-if="e.phase === 'done' && (e.task || e.result?.suggestion)" type="primary" :disabled="!!busy" @click="openEditor(e.row,e)">到编辑器核对</el-button>
                <el-button v-if="e.phase === 'error'" :disabled="!!busy" @click="e.phase = 'ready'; e.message = ''">重新排队</el-button>
                <el-button v-if="['done','ready','error'].includes(e.phase)" :disabled="!!busy" @click="e.phase = 'ignored'">忽略此条</el-button>
                <el-button v-if="e.phase === 'ignored'" :disabled="!!busy" @click="e.phase = e.task || e.result ? 'done' : e.message ? 'error' : 'ready'">撤销忽略</el-button>
                <el-button v-if="e.phase === 'opened'" :disabled="!!busy" @click="e.phase = 'done'">重新核对</el-button>
                <small v-if="e.phase === 'opened'">已转交编辑器，保存状态请在原表单确认。</small>
              </div>
            </article>
          </template>
        </el-tab-pane>
      </el-tabs>
      <SeoReviewPanel v-if="panel" :key="panel.row.key" v-bind="panel" :related="related(panel.row)" :task="currentTask"
        :busy="busy" :saved="saved" :message="message" :has-next="!!nextRow"
        @close="panel = undefined" @next="nextReview" @save="saveAndCheck" @stop="stop" @rewrite="rewrite" @revise="revise" />
    </template>
  </div>
</template>

<script setup lang="ts">
import { ElMessageBox } from 'element-plus';
import SeoSearchData from '~/components/admin/SeoSearchData.vue';
import WritingReviews from '~/components/admin/WritingReviews.vue';
import SeoReviewPanel from '~/components/admin/SeoReviewPanel.vue';
import { reviewProblems } from '~/utils/seo-writing-handoff';
import type { AuditRow } from '~/utils/seo-audit';

definePageMeta({ layout: 'admin', middleware: 'auth' });
const { loaded, allowed, loadPermissions, canEdit, canGenerate, rows, scanned, progress, busy, message,
  siteUrl, scan, stop, queue, budget, ready, prepare, generate, openEditor, reset,
  panel, inspect, reviewLabel, rewrite, revise, saveReview, saved,
  canReview, canWrite, activeTask, maximum, planned } = useSeoWorkbench();
const reviewID = Number(useRoute().query.review_page_id) || 0;
const tab = ref('audit');
const names = { page: '普通页面', news: '新闻', category: '项目类目', project: '项目', home: '首页' };
const phases = {
  ready: '待生成',
  sending: '正在生成',
  done: '已返回',
  error: '调用失败',
  stale: '未发送或已失效',
  ignored: '已忽略',
  opened: '已转交',
  /** 仅工作台实际保存成功时显示。 */
  saved: '已保存搜索文案',
};
const outcomes = { suggested: '待核对建议', keep: '建议保留', needs_review: '需人工复核', needs_input: '需补材料' };
const keyword = ref('');
const kind = ref('');
const issue = ref('');
const page = ref(1);
const scope = shallowRef<Set<string> | null>(null);
/** 统计卡片按问题分组，与细分检查结果互斥。 */
const group = ref('');
const chosen = ref<string[]>([]);
const issueTypes = computed(() => [...new Set(rows.value.flatMap(r => r.issues))]);
const byKey = computed(() => new Map(rows.value.map(r => [r.key, r])));
const canBatchWrite = computed(() => !!chosen.value.length && chosen.value.every(k => {
  const row = byKey.value.get(k);
  return row && canWrite(row);
}));
const related = (r: AuditRow) => r.similar.flatMap(key => byKey.value.get(key) || []);
const badge = (s: string) => /缺失/.test(s) ? 'danger' : /相似|重复|待核实/.test(s) ? 'warning' : 'info';
/** 统计数与点击后筛选使用同一匹配条件。 */
function matchesGroup(row: AuditRow, key: string) {
  return key === '重复' ? !!row.similar.length : !key || row.issues.some(item => item.includes(key));
}
const stats = computed(() => [
  ['', '已检查'], ['缺失', '缺失标题或描述'], ['重复', '标题重复或相似、描述重复'], ['回退', '使用回退'],
].map(([group, label]) => ({
  group,
  label,
  n: rows.value.filter(row => matchesGroup(row, group)).length,
})));
const filtered = computed(() => rows.value.filter(r =>
  (!scope.value || scope.value.has(r.key)) && (!kind.value || r.kind === kind.value)
  && matchesGroup(r, group.value) && (!issue.value || r.issues.includes(issue.value))
  && [r.title, r.subject, r.path].join(' ').toLowerCase().includes(keyword.value.trim().toLowerCase())));
const current = computed(() => filtered.value.slice((page.value - 1) * 20, page.value * 20));
const selectable = computed(() => current.value.filter(canGenerate).map(r => r.key));
const pageSelected = computed(() => !!selectable.value.length && selectable.value.every(k => chosen.value.includes(k)));
watch([keyword, kind, issue, scope, group], () => { page.value = 1; });
/** 保留清单的筛选和页码，保存后按需重读。 */
const reviews = ref<InstanceType<typeof WritingReviews>>();
/** 单篇审核沿用打开时的候选顺序，避免复查去重后跳过下一篇。 */
const remaining = shallowRef<string[]>([]);
/** 只向当前全文复审传递同一记录的候选。 */
const currentTask = computed(() => panel.value?.full ? queue.value?.entries.find(e => e.row.key === panel.value?.row.key)?.task : undefined);
/** 下一条使用重新检查后的版本，跳过被下架或已经失权的记录。 */
const nextRow = computed(() => remaining.value.map(key => byKey.value.get(key)).find(row => row && (panel.value?.full ? canWrite(row) : canGenerate(row))));

/** 复用同范围的批量审核结果，全文意见不会被用作独立 SEO 生成依据。 */
function openReview(row: AuditRow, full = false, reason = '', opinion = '') {
  const entries = queue.value?.entries.filter(e => e.phase === 'done') || [];
  const order = tab.value === 'review' ? entries.map(e => e.row) : tab.value === 'audit' ? filtered.value : [];
  remaining.value = tab.value === 'pending' ? reviews.value!.following(row, full)
    : order.slice(order.findIndex(item => item.key === row.key) + 1).map(item => item.key);
  const entry = entries.find(e => e.row.key === row.key && !!e.task === full);
  const problems = entry?.task ? reviewProblems(entry.task) : '';
  return inspect(row, full, [reason, problems].filter(Boolean).join('\n'), opinion, full ? undefined : entry?.result);
}

/** 继续当前审核范围，不重新创建批次。 */
function nextReview() {
  if (!nextRow.value) return;
  if (tab.value === 'pending') reviews.value!.inspectNext(nextRow.value, panel.value!.full);
  else void openReview(nextRow.value, panel.value!.full);
}

/** 重新检查后保留当前筛选，修正消失的末页。 */
async function saveAndCheck() {
  await saveReview();
  if (!saved.value) return;
  chosen.value = chosen.value.filter(key => key !== panel.value?.row.key);
  page.value = Math.min(page.value, Math.max(1, Math.ceil(filtered.value.length / 20)));
  await reviews.value?.refresh();
}

/** 点击全站汇总时展示与卡片计数一致的内容。 */
function filterGroup(value: string) {
  issue.value = kind.value = keyword.value = '';
  scope.value = null;
  group.value = value;
  page.value = 1;
}
watch(allowed, value => { if (!value) chosen.value = []; });
// 普通进入、政策定位和批次恢复共用一次检查，切换标签页时沿用同一份结果。
async function enterWorkbench() {
  await loadPermissions();
  if (queue.value) {
    tab.value = 'review';
    await nextTick();
  } else if (reviewID && canReview.value) {
    tab.value = 'pending';
  }
  await scan();
}
onMounted(enterWorkbench);
function toggle(key: string) {
  chosen.value = chosen.value.includes(key) ? chosen.value.filter(k => k !== key) : [...chosen.value, key].slice(0, 20);
}
function togglePage() {
  chosen.value = pageSelected.value ? chosen.value.filter(k => !selectable.value.includes(k))
    : [...new Set([...chosen.value, ...selectable.value])].slice(0, 20);
}
function clearFilters() {
  group.value = '';
  issue.value = kind.value = keyword.value = '';
  chosen.value = [];
  page.value = 1;
}
function selectOpportunities(keys: string[]) {
  clearFilters();
  scope.value = new Set(keys);
  tab.value = 'audit';
}
async function refresh() {
  clearFilters();
  scope.value = null;
  await scan();
}
async function reviewArticles(selected: AuditRow[]) {
  chosen.value = selected.map(r => r.key);
  await preview(true);
}
async function preview(full: boolean) {
  await prepare(rows.value.filter(r => chosen.value.includes(r.key)), full);
  if (queue.value) {
    chosen.value = [];
    tab.value = 'review';
  }
}
async function start() {
  if (!ready.value.length || !budget.value) return;
  await generate();
}
async function discard() {
  try {
    await ElMessageBox.confirm('清空本批材料与未采用建议？不会修改已保存的内容。', '清空批次', { type: 'warning' });
    reset();
    tab.value = 'audit';
  } catch { /* 保留批次 */ }
}
</script>

<style scoped>
.workbench { color: #26384a; line-height: 1.65; }
.workbench p { margin: 6px 0; font-size: 14px; overflow-wrap: anywhere; }
.workbench h3 { margin: 0; font-size: 16px; line-height: 1.55; overflow-wrap: anywhere; }
.workbench small, .muted, .meta { color: #617286; font-size: 13px; overflow-wrap: anywhere; }
.stats, .selection, .filters, .controls, .entry-header { display: flex; align-items: center; flex-wrap: wrap; gap: 12px; }
.stats, .batch, .entry { background: #fff; border: 1px solid #e0e7ef; border-radius: 12px; padding: 20px; margin-bottom: 16px; }
.stats { display: grid; grid-template-columns: repeat(4, 1fr); gap: 20px; }
.stats button { display: grid; color: #566477; font-size: 13px; background: transparent; border: 1px solid transparent; text-align: left; border-radius: 8px; padding: 8px 12px; cursor: pointer; }
.stats button:hover, .stats button[aria-pressed=true] { background: #eff6fd; border-color: #b2d1ef; }
.row-actions { display: grid; justify-items: start; gap: 6px; }
.stats strong { font-size: 25px; color: #173955; font-variant-numeric: tabular-nums; }
.filters { margin: 16px 0; }
.filters .el-select { width: 156px; }
.filters .el-input { width: min(100%, 300px); }
.selection { margin: 8px 0; font-size: 14px; }
.workbench .el-button + .el-button { margin-left: 0; }
.audit-row { display: grid; grid-template-columns: 22px minmax(0,1fr) 170px 78px; gap: 14px; align-items: start; padding: 18px 20px; }
.audit-row + .audit-row { border-top: 1px solid #e8edf2; }
.audit-row h3 { color: #174875; margin: 4px 0; }
.meta span { color: #366b68; font-weight: 600; margin-right: 10px; }
.issues { display: flex; flex-wrap: wrap; gap: 6px; }
.workbench details { margin: 8px 0; }
.workbench summary { color: #1d5b92; cursor: pointer; font-size: 14px; }
.source { border-left: 3px solid #9ab4cb; padding: 6px 14px; background: #f5f8fc; white-space: pre-line; overflow-wrap: anywhere; }
.workbench .warning { color: #954b00; }
.batch { background: #f3f8fd; }
.controls { margin-top: 14px; }
.budget { width: 68px; min-height: 32px; border: 1px solid #b5c7d7; background: #fff; border-radius: 5px; padding: 0 8px; font: inherit; }
.diff { display: grid; gap: 16px; grid-template-columns: 1fr 2fr; padding: 12px 0; }
.diff p { padding: 8px 12px; background: #f6f8fa; border-radius: 5px; }
.diff p.new { background: #eaf7f0; color: #19533f; }
@media (max-width: 760px) {
  .stats { grid-template-columns: repeat(2,1fr); gap: 10px; }
  .audit-row { grid-template-columns: 18px 1fr; padding: 14px; gap: 8px; }
  .issues, .row-actions { grid-column: 2; justify-self: start; }
  .row-actions { display: flex; flex-wrap: wrap; }
  .diff { grid-template-columns: 1fr; }
  .filters .el-select { width: 100%; }
}
</style>
