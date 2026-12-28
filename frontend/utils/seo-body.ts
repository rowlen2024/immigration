import type { Editor } from '@tiptap/core';
import type { Node as PMNode } from '@tiptap/pm/model';
import { enhancedLimit, redact, sensitive, unmaskedContact, visibleContent } from './seo-input';

export type BodyKind = 'paragraph' | 'list_item' | 'heading' | 'table_row' | 'faq';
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

// 章节标题和表头作为独立可见块，每批只计一次。
export function bodyBatches(source: BodySource) {
  const batches: number[][] = [];
  let indices: number[] = [];
  let used = 0;
  const add = (row: BodyRow) => {
    used += Number(indices.length > 0) + row.cost;
    indices.push(row.index);
  };
  for (const row of source.rows) {
    if (row.unavailable) continue;
    const next = source.rows[row.index + 1];
    const pair = next && !next.unavailable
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
        if (used + source.rows[index].cost + 1 + needed + Number(used > 0) <= enhancedLimit) {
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
  const excerpt = rows.map(row => row.text).join('\n');
  const error = !rows.length ? '请选择至少一个可发送的正文段落。'
    : length(excerpt) > enhancedLimit || rows.length > 24 ? '每批最多 24 段、4000 字，请减少勾选。'
    : invalid(excerpt) ? '材料可能含有敏感信息，请检查所选段落。' : '';
  return { rows, error };
}

// 先检查每一格，再判断能否把首行显式改成表头。混合表头、跨列、空格子都不能猜测。
function tableProblem(table: PMNode) {
  if (table.childCount < 2) return '至少需要表头和一行数据。';
  const columns = table.firstChild!.childCount;
  if (columns < 2 || columns > 12) return '需要 2 至 12 列。';
  for (let i = 0; i < table.childCount; i++) {
    const row = table.child(i);
    const location = '第 ' + (i + 1) + ' 行';
    if (row.childCount !== columns) return location + '与首行列数不同，请检查合并单元格。';
    for (let j = 0; j < columns; j++) {
      const cell = row.child(j);
      const at = location + '第 ' + (j + 1) + ' 列';
      if (cell.attrs.rowspan !== 1 || cell.attrs.colspan !== 1) return at + '存在合并单元格。';
      if (!cell.textContent.trim() || cell.textContent.includes(' / ')
        || cell.childCount !== 1 || !cell.firstChild?.isTextblock) return at + '无法读取成单段非空文字。';
      if (i && cell.type.name !== 'tableCell') return at + '为表头，数据行应全部使用普通单元格。';
      if (!i && cell.type !== row.firstChild!.type) return at + '与首列类型不同，首行应全部使用表头。';
    }
  }
  return '';
}

// 只在用户选择了真实表头及其相邻数据行时保留列边界。不得从旧文章的扁平文案猜列。
export function tableLayouts(source: BodySource, rows: BodyRow[],
  report?: (number: number, reason: string, convertible?: BodyRow) => void): BodyRow[][] {
  const layouts: BodyRow[][] = [];
  const available = new Map(rows.map(row => [row.pos, row]));
  let number = 0;
  source.doc.descendants((table, pos) => {
    if (table.type.name !== 'table') return;
    number++;
    const problem = tableProblem(table);
    if (problem) {
      report?.(number, problem);
      return false;
    }
    if (table.firstChild!.firstChild!.type.name !== 'tableHeader') {
      report?.(number, '首行是普通单元格，请核对后设为表头。', available.get(pos + 1));
      return false;
    }
    const selected: BodyRow[] = [];
    table.forEach((_, offset) => {
      const row = available.get(pos + 1 + offset);
      if (row) selected.push(row);
    });
    if (selected.length !== table.childCount) report?.(number, '部分行未能安全读取，请核对未覆盖位置。');
    else layouts.push(selected);
    return false;
  });
  return layouts;
}
