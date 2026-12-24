<template>
  <div class="workbench">
    <AdminPageHeader title="SEO 工作台" description="直接在文章行查看问题和复查进度。站内检查只读取已发布内容，不调用 AI。">
      <template #actions>
        <el-button v-if="busy" @click="stop">{{ busy === 'generate' ? '停止生成' : '停止' }}</el-button>
        <el-button v-if="allowed && tab === 'audit'" :disabled="!!busy || !!confirming" @click="refresh">
          {{ range ? '重新检查' : '重新全站检查' }}
        </el-button>
        <el-button v-if="allowed && tab === 'audit' && range" type="primary" :disabled="!!busy || !!confirming" @click="scanAll">
          全站检查
        </el-button>
      </template>
    </AdminPageHeader>
    <AdminEmptyState v-if="!loaded" title="正在核对权限" action-label="重新检查" @action="enterWorkbench" />
    <AdminEmptyState v-else-if="!allowed" title="没有可查看的内容" />
    <template v-else>
      <p v-if="message" class="warning" role="alert">{{ message }}</p>
      <p v-if="busy === 'scan'" role="status">{{ range ? '正在检查' + sourceNames[range.resource] + '第 ' + range.page + ' 页…' : '正在全站检查，已读取 ' + progress + ' 条…' }}</p>
      <el-tabs v-model="tab" :before-leave="() => !confirming && (!busy || busy === 'scan')">
        <el-tab-pane label="站内检查" name="audit">
          <div ref="top" class="sources">
            <el-button v-for="source in sources" :key="source" :disabled="!!busy || !!confirming" :aria-pressed="activeSource === source"
              :type="activeSource === source ? 'primary' : 'default'" @click="browse(source)">
              {{ sourceNames[source] }}
            </el-button>
            <el-checkbox v-if="canReview" :model-value="range?.resource === 'pending'" :disabled="!!busy || !!confirming"
              @change="value => value ? showPending() : browse('page')">只看待复查</el-checkbox>
            <el-select v-if="range?.resource === 'pending'" :model-value="range.status || ''" aria-label="待复查类型" placeholder="全部待复查"
              :disabled="!!busy || !!confirming" style="width: 165px" @change="showPending">
              <el-option label="全部待复查" value="" />
              <el-option v-for="(label, key) in reviewNames" :key="key" :label="label" :value="key" />
            </el-select>
            <el-tag v-if="range?.resource === 'focus'" closable @close="browse('page')">政策影响清单 · 文章 #{{ range.focusId }}</el-tag>
            <span v-if="!range && scanned" class="muted">正在查看全站结果，选择内容类型可返回按页浏览。</span>
          </div>
          <template v-if="scanned">
            <div v-if="range" class="scope-info">
              <strong>共 {{ total }} 条 · 第 {{ range.page }} 页</strong>
              <span>下方统计和搜索仅限本页。跨页查重请点「全站检查」。</span>
            </div>
            <div class="stats">
              <button v-for="stat in stats" :key="stat.label" type="button" :aria-pressed="group === stat.group"
                @click="filterGroup(stat.group)"><span>{{ stat.label }}</span><strong>{{ stat.n }}</strong></button>
            </div>
            <div class="filters">
              <el-input v-model="keyword" clearable :placeholder="range ? '搜索本页标题、名称或路径' : '搜索标题、页面名称或路径'" aria-label="站内搜索" />
              <el-select v-if="!range || activeSource === 'page'" v-model="kind" clearable placeholder="全部类型" aria-label="页面类型">
                <el-option v-for="value in kinds" :key="value" :value="value" :label="names[value]" />
              </el-select>
              <el-select v-model="issue" clearable placeholder="全部检查结果" aria-label="检查结果" @change="group = ''">
                <el-option v-for="item in issueTypes" :key="item" :value="item" :label="item" />
              </el-select>
              <el-tag v-if="scope" closable @close="scope = null">来自搜索表现</el-tag>
              <span class="muted">{{ range ? '本页匹配' : '共' }} {{ filtered.length }} 条</span>
            </div>
            <div v-if="rows.some(canGenerate) || chosen.length" class="selection">
              <el-checkbox :model-value="pageSelected" :disabled="!selectable.length || !!queue || !!busy" @change="togglePage">选择本页可生成项</el-checkbox>
              <span v-if="chosen.length">已选 {{ chosen.length }} / 20</span>
              <el-button v-if="chosen.length" link :disabled="!!busy" @click="selection = []">清空选择</el-button>
              <el-button v-if="queue" :disabled="!!busy" @click="tab = 'review'">继续当前批次</el-button>
              <template v-else-if="chosen.length">
                <el-button type="primary" plain :disabled="!!busy || !!confirming" :loading="busy === 'preview'" @click="preview(false)">预览发送材料</el-button>
                <el-button v-if="canReview" type="primary" :disabled="!!busy || !!confirming || !canBatchWrite" @click="preview(true)">预览全文优化</el-button>
              </template>
              <span v-else class="muted">勾选用于批量生成建议。单篇审核直接点文章旁的按钮。</span>
            </div>
            <p v-if="canBatchWrite && !queue" class="muted">「预览全文优化」会在确认后生成改写稿。只核对原稿请点文章旁的审核按钮。</p>
            <p v-if="group === '回退' || issue?.includes('回退')" class="muted">内容回退使用正文或名称补足字段。全站回退使用站点默认文案。</p>
            <p v-if="statusFailed" class="warning" role="alert">未能读取复查状态。<el-button link type="primary" @click="loadStatuses">重新读取</el-button></p>
            <AdminTableShell v-if="current.length">
              <article v-for="{ row, review } in articles" :key="row.key" class="audit-row">
                <el-checkbox v-if="canGenerate(row)" :aria-label="'选择 '+row.subject" :disabled="!!queue || !!busy || !!confirming || (chosen.length >= 20 && !chosen.includes(row.key))"
                  :model-value="chosen.includes(row.key)" @change="toggle(row)" />
                <span v-else></span>
                <div class="copy">
                  <div class="meta"><span>{{ names[row.kind] }}</span> {{ row.path }}</div>
                  <strong v-if="review && row.subject !== row.title" class="original-title">原文 · {{ row.subject }}</strong>
                  <h3>{{ row.title || '标题缺失' }}</h3>
                  <p>{{ row.description || '描述缺失' }}</p>
                  <small>标题取自{{ row.titleSource }} · 描述取自{{ row.descriptionSource }}</small>
                  <div v-if="review" class="review-reason">
                    <p v-if="review.status === 'untracked'">先审核原文，无需填写修订意见。</p>
                    <p v-else>{{ review.reason }}</p>
                    <p v-if="review.suggestion">{{ review.suggestion }}</p>
                    <template v-if="review.seo_review">
                      <p>SEO 标题：{{ review.seo_review.title || '（未填写）' }}</p>
                      <p>SEO 描述：{{ review.seo_review.description || '（未填写）' }}</p>
                    </template>
                  </div>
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
                  <el-tag v-if="review" type="warning">待复查 · {{ review.seo_review ? '仅 SEO' : review.status === 'untracked' ? '首次审核' : reviewNames[review.status] }}</el-tag>
                  <el-tag v-for="item in row.issues" :key="item" size="small" :type="badge(item)">{{ item }}</el-tag>
                  <span v-if="!row.issues.length && !review" class="muted">{{ range ? '本页 SEO 无异常' : 'SEO 无异常' }}</span>
                </div>
                <div class="row-actions">
                  <el-button v-if="review?.seo_review && canWrite(row)" type="primary" size="small" :loading="confirming === row.id"
                    :disabled="!!busy || !!confirming" @click="confirmSEO(review)">确认 SEO 已复核</el-button>
                  <el-button v-else-if="canWrite(row)" type="primary" :link="!review" :size="review ? 'small' : 'default'"
                    :disabled="!!busy || !!confirming || statusLoading" @click="openReview(row, true)">
                    {{ statusLoading ? '核对中…' : reviewLabel(row, true, review?.suggestion ? '按建议修订' : review ? '审核原文' : '审核全文') }}
                  </el-button>
                  <el-button v-if="canGenerate(row)" link type="primary" :disabled="!!busy || !!confirming" @click="openReview(row)">{{ reviewLabel(row, false, '审核 SEO') }}</el-button>
                  <el-button v-if="canEdit(row)" link :disabled="!!busy || !!confirming" @click="openEditor(row)">回到编辑</el-button>
                </div>
              </article>
            </AdminTableShell>
            <AdminEmptyState v-else-if="range?.resource === 'pending' && !total" title="本次筛选没有待复查记录。" />
            <AdminEmptyState v-else-if="range?.resource === 'focus' && !total" title="未找到已发布的文章。" />
            <AdminEmptyState v-else :title="range ? '本页没有符合条件的记录' : '没有符合条件的记录'" />
            <div v-if="paginationTotal > 20" class="admin-pagination-wrap">
              <el-pagination :current-page="range?.page ?? page" :disabled="!!busy || !!confirming" :page-size="20" :total="paginationTotal"
                :pager-count="5" layout="prev, pager, next" @current-change="turnPage" />
            </div>
          </template>
        </el-tab-pane>
        <el-tab-pane label="搜索表现" name="search">
          <SeoSearchData v-if="scanned && !range" :rows="rows" :site-url="siteUrl" @select="selectOpportunities" />
          <AdminEmptyState v-else-if="!busy" title="先做全站检查，再导入搜索数据" action-label="全站检查" @action="scanAll"
            description="需要所有可读页面的路径才能匹配 CSV。文件和搜索词只在当前工作台处理。" />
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
                <p>
                  <template v-if="e.task.coverage">已审核 {{ e.task.coverage.assessed }} / {{ e.task.coverage.total }} 处</template>
                  <template v-else>暂无审核结果</template>
                  · 本篇调用 {{ e.task.calls }} 次
                </p>
                <p v-for="(item, i) in e.task.issues" :key="i" class="warning">{{ item }}</p>
                <details>
                  <summary>查看候选正文</summary>
                  <h3>{{ e.task.stage === 'optimize' ? e.row.subject : e.task.article_title }}</h3>
                  <p v-for="b in e.task.blocks" :key="b.id">{{ b.text }}</p>
                </details>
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
      <OriginalReview v-if="original" :key="original.row.key" v-bind="original" :check="checkOriginal" :busy="!!busy" :message="message"
        @close="original = undefined" @denied="accessDenied" @recorded="originalRecorded" @revise="revise" />
      <SeoReviewPanel v-else-if="panel" :key="panel.row.key" v-bind="panel" :related="related(panel.row)" :task="currentTask"
        :busy="busy" :saved="saved" :message="message" :has-next="!!nextRow"
        @close="panel = undefined" @next="nextReview" @save="saveAndCheck" @stop="stop" @rewrite="rewrite" @revise="revise"
        @audit="auditOriginal(panel.row, panel.note)" />
    </template>
  </div>
