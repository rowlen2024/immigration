import {
  emptySearchFilters, searchFilterIssue, searchPlatforms, summarizeSearch, type SearchData, type SearchFilters,
} from './seo-search-data.ts';

// 仅用于工作台内存中的已授权数据。使用当前可见的页面重新关联，不生成外发材料。
interface Source {
  data: SearchData;
  siteUrl: string;
  pages: Parameters<typeof summarizeSearch>[2];
  authorized: boolean;
}
type Platform = SearchFilters['platform'];
interface Period { start: string; end: string }
interface Scope {
  platform: Platform;
  key: string;
  query?: string;
  before: Period;
  after: Period;
}
interface InquiryData {
  authorized: boolean;
  origin: string;
  platform: Platform;
  path: string;
  // 仅支持同一页面、同一平台实际归因的点击咨询量。没有记录的日期不能补成零。
  daily: { date: string; count: number }[];
}
interface Topic {
  query: string;
  topic: string;
  key: string;
  subject: string;
  path: string;
  impressions: number;
  clicks: number;
  ctr: number;
  reason: string;
  days: number;
  lines: number[];
}
const normalize = (s: string) => s.normalize('NFKC').toLowerCase().trim().replace(/\s+/gu, ' ');
const rate = (n: number, base: number) => base ? 100 * n / base : null;
const points = (a: number | null, b: number | null) => a === null || b === null ? null : b - a;

function select(source: Source, filters: SearchFilters) {
  if (!source.authorized) throw Error('请先确认有权使用搜索数据。');
  const platform = filters.platform || (source.data.platforms.length === 1 ? source.data.platforms[0] : '');
  if (!platform || !Object.hasOwn(searchPlatforms, platform)) throw Error('请指定一个搜索平台。');
  const issue = searchFilterIssue(filters);
  if (issue) throw Error(issue);
  // 阈值应用到单个查询词，不能先用页面总量剔除小流量的词。
  const report = summarizeSearch(source.data, source.siteUrl, source.pages, {
    ...filters, platform, minImpressions: '', maxCtr: '',
  });
  return { platform, pages: report.pages.filter(p => p.key) };
}

export function suggestWritingTopics(source: Source, filters: SearchFilters) {
  const { platform, pages } = select(source, filters);
  const topics: Topic[] = [];
  if (!source.data.byQuery) return { topics, notice: '当前文件仅含页面总量，无法按查询词选题。' };
  const candidates = new Map<string, Topic>();
  const max = BigInt(Math.round(Number(filters.maxCtr) * 100));
  for (const p of pages) {
    for (const [word, t] of p.terms) {
      if (!t.impressions || t.impressions < Number(filters.minImpressions) ||
          (filters.maxCtr && BigInt(t.clicks) * 10000n > max * BigInt(t.impressions))) continue;
      const prior = candidates.get(word);
      // 一词只推荐一次，选曝光最多的落地页，不把多个页面同词曝光相加。
      if (prior && (prior.impressions > t.impressions ||
          (prior.impressions === t.impressions && prior.clicks <= t.clicks))) continue;
      candidates.set(word, {
        query: t.name, topic: t.name, key: p.key, subject: p.subject, path: p.path,
        impressions: t.impressions, clicks: t.clicks, ctr: 100 * t.clicks / t.impressions,
        reason: normalize(p.subject).includes(word) ? '已有同题内容，优先复查原稿是否回答读者问题。'
          : '检查现有页面是否覆盖查询意图，再决定补写或新建。',
        days: 0, lines: [],
      });
    }
  }
  source.data.rows.forEach((r, i) => {
    if (r.platform !== platform || (filters.start && r.date < filters.start) || (filters.end && r.date > filters.end)) return;
    const item = candidates.get(normalize(r.query));
    if (item && item.path === r.path) {
      item.lines.push(i + 2);
      item.days++;
    }
  });
  topics.push(...candidates.values());
  topics.sort((a, b) => b.impressions - a.impressions || a.clicks - b.clicks || a.query.localeCompare(b.query));
  return { topics, notice: '只比较文件内同一平台的已记录查询词。低点击率不能证明文案有问题。' };
}

