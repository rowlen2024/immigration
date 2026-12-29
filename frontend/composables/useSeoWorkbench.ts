import { useWritingTask } from './useWritingTask';
import { loadAuditSource, scanArticles, scanSeoAudit, type AuditPage, type AuditRow, type RelatedPage } from '~/utils/seo-audit';
import { prepareSeoInput, type SeoDraft, type SeoFields, type SeoInput, type SeoResult } from '~/utils/seo-input';
import { emptyFilters, type ReviewNote, type WorkbenchSummary } from '~/utils/seo-review';
import { homeSeoEditPermissions } from '~/utils/admin-settings';
import { LEGACY_ABOUT_PATH } from '~/utils/seo-indexing';

type Phase = 'ready' | 'sending' | 'done' | 'error' | 'stale' | 'ignored' | 'opened' | 'saved';
/** 单篇优化只持有打开时读取的底稿，不在批次中缓存额外的原始 HTML。 */
interface ReviewPanel {
  /** 检查行及当时的版本。 */
  row: AuditRow;
  /** 文章的真实编辑字段。 */
  draft: SeoDraft;
  /** 当前会话的搜索文案草稿和生成结果。 */
  note: ReviewNote;
}
/** 一条待生成或已返回的搜索文案。 */
interface Entry {
  /** 在列表中选中的记录和版本。 */
  row: AuditRow;
  /** 任务状态。 */
  phase: Phase;
  /** 失败或无法发送的原因。 */
  message: string;
  /** 用户确认的脱敏内容。 */
  input?: SeoInput;
  /** 脱敏前的搜索字段，仅用于对照和恢复未改动的字段。 */
  original?: SeoFields;
  /** 当前记录的 SEO 生成结果。 */
  result?: SeoResult;
}
/** 仅暂存在当前登录会话的 SEO 批次。 */
interface Batch {
  /** 创建批次时的会话编号。 */
  session: number;
  /** 按选择顺序保存的条目。 */
  entries: Entry[];
  /** 已确认的调用次数。 */
  sent: number;
}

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
  /** 任务执行中撤权时释放当前会话中的建议。 */
  const writer = useWritingTask(accessDenied);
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
  const comparisons = shallowRef(new Map<number, RelatedPage[]>());
  const total = ref(0);
  const scanned = ref(false);
  const progress = ref(0);
  const message = ref('');
  /** 操作中的阶段，用于控制按钮与停止行为。 */
  const busy = ref<'' | 'scan' | 'preview' | 'generate' | 'open' | 'suggest' | 'save'>('');
  /** 关闭面板后释放本次读取的原始 HTML。 */
  const panel = shallowRef<ReviewPanel>();
  /** 同一登录会话内保留未保存的搜索文案。 */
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
  const queue = computed(() => {
    const saved = cache.value;
    return saved && valid(saved.session) && saved.entries.every(e => canGenerate(e.row)) ? saved : null;
  });
  const ready = computed(() => queue.value?.entries.filter(e => e.phase === 'ready') || []);
  /** 单篇 SEO 请求一次，按选择顺序执行本轮额度内的文章。 */
  const planned = computed(() => ready.value.slice(0, budget.value));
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
    notes.value = {};
    saved.value = '';
    rows.value = [];
    summary.value = undefined;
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

  /** 任务请求和底稿读取时若服务端已撤权，撤掉旧内容并刷新权限。 */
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
    if ('summary' in data) {
      range.value = { resource: 'page', page: data.page };
      summary.value = data.summary;
      comparisons.value = data.related;
    } else {
      siteUrl.value = data.siteUrl || defaultSiteUrl;
      summary.value = undefined;
    }
    scanned.value = true;
    const latest = new Map(data.rows.map(r => [r.key, r]));
    for (const [key, note] of Object.entries(notes.value)) {
      const row = latest.get(key);
      // 本页之外的记录仍可继续处理，进入编辑器前另行复验底稿。
      if (!row && requested) continue;
      if (!row || row.revision !== note.revision || !canGenerate(row)) delete notes.value[key];
    }
    for (const e of queue.value?.entries || []) {
      const current = latest.get(e.row.key);
      if (e.phase === 'saved' || (!current && requested)) continue;
      if (!current || current.revision !== e.row.revision || !canGenerate(current)) {
        e.phase = 'stale';
        e.message = '内容已更改或不可用，请重新选择。';
        e.input = undefined;
        e.result = undefined;
      } else e.row = current;
    }
  });

  /** 打开搜索文案编辑器，沿用同一底稿的手写内容或批量建议。 */
  function inspect(row: AuditRow, result?: SeoResult) {
    return perform('open', async signal => {
      if (!canGenerate(row)) return;
      const draft = await loadAuditSource(api, row, signal);
      if (signal.aborted || !valid(owner)) return;
      if (notes.value[row.key]?.revision !== row.revision) {
        notes.value[row.key] = {
          revision: row.revision,
          title: draft.title,
          description: draft.description,
          result,
        };
      }
      saved.value = '';
      panel.value = {
        row,
        draft,
        note: notes.value[row.key]!,
      };
    });
  }

  /** 单篇与批量按同一协议发送完整脱敏正文或类目简介。 */
  function requestSeo(row: AuditRow, input: SeoInput) {
    return writer.start({
      mode: 'seo',
      budget: 1,
      scene: row.kind === 'category' ? 'seo-category' : row.kind === 'news' ? 'seo-news' : 'seo-page',
      subject: input.subject,
      seo: {
        title: input.title,
        description: input.description,
        body: input.body,
      },
    });
  }

  /** 重新生成时保留编辑框中的手写稿。 */
  function suggest(input: SeoInput) {
    const { row, note } = panel.value!;
    return perform('suggest', async signal => {
      await loadAuditSource(api, row, signal);
      if (signal.aborted || !valid(owner)) return;
      await requestSeo(row, input);
      if (signal.aborted || !valid(owner)) return;
      const task = writer.task.value;
      if (task?.state !== 'done' || !task.seo || !validSuggestion(task.seo)) {
        message.value = writer.error.value || task?.reason || '未收到有效建议，已保留材料，请核对后重试。';
        return;
      }
      // 再生成后批次和面板共用新结果，避免从“到编辑器核对”继续转交旧建议。
      const batch = queue.value;
      const entry = batch?.entries.find(e => e.row.key === row.key && e.row.revision === row.revision && e.phase === 'done');
      if (entry && batch) {
        batch.sent += task.calls;
        entry.input = input;
        entry.result = task.seo;
      }
      note.result = task.seo;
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
      delete notes.value[row.key];
      // 同时从对应批次移除已保存的旧材料。
      const entry = queue.value?.entries.find(e => e.row.key === row.key && e.row.revision === row.revision);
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

  /** 批量生成前逐项读取底稿，供编辑展开核对。 */
  async function prepare(selection: AuditRow[]) {
    if (!selection.length || selection.length > 20 || queue.value || new Set(selection.map(r => r.key)).size !== selection.length) return;
    await perform('preview', async signal => {
      const entries: Entry[] = [];
      for (const row of selection) {
        if (signal.aborted || !valid(owner) || !canGenerate(row)) return;
        // 按勾选顺序展示每个条目，包括未能准备材料的条目。
        const e: Entry = {
          row,
          phase: 'ready',
          message: '',
        };
        entries.push(e);
        try {
          const draft = await loadAuditSource(api, row, signal);
          const input = prepareSeoInput(draft);
          if (input.error) {
            e.phase = 'stale';
            e.message = input.error;
          } else {
            e.input = input.payload;
            e.original = {
              title: draft.title,
              description: draft.description,
            };
          }
        } catch (err: any) {
          if ([401, 403].includes(err?.response?.status)) throw err;
          e.phase = 'stale';
          e.message = '记录已变更或暂时无法读取，未加入生成。';
        }
      }
      if (signal.aborted || !valid(owner)) return;
      cache.value = {
        session: owner,
        entries,
        sent: 0,
      };
      budget.value = Math.max(1, ready.value.length);
    });
  }

  async function generate() {
    if (!Number.isInteger(budget.value) || budget.value < 1 || budget.value > 20) return;
    const requested = planned.value;
    await perform('generate', async signal => {
      for (const e of requested) {
        if (signal.aborted || !valid(owner) || !canGenerate(e.row) || !queue.value || !e.input || !e.original) break;
        try {
          const current = prepareSeoInput(await loadAuditSource(api, e.row, signal));
          if (signal.aborted || !valid(owner)) break;
          if (current.error || JSON.stringify(current.payload) !== JSON.stringify(e.input)) {
            e.phase = 'stale';
            e.message = '预览材料已变化，本条未发送。';
            continue;
          }
          e.phase = 'sending';
          await requestSeo(e.row, current.payload);
          if (signal.aborted || !valid(owner) || !queue.value) break;
          const task = writer.task.value;
          queue.value.sent += task?.calls ?? 0;
          if (task?.state !== 'done' || !task.seo) {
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
          // 只同步相同版本的建议，保留编辑器内手改的字段。
          const note = notes.value[e.row.key];
          if (note?.revision === e.row.revision) note.result = result;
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
  }

  /** 只有确认可用的标题和描述才可直接送往编辑器。 */
  function canOpenResult(entry: Entry) {
    return entry.phase === 'done' && !!entry.result?.suggestion;
  }

  /** 撤销忽略或从编辑器返回时，保留失败状态和重新排队入口。 */
  function restoreEntry(entry: Entry) {
    entry.phase = entry.result ? 'done' : entry.message ? 'error' : 'ready';
  }

  function requeue(entry: Entry) {
    entry.result = undefined;
    entry.message = '';
    entry.phase = 'ready';
  }

  /** 清空批次及其未采用建议，保留用户编辑的标题、描述和独立生成的结果。 */
  function reset() {
    if (busy.value) return;
    for (const entry of cache.value?.entries ?? []) {
      const note = notes.value[entry.row.key];
      // 批次与面板共享同一份结果。忽略后单篇重生成的建议即使底稿相同，也不属于本批。
      if (note?.result && note.result === entry.result) delete note.result;
    }
    writer.reset();
    cache.value = null;
  }

  /** 编辑器领取建议前，先确认文章内容和发布状态没有变化。 */
  function openEditor(row: AuditRow, entry?: Entry) {
    return perform('open', async signal => {
      if (!canEdit(row) || !valid(owner)) return;
      if (entry) {
        if (!canGenerate(row) || !canOpenResult(entry)) return;
        await loadAuditSource(api, row, signal);
        if (signal.aborted || !valid(owner)) return;
      }
      const opened = await handoff.open(row, entry?.result?.suggestion);
      if (opened && entry && valid(owner)) entry.phase = 'opened';
    });
  }

  return {
    loaded,
    allowed,
    loadPermissions,
    canEdit,
    canGenerate,
    planned,
    rows,
    scanned,
    progress,
    busy,
    message,
    siteUrl,
    panel,
    inspect,
    suggest,
    saveReview,
    saved,
    sources,
    range,
    total,
    filters,
    summary,
    comparisons,
    scan,
    stop,
    queue,
    budget,
    ready,
    prepare,
    generate,
    canOpenResult,
    restoreEntry,
    requeue,
    openEditor,
    reset,
  };
}
