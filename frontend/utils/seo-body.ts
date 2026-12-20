import type { Editor } from '@tiptap/core';
import type { Node as PMNode } from '@tiptap/pm/model';
import { closeHistory } from '@tiptap/pm/history';
import { enhancedLimit, redact, sensitive, unmaskedContact, visibleContent, type SeoResult } from './seo-input';
import type { PolicyCheck } from './seo-policy';
import { validSpan, type editLabels, type FactGroup, type FactResult, type FactSpan, type ReviewCoverage,
  type ReviewMode, type RevisionSet, type TableLayout } from './seo-facts';

export type BodyKind = 'paragraph' | 'list_item' | 'heading' | 'table_row' | 'faq';
export interface BodyFinding {
  block_id: string;
  kind: 'wording' | 'duplicate' | 'arithmetic' | 'conflict' | 'policy';
  severity: 'advisory' | 'blocking';
  before: string;
  after?: string;
  reason: string;
  basis: { block_id: string; quote: string }[];
  replaceable: boolean;
  evidence_ids?: string[];
  issue_code?: string;
  fact_ref?: string;
  group_id?: string;
  occurrence_id?: string;
  span?: FactSpan;
  edit_kind?: keyof typeof editLabels;
  depends_on?: string;
}
export interface BodyResult {
  review_mode?: ReviewMode;
  revision_sets?: RevisionSet[];
  coverage?: ReviewCoverage;
  status: SeoResult['status'];
  findings: BodyFinding[];
  reason: string;
  partial: boolean;
  warnings: string[];
  policy_checks?: PolicyCheck[];
  groups?: FactGroup[];
  fact_results?: FactResult[];
  complete?: boolean;
  review_revision?: string;
  review_expires_at?: string;
}
interface BodyRow {
  kind: BodyKind;
  context: number[];
  text: string;
  offset: number;
  part: string;
  pos: number;
  node: PMNode;
  unavailable: string;
  readOnlyContext: boolean;
  cost: number;
  index: number;
}
export interface BodySource {
  doc: PMNode;
  rows: BodyRow[];
  skipped: boolean;
  readOnly: boolean;
}
const length = (s: string) => Array.from(s).length;
const normal = (text: string) => text.replace(/[\p{Cf}\s]+/gu, '');
const clean = (text: string) => text.replace(/\s+/g, ' ').trim();
const invalid = (s: string) => sensitive(s) || unmaskedContact(s) || clean(s) !== redact(s)
  || /<[^>]+>|[\p{Cf}\u0000-\u0008]/u.test(s);

// 只在完整句末切分。不能把条件、例外或答复拆到另一批，也不截断超长单句。
// offset 是编辑器使用的 UTF-16 偏移。4000 字预算另按 Unicode 码点计数。
function splitParagraph(text: string, limit: number) {
  const parts: { text: string; offset: number }[] = [];
  let start = 0;
  let cursor = 0;
  let used = 0;
  const boundaries = /[。！？!?]+[”」』’）】]*\s*/gu;
  const append = (end: number) => {
    const size = length(text.slice(cursor, end));
    if (used && used + size > limit) {
      parts.push({ text: text.slice(start, cursor), offset: start });
      start = cursor;
      used = 0;
    }
    used += size;
    cursor = end;
  };
  for (const match of text.matchAll(boundaries)) {
    const end = match.index + match[0].length;
    if (/^(?:但|而|或|且|除|仅|不|否则|前提|条件|特别|注意|其中|例外|不过|也|如|若|注[:：]|[Aa答]\s*[:：])/.test(text.slice(end).trimStart())) continue;
    append(end);
  }
  if (cursor < text.length) append(text.length);
  parts.push({ text: text.slice(start), offset: start });
  return parts;
}

