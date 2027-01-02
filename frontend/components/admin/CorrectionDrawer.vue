<template>
  <el-drawer :model-value="true" size="min(1060px, 100%)" title="AI 政策纠错" append-to-body class="policy-correction-panel"
    :show-close="!writing" :close-on-click-modal="false" :close-on-press-escape="!writing" @close="emit('close')">
    <div class="correction-drawer">
      <div class="lead">
        <span>文章 #{{ target.pageId }}</span>
        <span v-if="task">任务 #{{ task.id }} · {{ correctionVersion(task) }}</span>
        <el-button type="primary" link :disabled="writing || !!preview" @click="showHistory = !showHistory">
          {{ showHistory ? '返回纠错' : '历史记录' }}
        </el-button>
      </div>
      <h3>{{ task?.title || target.title }}</h3>
      <template v-if="showHistory">
        <p>仅显示本人可见的任务。历史记录只供对照，请在最新任务中操作。</p>
        <div v-for="item in records?.items" :key="item.id" class="row record">
          <div>
            <div class="row">
              <strong>#{{ item.id }}</strong>
              <CorrectionSummary :task="item" />
              <span v-if="item.id === records?.latest_id">最新任务</span>
              <span v-else-if="records?.latest_id">已有后续任务 #{{ records.latest_id }}</span>
            </div>
            <div>{{ reviewTime.format(new Date(item.created_at)) }} · {{ correctionVersion(item) }} · 任务预算已用 {{ item.calls }} 次</div>
          </div>
          <el-button :disabled="writing" @click="openTask(item.id)">查看记录</el-button>
        </div>
        <p v-if="historyError" role="alert" class="warning">{{ historyError }} <el-button link @click="reloadHistory()">重试</el-button></p>
        <p v-else-if="!records" role="status">正在加载历史记录…</p>
        <p v-else-if="!records.total">还没有纠错记录。</p>
        <el-pagination v-if="records && records.total > 10" v-model:current-page="historyPage"
          :total="records.total" :page-size="10" layout="prev, pager, next" :pager-count="5" />
      </template>
      <template v-else>
        <div v-if="error" ref="warning" class="warning" role="alert">
          {{ error }}
          <el-button :disabled="writing" type="primary" link @click="refresh()">刷新结果</el-button>
        </div>
        <p v-if="loading && !task" role="status">正在查询最新任务…</p>
        <div v-else-if="!task && !error" class="intro">
          <strong>查证文章中的政策与官方数据</strong>
          <p>核对已保存的标题和正文，查找金额、日期、资格、限制条件等具体问题。保留作者观点、服务介绍和正常联系方式。</p>
          <p>通过当前模型渠道发送脱敏文字并按需查阅官方资料。每篇通常请求一次，补读后最多追加一次核对。补查和重试均计入额度，可能产生费用。关闭面板后任务仍会继续，不会自动修改文章。</p>
          <p v-if="editing">未保存的编辑不会发送。需要核查改稿时，请先保存后再开始。</p>
        </div>
        <template v-if="task">
          <section class="summary" aria-live="polite">
            <div class="row">
              <CorrectionSummary :task="task" />
              <span>{{ reviewTime.format(new Date(task.updated_at)) }}</span>
              <el-button size="small" :loading="loading" :disabled="writing || !!preview" @click="refresh()">刷新</el-button>
            </div>
            <span v-if="running && task.stage">{{ task.stage }} · </span>任务预算已用 {{ task.calls }} 次
            <span v-if="task.tokens"> · 已记录 {{ task.tokens.toLocaleString() }} tokens</span>
            <p v-if="running"><progress aria-label="政策纠错进行中"></progress>任务在后台执行，可关闭面板稍后查看。</p>
            <p v-if="historical" role="status">这是历史记录，仅供对照。最新任务为 #{{ report?.latest_id }}。</p>
            <p v-else-if="task.status === 'expired'" class="error">任务已过期，未生成报告。可按最新保存稿重新核查。</p>
            <p v-else-if="task.error" class="error">{{ task.error }}</p>
            <p v-if="saved" role="status">已保存 {{ saved.ids.length }} 处修改。以下为保存前的核查报告，旧建议不能重复保存。</p>
            <p v-else-if="!historical && stale && task.status !== 'expired'" role="status">文章已更新。本次报告仅供对照，无法覆盖新稿。</p>
            <details v-if="report?.limits.length" :key="report.id" :open="!report.findings.length">
              <summary>{{ report.limits.length }} 项未核实</summary>
              <p>以下事项仍需核实。引用或写回校验未通过的修改已保留原文。</p>
              <CorrectionLimits :limits="report.limits" />
            </details>
          </section>
          <CorrectionReportView v-if="report && finished" :key="report.id" :report="report" :busy="busy"
            :editable="canAdopt" :preview-ids="preview?.ids" :saved="!!saved" @decision="decide" />
          <p v-else-if="finished && !loading && !error" class="warning">报告尚未读取，请刷新结果。</p>
        </template>
      </template>
    </div>
    <template #footer>
      <div class="footer">
        <p v-if="saved && !showHistory" role="status">
          已保存 {{ saved.ids.length }} 处修改。{{ published ? '已更新官网。' : '文章仍为草稿。' }}
        </p>
        <p v-else-if="preview">
          <strong>{{ published ? '文章已发布，保存后将更新官网。' : '保存后仍为草稿。' }}</strong>
          仅写入这 {{ preview.ids.length }} 处修改，保留原 SEO。
          <span v-if="preview.ids.length < kept">其余未忽略的建议仍为待处理。若确定保留原文，请先返回选择并忽略相应建议。保存后需核查新稿才能继续采用。</span>
          <span v-if="seoActive">当前 SEO 建议基于旧稿，保存后请重新核对。</span>
        </p>
        <p v-else-if="canAdopt && kept && !showHistory">
          已选 {{ accepted }} / {{ kept }} 处。全部采用会跳过已忽略项，保存前可对比改动。
        </p>
        <p v-if="canAdopt && !showHistory && saveBlocked" class="error" role="alert">{{ saveBlocked }}</p>
        <div class="row controls">
          <template v-if="preview && !saved">
            <el-button :disabled="writing" @click="preview = undefined">返回选择</el-button>
            <el-button type="primary" :loading="writing" :disabled="busy || !!saveBlocked" @click="save">
              {{ published ? '保存并更新官网' : '保存草稿' }}
            </el-button>
          </template>
          <el-button v-else :disabled="writing" @click="emit('close')">关闭</el-button>
          <el-button v-if="preview && saved" @click="preview = undefined">查看报告</el-button>
          <template v-if="!showHistory && !preview">
            <el-button v-if="historical" type="primary" :disabled="busy" @click="refresh(0)">查看最新任务</el-button>
            <el-button v-else-if="running" :disabled="busy" @click="cancel">取消任务</el-button>
            <template v-else-if="!error">
              <el-button v-if="task && !stale && ['cancelled', 'failed'].includes(task.status)"
                type="primary" :disabled="busy" @click="start(true)">重试任务</el-button>
              <el-button v-else-if="!loading || task" :disabled="busy" :type="!canAdopt ? 'primary' : 'default'"
                @click="start(false)">{{ task ? '重新核查' : '开始核查' }}</el-button>
            </template>
            <el-button v-if="canAdopt && kept > accepted" :type="accepted ? 'default' : 'primary'" :disabled="busy"
              @click="review('all')">全部采用</el-button>
            <el-button v-if="canAdopt && accepted" type="primary" :disabled="busy"
              @click="review('selected')">保存已选（{{ accepted }}）</el-button>
          </template>
        </div>
      </div>
    </template>
  </el-drawer>
