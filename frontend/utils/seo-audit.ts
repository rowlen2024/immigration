import type { useApi } from '../composables/useApi';
import { categoryMetadata, formatSeoDescription, formatSeoTitle, homeMetadata, pageMetadata, projectMetadata, type SeoDisplayConfig } from './seo-display';
import type { SeoDraft } from './seo-input';
import type { ArticleReview, WorkbenchFilters, WorkbenchSummary } from './seo-review';
import { ABOUT_PATH, LEGACY_ABOUT_PATH, canonicalOrigin, categoryIndexStatus, type CategoryDetail } from './seo-indexing';

export interface AuditRow {
  key: string;
  kind: 'page' | 'news' | 'category' | 'project' | 'home';
  id: number;
  path: string;
  subject: string;
  title: string;
  description: string;
  titleSource: string;
  descriptionSource: string;
  indexable: boolean | null;
  issues: string[];
  similar: string[];
  page: number;
  revision: string;
  baseRevision?: string;
}

type Api = ReturnType<typeof useApi>;
type Kind = AuditRow['kind'];
type Resource = Exclude<Kind, 'home' | 'news'>;
/** 站内检查来源，普通页面与新闻共用后台分页。 */
export interface AuditPage {
  /** 具有独立分页的内容来源，首页单独展示。 */
  resource: Resource | 'home';
  /** 后台列表页码，从 1 开始。 */
  page: number;
}
type Site = SeoDisplayConfig & { canonical_base?: string };
type PublicCounts = Map<number, { slug: string; project_count: number }> | null;

const pageSize = 20;
const lists = {
  page: { url: '/admin/pages', status: 'published', permission: 'pages:read' },
  category: { url: '/admin/project-categories', status: 'published', permission: 'projects:read' },
  project: { url: '/admin/projects', status: '1', permission: 'projects:read' },
};
const fields = {
  page: ['title', 'content', 'page_type', 'meta_title', 'meta_description', 'base_revision'],
  category: ['name', 'intro', 'seo_title', 'seo_description'],
  project: ['name', 'tagline', 'investment_amount', 'processing_period', 'target_crowd', 'overview_text'],
  home: ['site_name', 'organization_name', 'seo_title', 'seo_description', 'canonical_base'],
} as const;
type Source = {
  id: number | string;
  status: string | number;
  slug: string;
  updated_at: string;
  deleted_at?: string | null;
} & Partial<Record<(typeof fields)[Resource][number], string>>;
interface Batch {
  items: Source[];
  total: number;
  page?: number;
  perPage?: number;
}

const changed = '列表或原文已变更，请重新检查。';

// 仅用于发现两次读取之间的变化。包括同秒更新和原文变更，不把原文写入结果或跳转参数。
export function auditRevision(kind: Kind, raw: object): string {
  const source = raw as Record<string, unknown>;
  const names = kind === 'home' ? fields.home : ['id', 'slug', 'status', 'updated_at', ...fields[kind === 'news' ? 'page' : kind]];
  let hash = 2166136261;
  for (const name of names) {
    const text = String(source[name] ?? '');
    hash = Math.imul(hash ^ text.length, 16777619);
    for (let i = 0; i < text.length; i++) hash = Math.imul(hash ^ text.charCodeAt(i), 16777619);
  }
  return kind + '-' + (hash >>> 0).toString(36);
}

// 后台类目数量包含未发布项目。官网汇总只列出仍有关联公开项目的类目。
async function publicCounts(api: Api, signal: AbortSignal): Promise<PublicCounts> {
  signal.throwIfAborted();
  try {
    const items = await api<{ id: number; slug: string; project_count: number }[]>('/project-categories', {
      signal, retry: 0, cache: 'no-store',
    });
    signal.throwIfAborted();
    if (!Array.isArray(items)) return null;
    const counts: NonNullable<PublicCounts> = new Map();
    for (const item of items) {
      if (!Number.isSafeInteger(item?.id) || item.id < 1 || counts.has(item.id) || !item.slug
        || !Number.isSafeInteger(item.project_count) || item.project_count < 1) return null;
      counts.set(item.id, { slug: item.slug, project_count: item.project_count });
    }
    return counts;
  } catch (error) {
    signal.throwIfAborted();
    const status = (error as { status?: number })?.status;
    if (status === 401 || status === 403) throw error;
    return null;
  }
}

/** 只有汇总和公开详情都能证明当前类目有公开项目时，才允许批量建议与交接。 */
async function categoryIndexable(api: Api, source: Source, counts: PublicCounts, signal: AbortSignal) {
  if (!counts) return null;
  const entry = counts.get(Number(source.id));
  if (!entry) return false;
  if (entry.slug !== source.slug) return null;
  try {
    const detail = await api<CategoryDetail>('/project-categories/' + encodeURIComponent(entry.slug), {
      signal, retry: 0, cache: 'no-store',
    });
    signal.throwIfAborted();
    return categoryIndexStatus(Number(source.id), entry.slug, detail);
  } catch (error) {
    signal.throwIfAborted();
    const status = (error as { status?: number })?.status;
    if (status === 401 || status === 403) throw error;
    return null;
  }
}