// 只在内存保留结构和位置。先核对整段可见性与敏感信息，再切分，避免把敏感内容拆开后绕过校验。
export function readBody(editor: Editor, html: string): BodySource {
  const doc = editor.view.state.doc;
  const rows: BodyRow[] = [];
  const headings: number[] = [];
  const content = visibleContent(html);
  const visible = normal(content.textContent || '');
  // 老文的图注、行内引语可能在解析为编辑器节点时丢失容器，歧义位置只允许定位。
  const protectedText = Array.from(content.querySelectorAll('figcaption, [data-caption], q'))
    .map(el => normal(el.textContent || '')).filter(Boolean);
  // 老文章的隐藏段落等属性可能无法被编辑器往返保留，不能用一次局部替换公开其他段落。
  const readOnly = visible !== normal(visibleContent(editor.getHTML()).textContent || '');
  const full = readOnly ? normal(doc.textContent) : '';
  let skipped = false;
  let header: number | undefined;
  doc.descendants((node, pos, parent) => {
    const name = node.type.name;
    if (name === 'table') header = undefined;
    if (name === 'codeBlock') {
      skipped = true;
      return false;
    }
    if (!['tableRow', 'heading', 'paragraph'].includes(name)) return;
    const isHeader = name === 'tableRow' && node.firstChild?.type.name === 'tableHeader';
    let kind: BodyKind;
    let text: string;
    if (name === 'tableRow') {
      kind = 'table_row';
      const cells: string[] = [];
      node.forEach(cell => cells.push(cell.textContent));
      text = cells.join(' / ');
      if (isHeader) header = undefined;
    } else if (name === 'heading') {
      kind = 'heading';
      headings.length = Math.max(0, node.attrs.level - 1);
      text = node.textContent;
    } else {
      // hardBreak 在 ProseMirror 中占一个位置，与换行长度一致。无需改写原 HTML。
      text = node.textBetween(0, node.content.size, '', '\n');
      kind = parent?.type.name === 'listItem' ? 'list_item' : 'paragraph';
      if (/^(?:[QA]|问|答)\s*[:：]/im.test(text)) kind = 'faq';
    }
    const token = normal(node.textContent);
    if (!token) return false;
    const start = doc.resolve(pos);
    let readOnlyContext = protectedText.some(s => s.includes(token) || token.includes(s));
    for (let i = start.depth; i > 0; i--) {
      if (start.node(i).type.name === 'blockquote') readOnlyContext = true;
    }
    let protectedBlock = false;
    node.descendants(child => {
      if (child.type.name === 'codeBlock' || child.marks.some(mark => mark.type.name === 'code')
        || (child.isLeaf && !child.isText && (child.type.name !== 'hardBreak' || name !== 'paragraph'))) protectedBlock = true;
    });
    // 隐藏内容与已显示内容有同文时，单靠全文的 includes 无法判断来源，宁可排除。
    const invisible = !visible.includes(token) || (readOnly && full.indexOf(token) !== full.lastIndexOf(token));
    const context = headings.filter(index => index !== undefined);
    if (kind === 'table_row' && header !== undefined) context.push(header);
    const contextCost = context.reduce((n, index) => n + rows[index].cost + 1, 0);
    const limit = contextCost < enhancedLimit / 2 ? enhancedLimit - contextCost : enhancedLimit;
    const unsafe = protectedBlock || invisible
      ? '含特殊结构或不可见文字，请手动核对' : invalid(text) ? '可能包含个人资料、链接或密钥，已排除' : '';
    const split = !unsafe && (kind === 'paragraph' || kind === 'list_item') && length(text) > limit;
    const parts = split ? splitParagraph(text, limit) : [{ text, offset: 0 }];
    for (const [i, part] of parts.entries()) {
      const cost = length(part.text);
      const unavailable = unsafe || (cost > enhancedLimit ? '没有安全的断句位置，请先手动拆分' : '');
      if (unavailable) skipped = true;
      const index = rows.length;
      if (!unavailable && kind === 'heading') headings.push(index);
      if (!unavailable && isHeader) header = index;
      rows.push({
        index, kind, context, text: unavailable ? '' : part.text, pos, node, cost, unavailable, readOnlyContext,
        offset: part.offset, part: parts.length > 1 ? (i + 1) + '/' + parts.length : '',
      });
    }
    return false;
  });
  return { doc, rows, skipped, readOnly };
}

