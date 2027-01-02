/** 纠错任务的核查状态，同时用于列表筛选和报告展示。 */
export const correctionStates = {
  /** 已入队，等待执行。 */
  queued: '排队中',
  /** 正在核查底稿。 */
  running: '核查中',
  /** 已生成报告且没有核查限制。 */
  completed: '核查完成',
  /** 已生成报告，部分内容未能核实或安全修改。 */
  partial: '核查受限',
  /** 核查失败，未生成报告。 */
  failed: '未完成',
  /** 任务已由用户取消。 */
  cancelled: '已取消',
  /** 底稿或模型设置已变更。 */
  expired: '已过期',
} as const;
export type CorrectionStatus = keyof typeof correctionStates;

/** 筛选按文章汇总，详情仍保留每一次任务的执行状态。 */
export const correctionFilters = {
  unchecked: '未检查', active: '检查中', recheck: '核查未完成', partial: '核查受限', completed: '核查完成',
} as const;
export type CorrectionFilter = keyof typeof correctionFilters;
export interface ActiveCorrection {
  id: number;
  page_id: number;
  status: 'queued' | 'running';
}
export const handlingFilters = {
  pending: '待处理', handled: '已处理', unchanged: '无需修改', unavailable: '暂无修改建议', unknown: '保存情况未知',
} as const;
export type CorrectionHandling = keyof typeof handlingFilters;

interface CorrectionDecisions {
  handling?: CorrectionHandling;
  saved_count?: number;
  ignored_count?: number;
  legacy_count?: number;
}
export interface CorrectionProgress {
  partial?: number;
  completed?: number;
  handling?: Partial<Record<CorrectionHandling, number>>;
  today: number;
  active: number;
  recheck: number;
  /** 旧服务端未提供时仍按原方式完整刷新。 */
  active_tasks?: ActiveCorrection[];
}
export interface ArticleCorrection extends CorrectionDecisions {
  stage?: string;
  id: number;
  status: CorrectionStatus | '';
  count: number;
  stale: boolean;
  state: CorrectionFilter;
}

export function correctionAction(item: ArticleCorrection) {
  if (item.state === 'active') return '查看进度';
  if (item.state === 'recheck') return '重新检查';
  if (item.state === 'unchecked') return 'AI 政策纠错';
  return '查看报告';
}

export interface CorrectionTask extends CorrectionDecisions {
  /** 旧报告未绑定技能版本。 */
  correction_skill_version?: number;
  id: number;
  page_id: number;
  title: string;
  base_revision: string;
  status: CorrectionStatus;
  stage: string;
  attempts: number;
  /** 任务预占的请求预算次数，包含因日额度不足而未发出的请求。 */
  calls: number;
  tokens: number;
  count: number;
  created_at: string;
  updated_at: string;
  error: string;
  stale: boolean;
}
export interface CorrectionSource {
  title: string;
  url: string;
  excerpt: string;
  page?: number;
}
export interface CorrectionFinding {
  id: number;
  line: number;
  quote: string;
  fix: string;
  problem: string;
  basis: string;
  boundary?: string;
  priority: '' | '优先改' | '时效更新' | '补限定';
  sources: CorrectionSource[];
  decision: 'pending' | 'accepted' | 'ignored';
}
export interface CorrectionReport extends CorrectionTask {
  latest_id: number;
  page_status: 'draft' | 'published';
  lines: string[];
  after: string[];
  findings: CorrectionFinding[];
  limits: string[];
}
export interface CorrectionList {
  latest_id?: number;
  items: CorrectionTask[];
  today: number;
  active: number;
  total: number;
}
export interface CorrectionTarget {
  pageId: number;
  title: string;
  revision?: string;
}
export interface CorrectionSelection {
  pageId: number;
  taskId: number;
  revision: string;
  ids: number[];
}
export interface SavedCorrection {
  title: string;
  content: string;
  page_id: number;
  base_revision: string;
  updated_at: string;
}

// 历史报告按当时的版本标注，接入前的报告不能视作首版。
export function correctionVersion(task: CorrectionTask) {
  return task.correction_skill_version ? '政策纠错 v' + task.correction_skill_version : '接入前固定规则';
}

export const inProgress = (t?: CorrectionTask) => t?.status === 'queued' || t?.status === 'running';
export const isOutdated = (t: CorrectionTask, revision?: string) =>
  t.stale || t.status === 'expired' || (!!revision && t.base_revision !== revision);

/** 仅完成和受限的任务生成了纠错报告，旧版报告仍可查看。 */
export function hasCorrectionReport(task?: CorrectionTask) {
  return task?.status === 'completed' || task?.status === 'partial';
}

