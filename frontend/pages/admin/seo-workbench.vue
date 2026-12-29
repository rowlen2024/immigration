<template>
  <div class="workbench">
    <AdminPageHeader title="SEO 工作台" description="站内检查不调用 AI。政策纠错核查已保存文章，SEO 优化只生成标题和描述。">
      <template #actions>
        <el-button v-if="busy" @click="stop">{{ busy === 'generate' ? '停止生成' : '停止' }}</el-button>
        <el-button v-if="allowed && tab === 'audit'" type="primary" :disabled="!!busy" @click="scan(page, true)">
          全站检查
        </el-button>
      </template>
    </AdminPageHeader>
    <AdminEmptyState v-if="!loaded" title="正在核对权限" action-label="重新检查" @action="enterWorkbench" />
    <AdminEmptyState v-else-if="!allowed" title="没有可查看的内容" />
    <template v-else>
      <p v-if="message" class="warning" role="alert">{{ message }}</p>
      <p v-if="busy === 'scan'" role="status">正在检查全站…</p>
      <p v-if="busy === 'paths'" role="status">正在读取站内路径…</p>
      <el-tabs v-model="tab" :before-leave="canSwitchTab">
        <el-tab-pane label="站内检查" name="audit">
          <div ref="top" class="audit-top">
            <SeoWorkbenchFilters v-if="summary" :kinds="kinds"
              :names="names" :summary="summary" :filters="filters" :disabled="!!busy"
              :page="page" :total="total" :loading="busy === 'scan'" :scoped="!!scope.length"
              :progress="correctionAllowed ? progress : undefined" @refresh="scanned ? refreshProgress() : scan()" @change="applyFilters" />
          </div>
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
            <p v-if="correctionProblem" class="warning" role="alert">纠错进度读取失败。{{ correctionProblem }} <el-button link type="primary" @click="refreshProgress()">重新查询</el-button></p>
            <AdminTableShell v-if="rows.length">
              <article v-for="row in rows" :key="row.key" class="audit-row">
                <el-checkbox v-if="pickable(row)" :aria-label="'选择 '+row.subject" :disabled="!!queue || !!busy || (chosen.length >= 20 && !chosen.includes(row.key))"
                  :model-value="chosen.includes(row.key)" @change="toggle(row)" />
                <span v-else></span>
                <div class="copy">
                  <div class="meta"><span>{{ names[row.kind] }}{{ row.id ? ' #' + row.id : '' }}</span> {{ row.path }}</div>
                  <strong v-if="(row.kind === 'page' || row.kind === 'news') && row.subject !== row.title" class="original-title">原文 · {{ row.subject }}</strong>
                  <h3>{{ row.title || '标题缺失' }}</h3>
                  <p>{{ row.description || '描述缺失' }}</p>
                  <small>标题取自{{ row.titleSource }} · 描述取自{{ row.descriptionSource }}</small>
                  <details v-if="row.related.length">
                    <summary>对照其他页面的搜索标题和描述（{{ row.related.length === 20 ? '最多显示 20 条' : row.related.length }}）</summary>
                    <p class="muted">检查未比对正文。请先核对原文，确认需要分别保留这些页面后，再调整搜索标题和描述。</p>
                    <div v-for="other in row.related" :key="other.kind + ':' + other.id" class="source">
                      <strong>{{ other.title }}</strong>　{{ other.path }}
                      <p>{{ other.description }}</p>
                    </div>
                  </details>
                </div>
                <div class="issues">
                  <CorrectionSummary v-if="canCorrect(row)" :article="row.correction" />
                  <div class="seo-issues">
                    <el-tag v-for="item in row.issues" :key="item" size="small" :type="badge(item)">{{ item }}</el-tag>
                    <span v-if="!row.issues.length" class="muted">SEO 无异常</span>
                  </div>
                </div>
                <div class="row-actions">
                  <el-button v-if="canCorrect(row)" size="small" type="primary" :disabled="!!busy" @click="openCorrection(row)">
                    {{ correctionAction(row.correction!) }}
                  </el-button>
                  <el-button v-if="canGenerate(row)" link type="primary" :disabled="!!busy" @click="openReview(row)">优化 SEO</el-button>
                  <el-button v-if="canEdit(row)" link :disabled="!!busy" @click="openEditor(row)">回到编辑</el-button>
                </div>
              </article>
            </AdminTableShell>
            <AdminEmptyState v-else-if="filters.focusId && !total" title="未找到已发布的文章。" />
            <AdminEmptyState v-else title="没有符合条件的记录" />
            <div v-if="total > 20" class="admin-pagination-wrap">
              <el-pagination :current-page="page" :disabled="!!busy" :page-size="20" :total="total"
                :pager-count="5" layout="prev, pager, next" @current-change="turnPage" />
            </div>
          </template>
        </el-tab-pane>
        <el-tab-pane label="搜索表现" name="search">
          <SeoSearchData v-if="paths" v-show="busy !== 'paths'" :rows="paths" :site-url="siteUrl" @select="selectOpportunities" />
          <AdminEmptyState v-else-if="!busy" title="未取得站内路径" action-label="重新读取" @action="readPaths" />
        </el-tab-pane>
        <el-tab-pane :label="'批量 SEO 建议' + (queue ? '（'+queue.entries.length+'）' : '')" name="review">
          <AdminEmptyState v-if="!queue" title="尚未选择要优化的内容" description="在站内检查中勾选页面、新闻或类目，然后点击「批量优化 SEO」。" action-label="去选择" @action="tab = 'audit'" />
          <template v-else>
            <div class="batch">
              <div>
                <h3>待生成 {{ ready.length }} 条 · 本批已确认调用 {{ queue.sent }} 次</h3>
                <p class="batch-progress" role="status">待处理 {{ pending.length }} 条 · 已保存 {{ savedCount }} 条 · 已保留原文 {{ keptCount }} 条</p>
                <p>每条调用 AI 一次。可采用标题、描述或两项，修改后再保存，也可直接保留原文。</p>
                <p>发送脱敏后的完整正文或类目简介、主题和现有 SEO。搜索词和统计数据留在本机。</p>
                <p>按顺序生成，失败不自动重试。已发出的请求可能计费，刷新会清空批次。</p>
              </div>
              <div class="controls">
                <el-button v-if="pending.length" type="primary" :disabled="!!busy" @click="openReview(pending[0]!.row)">处理下一篇</el-button>
                <template v-if="ready.length || busy === 'generate'">
                  <span>本轮最多</span>
                  <input v-model.number="budget" class="budget" type="number" aria-label="本轮请求预算" min="1" max="20" step="1" :disabled="!!busy || !ready.length" />
                  <span>次</span>
                  <el-button type="primary" :disabled="!!busy || !planned.length || !Number.isInteger(budget) || budget < 1 || budget > 20" :loading="busy === 'generate'" @click="start">确认生成 {{ planned.length }} 条</el-button>
                </template>
                <el-button v-if="busy === 'generate'" @click="stop">停止本轮</el-button>
                <el-button v-else :disabled="!!busy" @click="discard">清空批次</el-button>
              </div>
            </div>
            <article v-for="e in queue.entries" :key="e.row.key" class="entry">
              <div class="entry-header">
                <el-tag :type="e.phase === 'saved' ? 'success' : e.phase === 'done' ? 'primary' : e.phase === 'error' || e.phase === 'stale' ? 'warning' : 'info'">
                  {{ phases[e.phase] }}
                </el-tag>
                <h3>{{ e.row.subject }}</h3>
                <small>{{ e.row.path }}</small>
              </div>
              <details v-if="e.input && e.phase !== 'kept'">
                <summary>{{ e.result ? '查看已发送的内容' : '查看将发送的内容' }}</summary>
                <div class="source">
                  <strong>{{ e.input.subject }}</strong>
                  <p>标题　{{ e.input.title || '空' }}</p><p>描述　{{ e.input.description || '空' }}</p>
                  <p>{{ e.row.kind === 'category' ? '简介' : '正文' }}　{{ e.input.body || '空' }}</p>
                </div>
              </details>
              <p v-if="e.message" class="warning" role="alert">{{ e.message }}</p>
              <template v-if="e.result && e.phase !== 'kept'">
                <p>{{ e.result.reason }}</p>
                <p v-for="issue in e.result.issues" :key="issue.code + issue.quote" class="warning">{{ issue.reason }}</p>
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
                <el-button v-if="e.phase === 'done'" :disabled="!!busy" @click="retainReview(e.row)">保留原文</el-button>
                <el-button v-if="canOpenResult(e)" type="primary" :disabled="!!busy" @click="openEditor(e.row,e)">到编辑器核对</el-button>
                <el-button v-if="e.phase === 'error'" :disabled="!!busy" @click="requeue(e)">重新排队</el-button>
                <el-button v-if="['done','ready','error'].includes(e.phase)" :disabled="!!busy" title="从本批待办中移除，保留手改，不计入已保留原文" @click="e.phase = 'ignored'">忽略此条</el-button>
                <el-button v-if="e.phase === 'ignored'" :disabled="!!busy" @click="restoreEntry(e)">撤销忽略</el-button>
                <el-button v-if="e.phase === 'kept'" :disabled="!!busy" @click="restoreEntry(e)">撤销保留</el-button>
                <el-button v-if="e.phase === 'opened'" :disabled="!!busy" @click="restoreEntry(e)">重新核对</el-button>
                <small v-if="e.phase === 'opened'">已转交编辑器，保存状态请在原表单确认。</small>
              </div>
            </article>
          </template>
        </el-tab-pane>
      </el-tabs>
      <CorrectionDrawer v-if="correction && correctionAllowed" :target="correction"
        @close="correction = undefined" @changed="onCorrectionChange" @saved="onCorrectionSaved" />
      <SeoReviewPanel v-if="panel" :key="panel.row.key" v-bind="panel" :related="panel.row.related"
        :busy="busy" :saved="saved" :message="message" :has-next="!!nextRow"
        @close="panel = undefined" @next="nextReview" @retain="keepAndContinue" @save="saveAndCheck" @stop="stop" @suggest="suggest" />
    </template>
  </div>
