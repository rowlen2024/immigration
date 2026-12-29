<template>
  <el-drawer :model-value="true" size="min(1060px, 100%)" title="AI 政策纠错" append-to-body class="policy-correction-panel"
    :show-close="!writing" :close-on-click-modal="false" :close-on-press-escape="!writing" @close="emit('close')">
    <div class="correction-drawer">
      <div class="lead">
        <span>文章 #{{ target.pageId }}</span>
        <span v-if="task">任务 #{{ task.id }}</span>
        <el-button type="primary" link :disabled="writing" @click="showHistory = !showHistory">
          {{ showHistory ? '返回纠错' : '历史记录' }}
        </el-button>
      </div>
      <h3>{{ task?.title || target.title }}</h3>
      <template v-if="showHistory">
        <p>历史记录仅包含自己的纠错任务。旧版底稿只能查看。</p>
        <div v-for="item in records?.items" :key="item.id" class="row record">
          <div>
            <div class="row">
              <strong>#{{ item.id }}</strong>
              <CorrectionSummary :task="item" :revision="target.revision" />
            </div>
            <div>{{ reviewTime.format(new Date(item.created_at)) }} · 任务预算已用 {{ item.calls }} 次</div>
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
        <div v-if="error" class="warning" role="alert">
          {{ error }}
          <el-button :disabled="writing" type="primary" link @click="refresh()">刷新结果</el-button>
        </div>
        <p v-if="loading && !task" role="status">正在查询最新任务…</p>
        <div v-else-if="!task && !error" class="intro">
          <strong>查证文章中的政策与官方数据</strong>
          <p>核对已保存的标题和正文，查找金额、日期、资格、限制条件等具体问题。保留作者观点、服务介绍和正常联系方式。</p>
          <p>通过当前模型渠道发送脱敏文字并联网查询官方资料，可能产生费用。关闭面板后任务仍会继续，不会自动修改文章。</p>
          <p v-if="editing">未保存的编辑不会发送。需要核查改稿时，请先保存后再开始。</p>
        </div>
        <template v-if="task">
          <section class="summary" aria-live="polite">
            <div class="row">
              <CorrectionSummary :task="task" :revision="target.revision" />
              <span>{{ reviewTime.format(new Date(task.updated_at)) }}</span>
              <el-button size="small" :loading="loading" :disabled="writing" @click="refresh()">刷新</el-button>
            </div>
            <span v-if="running && task.stage">{{ task.stage }} · </span>任务预算已用 {{ task.calls }} 次
            <span v-if="task.tokens"> · 已记录 {{ task.tokens.toLocaleString() }} tokens</span>
            <p v-if="running"><progress aria-label="政策纠错进行中"></progress>任务在后台执行，可关闭面板稍后查看。</p>
            <p v-if="task.error" class="error">{{ task.error }}</p>
            <p v-if="stale" class="error">任务已过期或原稿版本已变化。旧结果仅供对照，请用最新保存稿重新核查。</p>
            <p v-else-if="task.status === 'partial'" class="error">部分内容未能核实或安全修改，已保留原文。</p>
            <details v-if="report?.limits.length" :key="report.id" :open="!report.findings.length">
              <summary>核查范围与限制（{{ report.limits.length }}）</summary>
              <ul><li v-for="(note, i) in report.limits" :key="i">{{ note }}</li></ul>
            </details>
          </section>
          <CorrectionReportView v-if="report && finished" :key="report.id" :report="report" :busy="busy"
            :editable="canAdopt" @decision="decide" @adopt="adopt" />
          <p v-else-if="finished && !loading && !error" class="warning">报告尚未读取，请刷新结果。</p>
        </template>
      </template>
    </div>
    <template #footer>
      <div class="footer">
        <p v-if="canAdopt && kept && !showHistory">
          {{ kept }} 处可选，{{ accepted }} 处已选用。{{ editing ? '填入会替换当前标题和正文。' : '采用后前往编辑器。' }}需手动保存。
        </p>
        <div class="row controls">
          <el-button :disabled="writing" @click="emit('close')">关闭</el-button>
          <template v-if="!showHistory">
            <el-button v-if="running" :disabled="busy" @click="cancel">取消任务</el-button>
            <template v-else-if="!error">
              <el-button v-if="task && !stale && ['cancelled', 'failed'].includes(task.status)"
                type="primary" :disabled="busy" @click="start(true)">重试任务</el-button>
              <el-button v-else-if="!loading || task" :disabled="busy" :type="!canAdopt ? 'primary' : 'default'"
                @click="start(false)">{{ task ? '重新核查' : '开始联网纠错' }}</el-button>
            </template>
            <el-button v-if="canAdopt && kept" type="primary" :disabled="busy"
              @click="adopt()">全部采用到编辑稿</el-button>
          </template>
        </div>
      </div>
    </template>
  </el-drawer>
