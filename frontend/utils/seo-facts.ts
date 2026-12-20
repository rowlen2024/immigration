import type { BodyResult, BodySelection } from './seo-body';
import type { SeoResult } from './seo-input';
import type { PolicyCheck, PolicyMatch, PolicyQuery } from './seo-policy';

export type ReviewMode = 'guided' | 'clause';
export interface FactSpan {
  start_utf16: number;
  end_utf16: number;
}
export const actorNames = {
  applicant: '申请人', sponsor: '保证人', dependant: '受养人', spouse: '配偶', child: '子女', parent: '父母',
  former_employer: '原雇主', new_employer: '新雇主', employer: '雇主', school: '院校', bank: '银行', agency: '机构',
  other: '其他主体', unknown: '主体待确认',
};
export const actionNames = {
  employment: '就业', study: '就读', sponsorship: '担保', job_change: '转任', resignation: '离职', renewal: '续签',
  absence: '离港', status_gap: '身份断档', admission: '入学', tuition: '学费', submission: '提交', transaction: '交易',
  document: '证件材料', account: '开户', age_calculation: '年龄计算', other: '其他事项', unknown: '行为待确认',
};
export const basisNames = {
  explicit: '原文明示', shared: '同句共用主语或条件', section: '结合前文', ambiguous: '需补充主体',
};
export const editLabels = {
  full: '完整结论', scoped: '局部修订', reminder: '同段提醒', arithmetic: '复算结果', manual: '手动核对',
};
export interface FactActor {
  target: keyof typeof actorNames;
  related: keyof typeof actorNames | 'none';
  action: keyof typeof actionNames;
  basis: keyof typeof basisNames;
}
export interface RevisionSet {
  set_id: string;
  summary: string;
  occurrence_ids: string[];
}

export type FactScope = Omit<PolicyQuery, 'scene' | 'text' | 'event_date' | 'historical'>;
export type FactHint = Partial<Omit<PolicyQuery, 'scene' | 'text'>> & { fact_ref: string };
export interface TableLayout {
  header_block_id: string;
  row_block_ids: string[];
  columns: number;
}
export const contextLabels = {
  question: '开放提问', hypothesis: '假设情境', quotation: '引述', refutation: '反驳',
  guide: '导读', claim: '事实陈述', mixed: '多个事项', uncertain: '语境待核',
};
export const coverageLabels = {
  scope_limit: '事项数量超限', position_limit: '事实位置超限', evidence_limit: '证据版本超限',
  missing_assessment: '有位置缺少判断', finding_limit: '问题超过 48 处', ambiguous_table: '表格列不明确',
};
export interface Coverage {
  block_count: number;
  fact_count: number;
  omitted_block_ids: string[];
  reasons: (keyof typeof coverageLabels)[];
}
export interface ReviewCoverage extends Coverage {
  assessed_count: number;
  finding_count: number;
  returned_count: number;
}
export interface FactQuery {
  review_mode: ReviewMode;
  table_layouts?: TableLayout[];
  page_type: 'default' | 'news';
  subject: string;
  partial: boolean;
  blocks: BodySelection['blocks'];
  hints?: FactHint[];
}
export interface PolicyFact {
  actor?: FactActor;
  span?: FactSpan;
  context_kind?: keyof typeof contextLabels;
  table_cell?: { header_block_id: string; column: number };
  fact_ref: string;
  block_id: string;
  quote: string;
  role: string;
  status: PolicyMatch['status'];
  reason: string;
  scope: FactScope;
  event_date: string;
  historical: boolean;
  missing: string[];
  checks: PolicyCheck[];
}
export interface FactMatch {
  review_mode: ReviewMode;
  coverage: Coverage;
  complete: boolean;
  facts: PolicyFact[];
  fact_revision?: string;
  expires_at?: string;
}
export interface FactReceipt {
  query: FactQuery;
  match: FactMatch;
  context: {
    fact_revision: string;
    bindings: { fact_ref: string; evidence_ids: string[] }[];
  };
}
export interface FactGroup {
  occurrence_ids: string[];
  group_id: string;
  summary: string;
  fact_refs: string[];
  block_ids: string[];
  blocking: boolean;
}
export interface FactResult {
  context_kind?: keyof typeof contextLabels;
  fact_ref: string;
  block_id: string;
  quote: string;
  issue_code: string;
  severity: 'blocking' | 'advisory';
  reason: string;
  evidence_ids?: string[];
}
export interface ReviewTicket {
  review_revision: string;
  review_expires_at: string;
}