</template>

<script setup lang="ts">
import { ElMessageBox } from 'element-plus';
import SeoSearchData from '~/components/admin/SeoSearchData.vue';
import { reviewNames, type ArticleReview } from '~/utils/seo-review';
import SeoReviewPanel from '~/components/admin/SeoReviewPanel.vue';
import OriginalReview from '~/components/admin/OriginalReview.vue';
import type { AuditPage, AuditRow } from '~/utils/seo-audit';

definePageMeta({ layout: 'admin', middleware: 'auth' });
const { loaded, allowed, loadPermissions, canEdit, canGenerate, rows, scanned, progress, busy, message,
  siteUrl, scan, stop, queue, budget, ready, prepare, generate, canOpenResult, restoreEntry, requeue, openEditor, reset,
  panel, inspect, reviewLabel, reviewNote, rewrite, revise, original, auditOriginal, checkOriginal, accessDenied, saveReview, saved, sources, range, total, pending,
  canReview, canWrite, activeTask, maximum, planned } = useSeoWorkbench();
/** 政策影响清单只会交接一个正整数文章编号。 */
const focusId = Number(useRoute().query.review_page_id);
const reviewID = Number.isSafeInteger(focusId) && focusId > 0 ? focusId : 0;
const tab = ref('audit');
/** 翻页后定位到新列表的开头。 */
const top = ref<HTMLElement>();
const names = { page: '普通页面', news: '新闻', category: '项目类目', project: '项目', home: '首页' };
/** 单页来源中只有页面和新闻共用列表。 */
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
  /** 复查分页只读取命中的文章。 */
  pending: '待复查文章',
  /** 通过政策影响清单打开的文章。 */
  focus: '指定文章',
};
/** 复查和定位仍在页面与新闻列表内处理。 */
const activeSource = computed(() => range.value?.resource === 'pending' || range.value?.resource === 'focus' ? 'page' : range.value?.resource);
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
/** 保留选中项的轻量快照，翻页不清空，预览时重新校验原稿。 */
const selection = shallowRef<AuditRow[]>([]);
const chosen = computed(() => selection.value.map(row => row.key));
const issueTypes = computed(() => [...new Set(rows.value.flatMap(r => r.issues))]);
const byKey = computed(() => new Map(rows.value.map(r => [r.key, r])));
const canBatchWrite = computed(() => !!selection.value.length && selection.value.every(canWrite));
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
/** 单页结果已经由服务端分页，全站检查完成后才在本地翻页。 */
const paginationTotal = computed(() => range.value ? total.value : filtered.value.length);
const current = computed(() => range.value ? filtered.value : filtered.value.slice((page.value - 1) * 20, page.value * 20));
const selectable = computed(() => current.value.filter(canGenerate));
const pageSelected = computed(() => !!selectable.value.length && selectable.value.every(row => chosen.value.includes(row.key)));
watch([keyword, kind, issue, scope, group], () => { page.value = 1; });
/** 服务端分页直接复用整页编号，输入本页关键词时不重复请求。全站模式只关联可见页。 */
const reviewTargets = computed(() => !canReview.value || !scanned.value ? [] : range.value ? rows.value : current.value);
/** 复核确认后更新当前筛选，末页被清空时回到上一页。 */
async function refreshReviews() {
  const request = range.value!;
  await scan(request);
  if (scanned.value && request.page > 1 && !rows.value.length) turnPage(request.page - 1);
}
/** 每行的待复查状态和人工确认操作。 */
const { reviewFor, loading: statusLoading, failed: statusFailed, load: loadStatuses, confirmSEO, confirming } = useSeoReviews(reviewTargets, pending, refreshReviews);
/** 待复查信息只在列表展示，交接给编辑器的仍是原始检查行。 */
const articles = computed(() => current.value.map(row => ({
  row,
  review: reviewFor(row),
})));
/** 单篇审核沿用打开时的候选顺序，避免复查去重后跳过下一篇。 */
const remaining = shallowRef<string[]>([]);
/** 只向当前全文复审传递同一记录的候选。 */
const currentTask = computed(() => panel.value?.full ? queue.value?.entries.find(e => e.phase === 'done'
  && e.row.key === panel.value?.row.key && e.row.revision === panel.value.row.revision)?.task : undefined);
