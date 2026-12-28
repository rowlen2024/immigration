import { aiRequestId } from '~/utils/ai-request-id';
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
  /** 只发送待核任务的编号与版本。服务端按底稿定位问题并重新检索。 */
  source_review?: Pick<WritingTask, 'task_id' | 'revision'>;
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
  blocks?: (Pick<WritingBlock, 'id' | 'kind' | 'text'> & Partial<Pick<WritingBlock, 'table_header' | 'read_only'>>)[];
  changes?: string[];
  evidence?: PolicyCheck[];
  issues?: string[];
  /** 可选的编辑建议，不参与缺证计数或修订交接。 */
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

/** 后端已从指定版本抽取、分批的原稿。客户端只展示，不回传正文。 */
export interface ReviewSnapshot {
  task: WritingTask;
  subject: string;
  blocks: WritingBlock[];
  part_count: number;
  base_revision: string;
  seo: { title: string; description: string };
  page_id: number;
  original: boolean;
  reader?: string;
  references?: string;
  brief?: string;
  project_ids?: number[];
}

/** 部分批次也可能已核对 100%，不能据此判断全文。 */
export function reviewFinished(task: WritingTask) {
  const c = task.coverage;
  return !!c && c.total > 0 && c.assessed === c.total && c.status !== 'incomplete'
    && (task.state === 'needs_review' || (task.body_approved && task.stage === 'seo'
      && (task.state === 'done' || task.state === 'failed')));
}

export function retryHint(task: WritingTask, parts: number) {
  if (task.state === 'running') return '上次请求仍在处理，费用以实际调用为准。继续时先查询进度，不重复发送在途请求。';
  if (task.state === 'uploading') return '先核对已接收批次，再上传剩余正文。开始调用模型后可能产生费用。';
  const phase = { plan: '检索依据', create: '生成文章', optimize: '优化正文', review: '审校',
    revise: '修订', recheck: '复审', seo: '生成 SEO' }[task.stage];
  const batch = parts > 1 && !['plan', 'seo'].includes(task.stage) ? '第 ' + task.part + ' / ' + parts + ' 批' : '';
  const extra = task.calls >= task.budget && task.state === 'failed' ? '，本次追加 1 次调用额度' : '';
  return '先查询进度，再从' + batch + phase + '继续。已完成步骤不重复调用。重试可能产生费用' + extra + '。';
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
  const sourceRejected = ref(false);
  const running = ref(false);
  type Operation = 'advance' | 'verify' | 'preview';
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
    // 首次请求丢失时，客户端仍可能停在零调用预览。不能用旧调用数推断服务端未执行。
    if (running.value || task.value?.state === 'uploading') cancel();
    first = undefined;
    uploads = [];
    task.value = undefined;
    error.value = '';
    unsupported.value = false;
    sourceRejected.value = false;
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
      if (operation === 'advance' && first?.source_review && (!task.value || task.value.state === 'uploading')
        && (status === 404 || status === 409)) {
        sourceRejected.value = true;
        error.value = status === 404 ? '上轮审核任务已过期或不可用，请重新审核当前稿。'
          : '上轮审核与当前稿不匹配，请核对文章版本后重新审核。';
      } else if ((operation === 'preview' || operation === 'advance') && status === 422 && typeof err.data?.message === 'string' && err.data.message) {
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
      || latest.stage !== state.stage || latest.part !== state.part || latest.body_approved !== state.body_approved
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
        if (state.revision !== shown.revision && ['failed', 'ready', 'waiting', 'running', 'uploading'].includes(state.state)) {
          task.value = state;
          error.value = '服务端进度已更新，本次只查询了状态。请核对当前步骤和剩余额度后继续。';
          return;
        }
      } else if (first) {
        state = await post(root, first);
      } else if (!state) return;
      // 即使服务端状态异常，也不无限轮询或突破本次批准的上限。
      // 即使每分钟只可调用一次，每个实际步骤也可能先返回一次 waiting。
      const limit = 2 * (state.budget + extraBudget) + uploads.length + 4;
      for (let n = 0; active() && n <= limit; ++n) {
        if (!state.task_id || !state.revision || (task.value && task.value.task_id !== state.task_id)) break;
        task.value = state;
        const { revision } = state;
        // 策划结果被拒绝时，先展示待补证限制，由编辑决定是否继续付费核对。
        if (!resuming && state.state === 'ready' && state.stage === 'review' && state.reason) return;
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
    first = { ...input, client_request_id: aiRequestId() };
    uploads = parts;
    await advance(false);
  }

  /** 已提交任务的只读重开不执行步骤，也不自动登记或签发采用凭证。 */
  async function restoreProgress(id: string, pageId: number, base: string) {
    if (running.value || task.value || !id || !base) return;
    const data = await execute('preview', signal => withAIRequestTimeout(stepSignal =>
      api<ReviewSnapshot>(root + '/' + encodeURIComponent(id) + '/review-progress', {
        signal: stepSignal, cache: 'no-store', retry: 0,
      }), signal));
    if (!data) return;
    if (data.page_id !== pageId || data.base_revision !== base || data.task?.task_id !== id
      || data.original !== false || !data.task.revision || !data.blocks?.length
      || !data.part_count || !data.seo || ['cancelled', 'uploading'].includes(data.task.state)) {
      error.value = failures[409];
      return;
    }
    task.value = data.task;
    return data;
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
    // 关闭页面不等同于撤销已提交任务。未传完的任务仍释放。
    if (task.value && task.value.state !== 'uploading') {
      pending?.controller.abort();
      pending = undefined;
      running.value = false;
    }
    reset();
  });
  return { task, running, error, unsupported, sourceRejected, start, resume, cancel, reset, verify, checkCandidate,
    restoreProgress };
}