function validCoverage(query: FactQuery, coverage: Coverage | undefined, count: number, complete: boolean) {
  return !!coverage && coverage.block_count === query.blocks.length && coverage.fact_count === count
    && Array.isArray(coverage.omitted_block_ids)
    && coverage.omitted_block_ids.every(id => query.blocks.some(b => b.id === id))
    && Array.isArray(coverage.reasons) && coverage.reasons.every(code => Object.hasOwn(coverageLabels, code))
    && (!complete || (!coverage.omitted_block_ids.length && !coverage.reasons.length));
}

// 所有偏移均基于发送块的原始 UTF-16 文本，不在折叠空格或替换别名后的文本中查找。
export function validSpan(text: string, span: FactSpan | undefined, quote: string): span is FactSpan {
  if (!span || typeof quote !== 'string' || !quote) return false;
  const { start_utf16: start, end_utf16: end } = span;
  return Number.isInteger(start) && Number.isInteger(end) && start >= 0 && end <= text.length && start < end
    && !/^[\uDC00-\uDFFF]|[\uD800-\uDBFF]$/.test(quote) && text.slice(start, end) === quote;
}

function validClause(query: FactQuery, fact: PolicyFact) {
  const { span, actor, table_cell: cell } = fact;
  const block = query.blocks.find(b => b.id === fact.block_id);
  if (!actor || !Object.hasOwn(actorNames, actor.target) || !Object.hasOwn(actionNames, actor.action)
    || !Object.hasOwn(basisNames, actor.basis) || !(actor.related === 'none' || Object.hasOwn(actorNames, actor.related))
    || !block || !validSpan(block.text, span, fact.quote)) return false;
  if (!cell) return true;
  const parts = block.text.split(' / ');
  const start = parts.slice(0, cell.column - 1).join(' / ').length + 3;
  return block.kind === 'table_row' && cell.column > 1 && cell.column <= parts.length
    && span.start_utf16 >= start && span.end_utf16 <= start + parts[cell.column - 1].length;
}

export function factReceipt(query: FactQuery, match: FactMatch): FactReceipt | undefined {
  if (!match || typeof match.complete !== 'boolean' || !Array.isArray(match.facts)
    || !['guided', 'clause'].includes(query.review_mode) || match.review_mode !== query.review_mode || !validCoverage(query, match.coverage, match.facts.length, match.complete)
    || (match.complete && !match.fact_revision) || (match.fact_revision && !Date.parse(match.expires_at || ''))) return;
  const bindings: FactReceipt['context']['bindings'] = [];
  const seen = new Set<string>();
  for (const row of match.facts) {
    if (!row?.fact_ref || seen.has(row.fact_ref) || !row.scope || !row.quote
      || (row.context_kind !== undefined && !Object.hasOwn(contextLabels, row.context_kind))
      || !query.blocks.some(b => b.id === row.block_id && b.text.includes(row.quote))
      || (query.review_mode === 'clause' && !validClause(query, row))
      || (row.table_cell && !query.table_layouts?.some(t => t.header_block_id === row.table_cell!.header_block_id
        && t.row_block_ids.includes(row.block_id) && Number.isInteger(row.table_cell!.column)
        && row.table_cell!.column > 0 && row.table_cell!.column <= t.columns))
      || !['matched', 'needs_input', 'unavailable', 'conflict'].includes(row.status)
      || !Array.isArray(row.checks) || row.checks.some(c => !c?.id || !c.version)
      || (row.status === 'matched') !== !!row.checks.length) return;
    seen.add(row.fact_ref);
    if (row.status === 'matched') {
      bindings.push({ fact_ref: row.fact_ref, evidence_ids: row.checks.map(c => c.id) });
    }
  }
  return { query, match, context: { fact_revision: match.fact_revision || '', bindings } };
}