</template>

<script setup lang="ts">
import { correctionVersion, correctionError, compareCorrections, hasCorrectionReport, inProgress, isOutdated, selectCorrections,
  type CorrectionFinding, type CorrectionTarget, type CorrectionReport, type CorrectionSelection, type CorrectionTask,
  type SavedCorrection } from '~/utils/ai-corrections';
import { reviewTime } from '~/utils/seo-review';
import CorrectionReportView from './CorrectionReportView.vue';
import CorrectionSummary from './CorrectionSummary.vue';
import CorrectionLimits from './CorrectionLimits.vue';

const props = defineProps<{
  target: CorrectionTarget;
  editing?: boolean;
  saveBlocked?: string;
  seoActive?: boolean;
}>();
const emit = defineEmits<{ close: []; changed: []; saved: [article: SavedCorrection] }>();
const api = useCorrections();
const notify = useNotify();
const showHistory = ref(false);
const historyPage = ref(1);
const task = shallowRef<CorrectionTask>();
const report = shallowRef<CorrectionReport>();
const preview = shallowRef<CorrectionSelection>();
const saved = shallowRef<CorrectionSelection>();
const published = computed(() => report.value?.page_status === 'published');
const loading = ref(false);
const writing = ref(false);
const error = ref('');
const warning = ref<HTMLElement>();
const busy = computed(() => loading.value || writing.value);
const running = computed(() => inProgress(task.value));
const stale = computed(() => task.value && isOutdated(task.value, props.target.revision));
const finished = computed(() => hasCorrectionReport(task.value));
const historical = computed(() => !!report.value?.latest_id && report.value.id !== report.value.latest_id);
const canAdopt = computed(() => !!report.value && !historical.value && finished.value && !stale.value && !saved.value && !error.value
  && !!compareCorrections(report.value));