/** 下一条使用重新检查后的版本，跳过被下架或已经失权的记录。 */
const nextRow = computed(() => remaining.value.map(key => {
  if (tab.value === 'review') return queue.value?.entries.find(entry => entry.row.key === key && entry.phase === 'done')?.row;
  return byKey.value.get(key);
}).find(row => row && (panel.value?.full ? canWrite(row) : canGenerate(row))));

/** 复用同范围的批量审核结果，全文意见不会被用作独立 SEO 生成依据。 */
function openReview(row: AuditRow, full = false) {
  const entries = queue.value?.entries.filter(e => e.phase === 'done') || [];
  const order = tab.value === 'review' ? entries.map(e => e.row) : current.value;
  remaining.value = order.slice(order.findIndex(item => item.key === row.key) + 1).map(item => item.key);
  const entry = entries.find(e => e.row.key === row.key && e.row.revision === row.revision && !!e.task === full);
  const review = tab.value === 'audit' ? reviewFor(row) : undefined;
  // “尚无记录”是状态，首次审核不把它作为问题交给文案助手。
  if (full && review && !review.suggestion && entry?.task?.state !== 'needs_review' && !reviewNote(row, full)) return auditOriginal(row);
  const reason = (full && review?.status !== 'untracked' || !full && review?.seo_review) ? review?.reason : '';
  return inspect(row, full, reason, full ? review?.suggestion : '', full ? undefined : entry?.result);
}