</template>

<script setup lang="ts">
import { ElMessage, ElMessageBox } from 'element-plus';
import SeoSearchData from '~/components/admin/SeoSearchData.vue';
import { emptyFilters, type WorkbenchFilters } from '~/utils/seo-review';
import SeoWorkbenchFilters from '~/components/admin/SeoWorkbenchFilters.vue';
import SeoReviewPanel from '~/components/admin/SeoReviewPanel.vue';
import CorrectionDrawer from '~/components/admin/CorrectionDrawer.vue';
import CorrectionSummary from '~/components/admin/CorrectionSummary.vue';
import { correctionAction, correctionError, hasCorrectionReport, inProgress, type SavedCorrection, type CorrectionTarget } from '~/utils/ai-corrections';
import { LEGACY_ABOUT_PATH } from '~/utils/seo-indexing';
import type { AuditKey, AuditRow } from '~/utils/seo-audit';

definePageMeta({ layout: 'admin', middleware: 'auth' });
const { loaded, allowed, loadPermissions, canEdit, canGenerate, rows, scanned, paths, readPaths, correctionRevision, busy, message,
  corrections, progress, refreshProgress, stopPolling, correctionProblem,
  siteUrl, scan, stop, queue, budget, ready, prepare, generate, canOpenResult, restoreEntry, requeue, openEditor, reset,
  panel, inspect, suggest, saveReview, retainReview, saved, kinds, scope, page, total, filters, summary, planned } = useSeoWorkbench();
