import { ElMessage } from 'element-plus';
import type { useSeoWorkbench } from './useSeoWorkbench';
import type { AuditRow } from '~/utils/seo-audit';
import { LEGACY_ABOUT_PATH } from '~/utils/seo-indexing';
import { correctionError, hasCorrectionReport, inProgress, type ActiveCorrection,
  type SavedCorrection, type CorrectionTarget } from '~/utils/ai-corrections';

/** 站内检查的纠错抽屉、批量提交和跨页任务进度。筛选和分页由工作台统一处理。 */
export function useSeoCorrections(workbench: ReturnType<typeof useSeoWorkbench>, tab: Ref<string>, selection: Ref<AuditRow[]>) {
  const { busy, scanned, rows, page, panel, scan, corrections, progress, correctionProblem,
    refreshAudit, accessDenied, correctionRevision, invalidateArticle } = workbench;
  const notify = useNotify();

  // 主动操作、切换页签和卸载都使旧响应失效。
  let polling: AbortController | undefined;
  function stopPolling() {
    polling?.abort();
    polling = undefined;
  }
  watch(busy, stopPolling, { flush: 'sync' });
  onScopeDispose(stopPolling);

  /** 活动任务集合不变时，只需在本页更新排队和执行状态。 */
  function updateActive(previous: ActiveCorrection[], items: ActiveCorrection[]) {
    if (previous.length !== items.length) return false;
    const tasks = new Map(items.map(task => [task.page_id, task]));
    let changed = false;
    for (const task of previous) {
      const current = tasks.get(task.page_id);
      if (current?.id !== task.id) return false;
      if (current.status !== task.status) changed = true;
    }
    if (changed) {
      rows.value = rows.value.map(row => {
        const task = tasks.get(row.id);
        if (!task || task.id !== row.correction?.id || task.status === row.correction.status) return row;
        return { ...row, correction: { ...row.correction, status: task.status } };
      });
    }
    return true;
  }

  async function refreshProgress(poll = false) {
    if (!corrections.active() || !scanned.value || busy.value) return;
    stopPolling();
    const current = new AbortController();
    polling = current;
    try {
      const baseline = progress.value;
      if (poll && baseline?.active_tasks && baseline.active_tasks.length === baseline.active) {
        const { items } = await corrections.activeTasks(current.signal);
        if (current !== polling || !corrections.active() || !scanned.value) return;
        if (updateActive(baseline.active_tasks, items)) {
          progress.value = { ...baseline, active_tasks: items };
          return;
        }
      }
      // 任务新增、替换或结束后，按原范围交给服务端重算匹配数和页码。
      await refreshAudit(current.signal);
    } catch (error: any) {
      if (polling !== current) return;
      if ([401, 403].includes(error?.response?.status)) await accessDenied();
      else correctionProblem.value = correctionError(error);
    } finally {
      if (current === polling) polling = undefined;
    }
  }

  const correctionAllowed = corrections.allowed;
  const correction = shallowRef<CorrectionTarget & { key: string }>();
  const correcting = ref(false);
  const canCorrect = (row: AuditRow) => correctionAllowed.value && !!row.correction && ['page', 'news'].includes(row.kind)
    && row.path !== LEGACY_ABOUT_PATH && row.id > 0;
  const canBatchCorrect = computed(() => selection.value.length > 0 && selection.value.every(canCorrect));

  // 统计覆盖全部已发布文章，即使检查中的记录因筛选或翻页离开当前页也要继续更新。
  watch([tab, progress, busy, scanned, correctionAllowed, correctionProblem], (_, __, cleanup) => {
    if (tab.value !== 'audit' || !scanned.value || !correctionAllowed.value || busy.value) {
      stopPolling();
      return;
    }
    if (!progress.value?.active || correctionProblem.value) return;
    const timer = setTimeout(() => refreshProgress(true), 5500);
    cleanup(() => clearTimeout(timer));
  });
  watch(correctionAllowed, value => { if (!value) correction.value = undefined; });

  /** 打开纠错前读取完整版本，供提交时核对。 */
  async function openCorrection(row: AuditRow) {
    if (busy.value || !canCorrect(row)) return;
    panel.value = undefined;
    const revision = await correctionRevision(row);
    if (revision && canCorrect(row)) correction.value = {
      key: row.key,
      pageId: row.id,
      title: row.subject,
      revision,
    };
  }

  function onCorrectionSaved(article: SavedCorrection) {
    if (correction.value?.pageId !== article.page_id) return;
    invalidateArticle(correction.value.key);
    correction.value = { ...correction.value, revision: article.base_revision, title: article.title };
    selection.value = selection.value.filter(row => !canCorrect(row) || row.id !== article.page_id);
    void scan(page.value, true);
  }

  async function startCorrections(recheck = false) {
    if (!canBatchCorrect.value || correcting.value || busy.value) return;
    const targets = selection.value;
    if (targets.length > 20) return;
    correcting.value = true;
    try {
      // 跨页勾选期间可能已有其他窗口完成检查。确认前先排除运行中、已有当前报告和已被替代的任务。
      const status = await corrections.statuses(targets.map(row => row.id));
      if (!corrections.active() || selection.value !== targets || busy.value) return;
      const latest = new Map(status.items.map(task => [task.page_id, task]));
      const pending = targets.filter(row => {
        const current = latest.get(row.id);
        if ((current?.id || 0) !== row.correction?.id || inProgress(current)) return false;
        return recheck ? current?.status === 'partial' && row.correction?.state === 'partial' : !hasCorrectionReport(current);
      });
      const skipped = targets.length - pending.length;
      if (!pending.length) {
        ElMessage.info(recheck ? '所选受限报告已更新，本次未提交。' : '已跳过已有报告、正在检查或任务已更新的文章。可从报告或核查受限筛选中主动重查。');
        void refreshProgress();
        return;
      }
      const text = (recheck ? '本次重新检查 ' : '本次核查 ') + pending.length + ' 篇文章。' + (skipped ? '已跳过 ' + skipped + ' 篇已有报告、检查中或任务已更新的文章。' : '')
        + '最新保存稿的脱敏标题和正文会发送给联网模型，可能产生费用。任务在后台运行，结果不会自动写入文章。';
      if (!await notify.confirm(text, recheck ? '重查受限文章' : '批量政策纠错').then(() => true, () => false)) return;
      if (!corrections.active() || selection.value !== targets || busy.value) return;
      const data = await corrections.batch(pending.map(row => row.id), pending.map(row => row.correction!.id));
      const queued = new Set(data.items.map(task => task.page_id));
      selection.value = selection.value.filter(row => !targets.includes(row) || (pending.includes(row) && !queued.has(row.id)));
      const submitted = '已提交 ' + queued.size + ' 篇文章';
      if (pending.some(row => !queued.has(row.id))) notify.error(null, submitted + '，未加入队列的文章已保留勾选。请刷新进度。');
      else notify.success(submitted + '，任务在后台进行。');
      void refreshProgress();
    } catch (error) {
      if (corrections.active()) {
        notify.error(null, correctionError(error));
        void refreshProgress();
      }
    } finally { correcting.value = false; }
  }

  return { correctionAllowed, correction, correcting, canCorrect, canBatchCorrect, openCorrection,
    startCorrections, onCorrectionSaved, refreshProgress };
}
