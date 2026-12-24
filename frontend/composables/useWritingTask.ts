import { withAIRequestTimeout } from '~/utils/ai-timeout';
import type { SeoResult } from '~/utils/seo-input';
import type { PolicyCheck } from '~/utils/seo-policy';
import type { BodyKind } from '~/utils/seo-body';
import { useAdminSeoSession } from './useAuth';

export type WritingField = 'body' | 'title' | 'description';
export interface WritingBlock {
  id: string;
  kind: BodyKind;
  text: string;
  read_only: boolean;
  table_header?: string;
}
export interface WritingInput {
  /** review 复核编辑器提交的手改原稿，正文审校阶段不允许改写内容。 */
  mode: 'create' | 'optimize' | 'review' | 'seo';
  scene: 'seo-page' | 'seo-news' | 'seo-category';
  subject: string;
  reader?: string;
  brief?: string;
  references?: string;
  project_ids?: number[];
  budget: number;
  page_id?: number;
  base_revision?: string;
  seo?: { title: string; description: string; excerpt?: string; partial?: boolean };
  category_id?: number;
  context_revision?: string;
  blocks?: WritingBlock[];
  part_count?: number;
}
export interface WritingTask {
  task_id: string;
  revision: string;
  state: 'uploading' | 'ready' | 'running' | 'waiting' | 'failed' | 'needs_review' | 'done' | 'cancelled';
  stage: 'plan' | 'create' | 'optimize' | 'review' | 'revise' | 'recheck' | 'seo';
  part: number;
  calls: number;
  budget: number;
  expires_at: string;
  resume_at?: string;
  reason?: string;
  article_title?: string;
  blocks?: Pick<WritingBlock, 'id' | 'kind' | 'text'>[];
  changes?: string[];
  evidence?: PolicyCheck[];
  issues?: string[];
  checks?: { ref: string; status: string; reason: string; evidence_ids?: string[] }[];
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

// 后台可能在尚未启用 HTTPS 的内网使用。非安全上下文没有 randomUUID，仍使用浏览器随机源。
function requestId() {
  if (crypto.randomUUID) return crypto.randomUUID();
  const bytes = crypto.getRandomValues(new Uint8Array(16));
  bytes[6] = (bytes[6] & 15) | 64;
  bytes[8] = (bytes[8] & 63) | 128;
  const hex = Array.from(bytes, b => b.toString(16).padStart(2, '0')).join('');
  return [hex.slice(0, 8), hex.slice(8, 12), hex.slice(12, 16), hex.slice(16, 20), hex.slice(20)].join('-');
}

// 每个实例仅允许一条执行链。超时和网络中断时保留最后的服务端状态，用户主动继续才重新查询。
export function useWritingTask() {
  const api = useApi();
  const auth = useAdminSeoSession();
  const session = auth.session.value;
  const task = shallowRef<WritingTask>();
  const error = ref('');
  const unsupported = ref(false);
  const running = ref(false);
  type Operation = 'advance' | 'verify';
  let pending: { controller: AbortController; operation: Operation } | undefined;
  let uploads: WritingBlock[][] = [];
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
    // 已完成正文但 SEO 失败的工作台候选稿仍需交给编辑器复核，不因切换条目撤销服务端授权。
    if (running.value || task.value?.state !== 'failed') cancel();
    first = undefined;
    uploads = [];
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
      if (!task.value && status === 404) unsupported.value = true;
      error.value = (err?.name === 'TimeoutError' ? failures[504] : failures[status]) || '连接中断，未自动重发请求。';
    } finally {
      if (!signal.aborted) {
        pending = undefined;
        running.value = false;
      }
    }
  }

  function advance(resuming: boolean, extraBudget = 0) {
    return execute('advance', async (signal, active) => {
      const post = (url: string, body: unknown) => withAIRequestTimeout(stepSignal =>
        api<WritingTask>(url, { method: 'POST', body: body as Record<string, unknown>, retry: 0, signal: stepSignal }), signal);
      let state = task.value;
      if (resuming && state) {
        const url = path(state);
        state = await withAIRequestTimeout(stepSignal =>
          api<WritingTask>(url, { signal: stepSignal, cache: 'no-store', retry: 0 }), signal);
      } else if (first) {
        state = await post(root, first);
      } else return;
      // 即使服务端状态异常，也不无限轮询或突破本次批准的上限。
      // 即使每分钟只可调用一次，每个实际步骤也可能先返回一次 waiting。
      const limit = 2 * (state.budget + extraBudget) + uploads.length + 4;
      for (let n = 0; active() && n <= limit; ++n) {
        if (!state.task_id || !state.revision || (task.value && task.value.task_id !== state.task_id)) break;
        task.value = state;
        const { revision } = state;
        if (state.state === 'uploading') {
          const blocks = uploads[state.part - 1];
          if (!blocks) break;
          state = await post(path(state) + '/parts', { revision, part: state.part + 1, blocks });
          continue;
        }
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

  async function start(input: WritingInput, parts: WritingBlock[][] = []) {
    if (running.value) return;
    reset();
    first = { ...input, client_request_id: requestId() };
    uploads = parts;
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
  onScopeDispose(reset);
  return { task, running, error, unsupported, start, resume, cancel, reset, verify };
}