/** 通过链接定位文章时，只接受正整数编号。 */
const route = useRoute();
const router = useRouter();
const focusId = Number(route.query.review_page_id);
const reviewID = Number.isSafeInteger(focusId) && focusId > 0 ? focusId : 0;
const tab = ref('audit');
/** 内部回跳会同时切换页签并发起查询，只在操作期间阻止用户切走。 */
function canSwitchTab(next: string | number) {
  return next === tab.value || !busy.value;
}
/** 翻页后定位到新列表的开头。 */
const top = ref<HTMLElement>();
const names = {
  /** 文章合并筛选项。 */
  'page,news': '页面与新闻',
  page: '普通页面',
  news: '新闻',
  category: '项目类目',
  project: '项目',
  home: '首页',
};
const phases = {
  ready: '待生成',
  sending: '正在生成',
  done: '待处理',
  kept: '已保留原文',
  error: '调用失败',
  stale: '未发送或已失效',
  ignored: '已忽略',
  opened: '已转交',
  saved: '已保存',
};
const pending = computed(() => queue.value?.entries.filter(entry => entry.phase === 'done') || []);
const savedCount = computed(() => queue.value?.entries.filter(entry => entry.phase === 'saved').length || 0);
const keptCount = computed(() => queue.value?.entries.filter(entry => entry.phase === 'kept').length || 0);
/** 翻页保留轻量选择快照，预览时再次校验底稿。 */
const selection = shallowRef<AuditRow[]>([]);
const chosen = computed(() => selection.value.map(row => row.key));
const byKey = computed(() => new Map(rows.value.map(r => [r.key, r])));
const badge = (s: string) => /缺失/.test(s) ? 'danger' : /相似|重复|待核实/.test(s) ? 'warning' : 'info';
const notify = useNotify();
const correctionAllowed = corrections.allowed;
const correction = shallowRef<CorrectionTarget>();
const correcting = ref(false);
const canCorrect = (row: AuditRow) => correctionAllowed.value && !!row.correction && ['page', 'news'].includes(row.kind)
  && row.path !== LEGACY_ABOUT_PATH && row.id > 0;
