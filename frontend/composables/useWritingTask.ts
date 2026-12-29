import { aiRequestId } from '~/utils/ai-request-id';
import { withAIRequestTimeout } from '~/utils/ai-timeout';
import type { SeoResult } from '~/utils/seo-input';
import type { PolicyCheck } from '~/utils/seo-policy';
import { useAdminSeoSession } from './useAuth';

export type WritingField = 'body' | 'title' | 'description';
export interface WritingBlock {
  id: string;
  /** 新稿允许的可写正文类型。 */
  kind: 'paragraph' | 'heading' | 'list_item';
  text: string;
}
export interface WritingInput {
  /** 独立 SEO 或空白页创作。 */
  mode: 'create' | 'seo';
  scene: 'seo-page' | 'seo-news' | 'seo-category';
  subject: string;
  reader?: string;
  brief?: string;
  references?: string;
  project_ids?: number[];
  budget: number;
  page_id?: number;
  base_revision?: string;
  /** 当前搜索文案，独立优化时附带可见正文。 */
  seo?: {
    /** 原 SEO 标题。 */
    title: string;
    /** 原 SEO 描述。 */
    description: string;
    /** 完整脱敏正文或类目简介。 */
    body?: string;
  };
  category_id?: number;
  context_revision?: string;
}
export interface WritingTask {
  task_id: string;
  revision: string;
  state: 'ready' | 'running' | 'waiting' | 'failed' | 'needs_review' | 'done' | 'cancelled';
  stage: 'plan' | 'create' | 'review' | 'revise' | 'recheck' | 'seo';
  calls: number;
  budget: number;
  expires_at: string;
  resume_at?: string;
  reason?: string;
  article_title?: string;
  blocks?: WritingBlock[];
  changes?: string[];
  evidence?: PolicyCheck[];
  issues?: string[];
  /** 可选的编辑建议，不参与缺证计数。 */
  suggestions?: string[];
  checks?: { ref: string; quote?: string; status: string; reason: string; evidence_ids?: string[] }[];
  coverage?: { status: 'supported' | 'no_policy' | 'missing_evidence' | 'incomplete'; total: number; assessed: number };
  seo?: SeoResult;
  body_approved: boolean;
}
export interface WritingAdoption {
  task_id: string;
  adoption_revision: string;
  base_revision: string;
  fields: WritingField[];
}

/** 核验完成需覆盖全部位置，并且已进入待核或审核完成状态。 */
export function reviewFinished(task: WritingTask) {
  const c = task.coverage;
  return !!c && c.total > 0 && c.assessed === c.total && c.status !== 'incomplete'
    && (task.state === 'needs_review' || (task.body_approved && task.stage === 'seo'
      && (task.state === 'done' || task.state === 'failed')));
}

/** 提示下次继续的阶段、进度查询和可能增加的调用费用。 */
export function retryHint(task: WritingTask) {
  if (task.state === 'running') return '上次请求仍在处理，费用以实际调用为准。继续时先查询进度，不重复发送在途请求。';
  /** 显示可从上次任务继续的具体步骤。 */
  const phase = {
    plan: '检索依据',
    create: '生成文章',
    review: '审校',
    revise: '修订',
    recheck: '复审',
    seo: '生成 SEO',
  }[task.stage];
  const extra = task.calls >= task.budget && task.state === 'failed' ? '，本次追加 1 次调用额度' : '';
  return '先查询进度，再从' + phase + '继续。已完成步骤不重复调用。重试可能产生费用' + extra + '。';
}

const root = '/admin/ai-writing/tasks';
const path = (task: WritingTask) => root + '/' + encodeURIComponent(task.task_id);
const failures: Record<number, string> = {
  400: '请检查材料的格式和长度。', 401: '请重新登录。', 403: '当前账号已无权执行此操作。',
  404: '任务已失效或不存在，可能已过期或服务已重启。请保留本地编辑，重新创建任务。', 409: '任务、材料或依据已变化，请刷新后重新核对。',
  422: '无法校验内容，请检查敏感信息和正文结构。', 429: '当前频率或额度已达上限，请稍后再试。',
  502: '模型未返回有效结果。', 503: '服务暂不可用，请检查模型渠道和技能配置。', 504: '调用超时，已停止后续步骤。',
};