// 只比较版本和适用范围。改稿可以改变引文，但不得把另一组证据自动交给模型。
export function sameFacts(a: FactReceipt, b: FactReceipt) {
  return a.query.review_mode === b.query.review_mode && JSON.stringify(a.query.table_layouts) === JSON.stringify(b.query.table_layouts)
    && a.match.complete === b.match.complete && a.match.facts.length === b.match.facts.length
    && a.match.facts.every((f, i) => {
      const g = b.match.facts[i];
      return f.fact_ref === g.fact_ref && f.block_id === g.block_id && f.status === g.status && f.role === g.role
        && f.actor?.target === g.actor?.target && f.actor?.related === g.actor?.related
        && f.actor?.action === g.actor?.action && f.actor?.basis === g.actor?.basis
        && f.context_kind === g.context_kind && f.table_cell?.column === g.table_cell?.column
        && f.table_cell?.header_block_id === g.table_cell?.header_block_id
        && f.event_date === g.event_date && f.historical === g.historical
        && (Object.keys(f.scope) as (keyof FactScope)[]).every(k => f.scope[k] === g.scope[k])
        && f.checks.length === g.checks.length
        && f.checks.every((c, n) => c.id === g.checks[n].id && c.version === g.checks[n].version);
    });
}

export function sameFactChecks(receipt: FactReceipt, checks: PolicyCheck[] = []) {
  const ids = new Map(receipt.match.facts.flatMap(f => f.checks.map(c => [c.id, c.version] as const)));
  return Array.isArray(checks) && ids.size === checks.length
    && Array.from(ids).every(([id, version], i) => checks[i]?.id === id && checks[i]?.version === version);
}

