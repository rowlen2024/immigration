import { useSeoReviewSession, type Entry } from './useSeoReviewSession';
import { useWritingTask } from './useWritingTask';
import { loadAuditPaths, loadAuditSource, loadAuditSources, scanSeoAudit, type AuditKey, type AuditPath, type AuditRow } from '~/utils/seo-audit';
import { prepareSeoInput, type SeoDraft, type SeoInput, type SeoResult } from '~/utils/seo-input';
import { emptyFilters, type ReviewNote, type WorkbenchSummary } from '~/utils/seo-review';
import { homeSeoEditPermissions } from '~/utils/admin-settings';
import { canonicalOrigin, LEGACY_ABOUT_PATH } from '~/utils/seo-indexing';
import { correctionError, type CorrectionProgress } from '~/utils/ai-corrections';

/** 单篇优化只持有打开时读取的底稿，不在批次中缓存额外的原始 HTML。 */
interface ReviewPanel {
  /** 检查行及当时的版本。 */
  row: AuditRow;
  /** 文章的真实编辑字段。 */
  draft: SeoDraft;
  /** 当前会话的搜索文案草稿和生成结果。 */
  note: ReviewNote;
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
    && [...pair.description].length <= 512
    && (['title', 'description', 'both'] as const).every(key => typeof result.apply?.[key]?.allowed === 'boolean')
    && !result.issues?.some(issue => issue.blocking);
}

const failure: Record<number, string> = {
  401: '请重新登录。', 403: '当前授权已变化，请重新检查。', 409: '内容已变化，请重新检查。',
  422: '材料未通过校验，请回编辑器核实。', 429: '已达到调用限制，请稍后手动继续。',
  502: '模型响应异常，请核对后手动重试。', 503: '模型未启用或配置不可用。', 504: '模型响应超时。',
};