</template>

<script setup lang="ts">
import { correctionError, compareCorrections, hasCorrectionReport, inProgress, isOutdated, selectCorrections,
  type CorrectionFinding, type CorrectionTarget, type CorrectionReport, type CorrectionSelection, type CorrectionTask } from '~/utils/ai-corrections';
import { reviewTime } from '~/utils/seo-review';
import CorrectionReportView from './CorrectionReportView.vue';
import CorrectionSummary from './CorrectionSummary.vue';

const props = defineProps<{
  target: CorrectionTarget;
  editing?: boolean;
  apply: (choice: CorrectionSelection) => Promise<boolean>;
}>();
const emit = defineEmits<{ close: []; changed: [] }>();
const api = useCorrections();
const notify = useNotify();
const showHistory = ref(false);
const historyPage = ref(1);
const task = shallowRef<CorrectionTask>();
const report = shallowRef<CorrectionReport>();
const loading = ref(false);
const writing = ref(false);
const error = ref('');
const busy = computed(() => loading.value || writing.value);
const running = computed(() => inProgress(task.value));
const stale = computed(() => task.value && isOutdated(task.value, props.target.revision));
const finished = computed(() => hasCorrectionReport(task.value));
const canAdopt = computed(() => !!report.value && finished.value && !stale.value && !error.value && !!compareCorrections(report.value));
const kept = computed(() => report.value?.findings.filter(item => item.decision !== 'ignored').length || 0);
const accepted = computed(() => report.value?.findings.filter(item => item.decision === 'accepted').length || 0);
const { list: records, error: historyError, reload: reloadHistory } = useCorrectionList(
  () => showHistory.value && api.allowed.value ? props.target.pageId + ':' + historyPage.value : '',
  async () => ({ ...await api.history(props.target.pageId, historyPage.value), today: 0, active: 0 }),
);
let timer: ReturnType<typeof setTimeout> | undefined;
let version = 0;
function stop() {
  version++;
  loading.value = false;
  clearTimeout(timer);
}
onScopeDispose(stop);
watch(api.allowed, value => { if (!value) emit('close'); });

function show(data: CorrectionReport, expected?: number) {
  if (!data?.id || data.page_id !== props.target.pageId || (expected && data.id !== expected)) throw new Error();
  const changed = task.value?.status !== data.status;
  task.value = data;
  report.value = { ...data, findings: data.findings || [], limits: data.limits || [], lines: data.lines || [], after: data.after || [] };
  if (changed && expected) emit('changed');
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
onMounted(() => refresh(props.target.taskId));
watch(showHistory, open => {
  if (open) stop();
  else void refresh();
});
function openTask(id: number) {
  stop();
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
    report.value = undefined;
    task.value = next;
    updated = true;
    emit('changed');
  });
  if (updated) await refresh();
}
async function start(retry: boolean) {
  const current = task.value;
  if (current) {
    const warning = '将重新发送数据库中最新保存的脱敏标题和正文，调用联网模型，可能产生费用。未保存的编辑不会参与核查。';
    if (!await notify.confirm(warning, retry ? '重试任务' : '重新核查').then(() => true, () => false)) return;
  }
  await updateTask(() => retry && current ? api.retry(current.id)
    : api.create(props.target.pageId, props.target.revision));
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
    if (item.decision === 'accepted') notify.success('已取消选用。已填入的表单保持原样。');
  });
}
async function adopt(item?: CorrectionFinding) {
  if (!report.value || !canAdopt.value) return;
  const choice = selectCorrections(report.value, item);
  if (!choice.ids.length) return;
  await perform(async () => {
    if (await props.apply(choice)) emit('close');
  });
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