function validRevisions(receipt: FactReceipt, data: BodyResult, facts: Map<string, PolicyFact>) {
  const { findings, revision_sets: sets } = data;
  if (!Array.isArray(sets)) return false;
  const locations = new Map(findings.map(item => [item.occurrence_id, item]));
  const membership = new Map<string, string>();
  const names = new Set<string>();
  // 批量选择可跨问题类型，不能跨主体、适用范围、事件或版本。
  for (const set of sets) {
    if (!set?.set_id || names.has(set.set_id) || !Array.isArray(set.occurrence_ids)
      || set.occurrence_ids.length < 2 || typeof set.summary !== 'string') return false;
    names.add(set.set_id);
    let identity: string | undefined;
    for (const id of set.occurrence_ids) {
      const item = locations.get(id);
      const fact = item?.fact_ref && facts.get(item.fact_ref);
      if (!item || !fact || membership.has(id) || !fact.actor || item.evidence_ids?.length !== 1) return false;
      const { jurisdiction, program, topic, subject_type, event_type } = fact.scope;
      const key = JSON.stringify([jurisdiction, program, topic, subject_type, event_type, fact.event_date, fact.historical,
        fact.actor.target, fact.actor.related, fact.actor.action, item.evidence_ids[0], fact.checks.map(c => [c.id, c.version])]);
      if (identity !== undefined && identity !== key) return false;
      identity = key;
      membership.set(id, set.set_id);
    }
  }
  return findings.every(item => {
    const block = receipt.query.blocks.find(b => b.id === item.block_id);
    if (!block || !item.edit_kind || !Object.hasOwn(editLabels, item.edit_kind)
      || (item.span !== undefined && !validSpan(block.text, item.span, item.before))
      || (item.depends_on !== undefined && item.edit_kind !== 'reminder')) return false;
    const manual = item.edit_kind === 'manual';
    if (manual) {
      if (item.replaceable || item.after) return false;
      if (!membership.has(item.occurrence_id!)) return true;
    } else if (!data.complete || !item.span || !item.replaceable || typeof item.after !== 'string' || !item.after.trim()) return false;
    if (item.edit_kind === 'arithmetic') return item.kind === 'arithmetic' && !membership.has(item.occurrence_id!);
    const fact = facts.get(item.fact_ref!);
    const check = fact?.checks.find(c => c.id === item.evidence_ids?.[0]);
    const row = data.fact_results?.find(r => r.fact_ref === item.fact_ref);
    if (!fact?.actor || fact.actor.basis === 'ambiguous' || fact.status !== 'matched' || fact.role !== 'assertion' || fact.table_cell
      || [fact.actor.target, fact.actor.related, fact.actor.action].some(value => value === 'unknown' || value === 'other')
      || item.evidence_ids?.length !== 1 || !check || !row || row.severity !== 'blocking' || item.severity !== 'blocking'
      || row.issue_code !== item.issue_code || !['policy_conflict', 'missing_condition'].includes(row.issue_code)
      || row.evidence_ids?.length !== 1 || row.evidence_ids[0] !== check.id || item.before !== fact.quote
      || !item.span || item.span.start_utf16 !== fact.span?.start_utf16 || item.span.end_utf16 !== fact.span.end_utf16) return false;
    if (manual) return true;
    if (item.kind !== 'policy' || !item.after || item.before === item.after) return false;
    if (item.edit_kind === 'full') return item.after === check.conclusion;
    if (item.edit_kind === 'scoped') {
      // 只接收同一结论中完整的一句，正文仍有标点时由服务端去掉句号。
      const sentence = item.before.endsWith('。') ? item.after : item.after + '。';
      const compact = (s: string) => s.normalize('NFKC').replace(/[\s\p{Cf}]/gu, '').replace(/[–—−~〜]/g, '-');
      return ['employment', 'job_change', 'sponsorship'].includes(fact.actor.action)
        && !!check.conditions && sentence !== check.conclusion && sentence.endsWith('。')
        && check.conclusion.split(/(?<=。)/).some(s => s.trim() === sentence)
        && [check.conditions, check.exceptions].every(s => !s || s === '无' || compact(sentence).includes(compact(s).replace(/。+$/, '')));
    }
    const main = locations.get(item.depends_on);
    const set = membership.get(item.occurrence_id!);
    const label = fact.actor.target === 'spouse' ? '配偶' : fact.actor.target === 'dependant' ? '受养人' : '';
    return !!set && !!item.depends_on && membership.get(item.depends_on) === set
      && main?.edit_kind === 'full' && main.block_id === item.block_id && !!main.span && main.span.start_utf16 >= item.span.end_utf16
      && !!label && fact.actor.related === 'sponsor' && fact.actor.action === 'employment'
      && fact.scope.subject_type === '受养人' && fact.scope.topic === '就业' && check.conclusion.includes('受雇前') && check.conclusion.includes('许可')
      && item.before.startsWith(label) && item.after === label + '受雇前应核对许可要求' + (item.before.endsWith('。') ? '。' : '');
  });
}