// 采用当天可能包含两版内容，排除该日，再对比两侧相同天数。
export function writingWindows(date: string, days: number) {
  if (!date || searchFilterIssue({ ...emptySearchFilters(), start: date })) throw Error('请填写有效的采用日期。');
  if (!Number.isInteger(days) || days <= 0 || days > 365) throw Error('每段天数须为 1 到 365 的整数。');
  const offset = (n: number) => new Date(Date.parse(date) + n * 86400000).toISOString().slice(0, 10);
  return { before: { start: offset(-days), end: offset(-1) }, after: { start: offset(1), end: offset(days) } };
}

export function parseWritingInquiries(text: string) {
  if (!text.trim()) throw Error('请填写按日归因到点击的真实咨询量，或取消勾选。');
  return text.trim().split(/\r?\n/).map((line, i) => {
    const row = /^(\d{4}-\d{2}-\d{2})\s*[,，\t]\s*(\d+)$/.exec(line.trim());
    if (!row) throw Error('咨询数据第 ' + (i + 1) + ' 行请只填写日期和整数咨询量。');
    return { date: row[1], count: Number(row[2]) };
  });
}

function periodDays(period: Period) {
  if (!period.start || !period.end || searchFilterIssue({ ...emptySearchFilters(), ...period })) throw Error('请指定有效日期窗口。');
  return 1 + (Date.parse(period.end) - Date.parse(period.start)) / 86400000;
}

export function compareWritingPeriods(source: Source, scope: Scope, inquiries?: InquiryData) {
  const { platform, pages } = select(source, { ...emptySearchFilters(), platform: scope.platform });
  const page = pages.filter(p => p.key === scope.key);
  if (page.length !== 1) throw Error('请选择唯一可见、允许收录的页面。');
  const { path } = page[0];
  const word = normalize(scope.query || '');
  if (source.data.byQuery !== !!word) throw Error('按词数据仅比较同一查询词，页面总量不接受查询词。');
  const expectedDays = periodDays(scope.before);
  if (periodDays(scope.after) !== expectedDays || scope.before.end >= scope.after.start) {
    throw Error('前后窗口需等长、按时间先后排列且互不重叠。');
  }
  const daily = new Map<string, number>();
  if (inquiries) {
    if (!inquiries.authorized || word || inquiries.origin !== source.data.origin ||
        inquiries.platform !== platform || inquiries.path !== path) throw Error('咨询数据未授权或与页面统计范围不符。');
    for (const row of inquiries.daily) {
      if (!row.date || searchFilterIssue({ ...emptySearchFilters(), start: row.date }) ||
          !Number.isSafeInteger(row.count) || row.count < 0 || daily.has(row.date)) throw Error('咨询数据无效或日期重复。');
      daily.set(row.date, row.count);
    }
  }
  const summarize = ({ start, end }: Period) => {
    let days = 0, impressions = 0, clicks = 0, count = 0, tracked = 0;
    for (const r of source.data.rows) {
      if (r.platform !== platform || r.path !== path || normalize(r.query) !== word || r.date < start || r.date > end) continue;
      impressions += r.impressions;
      clicks += r.clicks;
      days++;
      const n = daily.get(r.date);
      if (n !== undefined) {
        if (n > r.clicks) throw Error('归因到点击的咨询量不能超过当日点击量。');
        count += n;
        tracked++;
      }
    }
    const complete = days === expectedDays;
    const consultations = tracked === expectedDays ? count : null;
    return { start, end, days, expectedDays, complete, impressions, clicks, ctr: rate(clicks, impressions),
      consultations, conversion: consultations === null ? null : rate(consultations, clicks) };
  };
  const before = summarize(scope.before);
  const after = summarize(scope.after);
  const delta = before.complete && after.complete ? {
    impressions: after.impressions - before.impressions, clicks: after.clicks - before.clicks,
    ctr: points(before.ctr, after.ctr), consultations: points(before.consultations, after.consultations),
    conversion: points(before.conversion, after.conversion),
  } : null;
  const notice = !delta ? '统计日期未覆盖完整窗口，缺失日期不计作零，不比较变化。'
    : '点击率与咨询转化率的变化用百分点表示。时间窗口差异不能归因于某次改稿。';
  return { before, after, delta, notice };
}