// 章节标题和表头作为独立可见块，每批只计一次。明确取消的段落不能作为上下文再次附带。
export function bodyBatches(source: BodySource, done: number[] = [], omitted: number[] = []) {
  const excluded = new Set([...done, ...omitted]);
  const batches: number[][] = [];
  let indices: number[] = [];
  let used = 0;
  const add = (row: BodyRow) => {
    used += Number(indices.length > 0) + row.cost;
    indices.push(row.index);
  };
  for (const row of source.rows) {
    if (row.unavailable || excluded.has(row.index)) continue;
    const next = source.rows[row.index + 1];
    const pair = next && !next.unavailable && !excluded.has(next.index)
      && /^(?:Q|问)\s*[:：]/i.test(row.text) && /^(?:A|答)\s*[:：]/i.test(next.text)
      && row.cost + 1 + next.cost <= enhancedLimit;
    const needed = row.cost + (pair ? 1 + next.cost : 0);
    if (indices.length && (indices.length + (pair ? 2 : 1) > 24 || used + 1 + needed > enhancedLimit)) {
      batches.push(indices);
      indices = [];
      used = 0;
    }
    if (!indices.length) {
      for (const index of row.context) {
        if (!omitted.includes(index) && used + source.rows[index].cost + 1 + needed + Number(used > 0) <= enhancedLimit) {
          add(source.rows[index]);
        }
      }
    }
    add(row);
  }
  if (indices.length) batches.push(indices);
  return batches;
}

export function bodySelection(source: BodySource, indices: number[]) {
  const selected = new Set(indices);
  const rows = source.rows.filter(row => selected.has(row.index) && !row.unavailable);
  // 正文匹配、正文审校和第二步 SEO 均只读取勾选块的 text，路径不再暗含未勾选的标题。
  const blocks = rows.map(({ kind, text }, i) => ({ id: 'B' + (i + 1), kind, heading: '', text }));
  const partial = source.skipped || rows.length < source.rows.length;
  const excerpt = blocks.map(b => b.text).join('\n');
  const error = !rows.length ? '请选择至少一个可发送的正文段落。'
    : length(excerpt) > enhancedLimit || rows.length > 24 ? '每批最多 24 段、4000 字，请减少勾选。'
    : invalid(excerpt) ? '材料可能含有敏感信息，请检查所选段落。' : '';
  return { source, rows, blocks, excerpt, partial, error };
}
export type BodySelection = ReturnType<typeof bodySelection>;

// 只在用户选择了真实表头及其相邻数据行时保留列边界。不得从旧文章的扁平文案猜列。
export function tableLayouts(batch: BodySelection): TableLayout[] {
  const layouts: TableLayout[] = [];
  const tables = new Set(batch.rows.filter(row => row.kind === 'table_row')
    .map(row => batch.source.doc.resolve(row.pos).parent));
  for (const table of tables) {
    if (table.type.name !== 'table' || table.childCount < 2 || table.firstChild?.firstChild?.type.name !== 'tableHeader') continue;
    const columns = table.firstChild.childCount;
    if (columns < 2 || columns > 12) continue;
    let valid = true;
    table.forEach((row, _, i) => {
      if (row.childCount !== columns || (i > 0 && row.firstChild?.type.name === 'tableHeader')) valid = false;
      row.forEach(cell => {
        if (!cell.textContent.trim() || cell.textContent.includes(' / ') || cell.attrs.rowspan > 1 || cell.attrs.colspan > 1
          || cell.childCount !== 1 || !cell.firstChild?.isTextblock) valid = false;
      });
    });
    if (!valid) continue;
    const selected = batch.rows.flatMap((row, i) => {
      if (row.kind !== 'table_row') return [];
      const pos = batch.source.doc.resolve(row.pos);
      return pos.parent === table ? [{ index: pos.index(), id: batch.blocks[i].id }] : [];
    });
    if (selected.length < 2 || selected.some((row, i) => row.index !== i)) continue;
    layouts.push({ header_block_id: selected[0].id, row_block_ids: selected.slice(1).map(r => r.id), columns });
  }
  return layouts;
}

