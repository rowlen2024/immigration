<template>
  <div class="workbench">
    <AdminPageHeader title="SEO 工作台" description="站内检查不调用 AI。政策纠错核查已保存文章，SEO 优化只生成标题和描述。">
      <template #actions>
        <el-button v-if="busy" @click="stop">{{ busy === 'generate' ? '停止生成' : '停止' }}</el-button>
        <el-button v-if="allowed && tab === 'audit'" :disabled="!!busy" @click="refresh">
          {{ range ? '重新检查 SEO' : '重新全站检查' }}
        </el-button>
        <el-button v-if="allowed && tab === 'audit' && range" type="primary" :disabled="!!busy" @click="scanAll">
          全站检查
        </el-button>
      </template>
    </AdminPageHeader>
    <AdminEmptyState v-if="!loaded" title="正在核对权限" action-label="重新检查" @action="enterWorkbench" />
    <AdminEmptyState v-else-if="!allowed" title="没有可查看的内容" />
    <template v-else>
      <p v-if="message" class="warning" role="alert">{{ message }}</p>
      <p v-if="busy === 'scan'" role="status">{{ remote ? '正在读取文章…' : '正在检查' + (range ? sourceNames[range.resource] : '全站') + '，已读取 ' + progress + ' 条…' }}</p>
      <el-tabs v-model="tab" :before-leave="() => !busy || busy === 'scan'">
        <el-tab-pane label="站内检查" name="audit">
          <div ref="top" class="sources">
            <el-button v-for="source in sources" :key="source" :disabled="!!busy" :aria-pressed="activeSource === source"
              :type="activeSource === source ? 'primary' : 'default'" @click="browse(source)">
              {{ sourceNames[source] }}
            </el-button>
            <span v-if="!range && scanned" class="muted">正在查看全站结果，选择内容类型可切回单一来源。</span>
          </div>
          <SeoWorkbenchFilters v-if="scanned || (busy === 'scan' && summary)" :source="range?.resource" :kinds="kinds"
            :names="names" :summary="summary || localSummary" :filters="filters" :disabled="!!busy"
            :page="pageNumber" :total="paginationTotal" :loading="busy === 'scan'" :scoped="!!scope" @change="applyFilters" />
          <template v-if="scanned">
            <div v-if="rows.some(pickable) || chosen.length" class="selection">
              <el-checkbox :model-value="pageSelected" :disabled="!selectable.length || !!queue || !!busy" @change="togglePage">选择本页可生成项</el-checkbox>
              <span v-if="chosen.length">已选 {{ chosen.length }} / 20</span>
              <el-button v-if="chosen.length" link :disabled="!!busy" @click="selection = []">清空选择</el-button>
              <el-button v-if="queue" :disabled="!!busy" @click="tab = 'review'">继续当前批次</el-button>
              <template v-else-if="chosen.length">
                <el-button v-if="canBatchCorrect" type="primary" :disabled="!!busy" :loading="correcting" @click="startCorrections">批量政策纠错</el-button>
                <el-button type="primary" plain :disabled="!!busy || !selection.every(canGenerate)" :loading="busy === 'preview'" @click="preview()">批量优化 SEO</el-button>
              </template>
              <span v-else class="muted">一次最多选择 20 条。</span>
            </div>
            <p v-if="correctionProblem" class="warning" role="alert">纠错进度读取失败。{{ correctionProblem }} <el-button link type="primary" @click="refreshCorrections()">重新查询</el-button></p>
            <AdminTableShell v-if="current.length">
              <article v-for="{ row, relatedRows } in articles" :key="row.key" class="audit-row">
                <el-checkbox v-if="pickable(row)" :aria-label="'选择 '+row.subject" :disabled="!!queue || !!busy || (chosen.length >= 20 && !chosen.includes(row.key))"
                  :model-value="chosen.includes(row.key)" @change="toggle(row)" />
                <span v-else></span>
                <div class="copy">
                  <div class="meta"><span>{{ names[row.kind] }}{{ row.id ? ' #' + row.id : '' }}</span> {{ row.path }}</div>
                  <strong v-if="(row.kind === 'page' || row.kind === 'news') && row.subject !== row.title" class="original-title">原文 · {{ row.subject }}</strong>
                  <h3>{{ row.title || '标题缺失' }}</h3>
                  <p>{{ row.description || '描述缺失' }}</p>
                  <small>标题取自{{ row.titleSource }} · 描述取自{{ row.descriptionSource }}</small>
                  <details v-if="relatedRows.length">
                    <summary>对照其他页面的搜索标题和描述（{{ remote && relatedRows.length === 20 ? '最多显示 20 条' : relatedRows.length }}）</summary>
                    <p class="muted">检查未比对正文。请先核对原文，确认需要分别保留这些页面后，再调整搜索标题和描述。</p>
                    <div v-for="other in relatedRows" :key="other.path" class="source">
                      <strong>{{ other.title }}</strong>　{{ other.path }}
                      <p>{{ other.description }}</p>
                    </div>
                  </details>
                </div>
                <div class="issues">
                  <el-tag v-if="canCorrect(row) && latest.has(row.id)" type="info">
                    {{ correctionLabel(latest.get(row.id), row.baseRevision) }}
                  </el-tag>
                  <div class="seo-issues">
                    <el-tag v-for="item in row.issues" :key="item" size="small" :type="badge(item)">{{ item }}</el-tag>
                    <span v-if="!row.issues.length" class="muted">SEO 无异常</span>
                  </div>
                </div>
                <div class="row-actions">
                  <el-button v-if="canCorrect(row)" size="small" type="primary" :disabled="!!busy" @click="openCorrection(row)">
                    {{ latest.has(row.id) ? '查看纠错' : 'AI 政策纠错' }}
                  </el-button>
                  <el-button v-if="canGenerate(row)" link type="primary" :disabled="!!busy" @click="openReview(row)">优化 SEO</el-button>
                  <el-button v-if="canEdit(row)" link :disabled="!!busy" @click="openEditor(row)">回到编辑</el-button>
                </div>
              </article>
            </AdminTableShell>
            <AdminEmptyState v-else-if="filters.focusId && !total" title="未找到已发布的文章。" />
            <AdminEmptyState v-else title="没有符合条件的记录" />
            <div v-if="paginationTotal > 20" class="admin-pagination-wrap">
              <el-pagination :current-page="pageNumber" :disabled="!!busy" :page-size="20" :total="paginationTotal"
                :pager-count="5" layout="prev, pager, next" @current-change="turnPage" />
            </div>
          </template>
        </el-tab-pane>
        <el-tab-pane v-if="correctionAllowed" label="政策纠错" name="corrections">
          <CorrectionTasks v-if="tab === 'corrections'" ref="taskList" :disabled="!!busy"
            @open="correction = $event" @browse="tab = 'audit'" />
        </el-tab-pane>
        <el-tab-pane label="搜索表现" name="search">
          <SeoSearchData v-if="scanned && !range" :rows="rows" :site-url="siteUrl" @select="selectOpportunities" />
          <AdminEmptyState v-else-if="!busy" title="先做全站检查，再导入搜索数据" action-label="全站检查" @action="scanAll"
            description="需要所有可读页面的路径才能匹配 CSV。文件和搜索词只在当前工作台处理。" />
        </el-tab-pane>
        <el-tab-pane :label="'批量 SEO 建议' + (queue ? '（'+queue.entries.length+'）' : '')" name="review">
          <AdminEmptyState v-if="!queue" title="尚未选择要优化的内容" description="在站内检查中勾选页面、新闻或类目，然后点击「批量优化 SEO」。" action-label="去选择" @action="tab = 'audit'" />
          <template v-else>
            <div class="batch">
              <div>
                <h3>待生成 {{ ready.length }} 条 · 本批已确认调用 {{ queue.sent }} 次</h3>
                <p>每条调用 AI 一次，仅生成标题和描述，需逐条核对并保存。</p>
                <p>发送脱敏后的完整正文或类目简介、主题和现有 SEO。搜索词和统计数据留在本机。</p>
                <p>按顺序生成，失败不自动重试。已发出的请求可能计费，刷新会清空批次。</p>
              </div>
              <div class="controls">
                <span>本轮最多</span>
                <input v-model.number="budget" class="budget" type="number" aria-label="本轮请求预算" min="1" max="20" step="1" :disabled="!!busy || !ready.length" />
                <span>次</span>
                <el-button type="primary" :disabled="!!busy || !planned.length || !Number.isInteger(budget) || budget < 1 || budget > 20" :loading="busy === 'generate'" @click="start">确认生成 {{ planned.length }} 条</el-button>
                <el-button v-if="busy === 'generate'" @click="stop">停止本轮</el-button>
                <el-button v-else :disabled="!!busy" @click="discard">清空批次</el-button>
              </div>
            </div>
            <article v-for="e in queue.entries" :key="e.row.key" class="entry">
              <div class="entry-header">
                <el-tag :type="e.phase === 'error' || e.phase === 'stale' ? 'warning' : 'info'">
                  {{ e.phase === 'done' && e.result ? outcomes[e.result.status] : phases[e.phase] }}
                </el-tag>
                <h3>{{ e.row.subject }}</h3>
                <small>{{ e.row.path }}</small>
              </div>
              <details v-if="e.input">
                <summary>{{ e.result ? '查看已发送的内容' : '查看将发送的内容' }}</summary>
                <div class="source">
                  <strong>{{ e.input.subject }}</strong>
                  <p>标题　{{ e.input.title || '空' }}</p><p>描述　{{ e.input.description || '空' }}</p>
                  <p>{{ e.row.kind === 'category' ? '简介' : '正文' }}　{{ e.input.body || '空' }}</p>
                </div>
              </details>
              <p v-if="e.message" class="warning" role="alert">{{ e.message }}</p>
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
                <el-button v-if="e.phase === 'done'" type="primary" plain :disabled="!!busy" @click="openReview(e.row)">核对 SEO</el-button>
                <el-button v-if="canOpenResult(e)" type="primary" :disabled="!!busy" @click="openEditor(e.row,e)">到编辑器核对</el-button>
                <el-button v-if="e.phase === 'error'" :disabled="!!busy" @click="requeue(e)">重新排队</el-button>
                <el-button v-if="['done','ready','error'].includes(e.phase)" :disabled="!!busy" @click="e.phase = 'ignored'">忽略此条</el-button>
                <el-button v-if="e.phase === 'ignored'" :disabled="!!busy" @click="restoreEntry(e)">撤销忽略</el-button>
                <el-button v-if="e.phase === 'opened'" :disabled="!!busy" @click="restoreEntry(e)">重新核对</el-button>
                <small v-if="e.phase === 'opened'">已转交编辑器，保存状态请在原表单确认。</small>
              </div>
            </article>
          </template>
        </el-tab-pane>
      </el-tabs>
      <CorrectionDrawer v-if="correction && correctionAllowed" :target="correction" :apply="applyCorrection"
        @close="correction = undefined" @changed="onCorrectionChange" />
      <SeoReviewPanel v-if="panel" :key="panel.row.key" v-bind="panel" :related="related(panel.row)"
        :busy="busy" :saved="saved" :message="message" :has-next="!!nextRow"
        @close="panel = undefined" @next="nextReview" @save="saveAndCheck" @stop="stop" @suggest="suggest" />
    </template>
  </div>