const pickable = (row: AuditRow) => canGenerate(row) || canCorrect(row);
// 统计覆盖全部已发布文章，即使检查中的记录因筛选或翻页离开当前页也要继续更新。
watch([tab, progress, busy, scanned, correctionAllowed, correctionProblem], (_, __, cleanup) => {
  if (tab.value !== 'audit' || !scanned.value || !correctionAllowed.value || busy.value) {
    stopPolling();
    return;
  }
  if (!progress.value?.active || correctionProblem.value) return;
  const timer = setTimeout(refreshProgress, 5500);
  cleanup(() => clearTimeout(timer));
});
const canBatchCorrect = computed(() => selection.value.length > 0 && selection.value.every(canCorrect));
/** 打开纠错前读取完整版本，供提交时核对。 */
async function openCorrection(row: AuditRow) {
  if (busy.value || !canCorrect(row)) return;
  panel.value = undefined;
  const revision = await correctionRevision(row);
  if (revision && canCorrect(row)) correction.value = {
    pageId: row.id,
    title: row.subject,
    revision,
  };
}
function onCorrectionChange() {
  void refreshProgress();
}
watch(correctionAllowed, value => { if (!value) correction.value = undefined; });
function onCorrectionSaved(article: SavedCorrection) {
  if (correction.value?.pageId !== article.page_id) return;
  correction.value = { ...correction.value, revision: article.base_revision, title: article.title };
  selection.value = selection.value.filter(row => !canCorrect(row) || row.id !== article.page_id);
  void scan(page.value, true);
}
async function startCorrections() {
  if (!canBatchCorrect.value || correcting.value || busy.value) return;
  const targets = selection.value;
  correcting.value = true;
  try {
    // 跨页勾选期间可能已有其他窗口完成检查。确认前先排除运行中、已有当前报告和已被替代的任务。
    const status = await corrections.statuses(targets.map(row => row.id));
    if (!corrections.active() || selection.value !== targets || busy.value) return;
    const latest = new Map(status.items.map(task => [task.page_id, task]));
    const pending = targets.filter(row => {
      const current = latest.get(row.id);
      return (current?.id || 0) === row.correction?.id && !inProgress(current)
        && !(hasCorrectionReport(current) && !current?.stale);
    });
    const skipped = targets.length - pending.length;
    if (!pending.length) {
      ElMessage.info('所选文章已有当前报告、正在检查或已有更新任务，本次未提交。需要再次核查时请打开单篇报告。');
      void refreshProgress();
      return;
    }
    const text = '本次核查 ' + pending.length + ' 篇文章。' + (skipped ? '已跳过 ' + skipped + ' 篇已有报告、检查中或任务已更新的文章。' : '')
      + '最新保存稿的脱敏标题和正文会发送给联网模型，可能产生费用。任务在后台运行，结果不会自动写入文章。';
    if (!await notify.confirm(text, '批量政策纠错').then(() => true, () => false)) return;
    if (!corrections.active() || selection.value !== targets || busy.value) return;
    const data = await corrections.batch(pending.map(row => row.id), pending.map(row => row.correction!.id));
    const queued = new Set(data.items.map(task => task.page_id));
    selection.value = selection.value.filter(row => !targets.includes(row) || (pending.includes(row) && !queued.has(row.id)));
    if (pending.some(row => !queued.has(row.id))) notify.error(null, '部分文章未加入队列，已保留勾选。请刷新进度。');
    else notify.success('已提交 ' + targets.length + ' 篇文章，任务在后台进行。');
    void refreshProgress();
  } catch (error) {
    if (corrections.active()) {
      notify.error(null, correctionError(error));
      void refreshProgress();
    }
  } finally { correcting.value = false; }
}
const selectable = computed(() => rows.value.filter(pickable));
const pageSelected = computed(() => !!selectable.value.length && selectable.value.every(row => chosen.value.includes(row.key)));
const remaining = shallowRef<string[]>([]);
/** 下一条使用重新检查后的版本，跳过被下架或已经失权的记录。 */
const nextRow = computed(() => remaining.value.map(key => {
  if (tab.value === 'review') return pending.value.find(entry => entry.row.key === key)?.row;
  return byKey.value.get(key);
}).find(row => row && canGenerate(row)));

/** 在相同底稿上打开批量生成的结果，不会再次调用 AI。 */
async function openReview(row: AuditRow) {
  const order = tab.value === 'review' ? pending.value.map(e => e.row) : rows.value;
  const entry = pending.value.find(e => e.row.key === row.key && e.row.revision === row.revision);
  await inspect(row, entry?.result, entry?.baseRevision);
  // 下一篇无法打开时，保留当前稿及继续处理的顺序。
  if (panel.value?.row.key === row.key) {
    remaining.value = order.slice(order.findIndex(item => item.key === row.key) + 1).map(item => item.key);
  }
}

