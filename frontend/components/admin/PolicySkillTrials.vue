<template>
  <section v-if="corrections.allowed.value" class="policy-trials">
    <p class="admin-row-meta">团队共享技能草稿。历史报告仅本人可见。测试结果只保留在当前页面，刷新或离开后需要重新测试。</p>
    <p v-if="error" role="alert" class="notice">{{ error }}</p>

    <div class="picker">
      <strong>选择一篇文章</strong>
      <PaginatedMultiSelect v-model="pageId" single :load-options="articles" :disabled="sending"
        aria-label="选择纠错文章" placeholder="输入文章标题或精确编号" />
      <p v-if="!pageId" class="admin-row-meta">可选已保存的普通页面和新闻，含未发布稿。选稿不会调用模型。</p>
      <template v-else>
        <div class="row">
          <el-button :type="source && 'page_id' in source ? 'primary' : 'default'" plain :disabled="sending" @click="choose()">
            当前已保存稿
          </el-button>
          <span class="admin-row-meta">以数据库中的版本为准，未保存的修改不参与。</span>
        </div>
        <details open>
          <summary>我的历史原稿</summary>
          <p v-if="historyError" role="alert">{{ historyError }} <el-button link @click="reload()">重试</el-button></p>
          <p v-else-if="!history">正在读取历史记录…</p>
          <p v-else-if="!history.items.length" class="admin-row-meta">没有历史报告，可使用当前已保存稿。</p>
          <div v-for="item in history?.items" :key="item.id" class="row history">
            <el-button plain :type="source && 'task_id' in source && item.id === source.task_id ? 'primary' : 'default'"
              :disabled="sending || !hasCorrectionReport(item)" @click="choose(item.id)">#{{ item.id }} 原稿</el-button>
            <span>{{ formatDateTime(item.created_at) }} · {{ correctionVersion(item) }} · {{ correctionStates[item.status] }}
              <template v-if="hasCorrectionReport(item)"> · {{ item.count }} 条建议</template>
            </span>
          </div>
          <el-pagination v-if="history && history.total > 10" v-model:current-page="historyPage" :page-size="10"
            layout="prev, pager, next" :total="history.total" />
        </details>
      </template>
    </div>
    <div v-if="selecting" role="status">正在核对底稿…</div>
    <div v-if="source" class="selection">
      <strong>文章 {{ pageId }} · {{ chosen ? chosen.lines[0] : title }}</strong>
      <p>{{ chosen ? '使用 #' + chosen.id + ' 当时的原稿，左侧复用原报告，右侧测试草稿' : '使用当前已保存稿，左侧展示原文，右侧测试草稿' }}
        · 核查日 {{ checkDate }}</p>
      <p v-if="chosen" class="notice">仅核查历史提取文本，未验证原网页写回。原报告的覆盖范围可能与本次不同。</p>
      <div class="row">
        <el-button type="primary" :disabled="blocked" @click="start('draft')">测试草稿 · 1 次审核</el-button>
        <el-button :disabled="blocked" @click="start('both')">对比生效版与草稿 · 2 次审核</el-button>
      </div>
      <p class="admin-row-meta">每版独立核查，通常请求一次。遇到可补读的官方材料时，最多追加一次局部核对。补查和技术重试均计入本人额度。测试不生成正式报告，不修改文章。</p>
    </div>
    <div v-if="sending" class="row" role="status">
      <span>{{ trial ? '正在测试技能…' : '正在核对测试材料…' }}</span>
      <el-button type="danger" plain @click="cancel">停止测试</el-button>
    </div>
    <div v-if="trial" class="result">
      <div class="row">
        <strong>测试结果 · 文章 {{ trial.page_id }} · {{ trial.task_id ? '历史原稿 #' + trial.task_id : '当前已保存稿' }}</strong>
        <span>核查日 {{ trial.check_date }} · {{ trial.model }} · {{ trial.mode === 'both' ? 2 : 1 }} 次新审核</span>
      </div>
      <p v-if="trial.draft_revision !== detail.draft_revision || trial.active_version !== detail.active_version" class="notice">
        此次结果使用当时的生效版 v{{ trial.active_version }} 和草稿修订 {{ trial.draft_revision }}，与当前版本不同。
      </p>
      <PolicyTrialComparison :trial="trial" :reference="reference" />
    </div>
  </section>
</template>

