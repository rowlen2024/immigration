import { aiRequestId } from '~/utils/ai-request-id';
import { withAIRequestTimeout } from '~/utils/ai-timeout';
import type { SeoInput, SeoResult } from '~/utils/seo-input';
import { useAdminSeoSession } from './useAuth';

/** 页面只允许采用搜索标题和描述。 */
export type WritingField = 'title' | 'description';
/** 编辑器与工作台共用的 SEO 任务材料。 */
export interface WritingInput {
  /** 服务端任务类型。 */
  mode: 'seo';
  scene: 'seo-page' | 'seo-news' | 'seo-category';
  subject: string;
  /** 首次生成只申请一次模型调用。 */
  budget: 1;
  page_id?: number;
  base_revision?: string;
  /** 当前搜索文案和完整脱敏正文或类目简介。 */
  seo: Pick<SeoInput, 'title' | 'description' | 'body'>;
  category_id?: number;
  context_revision?: string;
}
export interface WritingTask {
  task_id: string;
  revision: string;
  state: 'ready' | 'running' | 'waiting' | 'failed' | 'done' | 'cancelled';
  /** 任务只生成 SEO 标题和描述。 */
  stage: 'seo';
  calls: number;
  budget: number;
  expires_at: string;
  resume_at?: string;
  reason?: string;
  seo?: SeoResult;
}
export interface WritingAdoption {
  task_id: string;
  adoption_revision: string;
  base_revision: string;
  fields: WritingField[];
}

/** 说明重试前的进度查询和可能增加的调用费用。 */
export function retryHint(task: WritingTask) {
  if (task.state === 'running') return '上次请求仍在处理，费用以实际调用为准。继续时先查询进度，不重复发送在途请求。';
  const extra = task.calls >= task.budget && task.state === 'failed' ? '，本次追加 1 次调用额度' : '';
  return '先查询任务进度，再继续生成 SEO。重试可能产生费用' + extra + '。';
}

const root = '/admin/ai-writing/tasks';
const path = (task: WritingTask) => root + '/' + encodeURIComponent(task.task_id);
const failures: Record<number, string> = {
  400: '请检查材料的格式和长度。', 401: '请重新登录。', 403: '当前账号已无权执行此操作。',
  404: '任务已失效或不存在，可能已过期或服务已重启。请保留本地编辑，重新创建任务。', 409: '任务、材料或依据已变化，请刷新后重新核对。',
  422: '无法校验内容，请检查敏感信息和正文结构。', 429: '当前频率或额度已达上限，请稍后再试。',
  502: '模型未返回有效结果。', 503: '服务暂不可用，请检查模型渠道和技能配置。', 504: '调用超时，未自动重试。',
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
    // 取消复验只中止当前请求，保留已生成的建议以便再次复验。
    const verifying = pending?.operation === 'verify';
    pending?.controller.abort();
    pending = undefined;
    running.value = false;
    if (state && !verifying && !['done', 'cancelled'].includes(state.state) && auth.valid(session)) {
      task.value = { ...state, state: 'cancelled', reason: '已停止生成，已发出的调用可能计费。' };
      void api(path(state) + '/cancel', {
        method: 'POST', body: { revision: state.revision }, retry: 0, timeout: 10000,
      }).catch(() => { /* 本地已停止调度，服务端在途请求可能已结束。 */ });
    }
  }

  function reset() {
    // 生成请求的响应丢失时，本地调用数仍可能为零，不能据此判断服务端未执行。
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
          error.value = '服务端进度已更新，本次只查询了状态。请核对任务状态和剩余额度后继续。';
          return;
        }
      } else if (first) {
        state = await post(root, first);
      } else if (!state) return;
      // 即使服务端状态异常，也不无限轮询或突破本次批准的上限。
      // 生成或重试前如碰到分钟额度限制，服务端会先返回 waiting。
      const limit = 2 * (state.budget + extraBudget) + 4;
      for (let n = 0; active() && n <= limit; ++n) {
        if (!state.task_id || !state.revision || (task.value && task.value.task_id !== state.task_id)) break;
        task.value = state;
        const { revision } = state;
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
  return { task, running, error, unsupported, start, resume, cancel, reset, verify };
}