async function readPage(api: Api, resource: Resource, page: number, signal: AbortSignal) {
  signal.throwIfAborted();
  if (!Number.isSafeInteger(page) || page < 1) throw new Error(changed);
  const { url, status } = lists[resource];
  const list = await api<Batch>(url, {
    query: { status, page, per_page: pageSize }, signal, retry: 0, cache: 'no-store',
  });
  signal.throwIfAborted();
  if (!Array.isArray(list?.items) || !Number.isSafeInteger(list.total) || list.total < 0
    || (list.page !== undefined && list.page !== page) || (list.perPage !== undefined && list.perPage !== pageSize)
    || list.items.length !== Math.min(pageSize, list.total - (page - 1) * pageSize)) throw new Error(changed);

  checkSources(resource, list.items);
  return list;
}

/** 分页与待复查定位共用后台原稿字段及版本校验。 */
function checkSources(resource: Resource, items: Source[]) {
  const { status } = lists[resource];
  const ids = new Set<number>();
  for (const item of items) {
    const id = Number(item?.id);
    if (!Number.isSafeInteger(id) || id <= 0 || String(id) !== String(item.id) || ids.has(id) || item.deleted_at
      || item.status !== (resource === 'project' ? 1 : status)
      || (resource === 'page' && !item.base_revision)
      || typeof item.slug !== 'string' || !item.slug || typeof item.updated_at !== 'string' || !item.updated_at
      || fields[resource].some(name => typeof item[name] !== 'string')) throw new Error(changed);
    ids.add(id);
  }
}