const kept = computed(() => report.value?.findings.filter(item => item.decision !== 'ignored').length || 0);
const accepted = computed(() => report.value?.findings.filter(item => item.decision === 'accepted').length || 0);
const { list: records, error: historyError, reload: reloadHistory } = useCorrectionList(
  () => showHistory.value && api.allowed.value ? props.target.pageId + ':' + historyPage.value : '',
  () => api.history(props.target.pageId, historyPage.value),
);
let timer: ReturnType<typeof setTimeout> | undefined;
let version = 0;
function stop() {
  version++;
  loading.value = false;
  clearTimeout(timer);
}
onScopeDispose(stop);
onBeforeRouteLeave(() => !writing.value);
watch(api.allowed, value => { if (!value) emit('close'); });

function show(data: CorrectionReport, expected?: number) {
  if (!data?.id || data.page_id !== props.target.pageId || (expected && data.id !== expected)) throw new Error();
  if (saved.value?.taskId !== data.id) saved.value = undefined;
  // 同一任务从排队转到执行时，工作台会通过轻量轮询更新行状态。
  const changed = task.value?.id !== data.id ||
    (task.value.status !== data.status && !(inProgress(task.value) && inProgress(data)));
  task.value = data;
  report.value = { ...data, findings: data.findings || [], limits: data.limits || [], lines: data.lines || [], after: data.after || [] };
  if (changed && expected !== undefined) emit('changed');
}
async function refresh(id = task.value?.id, poll = false) {
  if (writing.value || !api.active()) return;
  stop();
  const ticket = version;
  loading.value = !poll;
  try {
    const data = id ? await api.detail(id) : (await api.latest(props.target.pageId)).task;
    if (ticket !== version || showHistory.value) return;
    if (data) show(data, id);
    else report.value = task.value = undefined;
    error.value = '';
    if (running.value) timer = setTimeout(() => refresh(id || task.value?.id, true), 3500);
  } catch (e) {
    if (ticket !== version) return;
    if ([401, 403, 404].includes((e as any)?.response?.status)) report.value = task.value = undefined;
    error.value = correctionError(e);
  } finally {
    if (ticket === version) loading.value = false;
  }
}
onMounted(() => refresh());
watch(showHistory, open => {
  if (open) stop();
  else void refresh();
});
function openTask(id: number) {
  stop();
  saved.value = undefined;
  task.value = records.value?.items.find(item => item.id === id);
  report.value = undefined;
  showHistory.value = false;
}

async function perform(job: () => Promise<void>) {
  if (busy.value || !api.active()) return;
  stop();
  writing.value = true;
  error.value = '';
  try {
    await job();
  } catch (e) {
    if (api.active()) {
      if ([401, 403, 404].includes((e as any)?.response?.status)) report.value = task.value = undefined;
      error.value = correctionError(e);
    }
  } finally {
    writing.value = false;
  }
}
async function updateTask(job: () => Promise<CorrectionTask>) {
  let updated = false;
  await perform(async () => {
    const next = await job();
    if (next.page_id !== props.target.pageId) throw new Error();
    saved.value = undefined;
    report.value = undefined;
    task.value = next;
    updated = true;
    emit('changed');
  });
  if (updated) await refresh();
}
async function start(retry: boolean) {
  if (historical.value || busy.value) return;
  const current = task.value;
  if (current) {
    const warning = (finished.value && !stale.value ? '当前底稿已有报告，' : '') +
      '将新建任务，重新发送最新保存的脱敏标题和正文，调用联网模型，可能产生费用。未保存的编辑不会参与核查。';
    if (!await notify.confirm(warning, retry ? '重试任务' : '重新核查').then(() => true, () => false)) return;
  }
  if (task.value !== current || historical.value) return;
  await updateTask(() => retry && current ? api.retry(current.id)
    : api.create(props.target.pageId, current?.id || 0, props.target.revision));
}
async function cancel() {
  const current = task.value;
  if (!current || !await notify.confirm('停止后续步骤，已经发出的模型请求仍可能计费。', '取消任务').then(() => true, () => false)) return;
  if (task.value?.id === current.id && running.value) await updateTask(() => api.cancel(current.id));
}
async function decide(item: CorrectionFinding, decision: CorrectionFinding['decision']) {
  await perform(async () => {
    const next = await api.decide(item.id, decision);
    show(next, task.value?.id);
    emit('changed');
  });
}
function review(scope: 'selected' | 'all') {
  if (!report.value || !canAdopt.value || busy.value) return;
  if (!['draft', 'published'].includes(report.value.page_status)) {
    notify.error(null, '无法确认文章发布状态，请刷新报告后重试。');
    return;
  }
  const choice = selectCorrections(report.value, scope);
  if (choice.ids.length) preview.value = choice;
}

