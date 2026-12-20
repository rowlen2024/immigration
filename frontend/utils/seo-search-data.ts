import type { AuditRow } from './seo-audit';

export const searchPlatforms = { baidu: '百度', google: 'Google', bing: '必应' };
export const searchCsvTemplate = '\uFEFF平台,日期,页面,曝光,点击,查询词\r\n';
export const searchCsvMaxBytes = 4 * 1024 * 1024;
type Platform = keyof typeof searchPlatforms;
type Page = Pick<AuditRow, 'key' | 'kind' | 'subject' | 'path' | 'indexable'>;
interface Counts { clicks: number; impressions: number }
interface SearchRow extends Counts {
  platform: Platform;
  date: string;
  path: string;
  query: string;
}
export interface SearchData {
  origin: string;
  rows: SearchRow[];
  byQuery: boolean;
  platforms: Platform[];
  start: string;
  end: string;
  days: number;
}
export interface SearchFilters {
  platform: Platform | '';
  start: string;
  end: string;
  page: string;
  query: string;
  minImpressions: string;
  maxCtr: string;
}
export const emptySearchFilters = (): SearchFilters => ({
  platform: '', start: '', end: '', page: '', query: '', minImpressions: '', maxCtr: '',
});

const columns = {
  platform: ['平台', '搜索平台', '搜索引擎', 'platform', 'engine', 'searchengine'],
  date: ['日期', '统计日期', 'date'],
  path: ['页面', '页面路径', '页面地址', '页面网址', '页面url', '网址', '网页', '路径', 'page', 'path', 'url', 'pageurl'],
  impressions: ['曝光', '曝光量', '曝光次数', '展示', '展示量', '展示次数', '展现', '展现量', '展现次数', 'impressions'],
  clicks: ['点击', '点击量', '点击次数', 'clicks'],
  query: ['查询词', '查询', '搜索词', '关键词', 'query', 'keyword', 'searchquery'],
};
const header = new Map(Object.entries(columns).flatMap(([k, names]) => names.map(name => [name, k] as const)));
const platforms = new Map<string, Platform>([
  ['百度', 'baidu'], ['baidu', 'baidu'], ['谷歌', 'google'], ['google', 'google'], ['必应', 'bing'], ['bing', 'bing'],
]);
const normalize = (s: string) => s.normalize('NFKC').toLowerCase().trim().replace(/\s+/gu, ' ');
const today = () => new Date(Date.now() + 8 * 3600_000).toISOString().slice(0, 10);
function validDate(value: string, until: string) {
  if (!/^\d{4}-\d{2}-\d{2}$/.test(value) || value.startsWith('0000') || value > until) return false;
  const date = new Date(value + 'T00:00:00Z');
  return Number.isFinite(date.getTime()) && date.toISOString().slice(0, 10) === value;
}
const whole = (s: string) => /^\d+$/.test(s) && Number.isSafeInteger(Number(s));

