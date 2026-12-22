import { useWritingTask, type WritingBlock, type WritingTask } from './useWritingTask';
import { captureWritingHTML, setWritingHandoff } from '~/utils/seo-writing-handoff';
import { loadAuditSource, scanSeoAudit, type AuditRow } from '~/utils/seo-audit';
import { prepareSeoInput, type SeoFields, type SeoInput, type SeoResult } from '~/utils/seo-input';
import { homeSeoEditPermissions } from '~/utils/admin-settings';
import { LEGACY_ABOUT_PATH } from '~/utils/seo-indexing';

type Phase = 'ready' | 'sending' | 'done' | 'error' | 'stale' | 'ignored' | 'opened';
interface Entry {
  row: AuditRow;
  phase: Phase;
  message: string;
  input?: SeoInput;
  partial?: boolean;
  original?: SeoFields;
  result?: SeoResult;
  parts?: WritingBlock[][];
  task?: WritingTask;
}
interface Batch { session: number; entries: Entry[]; sent: number; full: boolean }

function validSuggestion(result: SeoResult) {
  if (!result || typeof result.reason !== 'string' || !Array.isArray(result.basis)
    || !Array.isArray(result.warnings)) return false;
  if (result.status !== 'suggested') {
    return ['keep', 'needs_input', 'needs_review'].includes(result.status) && !result.suggestion && !result.apply;
  }
  const pair = result.suggestion;
  return pair && typeof pair.title === 'string' && typeof pair.description === 'string'
    && pair.title.trim() && pair.description.trim() && [...pair.title].length <= 128
    && [...pair.description].length <= 512 && result.apply?.both?.allowed === true
    && !result.issues?.some(issue => issue.blocking);
}

const failure: Record<number, string> = {
  401: '请重新登录。', 403: '当前授权已变化，请重新检查。', 409: '内容已变化，请重新检查。',
  422: '材料未通过校验，请回编辑器核实。', 429: '已达到调用限制，请稍后手动继续。',
  502: '模型响应异常，请核对后手动重试。', 503: '模型未启用或配置不可用。', 504: '模型响应超时。',
};