/** 原文通过不会改变底稿版本。清除此前的待修订提示，保留手写意见和单独的 SEO 笔记。 */
async function originalRecorded() {
  const current = original.value;
  if (!current) return;
  if (current.note) {
    const prior = reviewFor(current.row);
    current.note.reason = '';
    if (current.note.opinion === prior?.suggestion) current.note.opinion = '';
    current.note.stage = '审核中';
  }
  if (pending.value) await refreshReviews();
  else await loadStatuses();
}

/** 继续当前审核范围，不重新创建批次。 */
function nextReview() {
  if (!nextRow.value) return;
  void openReview(nextRow.value, panel.value!.full);
}

/** 重新检查后保留当前筛选，修正消失的末页。 */
async function saveAndCheck() {
  await saveReview();
  if (!saved.value) return;
  selection.value = selection.value.filter(row => row.key !== panel.value?.row.key);
  page.value = Math.min(page.value, Math.max(1, Math.ceil(filtered.value.length / 20)));
}

/** 点击全站汇总时展示与卡片计数一致的内容。 */
function filterGroup(value: string) {
  issue.value = kind.value = keyword.value = '';
  scope.value = null;
  group.value = value;
  page.value = 1;
}
watch(allowed, value => { if (!value) selection.value = []; });
/** 从政策清单或编辑器返回时不预读无关的站内列表。 */
async function enterWorkbench() {
  await loadPermissions();
  if (reviewID && canReview.value) {
    await scan({
      resource: 'focus',
      page: 1,
      focusId: reviewID,
    });
  } else if (queue.value) {
    tab.value = 'review';
  } else if (allowed.value) await browse(sources.value[0]!);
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
function clearFilters() {
  group.value = '';
  issue.value = kind.value = keyword.value = '';
  selection.value = [];
  page.value = 1;
}
function selectOpportunities(keys: string[]) {
  clearFilters();
  scope.value = new Set(keys);
  tab.value = 'audit';
}
/** 切换列表来源后从该来源的第一页开始。 */
function browse(resource: AuditPage['resource']) {
  filterGroup('');
  return scan({
    resource,
    page: 1,
  });
}
/** 只看待复查时，页码和总量由复查接口决定，不能在浏览页中截取。 */
function showPending(status?: ArticleReview['status'] | '') {
  filterGroup('');
  return scan({
    resource: 'pending',
    page: 1,
    status: status || undefined,
  });
}
/** 保留当前筛选，后台分页只加载用户点击的页码。 */
async function turnPage(target: number) {
  if (!range.value) page.value = target;
  else if (target !== range.value.page) await scan({
    ...range.value,
    page: target,
  });
  await nextTick();
  top.value?.scrollIntoView({ block: 'start' });
}
/** 跨页查重和搜索数据匹配需要明确发起全站检查。 */
function scanAll() {
  clearFilters();
  scope.value = null;
  return scan(undefined);
}
async function refresh() {
  clearFilters();
  scope.value = null;
  await scan(range.value && {
    ...range.value,
    page: 1,
  });
}
async function preview(full: boolean) {
  await prepare(selection.value, full);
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
.stats, .selection, .filters, .controls, .entry-header { display: flex; align-items: center; flex-wrap: wrap; gap: 12px; }
.stats, .batch, .entry { background: #fff; border: 1px solid #e0e7ef; border-radius: 12px; padding: 20px; margin-bottom: 16px; }
.stats { display: grid; grid-template-columns: repeat(4, 1fr); gap: 20px; }
.stats button { display: grid; color: #566477; font-size: 13px; background: transparent; border: 1px solid transparent; text-align: left; border-radius: 8px; padding: 8px 12px; cursor: pointer; }
.stats button:hover, .stats button[aria-pressed=true] { background: #eff6fd; border-color: #b2d1ef; }
.row-actions { display: grid; justify-items: start; gap: 6px; }
.stats strong { font-size: 25px; color: #173955; font-variant-numeric: tabular-nums; }
.filters { margin: 16px 0; }
.sources, .scope-info { display: flex; flex-wrap: wrap; align-items: center; gap: 8px 14px; margin-bottom: 14px; }
.sources { scroll-margin-top: 76px; }
.scope-info { color: #52677b; font-size: 14px; }
.scope-info strong { color: #173955; }
.filters .el-select { width: 156px; }
.filters .el-input { width: min(100%, 300px); }
.selection { margin: 8px 0; font-size: 14px; }
.workbench .el-button + .el-button { margin-left: 0; }
.audit-row { display: grid; grid-template-columns: 22px minmax(0,1fr) 162px 120px; gap: 14px; align-items: start; padding: 18px 20px; }
.review-reason { border-left: 3px solid #d8a554; padding-left: 10px; margin-top: 8px; color: #715327; }
.review-reason p { margin: 2px 0; white-space: pre-line; }
.original-title { display: block; font-size: 13px; overflow-wrap: anywhere; }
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
  .row-actions { display: flex; flex-wrap: wrap; align-items: center; gap: 12px; }
  .diff { grid-template-columns: 1fr; }
  .filters .el-select { width: 100%; }
}
</style>