<script setup lang="ts">
import PaginatedMultiSelect from './PaginatedMultiSelect.vue';
import PolicyTrialComparison from './PolicyTrialComparison.vue';
import type { SkillDetail } from '~/utils/ai-skills';
import type { PaginatedSelectRequest, PaginatedSelectResult } from '~/types/paginated-select';
import { correctionError, correctionStates, correctionVersion, hasCorrectionReport, type CorrectionReport } from '~/utils/ai-corrections';
import { aiRequestId } from '~/utils/ai-request-id';
import { formatDateTime } from '~/utils/date';
import { policyTrialPath, readSkillTest, type PolicyTrial, type PolicyTrialRequest, type TrialSide, type TrialSource } from '~/utils/policy-trial';

/** 保留当前选择，切换标签页不重建编辑或测试状态。 */
const props = defineProps<{
  /** 最新保存的技能详情。 */
  detail: SkillDetail;
  /** 是否正在查看测试。 */
  visible: boolean;
  /** 有未保存修改或技能冲突时禁用新运行。 */
  locked: boolean;
}>();
/** 只有技能冲突才交给主编辑器对照。 */
const emit = defineEmits<{ conflict: [error: unknown] }>();
/** 复用正式纠错的历史、详情和登录会话检查。 */
const corrections = useCorrections();
/** 使用后台统一解包的接口。 */
const api = useApi();
/** 当前文章编号。 */
const pageId = ref<number | null>(null);
/** 记录选择组件已返回的标题，避免为回显再读正文。 */
const titles = new Map<number, string>();
/** 当前稿标题。 */
const title = computed(() => pageId.value ? titles.get(pageId.value) : '');
/** 历史列表页码。 */
const historyPage = ref(1);
/** 所选原稿的最小引用。 */
const source = ref<TrialSource>();
/** 明确选中后才加载的历史报告。 */
const chosen = shallowRef<CorrectionReport>();
/** 按正式任务的东八区日期显示。 */
const checkDate = computed(() => new Intl.DateTimeFormat('sv-SE', { timeZone: 'Asia/Shanghai' })
  .format(chosen.value ? new Date(chosen.value.created_at) : new Date()));
/** 当前选稿请求序号。 */
let selection = 0;
/** 是否正在核对底稿。 */
const selecting = ref(false);
/** 当前可展示的错误。 */
const error = ref('');
/** 只在用户打开测试页并选好文章时读取本人历史。 */
const { list: history, error: historyError, reload } = useCorrectionList(
  () => props.visible && pageId.value && corrections.allowed.value ? pageId.value + ':' + historyPage.value : '',
  () => corrections.history(pageId.value!, historyPage.value),
);
/** 正在显示的结果，独立于编辑器版本和当前选择。 */
const trial = shallowRef<PolicyTrial>();
/** 对照用的旧报告，不参与新审核。 */
const reference = shallowRef<CorrectionReport>();
/** 测试随当前请求结束，无需任务编号和进度轮询。 */
let request: AbortController | undefined;
/** 运行期间禁止重复提交和更换底稿。 */
const sending = ref(false);
/** 测试只使用已经保存的当前草稿。 */
const blocked = computed(() => props.locked || sending.value || selecting.value);

/** 分页读取摘要，纯数字关键词按精确编号处理。 */
async function articles({ page, perPage, keyword }: PaginatedSelectRequest): Promise<PaginatedSelectResult<number>> {
  const data = await api<{ items: { id: number; title: string; page_type: string; status: string }[]; total: number }>(
    policyTrialPath + '/articles', {
      query: { page, per_page: perPage, ...(/^\d+$/.test(keyword) ? { id: keyword } : { title: keyword }) },
      cache: 'no-store', retry: 0,
    });
  return {
    items: data.items.map(row => {
      titles.set(row.id, row.title);
      return {
        value: row.id,
        label: '#' + row.id + ' · ' + row.title + ' · ' + (row.page_type === 'news' ? '新闻' : '页面')
          + (row.status === 'published' ? ' · 已发布' : ' · 未发布'),
      };
    }),
    total: data.total,
  };
}
/** 文章改变时取消正在等待的旧选择。 */
function clearSelection() {
  selection++;
  selecting.value = false;
  chosen.value = undefined;
  source.value = undefined;
}
watch(pageId, () => {
  clearSelection();
  historyPage.value = 1;
  error.value = '';
});
/** 只有主动点击底稿才取得完整页面版本或原报告。 */
async function choose(task?: number) {
  clearSelection();
  const ticket = selection;
  const id = pageId.value!;
  selecting.value = true;
  error.value = '';
  try {
    if (task) {
      const report = await corrections.detail(task);
      if (ticket !== selection) return;
      chosen.value = report;
      source.value = { task_id: task };
    } else {
      const data = await api<{ base_revision: string }>(policyTrialPath + '/articles/' + id + '/revision', { cache: 'no-store', retry: 0 });
      if (ticket === selection) source.value = {
        page_id: id,
        base_revision: data.base_revision,
      };
    }
  } catch (e) {
    if (ticket === selection) error.value = correctionError(e);
  } finally {
    if (ticket === selection) selecting.value = false;
  }
}
/** 终止时保留已送达的一侧，尚未返回的部分不再显示为运行中。 */
function finishPending(status: 'cancelled' | 'failed', message: string) {
  const data = trial.value;
  if (!data || data.status !== 'running') return;
  /** 已完成或已受限的结果仍可在当前页面核对。 */
  const stopSide = (side: TrialSide): TrialSide => ['queued', 'running'].includes(side.status) ? {
    ...side,
    status,
    message,
  } : side;
  trial.value = {
    ...data,
    status,
    active: data.active && stopSide(data.active),
    draft: stopSide(data.draft),
  };
}