export function useSeoWorkbench() {
  const api = useApi();
  const corrections = useCorrections();
  const progress = shallowRef<CorrectionProgress>();
  const correctionProblem = ref('');
  const notify = useNotify();
  const { permissions, hasPermission: can, hasAnyPermission, loaded, loadPermissions } = usePermissions();
  const { session, valid } = useAdminSeoSession();
  const handoff = useSeoHandoff();
  /** 任务执行中撤权时释放当前会话中的建议。 */
  const writer = useWritingTask(accessDenied);
  const owner = session.value;
  const defaultSiteUrl = String(useRuntimeConfig().public.siteUrl || '');
  const siteUrl = ref(defaultSiteUrl);
  const rows = shallowRef<AuditRow[]>([]);
  /** 服务端校正后的实际页码。 */
  const page = ref(1);
  /** 搜索表现回跳只保留标识。 */
  const scope = shallowRef<AuditKey[]>([]);
  /** 进入搜索表现后才读取路径目录。 */
  const paths = shallowRef<AuditPath[]>();
  /** 筛选提供当前用户有权读取的类型。 */
  const kinds = computed(() => {
    const items: Exclude<ReturnType<typeof emptyFilters>['kind'], ''>[] = [];
    if (can('settings:read')) items.push('home');
    if (can('pages:read')) items.push('page,news', 'page', 'news');
    if (can('projects:read')) items.push('category', 'project');
    return items;
  });
  const filters = shallowRef(emptyFilters());
  const summary = shallowRef<WorkbenchSummary>();
  const total = ref(0);
  const scanned = ref(false);
  const message = ref('');
  /** 操作中的阶段，用于控制按钮与停止行为。 */
  const busy = ref<'' | 'scan' | 'paths' | 'preview' | 'generate' | 'open' | 'suggest' | 'save'>('');
  /** 关闭面板后释放本次读取的原始 HTML。 */
  const panel = shallowRef<ReviewPanel>();
  /** 同一登录会话内保留未保存的搜索文案。 */
  const { cache, notes, markSaved } = useSeoReviewSession();
  /** 区分本次单篇保存与批量生成。 */
  const saved = ref('');
  const budget = ref(1);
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
    if (busy.value === 'suggest') message.value = '已停止生成，已发出的请求仍可能计费。';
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
    progress.value = undefined;
    correctionProblem.value = '';
    scope.value = [];
    paths.value = undefined;
    page.value = 1;
    total.value = 0;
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
        message.value = phase === 'paths' ? '未能获取站内路径，请重新读取。'
          : phase === 'scan' ? '站内检查未完成，请核对网络与读取权限后重试。'
          : phase === 'save' && code === 409 ? '页面已被修改，未保存。请先复制编辑内容，重新检查最新稿。'
          : phase === 'save' ? '无法确认保存结果，请重新检查页面后核对。' : '未能重新核对内容，请刷新站内检查。';
      }
    } finally {
      if (work === current) { work = null; busy.value = ''; }
    }
  }

  /** 首次进入、筛选、翻页及保存后复查统一走服务端分页。 */
  const scan = (requested = page.value, refresh = false) => perform('scan', async signal => {
    rows.value = [];
    scanned.value = false;
    correctionProblem.value = '';
    const include = corrections.allowed.value;
    if (!include && filters.value.correction) filters.value = { ...filters.value, correction: undefined };
    const query = (withProgress: boolean) => scanSeoAudit(api, signal, requested, filters.value, refresh, scope.value, withProgress);
    const data = await query(include).catch((error) => {
      // 纠错读数异常时，普通 SEO 检查仍可使用。指定纠错条件时不能回退到未筛选列表。
      if (signal.aborted || !include || filters.value.correction || !(error?.response?.status >= 500)) throw error;
      correctionProblem.value = correctionError(error);
      return query(false);
    });
    if (signal.aborted || !valid(owner)) return;
    applyPage(data);
  });

  function applyPage(data: Awaited<ReturnType<typeof scanSeoAudit>>) {
    progress.value = data.progress;
    rows.value = data.rows;
    total.value = data.total;
    page.value = data.page;
    summary.value = data.summary;
    scanned.value = true;
    const latest = new Map(data.rows.map(r => [r.key, r]));
    for (const [key, note] of Object.entries(notes.value)) {
      const row = latest.get(key);
      // 本页之外的记录仍可继续处理，进入编辑器前另行复验底稿。
      if (!row) continue;
      if (row.revision !== note.revision || !canGenerate(row)) delete notes.value[key];
    }
    for (const e of queue.value?.entries || []) {
      const current = latest.get(e.row.key);
      if (e.phase === 'saved' || !current) continue;
      if (current.revision !== e.row.revision || !canGenerate(current)) {
        e.phase = 'stale';
        e.message = '内容已更改或不可用，请重新选择。';
        e.input = undefined;
        e.result = undefined;
      } else e.row = current;
    }
  }

  // 静默刷新仍由服务端重算匹配数和页码。主动操作、切换页签和卸载都使旧响应失效。
  let polling: AbortController | undefined;
  function stopPolling() {
    polling?.abort();
    polling = undefined;
  }
  watch(busy, stopPolling, { flush: 'sync' });
  onScopeDispose(stopPolling);
  async function refreshProgress() {
    if (!corrections.active() || !scanned.value || busy.value) return;
    stopPolling();
    const current = new AbortController();
    polling = current;
    try {
      const data = await scanSeoAudit(api, current.signal, page.value, filters.value, false, scope.value, true);
      if (current !== polling || !corrections.active() || !scanned.value) return;
      correctionProblem.value = '';
      applyPage(data);
    } catch (error: any) {
      if (polling !== current) return;
      if ([401, 403].includes(error?.response?.status)) await accessDenied();
      else correctionProblem.value = correctionError(error);
    } finally {
      if (current === polling) polling = undefined;
    }
  }

  /** 每次进入搜索表现都刷新目录，保留浏览器内已授权导入的文件。 */
  function readPaths() {
    return perform('paths', async signal => {
      try {
        const data = await loadAuditPaths(api, signal);
        if (signal.aborted || !valid(owner)) return;
        siteUrl.value = canonicalOrigin(data.siteUrl) || defaultSiteUrl;
        paths.value = data.rows;
      } catch (error) {
        if (!signal.aborted) paths.value = undefined;
        throw error;
      }
    });
  }

  /** 纠错抽屉需要当前完整底稿版本，列表本身不携带正文。 */
  async function correctionRevision(row: AuditRow) {
    let revision: string | undefined;
    await perform('open', async signal => {
      const draft = await loadAuditSource(api, row, signal);
      if (!signal.aborted && valid(owner)) revision = draft.baseRevision;
    });
    return revision;
  }

  /** 打开搜索文案编辑器，沿用同一底稿的手写内容或批量建议。 */
  function inspect(row: AuditRow, result?: SeoResult, baseRevision?: string) {
    return perform('open', async signal => {
      if (!canGenerate(row)) return;
      const draft = await loadAuditSource(api, row, signal, baseRevision);
      if (signal.aborted || !valid(owner)) return;
      if (notes.value[row.key]?.baseRevision !== draft.baseRevision) {
        notes.value[row.key] = {
          revision: row.revision,
          baseRevision: draft.baseRevision,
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
      await loadAuditSource(api, row, signal, note.baseRevision);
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
      const entry = batch?.entries.find(e => e.row.key === row.key && e.baseRevision === note.baseRevision && (e.phase === 'done' || e.phase === 'kept'));
      if (entry && batch) {
        entry.phase = 'done';
        batch.sent += task.calls;
        entry.input = input;
        entry.result = task.seo;
      }
      note.result = task.seo;
    });
  }

  /** 列表和面板共用保留操作。只放弃同一底稿的手改，保留原建议供撤销后使用。 */
  async function retainReview(row: AuditRow) {
    const current = panel.value;
    if (busy.value || (current && (saved.value || current.row.key !== row.key))) return false;
    const entry = queue.value?.entries.find(e => e.phase === 'done' && e.row.key === row.key && e.row.revision === row.revision);
    const original = current?.draft ?? entry?.original;
    if (!original) return false;
    const note = notes.value[row.key];
    const revision = current?.note.baseRevision ?? entry?.baseRevision;
    if (note && note.baseRevision === revision && (note.title !== original.title || note.description !== original.description)) {
      if (!await notify.confirm('将放弃本条未保存的标题和描述，保留原文。确认继续？', '保留原文')
        .then(() => true, () => false)) return false;
      if (leaving || busy.value || !valid(owner) || current !== panel.value || notes.value[row.key] !== note) return false;
      note.title = original.title;
      note.description = original.description;
    }
    if (entry && entry.baseRevision === revision) entry.phase = 'kept';
    if (current) panel.value = undefined;
    notify.success('《' + row.subject + '》已保留原文');
    return true;
  }

  /** 类目仍由原编辑器确认，文章保存后按原来的检查范围复查。 */
  async function saveReview() {
    const { row, note } = panel.value!;
    let committed = false;
    await perform('save', async signal => {
      const drafts = await loadAuditSources(api, [row], signal, note.baseRevision);
      if (signal.aborted || !valid(owner)) return;
      if (drafts.get(row.key)?.baseRevision !== note.baseRevision) {
        message.value = '原稿已变更或不可用，未保存。请先复制编辑内容，重新检查最新稿。';
        return;
      }
      if (row.kind === 'category') {
        const entry = queue.value?.entries.find(e => e.row.key === row.key && e.baseRevision === note.baseRevision);
        const opened = await handoff.open(row, {
          title: note.title,
          description: note.description,
        }, note.baseRevision);
        if (opened && entry && valid(owner)) entry.phase = 'opened';
        return;
      }
      await api('/admin/pages/' + row.id + '/seo', {
        method: 'PUT',
        body: {
          base_revision: note.baseRevision,
          meta_title: note.title,
          meta_description: note.description,
        },
        signal,
        retry: 0,
      });
      if (signal.aborted || !valid(owner)) return;
      committed = true;
      markSaved(row, note.baseRevision);
      saved.value = '已保存，正在复查站内搜索文案…';
    });
    if (!committed) return;
    // 跨页批次、筛选结果移除当前文章时仍要给出最新的全局 SEO 对照结果。
    await scan(page.value, true);
    let current = rows.value.find(item => item.key === row.key);
    if (!current && panel.value && scanned.value) {
      await perform('open', async signal => {
        [current] = (await scanSeoAudit(api, signal, 1, { ...emptyFilters(), focusId: row.id })).rows;
      });
    }
    if (!panel.value) return;
    saved.value = !current ? '已保存，尚未取得最新检查结果，请重新检查。'
      : '已保存并复查。' + (current.issues.length ? '仍有' + current.issues.join('、') : '当前检查范围内未发现标题或描述问题。');
    return !!current && !message.value;
  }

  /** 批量生成前合并读取勾选的底稿，供编辑展开核对。 */
  async function prepare(selection: AuditRow[]) {
    if (!selection.length || selection.length > 20 || queue.value || new Set(selection.map(r => r.key)).size !== selection.length) return;
    await perform('preview', async signal => {
      if (!selection.every(canGenerate)) return;
      const drafts = await loadAuditSources(api, selection, signal);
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
        const draft = drafts.get(row.key);
        if (!draft) {
          e.phase = 'stale';
          e.message = '记录已变更或暂时无法读取，未加入生成。';
          continue;
        }
        const input = prepareSeoInput(draft);
        if (input.error) {
          e.phase = 'stale';
          e.message = input.error;
        } else {
          e.input = input.payload;
          e.baseRevision = draft.baseRevision;
          e.original = {
            title: draft.title,
            description: draft.description,
          };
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
          // 顺序发送时后续条目可能已发生变化，只重读当前条目的已确认版本。
          const draft = (await loadAuditSources(api, [e.row], signal, e.baseRevision)).get(e.row.key);
          if (!draft) {
            e.phase = 'stale';
            e.message = '无法核对当前记录，本条未发送。';
            continue;
          }
          const current = prepareSeoInput(draft);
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
          if (note && note.baseRevision === e.baseRevision) note.result = result;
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
    return entry.phase === 'done' && !!entry.result?.suggestion && entry.result.apply?.both?.allowed === true;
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
        await loadAuditSource(api, row, signal, entry.baseRevision);
        if (signal.aborted || !valid(owner)) return;
      }
      const opened = await handoff.open(row, entry?.result?.suggestion, entry?.baseRevision);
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
    paths,
    readPaths,
    correctionRevision,
    corrections,
    progress,
    refreshProgress,
    stopPolling,
    correctionProblem,
    busy,
    message,
    siteUrl,
    panel,
    inspect,
    suggest,
    saveReview,
    retainReview,
    saved,
    kinds,
    scope,
    page,
    total,
    filters,
    summary,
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