</template>

<script setup lang="ts">
import { ElMessageBox } from 'element-plus';
import SeoSearchData from '~/components/admin/SeoSearchData.vue';
import { emptyFilters, type WorkbenchFilters, type WorkbenchSummary } from '~/utils/seo-review';
import SeoWorkbenchFilters from '~/components/admin/SeoWorkbenchFilters.vue';
import SeoReviewPanel from '~/components/admin/SeoReviewPanel.vue';
import CorrectionDrawer from '~/components/admin/CorrectionDrawer.vue';
import CorrectionTasks from '~/components/admin/CorrectionTasks.vue';
import { correctionLabel, correctionError, type CorrectionSelection, type CorrectionTarget } from '~/utils/ai-corrections';
import { LEGACY_ABOUT_PATH } from '~/utils/seo-indexing';
import type { AuditPage, AuditRow } from '~/utils/seo-audit';

definePageMeta({ layout: 'admin', middleware: 'auth' });
const { loaded, allowed, loadPermissions, canEdit, canGenerate, rows, scanned, progress, busy, message,
  siteUrl, scan, stop, queue, budget, ready, prepare, generate, canOpenResult, restoreEntry, requeue, openEditor, reset,
  panel, inspect, suggest, saveReview, saved, sources, range, total, filters, summary, comparisons, planned } = useSeoWorkbench();
