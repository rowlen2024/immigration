import { useWritingTask, type WritingBlock, type WritingTask } from './useWritingTask';
import { manualCandidate } from '~/utils/seo-writing-adoption';
import { captureWritingHTML, setWritingHandoff, setRevisionHandoff, type RevisionRequest } from '~/utils/seo-writing-handoff';
import { loadAuditSource, scanArticles, scanSeoAudit, type AuditPage, type AuditRow, type RelatedPage } from '~/utils/seo-audit';
import { prepareSeoInput, type SeoDraft, type SeoFields, type SeoInput, type SeoResult } from '~/utils/seo-input';
import { policyExcerpt, emptyFilters, type ArticleReview, type ReviewNote, type WorkbenchSummary } from '~/utils/seo-review';
import type { PolicyDetail } from '~/utils/ai-policies';
import { homeSeoEditPermissions } from '~/utils/admin-settings';
import { LEGACY_ABOUT_PATH } from '~/utils/seo-indexing';

type Phase = 'ready' | 'sending' | 'done' | 'error' | 'stale' | 'ignored' | 'opened' | 'saved';
/** 单篇审核只持有打开时读取的底稿，不在批次中缓存额外的原始 HTML。 */
interface ReviewPanel {
  /** 检查行及当时的版本。 */
  row: AuditRow;
  /** 文章的真实编辑字段。 */
  draft: SeoDraft;
  /** 全文审核与标题审核不互相覆盖。 */
  full: boolean;
  /** 仅本次会话可继续的审核意见。 */
  note: ReviewNote;
}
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
  /** 对应独立分页的来源，优先打开页面和新闻。 */
  const sources = computed<AuditPage['resource'][]>(() => {
    const items: AuditPage['resource'][] = [];
    if (can('pages:read')) items.push('page');
    if (can('projects:read')) items.push('category', 'project');
    if (can('settings:read')) items.push('home');
    return items;
  });
  /** 文章按组合条件在后端分页，其他来源在完整检查结果内翻页。 */
  const range = shallowRef<AuditPage>();
  const filters = shallowRef(emptyFilters());
  const summary = shallowRef<WorkbenchSummary>();
  const reviews = shallowRef<ArticleReview[]>();
  const comparisons = shallowRef(new Map<number, RelatedPage[]>());
  const total = ref(0);
  const scanned = ref(false);
  const progress = ref(0);
  const message = ref('');
  const busy = ref<'' | 'scan' | 'preview' | 'generate' | 'open' | 'rewrite' | 'save'>('');
  /** 审核面板关闭后不保留完整原文。 */
  const panel = shallowRef<ReviewPanel>();
  /** 已保存原稿的预览由服务端创建，不携带编辑器 HTML 或上轮候选稿。 */
  const original = shallowRef<{ row: AuditRow; note?: ReviewNote }>();
  /** 同一登录会话中可以离开处理其他文章，再回到待补证或待修订项。 */
  const notes = useState<Record<string, ReviewNote>>('seo-review-notes', () => ({}));
  /** 区分本次单篇保存与批量生成。 */
  const saved = ref('');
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
    if (busy.value === 'scan') message.value = '站内检查已停止。可重新检查或选择内容类型。';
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
    panel.value = undefined;
    original.value = undefined;
    notes.value = {};
    saved.value = '';
    rows.value = [];
    summary.value = undefined;
    reviews.value = undefined;
    comparisons.value.clear();
    filters.value = emptyFilters();
    scanned.value = false;
    cache.value = null;
    message.value = '权限或会话变化，请重新检查。';
  }
  watch(() => [...permissions.value].sort().join('|'), (next, prev) => {
    if (next !== prev && prev) invalidate();
  }, { flush: 'sync' });
  watch(session, invalidate);
  onBeforeUnmount(() => { leaving = true; stop(); });

  /** 模型调用或登记期间撤权时，立即关闭原文预览并重新获取可用权限。 */
  async function accessDenied() {
    invalidate();
    await loadPermissions();
  }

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
        await accessDenied();
      } else {
        message.value = phase === 'scan' ? '站内检查未完成，请核对网络与读取权限后重试。'
          : phase === 'save' && code === 409 ? '页面已被修改，未保存。请先复制编辑内容，重新检查最新稿。'
          : phase === 'save' ? '无法确认保存结果，请重新检查页面后核对。' : '未能重新核对内容，请刷新站内检查。';
      }
    } finally {
      if (work === current) { work = null; busy.value = ''; }
    }
  }

  /** 仅显式传入全站范围时才拉取所有来源的分页。 */
  const scan = (requested?: AuditPage, refresh = false) => perform('scan', async signal => {
    if (requested?.resource !== range.value?.resource) summary.value = undefined;
    range.value = requested;
    rows.value = [];
    reviews.value = undefined;
    comparisons.value = new Map();
    scanned.value = false;
    progress.value = 0;
    const data = requested?.resource === 'page'
      ? await scanArticles(api, signal, requested.page, filters.value, refresh)
      : await scanSeoAudit(api, can, signal, n => { if (!signal.aborted) progress.value = n; },
        requested && { resource: requested.resource });
    if (signal.aborted || !valid(owner)) return;
    rows.value = data.rows;
    total.value = data.total ?? 0;
    if ('reviews' in data) {
      range.value = { resource: 'page', page: data.page };
      summary.value = data.summary;
      reviews.value = data.reviews;
      comparisons.value = data.related;
    } else {
      siteUrl.value = data.siteUrl || defaultSiteUrl;
      summary.value = undefined;
    }
    scanned.value = true;
    const latest = new Map(data.rows.map(r => [r.key, r]));
    for (const [key, note] of Object.entries(notes.value)) {
      const row = latest.get(key.slice(1));
      // 本页之外的记录仍可继续处理，进入编辑器前另行复验底稿。
      if (!row && requested) continue;
      if (!row || row.revision !== note.revision || !(key.startsWith('F') ? canWrite(row) : canGenerate(row))
        || (!can('ai:policy') && note.evidence.some(item => item.policy))) delete notes.value[key];
    }
    for (const e of queue.value?.entries || []) {
      const current = latest.get(e.row.key);
      if (e.phase === 'saved' || (!current && requested)) continue;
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

  /** 用范围区分同一篇文章的两项审核，避免将 SEO 建议用于正文复审。 */
  const noteKey = (row: AuditRow, full: boolean) => (full ? 'F' : 'S') + row.key;

  /** 仅在底稿与记录一致时继续处理原有意见。 */
  function reviewNote(row: AuditRow, full: boolean) {
    const note = notes.value[noteKey(row, full)];
    return note?.revision === row.revision ? note : undefined;
  }

  /** 根据上次处理状态提示下一步。 */
  function reviewLabel(row: AuditRow, full: boolean, initial = full ? '审核全文' : '人工审核') {
    const stage = reviewNote(row, full)?.stage;
    if (stage === '待补证') return '补充依据';
    if (stage === '待修订') return '继续修订';
    if (stage === '待确认') return '核对建议';
    if (stage === '保留原文') return '已保留 · 重审';
    return initial;
  }

  /** 从检查、待复查或批次打开同一份底稿，保留已手写的意见与草稿。 */
  function inspect(row: AuditRow, full = false, reason = '', opinion = '', result?: SeoResult) {
    return perform('open', async signal => {
      if (!(full ? canWrite(row) : canGenerate(row))) return;
      const draft = await loadAuditSource(api, row, signal);
      if (signal.aborted || !valid(owner)) return;
      const key = noteKey(row, full);
      const prior = reviewNote(row, full);
      if (!prior) {
        notes.value[key] = {
          revision: row.revision,
          title: draft.title,
          description: draft.description,
          reason: reason || result?.reason || (full ? '' : row.issues.join('、')),
          opinion,
          exclude: '',
          evidence: [],
          stage: result?.status === 'needs_input' ? '待补证' : result?.suggestion ? '待确认' : '审核中',
          result,
        };
      } else {
        if (reason) prior.reason = reason;
        if (!prior.opinion) prior.opinion = opinion;
      }
      saved.value = '';
      panel.value = {
        row,
        draft,
        full,
        note: notes.value[key],
      };
    });
  }

  /** 重新读取选定的政策，拒绝把旧版本材料交给新任务。 */
  async function verifyEvidence(note: ReviewNote, signal: AbortSignal) {
    for (const item of note.evidence) {
      if (!item.policy) continue;
      const detail = await api<PolicyDetail>('/admin/ai-policies/' + item.policy, {
        signal,
        cache: 'no-store',
        retry: 0,
      });
      const latest = policyExcerpt(detail);
      if (latest?.version !== item.version || latest?.text !== item.text) {
        message.value = '所选政策版本或适用状态已变化，请移除后重新选择。';
        return false;
      }
    }
    return true;
  }

  /** 只将已经预览的脱敏摘录和搜索字段交给现有文案助手。 */
  function rewrite(input: SeoInput, partial: boolean) {
    const { row, note } = panel.value!;
    return perform('rewrite', async signal => {
      await loadAuditSource(api, row, signal);
      if (!await verifyEvidence(note, signal) || signal.aborted || !valid(owner)) return;
      await writer.start({
        mode: 'seo',
        budget: 1,
        scene: row.kind === 'category' ? 'seo-category' : row.kind === 'news' ? 'seo-news' : 'seo-page',
        subject: input.subject,
        seo: {
          title: input.title,
          description: input.description,
          excerpt: input.excerpt,
          partial,
        },
      });
      if (signal.aborted || !valid(owner)) return;
      const task = writer.task.value;
      if (task?.state !== 'done' || !task.seo || !validSuggestion(task.seo)) {
        message.value = writer.error.value || task?.reason || '未收到有效建议，已保留材料，请核对后重试。';
        return;
      }
      // 再生成后批次和面板共用新结果，避免从“到编辑器核对”继续转交旧建议。
      const batch = queue.value;
      const entry = batch?.entries.find(e => e.row.key === row.key && e.row.revision === row.revision && !e.parts && e.phase === 'done');
      if (entry && batch) {
        batch.sent += task.calls;
        entry.input = input;
        entry.partial = partial;
        entry.result = task.seo;
      }
      updateSuggestion(note, task.seo);
    });
  }

  /** 生成只替换建议和问题，不主动覆盖编辑框中的手写稿。 */
  function updateSuggestion(note: ReviewNote, result: SeoResult) {
    note.result = result;
    note.reason = result.reason;
    note.stage = result.suggestion ? '待确认' : result.status === 'keep' ? '审核中' : '待补证';
  }

  /** 从文章行或审核面板直接预览已保存的原文。选中的公开依据需再次校验。 */
  function auditOriginal(row: AuditRow, note?: ReviewNote) {
    if (busy.value || !canWrite(row)) return;
    message.value = '';
    original.value = { row, note };
    panel.value = undefined;
  }

  /** 预览和用户确认调用时分别核实权限及引用的政策版本。 */
  async function checkOriginal() {
    const current = original.value;
    if (!current) return false;
    let checked = false;
    await perform('open', async signal => {
      checked = canWrite(current.row) && (!current.note || await verifyEvidence(current.note, signal))
        && !signal.aborted && valid(owner);
    });
    return checked && original.value === current;
  }

  /** 只在确定修订时重新读取编辑底稿并交接到编辑器。 */
  function revise(request: RevisionRequest) {
    const { row, note } = (original.value || panel.value)!;
    return perform('open', async signal => {
      if (!canWrite(row)) return;
      const draft = await loadAuditSource(api, row, signal);
      if (!await versionMatches(row, signal)) {
        message.value = '底稿版本已变化，请重新检查。';
        return;
      }
      if (note) {
        if (!await verifyEvidence(note, signal) || signal.aborted || !valid(owner)) return;
        note.stage = '待修订';
      }
      if (signal.aborted || !valid(owner)) return;
      setRevisionHandoff(row.id, draft.content, row.baseRevision!, request);
      await handoff.open(row);
    });
  }

  /** 类目仍由原编辑器确认，文章保存后按原来的检查范围复查。 */
  async function saveReview() {
    const { row, note } = panel.value!;
    let committed = false;
    await perform('save', async signal => {
      await loadAuditSource(api, row, signal);
      if (signal.aborted || !valid(owner)) return;
      if (row.kind === 'category') {
        await handoff.open(row, {
          title: note.title,
          description: note.description,
        });
        return;
      }
      await api('/admin/pages/' + row.id + '/seo', {
        method: 'PUT',
        body: {
          base_revision: row.baseRevision,
          meta_title: note.title,
          meta_description: note.description,
        },
        signal,
        retry: 0,
      });
      if (signal.aborted || !valid(owner)) return;
      committed = true;
      delete notes.value[noteKey(row, false)];
      const entry = queue.value?.entries.find(e => e.row.key === row.key && e.row.revision === row.revision && !e.parts);
      if (entry) {
        entry.phase = 'saved';
        entry.input = entry.result = undefined;
        entry.message = '';
      }
      saved.value = '已保存，正在复查站内搜索文案…';
    });
    if (!committed) return;
    // 跨页批次、筛选结果移除当前文章时仍要给出最新的全局 SEO 对照结果。
    if (scanned.value && (!range.value || range.value.resource === 'page')) await scan(range.value);
    let current = rows.value.find(item => item.key === row.key);
    if (!current && panel.value) {
      await perform('open', async signal => {
        [current] = (await scanArticles(api, signal, 1, { ...emptyFilters(), focusId: row.id })).rows;
      });
    }
    if (!panel.value) return;
    saved.value = !current ? '已保存，尚未取得最新检查结果，请重新检查。'
      : '已保存并复查。' + (current.issues.length ? '仍有' + current.issues.join('、') : '当前检查范围内未发现标题或描述问题。');
  }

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
            // 失败仍中止队列。仅交接可与本次原稿逐块对应的候选，不签发采用凭证。
            if (e.parts && task?.state === 'failed') {
              const candidate = manualCandidate(task, e.parts);
              if (candidate) {
                e.task = task;
                e.message += candidate.kind === 'partial'
                  ? ' 已优化前 ' + candidate.completed + ' 批，其余保留原文。全文未通过审核，可到编辑器人工核对。'
                  : ' 已保留完整候选稿，全文未通过审核，可到编辑器人工核对。';
              }
            }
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
          const note = notes.value[noteKey(e.row, false)];
          if (note) updateSuggestion(note, result);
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

  function canOpenResult(entry: Entry) {
    return entry.phase === 'done' ? !!(entry.task || entry.result?.suggestion)
      : entry.phase === 'error' && entry.task?.state === 'failed' && !entry.task.body_approved;
  }

  /** 撤销忽略或从编辑器返回时，保留失败状态和重新排队入口。 */
  function restoreEntry(entry: Entry) {
    if (entry.task?.state === 'failed' && !entry.task.body_approved) entry.phase = 'error';
    else entry.phase = entry.task || entry.result ? 'done' : entry.message ? 'error' : 'ready';
  }

  function requeue(entry: Entry) {
    entry.task = entry.result = undefined;
    entry.message = '';
    entry.phase = 'ready';
  }

  function openEditor(row: AuditRow, entry?: Entry) {
    return perform('open', async signal => {
      if (!canEdit(row) || !valid(owner)) return;
      if (entry) {
        if (!canGenerate(row) || !canOpenResult(entry)) return;
        const draft = await loadAuditSource(api, row, signal);
        if (entry.task) {
          if (!canWrite(row) || !row.baseRevision || !await versionMatches(row, signal) || !(Date.parse(entry.task.expires_at) > Date.now())) {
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
    panel, inspect, reviewLabel, reviewNote, rewrite, revise, original, auditOriginal, checkOriginal, accessDenied, saveReview, saved, sources, range, total, filters, summary, reviews, comparisons,
    scan, stop, queue, budget, ready, prepare, generate, canOpenResult, restoreEntry, requeue, openEditor, reset: () => { if (!busy.value) cache.value = null; } };
}