/** 停止后撤销当前请求，旧响应不能替换下一次测试的内容。 */
function cancel() {
  request?.abort();
  request = undefined;
  sending.value = false;
  finishPending('cancelled', '已停止测试。');
}

/** 选稿和确认规则后才开始计费。后台在同一连接中返回脱敏底稿及逐侧进度。 */
async function start(mode: PolicyTrialRequest['mode']) {
  if (!source.value || blocked.value || !corrections.active()) return;
  const current = new AbortController();
  request = current;
  sending.value = true;
  error.value = '';
  trial.value = undefined;
  reference.value = chosen.value;
  const body: PolicyTrialRequest = {
    ...source.value,
    mode,
    client_request_id: aiRequestId(),
    active_version: props.detail.active_version,
    draft_revision: props.detail.draft_revision,
  };
  try {
    // 根据响应类型自动区分测试事件流和开始前的普通后台错误。
    const stream = await api<ReadableStream<Uint8Array>>(policyTrialPath + '/test', {
      method: 'POST',
      body,
      signal: current.signal,
      retry: 0,
      cache: 'no-store',
    });
    let finished = false;
    await readSkillTest(stream, frame => {
      if (request !== current || !corrections.active()) return;
      finished = frame.status !== 'running';
      // 原文只在首帧到达，草稿侧的进度不重复携带生效版的结果。
      trial.value = {
        ...trial.value,
        ...frame,
      };
    });
    if (request === current && corrections.active() && !finished) {
      error.value = '测试连接中断，请重新测试。已登记的用量仍计入额度。';
      finishPending('failed', '测试连接中断。');
    }
  } catch (e) {
    if (request !== current || !corrections.active()) return;
    const status = (e as { response?: { status: number } }).response?.status;
    error.value = status && status < 500 ? correctionError(e) : '测试连接中断，请重新测试。已登记的用量仍计入额度。';
    finishPending('failed', '测试未完成。');
    if (status === 403 || status === 404) {
      trial.value = undefined;
      reference.value = undefined;
      clearSelection();
    } else if (status === 409) {
      if (error.value.includes('底稿已更新')) clearSelection();
      else emit('conflict', e);
    }
  } finally {
    current.abort();
    if (request === current) {
      request = undefined;
      sending.value = false;
    }
  }
}

/** 页面关闭或离开时清空临时结果。切换本页的编辑和测试页签不影响请求。 */
function dispose() {
  cancel();
  trial.value = undefined;
  reference.value = undefined;
  clearSelection();
}
onMounted(() => window.addEventListener('pagehide', dispose));
onScopeDispose(() => {
  if (import.meta.client) window.removeEventListener('pagehide', dispose);
  dispose();
});
</script>

<style scoped>
.policy-trials { display: grid; gap: 14px; min-width: 0; }
.row { display: flex; flex-wrap: wrap; gap: 8px 14px; align-items: center; }
.row .el-button + .el-button { margin-left: 0; }
.selection { background: var(--color-bg-surface-muted); padding: 14px; border-radius: var(--radius-md); }
.picker { display: grid; gap: 12px; max-width: 850px; }
.history { padding: 6px 0; }
.notice { color: var(--color-warning); }
.selection p { margin: 8px 0; }
summary { cursor: pointer; color: var(--color-primary); }
.result { border-top: 1px solid var(--color-border); padding-top: 18px; min-width: 0; }
</style>
