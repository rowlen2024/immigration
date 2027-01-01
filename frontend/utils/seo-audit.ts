import type { useApi } from '../composables/useApi';
import type { SeoDraft } from './seo-input';
import type { WorkbenchFilters, WorkbenchSummary } from './seo-review';
import type { ArticleCorrection, CorrectionProgress } from './ai-corrections';

/** 跨来源时必须一起使用类型和编号。 */
export interface AuditKey {
  /** 后台记录类型。 */
  kind: 'page' | 'news' | 'category' | 'project' | 'home';
  /** 来源主键，首页为零。 */
  id: number;
}

/** 搜索表现只使用授权路径及其展示信息。 */
export interface AuditPath extends AuditKey {
  /** 用于浏览器内的选择和关联。 */
  key: string;
  /** 官网路径。 */
  path: string;
  /** 原始标题或名称。 */
  subject: string;
  /** 官网是否收录。 */
  indexable: boolean;
}

/** 后端已完成查重的跨页对照。 */
interface RelatedPage extends AuditKey {
  /** 对照的官网路径。 */
  path: string;
  /** 官网展示标题。 */
  title: string;
  /** 官网展示描述。 */
  description: string;
}

/** 当前结果页的一条检查记录，不缓存原始正文。 */
export interface AuditRow extends AuditPath, RelatedPage {
  correction?: ArticleCorrection;
  /** 最终标题使用的字段。 */
  titleSource: string;
  /** 最终描述使用的字段。 */
  descriptionSource: string;
  /** 该记录的检查问题。 */
  issues: string[];
  /** 同一授权范围内的关联记录。 */
  related: RelatedPage[];
  /** 本次检查的输入版本。 */
  revision: string;
}

/** 后台统一解包的请求函数。 */
type Api = ReturnType<typeof useApi>;
/** 路径目录的原始记录。 */
type PathItem = Omit<AuditPath, 'key'>;
/** 列表中的来源字段由后台使用下划线命名。 */
interface CheckItem extends Omit<AuditRow, 'key' | 'titleSource' | 'descriptionSource'> {
  /** 展示标题来源。 */
  title_source: string;
  /** 展示描述来源。 */
  description_source: string;
}
/** 服务器计算的全站统计和当前页。 */
interface CheckPage {
  correction_progress?: CorrectionProgress;
  /** 未筛选的授权统计。 */
  summary: WorkbenchSummary;
  /** 服务器修正后的页码。 */
  page: number;
  /** 满足筛选的条数。 */
  total: number;
  /** 仅当前页的检查结果。 */
  items: CheckItem[];
}

/** 生成和编辑使用完整底稿版本。 */
interface DraftItem extends AuditKey, Omit<SeoDraft, 'kind' | 'pageType'> {
  /** 与后台编辑器一致的底稿版本。 */
  base_revision: string;
}

/** 浏览器内按来源区分同号记录。 */
function keyOf(item: AuditKey) {
  return item.kind + ':' + item.id;
}

/** 普通翻页和搜索表现回跳共用同一套筛选和服务端分页。 */
export async function scanSeoAudit(api: Api, signal: AbortSignal, page: number, filters: WorkbenchFilters,
  refresh = false, scope: AuditKey[] = [], includeCorrections = false) {
  const data = await api<CheckPage>('/admin/seo-workbench/check', {
    method: scope.length ? 'POST' : 'GET',
    query: {
      page,
      per_page: 20,
      q: filters.keyword || undefined,
      kind: filters.kind || undefined,
      issues: filters.issues.join(',') || undefined,
      indexable: filters.indexable || undefined,
      focus_id: filters.focusId,
      correction: includeCorrections ? filters.correction || 'all' : undefined,
      handling: includeCorrections ? filters.handling : undefined,
      refresh: refresh || undefined,
    },
    // 导入文件的内容、查询词和统计信息都不进入请求。
    body: scope.length ? { keys: scope.map(({ kind, id }) => ({
      kind,
      id,
    })) } : undefined,
    signal,
    retry: 0,
    cache: 'no-store',
  });
  return {
    progress: data.correction_progress,
    summary: data.summary,
    page: data.page,
    total: data.total,
    rows: data.items.map(({ title_source, description_source, ...item }): AuditRow => ({
      ...item,
      key: keyOf(item),
      titleSource: title_source,
      descriptionSource: description_source,
    })),
  };
}

/** 用户查看搜索表现时一次性读取授权路径，不请求后台内容列表。 */
export async function loadAuditPaths(api: Api, signal: AbortSignal) {
  const data = await api<{
    /** 本站规范地址。 */
    canonical_base: string;
    /** 全站授权路径。 */
    items: PathItem[];
  }>('/admin/seo-workbench/paths', {
    signal,
    retry: 0,
    cache: 'no-store',
  });
  return {
    siteUrl: data.canonical_base,
    rows: data.items.map(item => ({
      ...item,
      key: keyOf(item),
    })),
  };
}

/** 仅发送定位和版本信息，交接过程中不传递编辑内容。 */
function reference(row: AuditRow, baseRevision?: string) {
  return {
    kind: row.kind,
    id: row.id,
    revision: row.revision,
    base_revision: baseRevision,
  };
}

/** 合并读取预览材料，缺少的版本由调用方在原勾选位置标为失效。 */
export async function loadAuditSources(api: Api, rows: AuditRow[], signal: AbortSignal, baseRevision?: string) {
  const data = await api<DraftItem[]>('/admin/seo-workbench/drafts', {
    method: 'POST',
    body: {
      items: rows.map(row => reference(row, baseRevision)),
    },
    signal,
    retry: 0,
    cache: 'no-store',
  });
  return new Map(data.map(({ kind, id, base_revision, ...draft }) => [keyOf({ kind, id }), {
    ...draft,
    kind: kind === 'category' ? 'category' as const : 'page' as const,
    pageType: kind === 'category' ? undefined : kind === 'news' ? 'news' : 'default',
    baseRevision: base_revision,
  }]));
}

/** 单条操作必须能重新读到同一版本。 */
export async function loadAuditSource(api: Api, row: AuditRow, signal: AbortSignal, baseRevision?: string) {
  const draft = (await loadAuditSources(api, [row], signal, baseRevision)).get(row.key);
  if (!draft) throw new Error('记录已变更或不可用');
  return draft;
}

/** 目标编辑器直接领取指定记录，不使用工作台页码。 */
export function loadEditorRecord<T>(api: Api, row: AuditRow, signal: AbortSignal, baseRevision?: string) {
  return api<T>('/admin/seo-workbench/editor', {
    method: 'POST',
    body: reference(row, baseRevision),
    signal,
    retry: 0,
    cache: 'no-store',
  });
}