function waitForQuota(ms: number, signal: AbortSignal) {
  return new Promise<void>(resolve => {
    const finish = () => {
      clearTimeout(timer);
      signal.removeEventListener('abort', finish);
      resolve();
    };
    const timer = setTimeout(finish, ms);
    signal.addEventListener('abort', finish, { once: true });
  });
}

// 每个实例仅允许一条执行链。超时和网络中断时保留最后的服务端状态，用户主动继续才重新查询。
export function useWritingTask(onAccessDenied?: () => void) {
  const api = useApi();
  const auth = useAdminSeoSession();
  const session = auth.session.value;
  const task = shallowRef<WritingTask>();
  const error = ref('');
  const unsupported = ref(false);
  const running = ref(false);
  /** 区分任务推进和采用前的复验请求。 */
  type Operation = 'advance' | 'verify';
  let pending: { controller: AbortController; operation: Operation } | undefined;
  let first: (WritingInput & { client_request_id: string }) | undefined;

  function cancel() {
    const state = task.value;
    // 取消复验只中止当前请求。正文已通过、SEO 失败的任务仍可再次复验。
    const verifying = pending?.operation === 'verify';
    pending?.controller.abort();
    pending = undefined;
    running.value = false;
    if (state && !verifying && !['done', 'cancelled', 'needs_review'].includes(state.state) && auth.valid(session)) {
      task.value = { ...state, state: 'cancelled', reason: '已停止后续步骤，已发出的调用可能计费。' };
      void api(path(state) + '/cancel', {
        method: 'POST', body: { revision: state.revision }, retry: 0, timeout: 10000,
      }).catch(() => { /* 本地已停止调度，服务端在途请求可能已结束。 */ });
    }
  }

  function reset() {
    // 首次请求丢失时，客户端仍可能停在零调用预览。不能用旧调用数推断服务端未执行。
    if (running.value) cancel();
    first = undefined;
    task.value = undefined;
    error.value = '';
    unsupported.value = false;
  }

  async function execute<T>(operation: Operation, run: (signal: AbortSignal, active: () => boolean) => Promise<T>) {
    if (running.value || !auth.valid(session)) return;
    pending = { operation, controller: new AbortController() };
    const { signal } = pending.controller;
    const active = () => !signal.aborted && auth.valid(session);
    running.value = true;
    error.value = '';
    try {
      const result = await run(signal, active);
      if (active()) return result;
    } catch (err: any) {
      if (!active()) return;
      const status = err?.response?.status;
      if (status === 401 || status === 403) onAccessDenied?.();
      if (!task.value && status === 404) unsupported.value = true;
      if (operation === 'advance' && status === 422 && typeof err.data?.message === 'string' && err.data.message) {
        error.value = err.data.message;
      } else {
        error.value = (err?.name === 'TimeoutError' ? failures[504] : failures[status]) || '连接中断，未自动重发请求。';
      }
    } finally {
      if (!signal.aborted) {
        pending = undefined;
        running.value = false;
      }
    }
  }

  function readTask(state: WritingTask, signal: AbortSignal) {
    return withAIRequestTimeout(stepSignal =>
      api<WritingTask>(path(state), { signal: stepSignal, cache: 'no-store', retry: 0 }), signal);
  }

  /** 人工采用只重读任务，确认当前用户仍有权读取同一份候选稿。不推进步骤或申请审核凭证。 */
  async function checkCandidate() {
    const state = task.value;
    if (!state?.blocks?.length) return false;
    const latest = await execute('verify', signal => readTask(state, signal));
    if (!latest || state !== task.value) return false;
    if (latest.task_id !== state.task_id || latest.revision !== state.revision || latest.state !== state.state
      || latest.stage !== state.stage || latest.body_approved !== state.body_approved
      || latest.article_title !== state.article_title || latest.blocks?.length !== state.blocks.length
      || state.blocks.some((block, i) => {
        const row = latest.blocks![i];
        return row.id !== block.id || row.kind !== block.kind || row.text !== block.text;
      })) {
      error.value = failures[409];
      return false;
    }
    return true;
  }

  function advance(resuming: boolean, extraBudget = 0) {
    return execute('advance', async (signal, active) => {
      const post = (url: string, body: unknown) => withAIRequestTimeout(stepSignal =>
        api<WritingTask>(url, { method: 'POST', body: body as Record<string, unknown>, retry: 0, signal: stepSignal }), signal);
      let state = task.value;
      if (resuming && state) {
        const shown = state;
        state = await readTask(shown, signal);
        if (!active()) return;
        if (state.task_id !== shown.task_id) {
          error.value = failures[409];
          return;
        }
        if (state.revision !== shown.revision && ['failed', 'ready', 'waiting', 'running'].includes(state.state)) {
          task.value = state;
          error.value = '服务端进度已更新，本次只查询了状态。请核对当前步骤和剩余额度后继续。';
          return;
        }
      } else if (first) {
        state = await post(root, first);
      } else if (!state) return;
      // 即使服务端状态异常，也不无限轮询或突破本次批准的上限。
      // 即使每分钟只可调用一次，每个实际步骤也可能先返回一次 waiting。
      const limit = 2 * (state.budget + extraBudget) + 4;
      for (let n = 0; active() && n <= limit; ++n) {
        if (!state.task_id || !state.revision || (task.value && task.value.task_id !== state.task_id)) break;
        task.value = state;
        const { revision } = state;
        // 策划结果被拒绝时，先展示待补证限制，由编辑决定是否继续付费核对。
        if (!resuming && state.state === 'ready' && state.stage === 'review' && state.reason) return;
        if (state.state === 'waiting' && state.resume_at) {
          const delay = Date.parse(state.resume_at) - Date.now();
          if (!Number.isFinite(delay) || delay > 65000) return;
          await waitForQuota(Math.max(500, delay), signal);
          if (!active()) return;
        }
        const retry = resuming && state.state === 'failed';
        if (!retry && state.state !== 'ready' && !(state.state === 'waiting' && state.resume_at)) return;
        resuming = false;
        state = await post(path(state) + '/step', {
          revision, action: retry ? 'retry' : 'continue', ...(retry && extraBudget ? { extra_budget: extraBudget } : {}),
        });
      }
      if (active()) error.value = '任务进度异常，已停止。请重新核对材料。';
    });
  }

  /** 为本次生成分配请求编号，中断后继续时复用同一份材料和编号。 */
  async function start(input: WritingInput) {
    if (running.value) return;
    reset();
    first = { ...input, client_request_id: aiRequestId() };
    await advance(false);
  }

  async function resume(extraBudget = 0) {
    if (!running.value) await advance(true, extraBudget);
  }

  async function verify(fields: WritingField[]) {
    const state = task.value;
    if (!state || !fields.length) return;
    const data = await execute('verify', signal => withAIRequestTimeout(stepSignal =>
      api<{ adoption_revision: string }>(path(state) + '/verify', {
        method: 'POST', body: { revision: state.revision, fields }, retry: 0, signal: stepSignal,
      }), signal));
    if (data && !data.adoption_revision) error.value = '未取得有效的采用凭证。';
    return data?.adoption_revision;
  }

  watch(auth.session, reset, { flush: 'sync' });
  onScopeDispose(() => {
    // 关闭页面只停止本次等待，不撤销已经提交的任务。
    pending?.controller.abort();
    pending = undefined;
    running.value = false;
    reset();
  });
  return { task, running, error, unsupported, start, resume, cancel, reset, verify, checkCandidate };
}