/** 通过链接定位文章时，只接受正整数编号。 */
const route = useRoute();
const router = useRouter();
const focusId = Number(route.query.review_page_id);
const reviewID = Number.isSafeInteger(focusId) && focusId > 0 ? focusId : 0;
const tab = ref('audit');
/** 翻页后定位到新列表的开头。 */
const top = ref<HTMLElement>();
const names = { page: '普通页面', news: '新闻', category: '项目类目', project: '项目', home: '首页' };
/** 单页来源中只有页面和新闻共用列表。 */
const remote = computed(() => range.value?.resource === 'page');
const kinds = computed<AuditRow['kind'][]>(() => range.value ? ['page', 'news'] : [...new Set(rows.value.map(row => row.kind))]);
/** 站内检查按后台来源翻页，新闻和普通页面共用列表。 */
const sourceNames = {
  /** 后台已发布的页面和新闻。 */
  page: '页面与新闻',
  /** 后台已发布的项目类目。 */
  category: '项目类目',
  /** 后台已发布的项目。 */
  project: '项目',
  /** 站点首页。 */
  home: '首页',
};
const activeSource = computed(() => range.value?.resource);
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
const page = ref(1);
const pageNumber = computed(() => remote.value ? range.value!.page : page.value);
const scope = shallowRef<Set<string> | null>(null);
/** 翻页保留轻量选择快照，预览时再次校验底稿。 */
const selection = shallowRef<AuditRow[]>([]);
const chosen = computed(() => selection.value.map(row => row.key));
const byKey = computed(() => new Map(rows.value.map(r => [r.key, r])));
const related = (r: AuditRow) => remote.value ? comparisons.value.get(r.id) || []
  : r.similar.flatMap(key => byKey.value.get(key) || []);