export function useSeoWorkbench() {
  const api = useApi();
  const { permissions, hasPermission: can, hasAnyPermission, loaded, loadPermissions } = usePermissions();
  const { session, valid } = useAdminSeoSession();
  const handoff = useSeoHandoff();
  const writer = useWritingTask();
  const owner = session.value;
  const defaultSiteUrl = String(useRuntimeConfig().public.siteUrl || '');
  const siteUrl = ref(defaultSiteUrl);
  const rows = shallowRef<AuditRow[]>([]);
  const scanned = ref(false);
  const progress = ref(0);
  const message = ref('');
  const busy = ref<'' | 'scan' | 'preview' | 'generate' | 'open'>('');
  const budget = ref(1);
  const cache = useState<Batch | null>('seo-workbench-queue', () => null);
  const allowed = computed(() => loaded.value && valid(owner)
    && hasAnyPermission(['pages:read', 'projects:read', 'settings:read']));
  const canEdit = (row: AuditRow) => {
    if (row.kind === 'home') return allowed.value && homeSeoEditPermissions.every(can);
    const module = ['page', 'news'].includes(row.kind) ? 'pages' : 'projects';
    return allowed.value && can(module + ':read') && can(module + ':write');
  };
  const canGenerate = (row: AuditRow) => canEdit(row) && can('ai:seo') && row.indexable === true
    && ['page', 'news', 'category'].includes(row.kind) && row.path !== LEGACY_ABOUT_PATH;
  const canReview = computed(() => allowed.value && ['ai:seo', 'ai:body', 'pages:read'].every(can));
  const canWrite = (row: AuditRow) => canReview.value && canGenerate(row) && ['news', 'page'].includes(row.kind);
  const queue = computed(() => {
    const saved = cache.value;
    return saved && valid(saved.session) && saved.entries.every(e => saved.full ? canWrite(e.row) : canGenerate(e.row)) ? saved : null;
  });
  const ready = computed(() => queue.value?.entries.filter(e => e.phase === 'ready') || []);
  const cost = (e: Entry) => e.parts ? 2 + 4 * e.parts.length : 1;
  const maximum = computed(() => queue.value?.full ? Math.max(1, ready.value.reduce((n, e) => n + cost(e), 0)) : 20);
  const planned = computed(() => {
    let left = budget.value;
    const items: Entry[] = [];
    for (const item of ready.value) {
      if (cost(item) > left) break;
      left -= cost(item);
      items.push(item);
    }
    return items;
  });
  let work: AbortController | null = null;
  let leaving = false;

  function stop() {
    if (writer.running.value) writer.cancel();
    work?.abort();
    work = null;
    if (busy.value === 'generate') {
      const item = queue.value?.entries.find(e => e.phase === 'sending');
      if (item) {
        item.phase = 'error';
        item.message = '已停止等待，本次调用可能已计费。';
      }
    }
    busy.value = '';
  }
  function invalidate() {
    stop();
    rows.value = [];
    scanned.value = false;
    cache.value = null;
    message.value = '权限或会话变化，请重新检查。';
  }
  watch(() => [...permissions.value].sort().join('|'), (next, prev) => {
    if (next !== prev && prev) invalidate();
  }, { flush: 'sync' });
  watch(session, invalidate);
  onBeforeUnmount(() => { leaving = true; stop(); });

  async function perform(phase: NonNullable<typeof busy.value>, job: (signal: AbortSignal) => Promise<void>) {
    if (busy.value || !allowed.value || !valid(owner)) return;
    const current = new AbortController();
    work = current;
    busy.value = phase;
    message.value = '';
    try {
      await loadPermissions();
      if (work !== current || !allowed.value || !valid(owner) || leaving) return;
      await job(current.signal);
    } catch (err: any) {
      if (work !== current) return;
      const code = err?.response?.status;
      if (code === 401 || code === 403) {
        invalidate();
        await loadPermissions();
      } else {
        message.value = phase === 'scan' ? '站内检查未完成，请核对网络与读取权限后重试。' : '未能重新核对内容，请刷新站内检查。';
      }
    } finally {
      if (work === current) { work = null; busy.value = ''; }
    }
  }

  const scan = () => perform('scan', async signal => {
    rows.value = [];
    scanned.value = false;
    progress.value = 0;
    const data = await scanSeoAudit(api, can, signal, n => { if (!signal.aborted) progress.value = n; });
    if (signal.aborted || !valid(owner)) return;
    rows.value = data.rows;
    siteUrl.value = data.siteUrl || defaultSiteUrl;
    scanned.value = true;
    const latest = new Map(data.rows.map(r => [r.key, r]));
    for (const e of queue.value?.entries || []) {
      const current = latest.get(e.row.key);
      if (!current || current.revision !== e.row.revision || !canGenerate(current)) {
        e.phase = 'stale';
        e.message = '内容已更改或不可用，请重新选择。';
        e.input = undefined;
        e.result = undefined;
        e.parts = e.task = undefined;
      } else e.row = current;
    }
  });

  const versionMatches = async (row: AuditRow, signal: AbortSignal) => {
    const data = await api<{ base_revision: string }>('/admin/ai-writing/pages/' + row.id + '/revision', { signal, cache: 'no-store', retry: 0 });
    return !!row.baseRevision && row.baseRevision === data?.base_revision;
  };

  async function prepare(selection: AuditRow[], full = false) {
    if (full && !selection.every(canWrite)) return;
    if (!selection.length || selection.length > 20 || queue.value || new Set(selection.map(r => r.key)).size !== selection.length) return;
    await perform('preview', async signal => {
      const entries: Entry[] = [];
      for (const row of selection) {
        if (signal.aborted || !valid(owner) || !canGenerate(row)) return;
        const e: Entry = { row, phase: 'ready', message: '' };
        entries.push(e);
        try {
          if (full && !await versionMatches(row, signal)) {
            e.phase = 'stale';
            e.message = '页面已变化，请重新检查。';
            continue;
          }
          const draft = await loadAuditSource(api, row, signal);
          const input = prepareSeoInput(draft);
          if (input.error) {
            e.phase = 'stale';
            e.message = input.error;
          } else {
            e.input = input.payload;
            e.partial = input.partial;
            e.original = { title: draft.title, description: draft.description };
            if (full) {
              const captured = captureWritingHTML(draft.content);
              if (!captured.coverage.complete || !captured.parts.length || captured.parts.length > 24) {
                e.phase = 'stale';
                e.message = captured.coverage.reasons.join(' ') || '稿件无法完整分包，未发送。';
              } else e.parts = captured.parts;
            }
          }
        } catch (err: any) {
          if ([401, 403].includes(err?.response?.status)) throw err;
          e.phase = 'stale';
          e.message = '记录已变更或暂时无法读取，未加入生成。';
        }
      }
      if (signal.aborted || !valid(owner)) return;
      cache.value = { session: owner, entries, sent: 0, full };
      budget.value = full ? maximum.value : Math.max(1, ready.value.length);
    });
  }

  async function generate() {
    if (!Number.isInteger(budget.value) || budget.value < 1 || budget.value > maximum.value) return;
    const requested = planned.value;
    await perform('generate', async signal => {
      for (const e of requested) {
        if (signal.aborted || !valid(owner) || !canGenerate(e.row) || !queue.value || !e.input || !e.original) break;
        try {
          const current = prepareSeoInput(await loadAuditSource(api, e.row, signal));
          if (signal.aborted || !valid(owner)) break;
          if (current.error || JSON.stringify(current.payload) !== JSON.stringify(e.input) || current.partial !== e.partial) {
            e.phase = 'stale';
            e.message = '预览材料已变化，本条未发送。';
            continue;
          }
          if (e.parts && !await versionMatches(e.row, signal)) {
            e.phase = 'stale';
            e.message = '页面已变化，请重新检查。';
            continue;
          }
          if (signal.aborted || !valid(owner)) break;
          const { subject, title, description, excerpt } = current.payload;
          e.phase = 'sending';
          await writer.start({
            mode: e.parts ? 'optimize' : 'seo', subject, budget: cost(e),
            scene: e.row.kind === 'category' ? 'seo-category' : e.row.kind === 'news' ? 'seo-news' : 'seo-page',
            seo: e.parts ? { title, description } : { title, description, excerpt, partial: current.partial },
            ...(e.parts ? { page_id: e.row.id, base_revision: e.row.baseRevision, blocks: e.parts[0], part_count: e.parts.length } : {}),
          }, e.parts?.slice(1));
          if (signal.aborted || !valid(owner) || !queue.value) break;
          const task = writer.task.value;
          queue.value.sent += task?.calls ?? 0;
          if (e.parts && task && (task.body_approved || task.state === 'needs_review')) {
            e.task = task;
            e.result = task.seo;
            e.message = task.reason || '';
            e.phase = 'done';
            if (task.state === 'failed') break;
            continue;
          }
          if (task?.state !== 'done' || !task.seo || e.parts) {
            e.phase = 'error';
            e.message = writer.error.value || task?.reason || '没有收到完整结果，已停止本批。';
            break;
          }
          const result = task.seo;
          if (!validSuggestion(result)) {
            e.phase = 'error';
            e.message = failure[502]!;
            continue;
          }
          // 脱敏后未改的字段沿用编辑原值，防止回填时覆盖联系方式或站点模板。
          if (result.suggestion) {
            for (const key of ['title', 'description'] as const) {
              if (result.suggestion[key] === current.payload[key]) result.suggestion[key] = e.original[key];
            }
          }
          e.result = result;
          e.phase = 'done';
        } catch (err: any) {
          if (signal.aborted || !valid(owner)) return;
          const code = err?.response?.status;
          if (code === 401 || code === 403) throw err;
          if (e.phase === 'sending') {
            e.phase = 'error';
            e.message = err?.name === 'TimeoutError' ? '等待模型响应超时，本次调用可能已计费。'
              : failure[code] || '请求失败，可能已计费。请检查后手动重试。';
          } else {
            e.phase = 'stale';
            e.message = '无法核对当前记录，本条未发送。';
          }
          if (code === 429 || code === 503 || !code) break;
        }
      }
    });
    if (queue.value?.full && ready.value.length) budget.value = Math.min(budget.value, maximum.value);
  }

  function openEditor(row: AuditRow, entry?: Entry) {
    return perform('open', async signal => {
      if (!canEdit(row) || !valid(owner)) return;
      if (entry) {
        if (!canGenerate(row) || entry.phase !== 'done' || (!entry.task && !entry.result?.suggestion)) return;
        const draft = await loadAuditSource(api, row, signal);
        if (entry.task) {
          if (!canWrite(row) || !row.baseRevision || !await versionMatches(row, signal) || Date.parse(entry.task.expires_at) <= Date.now()) {
            entry.phase = 'stale';
            entry.message = '任务已过期、权限或原稿已变化，请重新检查。';
            return;
          }
          if (signal.aborted || !valid(owner)) return;
          setWritingHandoff(row.id, entry.task, draft.content, row.baseRevision);
        }
        if (signal.aborted || !valid(owner)) return;
      }
      const opened = await handoff.open(row, entry?.task ? undefined : entry?.result?.suggestion);
      if (opened && entry && valid(owner)) entry.phase = 'opened';
    });
  }

  return { loaded, allowed, loadPermissions, canEdit, canGenerate, canReview, canWrite, maximum, planned, rows, scanned, progress, busy, message, siteUrl, activeTask: writer.task,
    scan, stop, queue, budget, ready, prepare, generate, openEditor, reset: () => { if (!busy.value) cache.value = null; } };
}