// 只拆当前已选的完整段落。问答、表格和标题与首段保持连续，不带回曾取消的上下文。
export function splitReview(batch: BodySelection) {
  const rows = batch.rows;
  let cut = 0;
  for (let i = 1; i < rows.length; i++) {
    const prev = rows[i - 1];
    const next = rows[i];
    if (prev.kind === 'heading' || (prev.kind === 'table_row' && next.kind === 'table_row')
      || (prev.kind === 'faq' && /^(?:A|答)\s*[:：]/i.test(next.text))) continue;
    if (!cut || Math.abs(2 * i - rows.length) < Math.abs(2 * cut - rows.length)) cut = i;
  }
  if (!cut) return;
  const head = rows.slice(0, cut).map(r => r.index);
  const context = rows[cut].context.filter(index => head.includes(index));
  const tail = [...context, ...rows.slice(cut).map(r => r.index)];
  if (tail.length >= rows.length) return;
  return { head, tail };
}

function rowOf(batch: BodySelection, finding: Pick<BodyFinding, 'block_id'>) {
  const index = batch.blocks.findIndex(b => b.id === finding.block_id);
  return batch.rows[index];
}

function within(row: BodyRow, before: string, span?: FactSpan) {
  if (!before || row.kind === 'table_row') return;
  if (span && !validSpan(row.text, span, before)) return;
  const index = span ? span.start_utf16 : row.text.indexOf(before);
  if (index < 0 || (!span && index !== row.text.lastIndexOf(before))) return;
  const offset = row.offset + index;
  const from = row.pos + 1 + offset;
  return { from, to: from + before.length, offset };
}

function locate(batch: BodySelection, finding: BodyFinding) {
  if (batch.source.readOnly) return;
  const row = rowOf(batch, finding);
  const { before, after } = finding;
  if (!row || !finding.replaceable || !before || !after || !after.trim() || before === after
    || length(before) > 300 || length(after) > 300 || invalid(after) || /[\r\n<>]/.test(after)
    || !['paragraph', 'list_item'].includes(row.kind)) return;
  if (finding.edit_kind && (row.readOnlyContext || !finding.span || finding.edit_kind === 'manual')) return;
  const range = within(row, before, finding.span);
  if (!range) return;
  const { offset } = range;
  const child = row.node.childAfter(offset);
  if (!child.node?.isText || offset + before.length > child.offset + child.node.nodeSize
    || child.node.marks.some(mark => ['link', 'code'].includes(mark.type.name))) return;
  if (batch.source.doc.textBetween(range.from, range.to) !== before) return;
  return { ...range, row, after, marks: child.node.marks };
}

export function canReplace(batch: BodySelection, finding: BodyFinding) {
  return !!locate(batch, finding);
}

// 表格行的发送文本用分隔符拼接，不能把其中的字符串下标当成文档位置。
// 只在服务端确认的列内定位，保留整行滚动作为无法对齐时的退路。
export function findingAnchor(row: BodyRow, quote: string, column?: number, span?: FactSpan) {
  if (row.kind !== 'table_row') return within(row, quote, span);
  if (!column || !Number.isInteger(column) || column < 2 || column > row.node.childCount || !quote) return;
  const cell = row.node.child(column - 1);
  if (cell.childCount !== 1 || !cell.firstChild?.isTextblock || cell.attrs.colspan > 1 || cell.attrs.rowspan > 1) return;
  const text = cell.textContent;
  const offset = text.indexOf(quote);
  if (offset < 0 || offset !== text.lastIndexOf(quote)) return;
  // 跳过行、单元格及文字块的起始位置，前序单元格按节点实际大小计。
  let from = row.pos + 3 + offset;
  for (let i = 0; i < column - 1; i++) from += row.node.child(i).nodeSize;
  return { from, to: from + quote.length };
}