const badge = (s: string) => /缺失/.test(s) ? 'danger' : /相似|重复|待核实/.test(s) ? 'warning' : 'info';
/** 非文章来源和跨来源检查均完成全量对照后，在完整结果内筛选。 */
function issuesOf(row: AuditRow) {
  return row.issues.length ? row.issues : ['无异常'];
}
const localSummary = computed<WorkbenchSummary>(() => {
  const issues: Record<string, number> = {};
  for (const row of rows.value) {
    for (const issue of issuesOf(row)) issues[issue] = (issues[issue] || 0) + 1;
  }
  return { all: rows.value.length, issues };
});
const filtered = computed(() => {
  const { keyword, kind, indexable, issues } = filters.value;
  const query = keyword.toLowerCase();
  return rows.value.filter(row => (!scope.value || scope.value.has(row.key)) && (!kind || row.kind === kind)
    && (!indexable || indexable === (row.indexable === null ? 'unknown' : String(row.indexable)))
    && (!issues.length || issuesOf(row).some(issue => issues.includes(issue)))
    && (!query || String(row.id) === query.replace(/^#/, '') || [row.title, row.subject, row.path].join(' ').toLowerCase().includes(query)));
});
const paginationTotal = computed(() => remote.value ? total.value : filtered.value.length);
const current = computed(() => remote.value ? rows.value : filtered.value.slice((page.value - 1) * 20, page.value * 20));
const notify = useNotify();
const corrections = useCorrections();
const correctionAllowed = corrections.allowed;
const correctionHandoff = useCorrectionHandoff();
const correction = shallowRef<CorrectionTarget>();
const taskList = ref<InstanceType<typeof CorrectionTasks>>();
const correcting = ref(false);
const canCorrect = (row: AuditRow) => correctionAllowed.value && ['page', 'news'].includes(row.kind)
  && row.path !== LEGACY_ABOUT_PATH && row.id > 0;
const pickable = (row: AuditRow) => canGenerate(row) || canCorrect(row);
const correctionIds = computed(() => tab.value === 'audit' && scanned.value ? current.value.filter(canCorrect).map(row => row.id) : []);
const { list: correctionList, error: correctionProblem, reload: refreshCorrections } = useCorrectionList(
  () => correctionIds.value.join(','), () => corrections.statuses(correctionIds.value),
);
const latest = computed(() => new Map(correctionList.value?.items.map(task => [task.page_id, task])));
const canBatchCorrect = computed(() => selection.value.length > 0 && selection.value.every(canCorrect));
function openCorrection(row: AuditRow) {
  if (busy.value || !canCorrect(row)) return;
  panel.value = undefined;
  correction.value = { pageId: row.id, title: row.subject, revision: row.baseRevision };
}
function onCorrectionChange() {
  if (tab.value === 'corrections') void taskList.value?.reload(true);
  else void refreshCorrections(true);
}
watch(correctionAllowed, value => { if (!value) correction.value = undefined; });
async function applyCorrection(choice: CorrectionSelection) {
  if (!corrections.active() || !await correctionHandoff.open(choice)) {
    notify.error(null, '无法打开编辑器，原文已保留。请刷新后重试。');
    return false;
  }
  return true;
}
async function startCorrections() {
  if (!canBatchCorrect.value || correcting.value || busy.value) return;
  const targets = selection.value;
  correcting.value = true;
  try {
    const text = '将按最新保存版本核查所选 ' + targets.length + ' 篇文章。脱敏后的标题和正文会发送给联网模型，可能产生费用。任务在后台运行，结果不会自动写入文章。';
    if (!await notify.confirm(text, '批量政策纠错').then(() => true, () => false)) return;
    if (!corrections.active() || selection.value !== targets || busy.value) return;
    const data = await corrections.batch(targets.map(row => row.id));
    const queued = new Set(data.items.map(task => task.page_id));
    selection.value = selection.value.filter(row => !queued.has(row.id));
    if (targets.some(row => !queued.has(row.id))) notify.error(null, '部分文章未加入队列，已保留勾选。请核对任务列表。');
    else notify.success('已提交 ' + targets.length + ' 篇文章，任务在后台进行。');
    tab.value = 'corrections';
  } catch (error) {
    if (corrections.active()) notify.error(null, correctionError(error));
  } finally { correcting.value = false; }
}
const selectable = computed(() => current.value.filter(pickable));
const pageSelected = computed(() => !!selectable.value.length && selectable.value.every(row => chosen.value.includes(row.key)));
/** 先计算每行的相似页面，避免重复查找。 */
const articles = computed(() => current.value.map(row => ({
  row,
  relatedRows: related(row),
})));
const remaining = shallowRef<string[]>([]);
/** 下一条使用重新检查后的版本，跳过被下架或已经失权的记录。 */
const nextRow = computed(() => remaining.value.map(key => {
  if (tab.value === 'review') return queue.value?.entries.find(entry => entry.row.key === key && entry.phase === 'done')?.row;
  return byKey.value.get(key);
}).find(row => row && canGenerate(row)));

/** 在相同底稿上打开批量生成的结果，不会再次调用 AI。 */
function openReview(row: AuditRow) {
  const entries = queue.value?.entries.filter(e => e.phase === 'done') || [];
  const order = tab.value === 'review' ? entries.map(e => e.row) : current.value;
  remaining.value = order.slice(order.findIndex(item => item.key === row.key) + 1).map(item => item.key);
  /** 只复用与当前底稿版本一致的批量结果。 */
  const entry = entries.find(e => e.row.key === row.key && e.row.revision === row.revision);
  return inspect(row, entry?.result);
}

/** 在当前可编辑的 SEO 记录中继续核对。 */
function nextReview() {
  if (nextRow.value) void openReview(nextRow.value);
}

/** 重新检查后保留当前筛选，修正消失的末页。 */
async function saveAndCheck() {
  await saveReview();
  if (!saved.value) return;
  selection.value = selection.value.filter(row => row.key !== panel.value?.row.key);
  page.value = Math.min(page.value, Math.max(1, Math.ceil(paginationTotal.value / 20)));
}

watch(allowed, value => { if (!value) selection.value = []; });

/** 仅在当前登录会话返回编辑器来源时恢复查询，不保留正文和结果集。 */
const restore = useState<{
  source?: AuditPage['resource'];
  page: number;
  filters: WorkbenchFilters;
  scope?: string[];
} | null>('seo-workbench-return', () => null);
onBeforeRouteLeave(to => {
  if (['audit', 'corrections'].includes(tab.value) && allowed.value && scanned.value &&
    ['/admin/pages', '/admin/project-categories', '/admin/projects', '/admin/settings'].includes(to.path)) {
    restore.value = { source: range.value?.resource, page: pageNumber.value, filters: filters.value,
      scope: scope.value ? [...scope.value] : undefined };
  }
});

/** 链接指定的文章优先于上次编辑的筛选条件。只在获得对应权限后恢复上次条件。 */
async function enterWorkbench() {
  await loadPermissions();
  const last = restore.value;
  restore.value = null;
  if (!allowed.value) return;
  if (reviewID && sources.value.includes('page')) {
    filters.value = { ...emptyFilters(), focusId: reviewID };
    await scan({ resource: 'page', page: 1 });
  } else if (last && (!last.source || sources.value.includes(last.source))) {
    filters.value = last.filters;
    scope.value = last.scope ? new Set(last.scope) : null;
    await scan(last.source && { resource: last.source, page: last.page });
    page.value = Math.min(last.page, Math.max(1, Math.ceil(paginationTotal.value / 20)));
  } else if (queue.value) {
    tab.value = 'review';
  } else await browse(sources.value[0]!);
}
/** 直达其他页签后，首次进入站内检查再读第一页。 */
watch(tab, value => {
  if (value === 'audit' && allowed.value && !scanned.value && !busy.value && !range.value) void browse(sources.value[0]!);
});
onMounted(enterWorkbench);
function toggle(row: AuditRow) {
  selection.value = chosen.value.includes(row.key) ? selection.value.filter(r => r.key !== row.key) : [...selection.value, row].slice(0, 20);
}
function togglePage() {
  selection.value = pageSelected.value ? selection.value.filter(r => !selectable.value.some(row => row.key === r.key))
    : [...selection.value, ...selectable.value.filter(row => !chosen.value.includes(row.key))].slice(0, 20);
}
/** 清除文章定位时同步移除路由编号，避免从编辑器返回又锁定同一篇。 */
function leaveFocus() {
  if (route.query.review_page_id) {
    const { review_page_id, ...query } = route.query;
    void router.replace({ query });
  }
}
async function applyFilters(next: WorkbenchFilters, clearScope = false) {
  if (busy.value) return;
  if (!next.focusId) leaveFocus();
  filters.value = next;
  if (clearScope) scope.value = null;
  page.value = 1;
  if (remote.value) await scan({ resource: 'page', page: 1 });
}
function selectOpportunities(keys: string[]) {
  filters.value = emptyFilters();
  selection.value = [];
  page.value = 1;
  scope.value = new Set(keys);
  tab.value = 'audit';
}
/** 指定来源独立统计。只有全站检查会读取所有来源并进行跨来源对照。 */
function browse(resource?: AuditPage['resource']) {
  leaveFocus();
  filters.value = emptyFilters();
  scope.value = null;
  page.value = 1;
  return scan(resource && { resource, page: 1 });
}
async function turnPage(target: number) {
  if (busy.value || target === pageNumber.value) return;
  if (remote.value) await scan({ resource: 'page', page: target });
  else page.value = target;
  await nextTick();
  top.value?.scrollIntoView({ block: 'start' });
}
function scanAll() {
  selection.value = [];
  return browse();
}
async function refresh() {
  await scan(range.value, true);
  page.value = Math.min(page.value, Math.max(1, Math.ceil(paginationTotal.value / 20)));
}
/** 只准备批次，等待确认后调用模型。 */
async function preview() {
  await prepare(selection.value);
  if (queue.value) {
    selection.value = [];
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
.selection, .controls, .entry-header { display: flex; align-items: center; flex-wrap: wrap; gap: 12px; }
.batch, .entry { background: #fff; border: 1px solid #e0e7ef; border-radius: 12px; padding: 20px; margin-bottom: 16px; }
.row-actions { display: grid; justify-items: start; gap: 6px; }
.sources { display: flex; flex-wrap: wrap; align-items: center; gap: 8px 14px; margin-bottom: 14px; scroll-margin-top: 76px; }
.selection { margin: 8px 0; font-size: 14px; }
.workbench .el-button + .el-button { margin-left: 0; }
.audit-row { display: grid; grid-template-columns: 22px minmax(0,1fr) 162px 120px; gap: 14px; align-items: start; padding: 18px 20px; }
.original-title { display: block; font-size: 13px; overflow-wrap: anywhere; }
.audit-row + .audit-row { border-top: 1px solid #e8edf2; }
.audit-row h3 { color: #174875; margin: 4px 0; }
.meta span { color: #366b68; font-weight: 600; margin-right: 10px; }
.issues { display: grid; justify-items: start; gap: 6px; }
.seo-issues { display: flex; flex-wrap: wrap; gap: 6px; }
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
  .audit-row { grid-template-columns: 18px minmax(0,1fr); padding: 14px; gap: 8px; }
  .issues, .row-actions { grid-column: 2; justify-self: start; }
  .row-actions { display: flex; flex-wrap: wrap; align-items: center; gap: 12px; }
  .diff { grid-template-columns: 1fr; }
}
</style>