export function searchOrigin(siteUrl: string) {
  const site = siteUrl.trim();
  if (!/^https?:\/\/[^/?#@\\\s%]+\/?$/i.test(site)) return '';
  try { return new URL(site).origin; } catch { return ''; }
}

// 与官网一致保留路径大小写、去掉末尾斜线。URL 构造器会自行折叠点段，须先排除。
function pagePath(raw: string, origin: string) {
  const path = raw.replace(/^https?:\/\/[^/?#]+/i, '');
  if ((!/^https?:\/\/[^/?#@\\%\s]+(?:\/|$)/i.test(raw) && !/^\/(?!\/)/.test(raw)) ||
      /[?#\\\s]/u.test(raw) || /\/\/|%(?:2f|5c|25)/i.test(path)) return '';
  try {
    const decoded = decodeURIComponent(path || '/');
    if (/[\p{Cc}\p{Cf}?#\\]/u.test(decoded) || decoded.split('/').some(v => v === '.' || v === '..')) return '';
    const u = new URL(raw, origin);
    if (u.origin !== origin || u.username || u.password) return '';
    return decodeURIComponent(u.pathname).replace(/\/+$/, '') || '/';
  } catch { return ''; }
}

// 一行一条记录。支持引号内的逗号、双写引号，不接收跨行字段。
function fields(line: string, n: number) {
  const cells: string[] = [];
  let start = 0;
  do {
    if (cells.length === 6) throw Error('第 ' + n + ' 行超过 6 列。');
    let i = start;
    let cell = '';
    if (line[i] === '"') {
      i++;
      for (; i < line.length; i++) {
        if (line[i] !== '"') cell += line[i];
        else if (line[i+1] === '"') { cell += '"'; i++; }
        else break;
      }
      if (i === line.length || (line[i + 1] && line[i + 1] !== ',')) throw Error('第 ' + n + ' 行引号未闭合或位置错误。');
      i++;
    } else {
      while (i < line.length && line[i] !== ',') i++;
      cell = line.slice(start, i);
      if (cell.includes('"')) throw Error('第 ' + n + ' 行含未转义的引号。');
    }
    cells.push(cell.trim());
    start = i + 1;
  } while (start <= line.length);
  return cells;
}

export function parseSearchCsv(buffer: ArrayBuffer, siteUrl: string): SearchData {
  const origin = searchOrigin(siteUrl);
  if (!origin) throw Error('请先确认站点首选域名。');
  if (buffer.byteLength > searchCsvMaxBytes) throw Error('文件超过 4 MB，请拆分后重试。');
  let text: string;
  try { text = new TextDecoder('utf-8', { fatal: true }).decode(buffer); }
  catch { throw Error('文件编码无效，请另存为 UTF-8 CSV。'); }
  const lines = text.split(/\r\n?|\n/, 50003);
  if (lines.at(-1) === '') lines.pop();
  if (lines.length > 50001) throw Error('文件超过 50,000 条记录，请拆分后重试。');
  if (lines.length < 2) throw Error('请填写表头和至少一条搜索记录。');
  const indexes = new Map<string, number>();
  const names = fields(lines[0], 1);
  names.forEach((name, i) => {
    const column = header.get(normalize(name).replace(/[ _-]/g, ''));
    if (!column) throw Error('表头第 ' + (i + 1) + ' 列无法识别，请对照模板。');
    if (indexes.has(column)) throw Error('表头包含重复列。');
    indexes.set(column, i);
  });
  if (Object.keys(columns).some(c => c !== 'query' && !indexes.has(c))) {
    throw Error('缺少必填列，请提供平台、日期、页面、曝光和点击。');
  }

  const days = new Set<string>();
  const engines = new Set<Platform>();
  const seen = new Map<string, number>();
  const rows: SearchRow[] = [];
  const now = today();
  let start = '', end = '', total = 0;
  for (let i = 1; i < lines.length; i++) {
    const prefix = '第 ' + (i + 1) + ' 行';
    if (lines[i].length > 8192 || /[\p{Cc}\p{Cf}]/u.test(lines[i])) throw Error(prefix + '过长或含隐藏控制字符。');
    const cells = fields(lines[i], i + 1);
    if (cells.length !== names.length) throw Error(prefix + '列数与表头不符。');
    const value = (name: keyof typeof columns) => cells[indexes.get(name) ?? -1] ?? '';
    const platform = platforms.get(normalize(value('platform')));
    if (!platform) throw Error(prefix + '平台须为百度、Google 或必应。');
    const date = value('date');
    if (!validDate(date, now)) throw Error(prefix + '日期无效或晚于今天，请使用 YYYY-MM-DD。');
    const path = pagePath(value('path'), origin);
    if (!path) throw Error(prefix + '页面须为同源网址或站内路径，不含账号、参数、片段或跳转路径。');
    if (!whole(value('clicks')) || !whole(value('impressions'))) throw Error(prefix + '曝光和点击须为非负安全整数。');
    const clicks = Number(value('clicks'));
    const impressions = Number(value('impressions'));
    if (clicks > impressions) throw Error(prefix + '点击不能超过曝光。');
    total += impressions;
    if (!Number.isSafeInteger(total)) throw Error(prefix + '曝光合计超出安全整数范围，请拆分数据。');
    const query = value('query');
    if (query.length > 512) throw Error(prefix + '查询词过长。');
    if (rows.length && !!query !== !!rows[0].query) throw Error(prefix + '混用了页面总量和查询词明细，请分文件导入。');
    const id = JSON.stringify([platform, date, path, normalize(query)]);
    if (seen.has(id)) throw Error(prefix + '与第 ' + seen.get(id) + ' 行统计范围重复。');
    seen.set(id, i + 1);
    days.add(date);
    engines.add(platform);
    if (!start || start > date) start = date;
    if (end < date) end = date;
    rows.push({ platform, date, path, impressions, clicks, query });
  }
  return { origin, rows, start, end, days: days.size, platforms: Array.from(engines), byQuery: !!rows[0].query };
}

export function searchFilterIssue(f: SearchFilters) {
  const now = today();
  if ((f.start && !validDate(f.start, now)) || (f.end && !validDate(f.end, now))) return '请使用有效日期，截止不晚于今天。';
  if (f.start && f.end && f.start > f.end) return '起始日期不能晚于结束日期。';
  if (f.minImpressions && !whole(f.minImpressions)) return '最低曝光须为非负整数。';
  if (f.maxCtr && (!/^\d+(?:\.\d{1,2})?$/.test(f.maxCtr) || Number(f.maxCtr) > 100)) return '最高点击率须为 0 到 100 的百分数，最多两位小数。';
  return '';
}
const add = (sum: Counts, item: Counts) => {
  sum.clicks += item.clicks;
  sum.impressions += item.impressions;
};
export function searchCtr(item: Counts) {
  return item.impressions ? (100 * item.clicks / item.impressions).toFixed(2) + '%' : '—';
}
interface Total extends Counts {
  path: string;
  subject: string;
  key: string;
  reason: string;
  matched: boolean;
  terms: Map<string, Counts & { name: string }>;
}

// 文件不记录站内标识。每次按当前授权列表重新匹配，查询词过滤必须在汇总之前。
export function summarizeSearch(data: SearchData, siteUrl: string, rows: Page[], f: SearchFilters) {
  const origin = searchOrigin(siteUrl);
  const issue = searchFilterIssue(f);
  if (!origin || origin !== data.origin || issue) throw Error(issue || '站点域名已变化，请重新导入。');
  const byPath = new Map<string, Page | null>();
  for (const row of rows) {
    const path = pagePath(row.path, origin);
    if (path) byPath.set(path, byPath.has(path) ? null : row);
  }
  const page = normalize(f.page);
  const word = normalize(f.query);
  const groups = new Map<string, Total>();
  for (const point of data.rows) {
    const { path, query, date } = point;
    if ((f.platform && f.platform !== point.platform) || (f.start && date < f.start) || (f.end && date > f.end) ||
        (word && !normalize(query).includes(word))) continue;
    let group = groups.get(path);
    if (!group) {
      const row = byPath.get(path);
      if (page && !normalize(path).includes(page) && !normalize(row?.subject || '').includes(page)) continue;
      let reason = '';
      if (row === undefined) reason = '当前可见内容中未找到此路径';
      else if (row === null) reason = '同一路径匹配多条记录，无法唯一关联';
      else if (row.indexable !== true) reason = row.indexable === false ? '页面不收录' : '收录设置待确认';
      else if (!['page', 'news', 'category'].includes(row.kind)) reason = '该类型仅供分析';
      group = {
        path, subject: row?.subject || '', key: !reason && row ? row.key : '', reason, matched: !!row,
        impressions: 0, clicks: 0, terms: new Map(),
      };
      groups.set(path, group);
    }
    add(group, point);
    if (query) {
      const id = normalize(query);
      const term = group.terms.get(id) ?? { name: query, clicks: 0, impressions: 0 };
      add(term, point);
      group.terms.set(id, term);
    }
  }
  const totals = { impressions: 0, clicks: 0, unmatched: 0 };
  const min = Number(f.minImpressions);
  const max = Math.round(Number(f.maxCtr) * 100);
  const pages = Array.from(groups.values()).filter(p => {
    if (p.impressions < min || (f.maxCtr && (!p.impressions || BigInt(p.clicks) * 10000n > BigInt(p.impressions) * BigInt(max)))) return false;
    add(totals, p);
    if (!p.matched) totals.unmatched++;
    return true;
  }).sort((a, b) => b.impressions - a.impressions || a.clicks - b.clicks || a.path.localeCompare(b.path));
  const keys = [...new Set(pages.flatMap(p => p.key ? [p.key] : []))];
  return { pages, totals, keys };
}