/** 报告记录当次核查，底稿版本只用于限制操作。兼容未提供保存凭据的旧服务。 */
export function correctionSummary(task: CorrectionTask | ArticleCorrection) {
  const state = task.status || 'unchecked';
  const label = state === 'unchecked' ? correctionFilters.unchecked
    : state === 'expired' ? '任务已过期' : correctionStates[state];
  let suggestions = '';
  if (state === 'completed' || state === 'partial') {
    const handling = task.handling || (!task.count ? (state === 'partial' ? 'unavailable' : 'unchanged') : undefined);
    if (handling === 'handled' || (handling === 'pending' && task.saved_count)) {
      suggestions = handlingFilters[handling] + ' · 已采纳 ' + (task.saved_count || 0) + '/' + task.count;
    } else if (handling && !task.count) {
      suggestions = handlingFilters[handling];
    } else {
      suggestions = (handling ? handlingFilters[handling] + ' · ' : '') + task.count + ' 处修改建议';
    }
  }
  return { state, label, suggestions };
}

export function officialLink(source: CorrectionSource) {
  try {
    const url = new URL(source.url);
    if (url.protocol !== 'https:' || url.username || url.password || url.port || /[\s\\]/.test(source.url)) return;
    if (source.page && Number.isSafeInteger(source.page) && source.page > 0) url.hash = 'page=' + source.page;
    return url.href;
  } catch {
    return;
  }
}

export interface TextChange {
  before: string;
  after: string;
  finding?: CorrectionFinding;
}
export interface ComparisonLine {
  line: number;
  parts: TextChange[];
  changed: boolean;
}

/** 使用原文中的唯一文本位置。高亮前先与服务器返回的完整优化稿比对，定位失效不生成替换稿。 */
export function compareCorrections(task: CorrectionReport, skipIgnored = true, selected?: number[]): ComparisonLine[] | undefined {
  if (!task.lines?.length || task.lines.length !== task.after?.length || task.count !== task.findings.length) return;
  const grouped = task.lines.map(() => [] as { start: number; finding: CorrectionFinding }[]);
  const seen = new Set<number>();
  for (const finding of task.findings) {
    const { id, line, quote } = finding;
    const original = task.lines[line];
    if (!Number.isInteger(line) || original === undefined || !quote || !Number.isSafeInteger(id) || id < 1 || seen.has(id)
      || !finding.fix?.trim() || finding.fix === quote || !finding.sources?.length) return;
    seen.add(id);
    const start = original.indexOf(quote);
    if (start < 0 || start !== original.lastIndexOf(quote)) return;
    grouped[line].push({ start, finding });
  }
  const rows: ComparisonLine[] = [];
  for (const [line, text] of task.lines.entries()) {
    const parts: TextChange[] = [];
    let cursor = 0;
    const plain = (s: string) => { if (s) parts.push({ before: s, after: s }); };
    for (const { start, finding } of grouped[line].sort((a, b) => a.start - b.start)) {
      if (start < cursor) return;
      plain(text.slice(cursor, start));
      parts.push({ before: finding.quote, after: finding.fix, finding });
      cursor = start + finding.quote.length;
    }
    plain(text.slice(cursor));
    if (parts.map(item => item.after).join('') !== task.after[line]) return;
    // 先校验整份报告，再按本次选择还原未采用的片段。同一段可能只有部分改句被选中。
    if (skipIgnored || selected) {
      for (const item of parts) {
        if (!item.finding) continue;
        const ignored = skipIgnored && item.finding.decision === 'ignored';
        if (!ignored && (!selected || selected.includes(item.finding.id))) continue;
        item.after = item.before;
        delete item.finding;
      }
    }
    rows.push({ line, parts, changed: parts.some(item => !!item.finding) });
  }
  return rows;
}

/** 以完整报告为准，列表筛选不改变保存范围。 */
export function selectCorrections(task: CorrectionReport, scope: 'selected' | 'all'): CorrectionSelection {
  const ids = task.findings.filter(item => scope === 'all' ? item.decision !== 'ignored' : item.decision === 'accepted')
    .map(item => item.id);
  return { pageId: task.page_id, taskId: task.id, revision: task.base_revision, ids };
}

export const correctionLocation = (line: number) => line === 0 ? '标题' : '第 ' + line + ' 段';

export function correctionError(err: unknown) {
  const e = err as { response?: { status: number }; data?: { message?: string } };
  const messages: Record<number, string> = {
    400: '请求无效，请重新选择文章或修改项。', 401: '登录已失效，请重新登录。',
    403: '纠错权限已变化，请检查账号及关联项目权限。',
    404: '未找到文章或纠错记录，请刷新后重试。',
    409: '文章版本或任务状态已变化。请重新打开最新文章后再操作。',
    422: '当前内容无法安全核查，原稿已保留。', 429: '调用频率或额度已达上限，请稍后重试。',
    503: '纠错服务暂不可用，请检查 AI 渠道配置。',
  };
  const status = e?.response?.status || 0;
  if ([400, 409, 422, 429, 503].includes(status) && typeof e.data?.message === 'string' && e.data.message) return e.data.message;
  return messages[status] || '连接未完成。请刷新纠错进度确认最新状态，避免重复发送。';
}
