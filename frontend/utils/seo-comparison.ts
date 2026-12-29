import {
  emptySearchFilters, searchFilterIssue, searchPlatforms, summarizeSearch, type SearchData, type SearchFilters,
} from './seo-search-data.ts';

// 仅用于工作台内存中的已授权数据。使用当前可见的页面重新关联，不生成外发材料。
interface Source {
  // 已导入的完整搜索数据。
  data: SearchData;
  // 用于匹配站内路径的站点地址。
  siteUrl: string;
  // 当前账号可见的工作台页面。
  pages: Parameters<typeof summarizeSearch>[2];
  // 操作人已确认有权使用这批数据。
  authorized: boolean;
}
// 沿用搜索筛选器的平台标识。
type Platform = SearchFilters['platform'];
// 统计区间包含首尾两天。
interface Period {
  // 区间首日。
  start: string;
  // 区间末日。
  end: string;
}
// 同一页面和查询词对应的两段搜索统计范围。
interface Scope {
  // 本次统计的搜索平台。
  platform: Platform;
  // 工作台页面标识。
  key: string;
  // 按词统计时指定的查询词。
  query?: string;
  // 采用建议之前的区间。
  before: Period;
  // 采用建议之后的区间。
  after: Period;
}
// 编辑在当前页面单独授权的咨询统计。
interface InquiryData {
  // 操作人已确认有权使用这批数据。
  authorized: boolean;
  // 归因数据所属的站点源。
  origin: string;
  // 本次统计的搜索平台。
  platform: Platform;
  // 承接搜索点击的页面路径。
  path: string;
  // 仅支持同一页面、同一平台实际归因的点击咨询量。没有记录的日期不能补成零。
  daily: {
    // 咨询归因日期。
    date: string;
    // 当日归因到点击的咨询次数。
    count: number;
  }[];
}
// 按搜索报表的查询词匹配规则合并大小写、全半角和空白差异。
const normalize = (s: string) => s.normalize('NFKC').toLowerCase().trim().replace(/\s+/gu, ' ');
// 以百分数计算比率，分母为零时无法计算。
const rate = (n: number, base: number) => base ? 100 * n / base : null;
// 计算前后差值，任一侧缺失时不比较。
const points = (a: number | null, b: number | null) => a === null || b === null ? null : b - a;

// 采用当天可能包含两版内容，排除该日，再对比两侧相同天数。
export function seoWindows(date: string, days: number) {
  if (!date || searchFilterIssue({ ...emptySearchFilters(), start: date })) throw Error('请填写有效的采用日期。');
  if (!Number.isInteger(days) || days <= 0 || days > 365) throw Error('每段天数须为 1 到 365 的整数。');
  // 以采用日为基准按 UTC 自然日偏移。
  const offset = (n: number) => new Date(Date.parse(date) + n * 86400000).toISOString().slice(0, 10);
  return { before: { start: offset(-days), end: offset(-1) }, after: { start: offset(1), end: offset(days) } };
}

/** 按行解析编辑授权使用的每日归因咨询量。 */
export function parseSeoInquiries(text: string) {
  if (!text.trim()) throw Error('请填写按日归因到点击的真实咨询量，或取消勾选。');
  return text.trim().split(/\r?\n/).map((line, i) => {
    const row = /^(\d{4}-\d{2}-\d{2})\s*[,，\t]\s*(\d+)$/.exec(line.trim());
    if (!row) throw Error('咨询数据第 ' + (i + 1) + ' 行请只填写日期和整数咨询量。');
    return { date: row[1], count: Number(row[2]) };
  });
}

// 计算有效统计窗口包含的自然日数。
function periodDays(period: Period) {
  if (!period.start || !period.end || searchFilterIssue({ ...emptySearchFilters(), ...period })) throw Error('请指定有效日期窗口。');
  return 1 + (Date.parse(period.end) - Date.parse(period.start)) / 86400000;
}

/** 在同一平台和页面下对比两个等长窗口的搜索表现。 */
export function compareSeoPeriods(source: Source, scope: Scope, inquiries?: InquiryData) {
  if (!source.authorized) throw Error('请先确认有权使用搜索数据。');
  const platform = scope.platform || (source.data.platforms.length === 1 ? source.data.platforms[0] : '');
  if (!platform || !Object.hasOwn(searchPlatforms, platform)) throw Error('请指定一个搜索平台。');
  // 对比使用完整文件，按当前权限重新匹配可收录页面。
  const report = summarizeSearch(source.data, source.siteUrl, source.pages, { ...emptySearchFilters(), platform });
  const page = report.pages.filter(p => p.key && p.key === scope.key);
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
  // 汇总当前页面在指定窗口内的搜索量及按日匹配的咨询量。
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