export function scrollToFinding(editor: Editor, batch: BodySelection, finding: Pick<BodyFinding, 'block_id' | 'before' | 'span'>, column?: number) {
  if (editor.view.state.doc !== batch.source.doc) return;
  const row = rowOf(batch, finding);
  if (!row) return;
  const dom = editor.view.nodeDOM(row.pos);
  if (dom instanceof HTMLElement) dom.scrollIntoView({ block: 'center' });
  const range = findingAnchor(row, finding.before, column, finding.span);
  if (row.kind === 'table_row' && (!range || batch.source.doc.textBetween(range.from, range.to) !== finding.before)) return;
  const start = row.pos + 1 + row.offset;
  editor.chain().focus().setTextSelection(range
    ? { from: range.from, to: range.to }
    : { from: start, to: start + row.text.length }).scrollIntoView().run();
}

// 单一事务，任何一处不再匹配都拒绝整批。以文档对象身份防止撤销覆盖后续手改。
export function applyFindings(editor: Editor, batch: BodySelection, selected: BodyFinding[]) {
  if (editor.view.state.doc !== batch.source.doc || !selected.length) return;
  // 即使脱离选择控件调用，也必须让同段提醒和对应完整主句在一个事务中应用。
  if (selected.some(item => item.edit_kind === 'reminder' && (!item.depends_on || !selected.some(main =>
    main.edit_kind === 'full' && main.block_id === item.block_id && main.occurrence_id === item.depends_on)))) return;
  const ranges = selected.map(item => locate(batch, item)).filter(item => !!item);
  if (ranges.length !== selected.length) return;
  const { state } = editor.view;
  const tr = closeHistory(state.tr).setMeta('preventAutolink', true);
  const expected = new Map<BodyRow, string>();
  let end = Infinity;
  for (const range of ranges.sort((a, b) => b.from - a.from)) {
    if (range.to > end) return;
    tr.replaceWith(range.from, range.to, state.schema.text(range.after, range.marks));
    const text = expected.get(range.row) ?? range.row.text;
    const at = range.offset - range.row.offset;
    expected.set(range.row, text.slice(0, at) + range.after + text.slice(at + range.to - range.from));
    end = range.from;
  }
  if (selected.some(item => item.edit_kind)) {
    const excerpt = batch.rows.map(row => expected.get(row) ?? row.text).join('\n');
    if (length(excerpt) > enhancedLimit || invalid(excerpt)) return;
  }
  const inverse = tr.steps.map((step, i) => step.invert(tr.docs[i]!)).reverse();
  editor.view.dispatch(tr);
  const after = editor.view.state.doc;
  return {
    after,
    count: selected.length,
    // 替换后若断句位置移动，原勾选序号可能已指向别的材料。停在编辑器，不能沿旧序号发送。
    matches(next?: BodySelection) {
      return !!next && next.source.doc === after && !next.error && next.source.rows.length === batch.source.rows.length
        && next.rows.length === batch.rows.length && next.rows.every((row, i) => {
          const old = batch.rows[i];
          return old.index === row.index && old.kind === row.kind && row.text === (expected.get(old) ?? old.text)
            && row.pos + 1 + row.offset === tr.mapping.map(old.pos + 1 + old.offset, -1);
        });
    },
    undo() {
      if (editor.isDestroyed || editor.view.state.doc !== after) return false;
      const reverse = closeHistory(editor.view.state.tr).setMeta('preventAutolink', true);
      for (const step of inverse) reverse.step(step);
      editor.view.dispatch(reverse);
      return true;
    },
  };
}