export function validFactReview(receipt: FactReceipt, data: BodyResult) {
  const facts = new Map(receipt.match.facts.map(f => [f.fact_ref, f]));
  const valid = (f: Pick<FactResult, 'block_id' | 'evidence_ids'> & { fact_ref?: string }) => {
    const fact = f.fact_ref && facts.get(f.fact_ref);
    if (!f.fact_ref) return !f.evidence_ids?.length;
    return !!fact && fact.block_id === f.block_id
      && (!f.evidence_ids?.length || f.evidence_ids.every(id => fact.checks.some(c => c.id === id)));
  };
  const { coverage, findings, fact_results: results, groups } = data;
  if (data.review_mode !== receipt.query.review_mode || typeof data.complete !== 'boolean' || data.partial !== receipt.query.partial
    || !coverage || !validCoverage(receipt.query, coverage, facts.size, data.complete)
    || !sameFactChecks(receipt, data.policy_checks) || !Array.isArray(groups) || !Array.isArray(results)
    || !results.every(f => f?.fact_ref && valid(f) && ['blocking', 'advisory'].includes(f.severity)
      && facts.get(f.fact_ref)?.quote === f.quote
      && (f.context_kind === undefined || Object.hasOwn(contextLabels, f.context_kind)))
    || new Set(results.map(f => f.fact_ref)).size !== results.length
    || !findings.every(f => f.occurrence_id && f.group_id && valid(f))) return false;
  if (receipt.query.review_mode === 'clause' && !validRevisions(receipt, data, facts)) return false;
  const assessed = results.filter(f => f.issue_code !== 'incomplete').length;
  if (coverage.assessed_count !== assessed || coverage.returned_count !== findings.length || findings.length > 48
    || !Number.isInteger(coverage.finding_count) || coverage.finding_count < findings.length
    || (data.complete && (!receipt.match.complete || assessed !== facts.size || coverage.finding_count !== findings.length))) return false;
  // 不能让客户端只看见某组中一部分位置，或允许一个原句跨组重复写入。
  const occurrences = new Map(findings.map(f => [f.occurrence_id, f]));
  const seen = new Set<string>();
  return occurrences.size === findings.length && groups.every(g => g?.group_id && Array.isArray(g.fact_refs)
    && g.fact_refs.every(id => facts.has(id)) && Array.isArray(g.block_ids)
    && g.block_ids.every(id => receipt.query.blocks.some(b => b.id === id))
    && Array.isArray(g.occurrence_ids) && g.occurrence_ids.length && g.occurrence_ids.every(id => {
      const f = occurrences.get(id);
      if (!f || f.group_id !== g.group_id || seen.has(id) || !g.block_ids.includes(f.block_id)
        || (f.fact_ref && !g.fact_refs.includes(f.fact_ref))) return false;
      seen.add(id);
      return true;
    })) && seen.size === findings.length && new Set(groups.map(g => g.group_id)).size === groups.length;
}

export const diagnosticStages = {
  source: '原文', primary: '主稿', guide: '导读备选', apply_title: '单改标题', apply_description: '单改描述',
};
export const diagnosticFields = { title: '标题', description: '描述', pair: '标题与描述', excerpt: '正文' };
const markers = new Set(['须', '必须', '无须', '不得', '仅限', '一定', '自动', '有效期']);
const diagnosticCodes = new Set(['source_conflict', 'unsupported_claim', 'unverified_number', 'condition_missing',
  'basis_mismatch', 'unsupported_promise', 'pair_conflict', 'unresolved']);

export function validGuidedSeo(proof: FactReceipt, data: SeoResult) {
  const known = (id: string) => proof.match.facts.some(f => f.fact_ref === id);
  return data.review_mode === proof.query.review_mode
    && (data.status === 'suggested' ? data.variant === 'primary' || data.variant === 'guide' : data.variant === undefined)
    && (!data.fact_refs || [data.fact_refs.title, data.fact_refs.description].every(ids => Array.isArray(ids) && ids.every(known)))
    && (!data.diagnostics || (Array.isArray(data.diagnostics) && data.diagnostics.length <= 6
      && data.diagnostics.every(d => d && Object.hasOwn(diagnosticStages, d.stage) && Object.hasOwn(diagnosticFields, d.field)
        && diagnosticCodes.has(d.code) && (!d.marker || markers.has(d.marker)) && typeof d.reason === 'string'
        && (!d.fact_refs || Array.isArray(d.fact_refs) && d.fact_refs.every(known)))));
}

export async function fetchFacts(api: ReturnType<typeof useApi>, query: FactQuery, signal?: AbortSignal, revision?: string) {
  const data = await api<FactMatch>('/admin/pages/fact-matches', {
    method: 'POST', retry: 0, timeout: 10000, signal,
    body: revision ? { ...query, fact_revision: revision } : query,
  });
  return factReceipt(query, data);
}

export async function recheckFacts(api: ReturnType<typeof useApi>, receipt: FactReceipt, signal?: AbortSignal) {
  const revision = receipt.context.fact_revision;
  if (!revision) return false;
  const next = await fetchFacts(api, receipt.query, signal, revision);
  return !!next && next.context.fact_revision === revision && sameFacts(receipt, next)
    && receipt.match.facts.every((f, i) => {
      const g = next.match.facts[i];
      return f.quote === g.quote && f.span?.start_utf16 === g.span?.start_utf16 && f.span?.end_utf16 === g.span?.end_utf16;
    });
}