function resourcePath(resource: Resource, slug: string) {
  const prefix = resource === 'page' ? '/pages/' : resource === 'category' ? '/projects/category/' : '/projects/';
  const segments = slug.split('/');
  if ((resource !== 'page' && segments.length > 1) || segments.some(s => !s || s === '.' || s === '..' || /[\\?#]/.test(s))) {
    throw new Error('内容路径无效，请检查 URL 标识。');
  }
  return prefix + segments.map(encodeURIComponent).join('/');
}

function draftOf(resource: 'page' | 'category', source: Source): SeoDraft {
  if (resource === 'page') {
    return {
      kind: 'page', pageType: source.page_type, subject: source.title || '',
      title: source.meta_title || '', description: source.meta_description || '', content: source.content || '',
    };
  }
  return {
    kind: 'category', subject: source.name || '',
    title: source.seo_title || '', description: source.seo_description || '', content: source.intro || '',
  };
}

/** 只生成展示文案，编辑和复验仍使用原始字段。 */
function metadata(resource: Resource, source: Source) {
  if (resource === 'project') return projectMetadata(source, source.slug);
  return resource === 'category' ? categoryMetadata(source) : pageMetadata(source);
}

function renderRow(site: Site, row: Omit<AuditRow, 'key' | 'issues' | 'similar'>): AuditRow {
  const key = row.kind + ':' + row.id;
  if (row.path === LEGACY_ABOUT_PATH) {
    const redirect = '重定向至 ' + ABOUT_PATH;
    return {
      ...row,
      key,
      title: '',
      description: '',
      titleSource: redirect,
      descriptionSource: redirect,
      indexable: false,
      issues: ['不收录'],
      similar: [],
    };
  }
  const issues: string[] = [];
  const title = formatSeoTitle(row.title, site);
  const description = formatSeoDescription(row.description, site);
  let { titleSource, descriptionSource } = row;
  if (!title) titleSource = '未设置';
  else if (!row.title.trim()) titleSource = '站点名';
  if (!description) descriptionSource = '未设置';
  else if (!row.description.trim()) descriptionSource = '全站默认描述';

  if (row.indexable === false) issues.push('不收录');
  else if (row.indexable === null) issues.push('待核实');
  else {
    if (!title) issues.push('标题缺失');
    if (!description) issues.push('描述缺失');
    if (titleSource === '站点名' || descriptionSource === '全站默认描述') issues.push('全站回退');
    if (['页面标题', '类目名称'].includes(titleSource) || ['正文摘要', '类目简介'].includes(descriptionSource)) issues.push('内容回退');
  }
  return { ...row, key, title, description, titleSource, descriptionSource, issues, similar: [] };
}

// 匹配时忽略排版、标题两端的品牌。保留数字、小数点和地名，不进行同义改写。
function normalize(text: string) {
  return text.normalize('NFKC').toLowerCase().replace(/(?<=\d)\.(?=\d)/g, '\u0001')
    .replace(/[\s\p{Cf}\p{P}\p{S}]/gu, '');
}

async function findConflicts(rows: AuditRow[], site: Site, signal: AbortSignal) {
  const brands = [site.site_name, site.organization_name, site.site_name?.replace(/官网$/, '')]
    .map(s => normalize(s || '')).filter(Boolean).sort((a, b) => b.length - a.length);
  const labels = new Map<string, AuditRow[]>();
  const descriptions = new Map<string, AuditRow[]>();
  const grams = new Map<string, { row: AuditRow; size: number; title: string }[]>();
  const links = new Map<AuditRow, Set<string>>();
  function flag(row: AuditRow, other: AuditRow, issue: string) {
    if (!row.issues.includes(issue)) row.issues.push(issue);
    if (!links.has(row)) links.set(row, new Set());
    links.get(row)!.add(other.key);
  }
  function duplicates(map: Map<string, AuditRow[]>, key: string, row: AuditRow, issue: string) {
    if (!key) return;
    const previous = map.get(key) || [];
    for (const other of previous) {
      flag(row, other, issue);
      flag(other, row, issue);
    }
    previous.push(row);
    map.set(key, previous);
  }

  for (const [i, row] of rows.entries()) {
    if (i && i % 100 === 0) await new Promise(resolve => setTimeout(resolve, 0));
    signal.throwIfAborted();
    if (!row.indexable) continue;
    const title = normalize(row.title);
    const brand = brands.find(name => title.startsWith(name) || title.endsWith(name));
    const label = !brand ? title : title.startsWith(brand) ? title.slice(brand.length) : title.slice(0, -brand.length);
    duplicates(labels, label, row, '标题重复');
    if (row.descriptionSource !== '全站默认描述') {
      duplicates(descriptions, normalize(row.description), row, '描述重复');
    }

    // 至少八个字才比较相邻双字集合，Dice 相似度达到 0.8 时提示人工对照。
    const chars = Array.from(label);
    if (chars.length < 8) continue;
    const pairs = new Set(chars.slice(1).map((char, index) => chars[index] + char));
    const current = { row, title: label, size: pairs.size };
    const matches = new Map<typeof current, number>();
    for (const pair of pairs) {
      const group = grams.get(pair) || [];
      for (const other of group) {
        if (other.title !== label) matches.set(other, (matches.get(other) || 0) + 1);
      }
      group.push(current);
      grams.set(pair, group);
    }
    for (const [other, count] of matches) {
      if (2 * count / (other.size + pairs.size) < 0.8) continue;
      flag(row, other.row, '标题相似');
      flag(other.row, row, '标题相似');
    }
  }
  for (const [row, keys] of links) row.similar = [...keys];
}

/** 站内检查和复查清单使用相同的官网标题、描述和规范域名。 */
async function readSite(api: Api, signal: AbortSignal) {
  const site = await api<Site>('/site-config', {
    signal,
    retry: 0,
    cache: 'no-store',
  });
  signal.throwIfAborted();
  if (typeof site?.site_name !== 'string' || fields.home.some(name => site[name] !== undefined && typeof site[name] !== 'string')) {
    throw new Error('站点设置读取失败，请重新检查。');
  }
  return {
    ...site,
    site_name: site.site_name,
  };
}

/** 将后台来源转换为轻量检查行，页码始终使用编辑器的原列表页码。 */
function sourceRow(site: Site, resource: Resource, source: Source, page: number, indexable: boolean | null) {
  const kind = resource === 'page' && source.page_type === 'news' ? 'news' : resource;
  return renderRow(site, {
    kind,
    id: Number(source.id),
    path: resourcePath(resource, source.slug),
    page,
    indexable,
    ...metadata(resource, source),
    revision: auditRevision(kind, source),
    baseRevision: source.base_revision,
  });
}

/** 仅回传对照所需字段，不给批次与编辑器交接额外的文章。 */
export type RelatedPage = Pick<AuditRow, 'path' | 'title' | 'description'>;

interface WorkbenchPage {
  page: number;
  total: number;
  summary: WorkbenchSummary;
  items: {
    source: Source & { position: number };
    issues: string[];
    related: RelatedPage[];
    review?: ArticleReview;
  }[];
}

/** 后端先查重、筛选再分页。编辑交接仍需原始发布顺序中的页码。 */
export async function scanArticles(api: Api, signal: AbortSignal, page: number, filters: WorkbenchFilters, refresh = false) {
  const [site, data] = await Promise.all([
    readSite(api, signal),
    api<WorkbenchPage>('/admin/seo-workbench/articles', {
      query: {
        page,
        per_page: pageSize,
        q: filters.keyword || undefined,
        kind: filters.kind || undefined,
        state: filters.state || undefined,
        reasons: filters.reasons.join(',') || undefined,
        issues: filters.issues.join(',') || undefined,
        indexable: filters.indexable || undefined,
        focus_id: filters.focusId,
        refresh: refresh || undefined,
      },
      signal,
      retry: 0,
      cache: 'no-store',
    }),
  ]);
  signal.throwIfAborted();
  const { items, summary, total } = data;
  if (!Array.isArray(items) || !Number.isSafeInteger(total) || total < 0 || !Number.isSafeInteger(data.page)
    || data.page < 1 || items.length !== Math.min(pageSize, total - (data.page - 1) * pageSize)
    || !Number.isSafeInteger(summary.all) || summary.all < total) throw new Error(changed);
  checkSources('page', items.map(item => item.source));
  const related = new Map<number, RelatedPage[]>();
  const reviews: ArticleReview[] = [];
  const rows = items.map(({ source, issues, related: others, review }) => {
    if (!Number.isSafeInteger(source.position) || source.position < 1) throw new Error(changed);
    const row = sourceRow(site, 'page', source, Math.ceil(source.position / pageSize), true);
    if (review) {
      if (review.page_id !== row.id) throw new Error(changed);
      reviews.push(review);
    }
    if (others?.length) related.set(row.id, others);
    row.issues = issues || [];
    return row;
  });
  return { rows, summary, total, page: data.page, reviews, related };
}

/** 指定来源时可只取某页或跨页汇总，省略来源时才跨所有可读来源对照。 */
export async function scanSeoAudit(
  api: Api, can: (code: string) => boolean, signal: AbortSignal, progress: (n: number) => void,
  range?: { resource: AuditPage['resource']; page?: number },
) {
  signal.throwIfAborted();
  const resources = (['page', 'category', 'project'] as const)
    .filter(resource => (!range || range.resource === resource) && can(lists[resource].permission));
  const home = (!range || range.resource === 'home') && can('settings:read');
  const rows: AuditRow[] = [];
  let count = home ? 1 : 0;
  if (!home && !resources.length) return { rows, siteUrl: '' };
  const checkAccess = () => {
    signal.throwIfAborted();
    if ((home && !can('settings:read')) || resources.some(resource => !can(lists[resource].permission))) {
      throw new Error('读取权限已变化，请重新检查。');
    }
  };
  const site = await readSite(api, signal);
  checkAccess();
  if (home) {
    rows.push(renderRow(site, {
      kind: 'home', id: 0, path: '/', subject: site.site_name.trim() || '首页', page: 1,
      ...homeMetadata(site),
      indexable: true, revision: auditRevision('home', site),
    }));
    progress(rows.length);
  }
  for (const resource of resources) {
    checkAccess();
    const counts = resource === 'category' ? await publicCounts(api, signal) : null;
    let total: number | undefined;
    const seen = new Set<number>();
    for (let page = range?.page ?? 1; ; page++) {
      checkAccess();
      const list = await readPage(api, resource, page, signal);
      checkAccess();
      if (total !== undefined && list.total !== total) throw new Error(changed);
      total = list.total;
      for (const source of list.items) {
        const id = Number(source.id);
        if (seen.has(id)) throw new Error(changed);
        seen.add(id);
        const indexable = resource === 'category' ? await categoryIndexable(api, source, counts, signal) : true;
        rows.push(sourceRow(site, resource, source, page, indexable));
      }
      progress(rows.length);
      if (range?.page || seen.size >= total) break;
    }
    count += total;
  }
  await findConflicts(rows, site, signal);
  checkAccess();
  return {
    rows,
    total: count,
    siteUrl: canonicalOrigin(site.canonical_base),
  };
}

// 仅在预览或逐条生成时重取原始编辑字段，不用官网回退后的文字填充 SEO 原稿。
export async function loadAuditSource(api: Api, row: AuditRow, signal: AbortSignal): Promise<SeoDraft> {
  signal.throwIfAborted();
  if (!row.indexable || row.kind === 'project' || row.kind === 'home' || row.path === LEGACY_ABOUT_PATH) {
    throw new Error('此内容不适用批量建议。');
  }
  const resource = row.kind === 'category' ? 'category' : 'page';
  const list = await readPage(api, resource, row.page, signal);
  const source = list.items.find(item => Number(item.id) === row.id);
  if (!source || (source.page_type === 'news') !== (row.kind === 'news')
    || resourcePath(resource, source.slug) !== row.path || auditRevision(row.kind, source) !== row.revision) throw new Error(changed);
  if (resource === 'category') {
    const current = await categoryIndexable(api, source, await publicCounts(api, signal), signal);
    if (current === null) throw new Error('无法核实类目是否还有已发布项目。');
    if (!current) throw new Error(changed);
  }
  signal.throwIfAborted();
  return draftOf(resource, source);
}