async function save() {
  const choice = preview.value;
  const current = report.value;
  if (!choice || !current || !canAdopt.value || props.saveBlocked || choice.pageId !== props.target.pageId
    || choice.taskId !== current.id || choice.revision !== current.base_revision) return;
  await perform(async () => {
    const article = await api.save(choice);
    if (article.page_id !== choice.pageId || !article.base_revision || article.base_revision === choice.revision
      || !article.title || !article.content || !article.updated_at) throw new Error();
    saved.value = choice;
    // 旧报告保持在当前对照位置，不能重复写回。父页面同步下一次编辑或重新核查所用的版本。
    report.value = {
      ...current, stale: true, saved_count: choice.ids.length, legacy_count: 0,
      handling: choice.ids.length === kept.value ? 'handled' : 'pending',
      findings: current.findings.map(item => choice.ids.includes(item.id) ? { ...item, decision: 'accepted' } : item),
    };
    task.value = report.value;
    emit('saved', article);
  });
  if (error.value) {
    preview.value = undefined;
    await nextTick();
    warning.value?.scrollIntoView({ block: 'start' });
  }
}
</script>

<style>
.policy-correction-panel.el-drawer {
  --el-color-primary: #0c7167;
  --el-color-primary-dark-2: #08574e;
  --el-color-primary-light-3: #288479;
  --el-color-primary-light-5: #55a69d;
  --el-color-primary-light-7: #a6d6d1;
  --el-color-primary-light-9: #f0f9f7;
}
.policy-correction-panel .el-drawer__header {
  border-bottom: 1px solid #e3eaef;
  color: #1a394c;
  font-weight: 600;
  margin-bottom: 0;
  padding-block: 14px;
}
.policy-correction-panel .el-drawer__footer { border-top: 1px solid #e3eaef; padding-top: 12px; }
@media (max-width: 540px) {
  .policy-correction-panel.el-drawer { --el-drawer-padding-primary: 12px; }
}
</style>

<style scoped>
.correction-drawer, .footer { font-size: 14px; line-height: 1.65; color: #314e64; overflow-wrap: anywhere; }
.lead, .row, .footer { display: flex; gap: 6px 12px; align-items: center; flex-wrap: wrap; }
.lead { color: #587183; font-size: 13px; }
.lead .el-button { margin-left: auto; }
h3 { color: #15394e; margin: 6px 0 14px; line-height: 1.4; font-size: 20px; }
.summary, .intro, .warning { padding: 12px 16px; background: #f1f7f7; border-radius: 10px; }
.summary { font-size: 13px; }
.summary .el-button { margin-left: auto; }
.warning, .error { color: #874318; }
.warning { background: #fff6e8; margin-bottom: 8px; }
.record { padding: 14px 0; border-bottom: 1px solid #dbe5ed; justify-content: space-between; }
progress { display: block; height: 7px; width: 100%; accent-color: #157662; margin-bottom: 5px; }
details, p { margin: 6px 0; }
summary { cursor: pointer; color: #126054; font-weight: 600; padding-block: 5px; }
summary::after { float: right; content: '展开'; }
details[open] summary::after { content: '收起'; }
ul { margin-block: 4px; padding-inline-start: 21px; }
.footer { justify-content: space-between; text-align: left; }
.footer p { font-size: 13px; margin: 0; }
.controls { margin-left: auto; gap: 6px; }
.controls .el-button { margin: 0; }
@media (max-width: 540px) {
  h3 { font-size: 17px; }
  .controls .el-button { font-size: 13px; padding-inline: 9px; }
}
</style>