/** 暂时跳过不改变本条状态，已完成时若没有下一条则回到列表。 */
function nextReview() {
  if (nextRow.value) void openReview(nextRow.value);
  else panel.value = undefined;
}

async function keepAndContinue() {
  if (panel.value && await retainReview(panel.value.row)) nextReview();
}

/** 等保存及复查完成后再找下一篇，出错时留在当前记录。 */
async function saveAndCheck(advance: boolean) {
  const reviewed = await saveReview();
  if (!saved.value || !panel.value) return;
  selection.value = selection.value.filter(row => row.key !== panel.value?.row.key);
  if (advance && reviewed) {
    notify.success('《' + panel.value.row.subject + '》' + saved.value);
    nextReview();
  }
}

watch(summary, value => { if (!value) selection.value = []; });

/** 仅在当前登录会话返回编辑器来源时恢复查询，不保留正文和结果集。 */
const restore = useState<{
  /** 离开时的实际结果页。 */
  page: number;
  /** 工作台筛选条件。 */
  filters: WorkbenchFilters;
  /** 搜索表现选中的站内编号。 */
  scope: AuditKey[];
} | null>('seo-workbench-return', () => null);
onBeforeRouteLeave(to => {
  if (tab.value === 'audit' && allowed.value && scanned.value &&
    ['/admin/pages', '/admin/project-categories', '/admin/projects', '/admin/settings'].includes(to.path)) {
    restore.value = {
      page: page.value,
      filters: filters.value,
      scope: scope.value,
    };
  }
});

/** 链接指定的文章优先于上次编辑的筛选条件。只在获得对应权限后恢复上次条件。 */
async function enterWorkbench() {
  await loadPermissions();
  const last = restore.value;
  restore.value = null;
  if (!allowed.value) return;
  if (reviewID) {
    filters.value = {
      ...emptyFilters(),
      focusId: reviewID,
    };
  } else if (last) {
    filters.value = last.filters;
    scope.value = last.scope;
    page.value = last.page;
  } else if (queue.value) {
    tab.value = 'review';
  }
  await scan();
}
/** 仅打开搜索表现时获取跨页路径，文件留在当前组件内。 */
watch(tab, value => {
  if (value === 'search') void readPaths();
  if (value === 'audit' && scanned.value && correctionAllowed.value) void refreshProgress();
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
  if (clearScope) scope.value = [];
  await scan(1);
}
/** 从本地匹配结果提取站内标识，避免发送文件和查询词。 */
function selectOpportunities(keys: string[]) {
  const selected = new Set(keys);
  scope.value = paths.value!.filter(row => selected.has(row.key)).map(({ kind, id }) => ({
    kind,
    id,
  }));
  selection.value = [];
  tab.value = 'audit';
  void applyFilters(emptyFilters());
}
/** 翻页使用服务端实际返回的页码，保留原筛选和跨页选择。 */
async function turnPage(target: number) {
  if (busy.value || target === page.value) return;
  await scan(target);
  await nextTick();
  top.value?.scrollIntoView({ block: 'start' });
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
.audit-top { scroll-margin-top: 76px; }
.selection { margin: 8px 0; font-size: 14px; }
.workbench .el-button + .el-button { margin-left: 0; }
.audit-row { display: grid; grid-template-columns: 22px minmax(0,1fr) 162px 120px; gap: 14px; align-items: start; padding: 18px 20px; }
.original-title { display: block; font-size: 13px; overflow-wrap: anywhere; }
.audit-row + .audit-row { border-top: 1px solid #e8edf2; }
.audit-row h3 { color: #174875; margin: 4px 0; }
.meta span { color: #366b68; font-weight: 600; margin-right: 10px; }
.issues { display: grid; justify-items: start; gap: 6px; }
.issues .correction-summary { flex-direction: column; align-items: flex-start; }
.seo-issues { display: flex; flex-wrap: wrap; gap: 6px; }
.workbench details { margin: 8px 0; }
.workbench summary { color: #1d5b92; cursor: pointer; font-size: 14px; }
.source { border-left: 3px solid #9ab4cb; padding: 6px 14px; background: #f5f8fc; white-space: pre-line; overflow-wrap: anywhere; }
.workbench .warning { color: #954b00; }
.batch { background: #f3f8fd; }
.batch-progress { font-weight: 600; color: #115e59; }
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
