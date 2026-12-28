import type { Editor } from '@tiptap/core';
import { Table } from '@tiptap/extension-table';
import { closeHistory } from '@tiptap/pm/history';
import { Fragment, Slice, type Node as PMNode } from '@tiptap/pm/model';
import { ReplaceStep } from '@tiptap/pm/transform';
import { bodyBatches, bodySelection, readBody, tableLayouts, type BodyKind, type BodySource } from './seo-body';
import { enhancedLimit, redact, sensitive, unmaskedContact } from './seo-input';

type Row = BodySource['rows'][number];
interface Block {
  readonly id: string;
  readonly kind: BodyKind;
  readonly text: string;
  readonly readOnly: boolean;
  readonly tableHeader?: string;
}
interface Batch {
  readonly context: readonly Block[];
  readonly blocks: readonly Block[];
}

// 仅供编辑器内组装已审核的候选稿。上下文重复出现时不算第二次覆盖，也不能再改一次。
interface BatchReview {
  covered: string[];
  edits: { ids: string[]; after: string[] }[];
}

let snapshotNumber = 0;

function unsafe(text: string) {
  return sensitive(text) || unmaskedContact(text) || redact(text) !== text.replace(/\s+/g, ' ').trim()
    || /[\p{Cf}\p{Cs}\u0000-\u0008\u000b-\u001f\u007f]|<[^>]+>/u.test(text);
}

function editable(row: Row, rows: Row[]) {
  const { node, kind } = row;
  if (row.unavailable || row.readOnlyContext || kind === 'faq' || kind === 'table_row'
    || (kind === 'heading' && ![2, 3].includes(node.attrs.level))
    || /^(?:[QA]|问|答)\s*[:：]/im.test(row.text.trimStart())
    || [row.index, ...row.context].some(i => rows[i].kind === 'heading'
      && /常见问题|常见问答|FAQ/i.test(rows[i].text))) return false;
  // 单一文字节点可以原样继承标记。链接、行内代码及混排格式不做跨节点猜测。
  return node.childCount === 1 && node.firstChild?.isText === true
    && !node.firstChild.marks.some(mark => mark.type.name === 'link' || mark.type.name === 'code');
}

// 只在离线比对副本中对齐编辑器序列化产生的差异，不改原稿或编辑器文档。
function normalizeSourceMarkup(content: DocumentFragment, layoutNotes: string[]) {
  // 仅折叠正文顶层紧邻块级元素的排版缩进，不能删除行内元素或相邻图片间的空格。
  const block = (node: ChildNode | null) => !!node && /^(P|H[123]|UL|OL|BLOCKQUOTE|TABLE)$/.test(node.nodeName);
  for (const node of Array.from(content.childNodes)) {
    if (node instanceof Text && /^[ \r\n\t]+$/.test(node.data)
      && (block(node.previousSibling) || block(node.nextSibling))) node.remove();
  }
  // 只展开段内无属性的纯文字或加粗文字包裹，不透传未知属性，保留字间空白。
  for (const span of content.querySelectorAll('p > span, h1 > span, h2 > span, h3 > span')) {
    if (span.hasAttributes() || !span.childNodes.length || Array.from(span.childNodes).some(child =>
      !(child instanceof Text) && !(child instanceof HTMLElement && child.tagName === 'STRONG'
        && !child.hasAttributes() && !child.childElementCount))) continue;
    const parent = span.parentNode!;
    while (span.firstChild) parent.insertBefore(span.firstChild, span);
    span.remove();
  }
  // 合并拆除包裹后相邻的文本节点。只处理已知样式的末尾分号。
  content.normalize();
  for (const span of content.querySelectorAll('span[style]')) {
    const style = span.getAttribute('style')!;
    if (/^color:[^;]+$/.test(style)) span.setAttribute('style', style + ';');
  }
  for (const paragraph of content.children) {
    if (paragraph.tagName !== 'P' || paragraph.hasAttributes()) continue;
    let first = paragraph.firstChild;
    // 普通段首的半角空格会被折叠，词间空格及不换行空格必须保留。
    if (first instanceof HTMLElement && first.tagName === 'STRONG' && !first.hasAttributes()) first = first.firstChild;
    if (first instanceof Text && first.data.startsWith(' ')) {
      first.data = first.data.replace(/^ +/, '');
      if (!first.data) first.remove();
    }
  }
  for (const cell of content.querySelectorAll('th,td')) {
    for (const name of ['rowspan', 'colspan']) {
      if (!cell.hasAttribute(name)) cell.setAttribute(name, '1');
    }
    const style = cell.getAttribute('style');
    if (style && /^text-align: (left|right|center|justify)$/.test(style)) cell.setAttribute('style', style + ';');
  }
  // 仅为未设宽度的普通表格构造 Tiptap 默认列组，再逐节点严格比对。
  // 已设列宽、合并、列组、表头类型以及默认值以外的布局差异均不在此忽略。
  const width = Table.options.cellMinWidth;
  for (const [index, table] of content.querySelectorAll('table').entries()) {
    const columns = table.rows[0]?.cells.length;
    if (!columns || columns > 12 || table.hasAttributes() || table.children.length !== 1
      || table.firstElementChild?.tagName !== 'TBODY'
      || table.querySelector('table,[width],[colwidth],[rowspan]:not([rowspan="1"]),[colspan]:not([colspan="1"])')
      || Array.from(table.rows).some(row => row.cells.length !== columns)) continue;
    const group = content.ownerDocument.createElement('colgroup');
    for (let i = 0; i < columns; i++) {
      const col = content.ownerDocument.createElement('col');
      col.setAttribute('style', 'min-width: ' + width + 'px;');
      group.append(col);
    }
    table.setAttribute('style', 'min-width: ' + width * columns + 'px;');
    table.prepend(group);
    layoutNotes.push('第 ' + (index + 1) + ' 张表原稿未设宽度，编辑器设为最小 ' + width * columns
      + 'px（' + columns + ' 列，每列最小 ' + width + 'px）。修改正文前请核对排版。');
  }
}

function markupProblem(html: string, rendered: string, layoutNotes: string[]) {
  if (html === rendered) return '';
  const before = document.createElement('template');
  const after = document.createElement('template');
  before.innerHTML = html;
  after.innerHTML = rendered;
  if (before.content.isEqualNode(after.content)) return '';
  normalizeSourceMarkup(before.content, layoutNotes);
  if (before.content.isEqualNode(after.content)) return '';
  // 不回显可能含个人资料的地址、属性值或隐藏文字。
  for (const [selector, label] of [['img', '张图片的地址、尺寸或属性'], ['a', '个链接的目标、文字或属性'],
    ['table', '张表的列宽、表头或单元格']]) {
    const a = before.content.querySelectorAll(selector);
    const b = after.content.querySelectorAll(selector);
    for (let i = 0; i < Math.max(a.length, b.length); i++) {
      if (selector === 'table' && a[i]?.querySelector('thead') && b[i] && !b[i].querySelector('thead')) {
        return '第 ' + (i + 1) + ' 张表的独立表头分区会并入表体，无法原样保留。如只需核查政策，请使用 AI 政策纠错。';
      }
      if (!a[i]?.isEqualNode(b[i] || null)) return '请核对第 ' + (i + 1) + ' ' + label + '，编辑器无法原样保留。';
    }
  }
  const a = before.content.childNodes;
  const b = after.content.childNodes;
  let i = 0;
  while (a[i]?.isEqualNode(b[i] || null)) i++;
  return '编辑器无法完整保留原稿结构，请从第 ' + (i + 1) + ' 个正文节点核对文字、样式和可见性。';
}

function replacement(doc: PMNode, rows: Row[], after: string[]) {
  const first = rows[0];
  const last = rows[rows.length - 1];
  const { schema } = doc.type;
  if (rows.length === 1 && after.length === 1) {
    if (first.text === after[0]) return;
    const from = first.pos + 1 + first.offset;
    const to = from + first.text.length;
    if (doc.textBetween(from, to) !== first.text) return;
    const text = schema.text(after[0], first.node.firstChild!.marks);
    return new ReplaceStep(from, to, new Slice(Fragment.from(text), 0, 0));
  }

  // 只有同批、顶层、实际相邻的无格式整段才能拆分或合并。不能跨图片、空段、列表或章节。
  const paragraph = schema.nodes.paragraph.create();
  let end = first.pos;
  for (const row of rows) {
    if (row.pos !== end || row.part || row.kind !== 'paragraph' || !row.node.sameMarkup(paragraph)
      || row.node.firstChild!.marks.length || doc.resolve(row.pos).depth !== 0) return;
    end += row.node.nodeSize;
  }
  if (rows.length === after.length && rows.every((row, i) => row.text === after[i])) return;
  const nodes = after.map(text => paragraph.copy(Fragment.from(schema.text(text))));
  return new ReplaceStep(first.pos, last.pos + last.node.nodeSize, new Slice(Fragment.fromArray(nodes), 0, 0));
}

function transact(editor: Editor, doc: PMNode, steps: ReplaceStep[]) {
  const current = (expected: PMNode) => !editor.isDestroyed && editor.isEditable && editor.view.state.doc === expected;
  if (!current(doc)) return;
  // 所有位置以初始文档计，从后往前生成同一笔事务。重叠、重复或无法落位时绝不派发。
  const tr = closeHistory(editor.view.state.tr).setMeta('preventAutolink', true);
  let end = doc.content.size;
  for (const step of steps.sort((a, b) => b.from - a.from)) {
    if (step.to > end || tr.maybeStep(step).failed) return;
    end = step.from;
  }
  if (unsafe(tr.doc.textContent) || !current(doc)) return;
  const inverse = tr.steps.map((step, i) => step.invert(tr.docs[i]!)).reverse();
  editor.view.dispatch(tr);
  const after = editor.view.state.doc;
  if (after !== tr.doc) return;
  return {
    undo() {
      if (!current(after)) return false;
      const reverse = closeHistory(editor.view.state.tr).setMeta('preventAutolink', true);
      for (const step of inverse) if (reverse.maybeStep(step).failed) return false;
      if (!reverse.doc.eq(doc)) return false;
      editor.view.dispatch(reverse);
      return editor.view.state.doc.eq(doc);
    },
  };
}

// 空白编辑器也必须没有图片、附件、空表格或旧稿遗留的标记。新稿只按节点白名单构造。
export function emptyWritingDocument(editor: Editor, html: string) {
  const { doc } = editor.view.state;
  return editor.isEditable && doc.eq(doc.type.createAndFill()!) && (!html || !markupProblem(html, editor.getHTML(), []));
}

export function insertWritingDocument(editor: Editor, html: string, blocks: { kind: BodyKind; text: string }[]) {
  if (!emptyWritingDocument(editor, html) || !blocks.length || blocks.length > 24) return;
  const { doc } = editor.view.state;
  const { schema } = doc.type;
  const nodes: PMNode[] = [];
  let items: PMNode[] = [];
  const flush = () => {
    if (items.length) nodes.push(schema.nodes.bulletList.createChecked(null, items));
    items = [];
  };
  for (const { kind, text } of blocks) {
    if (typeof text !== 'string' || !text.trim() || /[<>\r\n]/.test(text)
      || Array.from(text).length > enhancedLimit || unsafe(text)) return;
    if (kind !== 'list_item') flush();
    const paragraph = schema.nodes.paragraph.createChecked(null, schema.text(text));
    if (kind === 'list_item') items.push(schema.nodes.listItem.createChecked(null, paragraph));
    else if (kind === 'heading') nodes.push(schema.nodes.heading.createChecked({ level: 2 }, schema.text(text)));
    else if (kind === 'paragraph') nodes.push(paragraph);
    else return;
  }
  flush();
  return transact(editor, doc, [new ReplaceStep(0, doc.content.size, new Slice(Fragment.fromArray(nodes), 0, 0))]);
}

// 只把 batches 交给后续的纯文本适配层。节点、原始 HTML、偏移及逆操作均留在当前闭包中。
export function captureWritingDocument(editor: Editor, html: string) {
  const source = readBody(editor, html);
  const { doc, rows } = source;
  const prefix = 'W' + ++snapshotNumber + '.';
  const id = (row: Row) => prefix + (row.index + 1);
  const reasons = new Set<string>();
  const batches: Batch[] = [];
  const targets = new Map<string, Row>();
  const received = new Set<number>();
  const current = () => !editor.isDestroyed && editor.isEditable && editor.view.state.doc === doc;
  const layoutNotes: string[] = [];
  const problem = markupProblem(html, editor.getHTML(), layoutNotes);
  const blocked = source.readOnly || !!problem;
  if (problem) reasons.add(problem);
  if (source.readOnly) reasons.add('编辑器与原稿的可见文字不一致，请核对隐藏内容。');
  if (!rows.length) reasons.add('没有可审校的正文。');
  if (source.skipped) reasons.add('部分内容无法安全读取或分段。');
  const omitted = rows.filter(row => row.unavailable).map(row =>
    Object.freeze({ id: id(row), reason: row.unavailable }));
  const represented = new Set(rows.map(row => row.pos));
  let preservedMedia = 0;
  doc.descendants((node, pos) => {
    if (represented.has(pos)) return false;
    // ProseMirror 的文字叶节点也属于 atom，纯空白占位行不包含待审文字。
    if (node.isText && !node.textContent.trim()) return false;
    if (node.type.name === 'image' || node.type.name === 'youtube') {
      preservedMedia++;
      return false;
    }
    if ((node.isTextblock && node.textContent.trim()) || node.isAtom) {
      reasons.add('有未识别的文本或嵌入结构，已保留原稿。');
      return false;
    }
  });

  // 跨批时仍使用原表头的全局编号。不能确定列边界的合并单元格不参与整稿采用。
  const headers = new Map<number, string>();
  const headerFixes: { number: number; preview: string; apply: () => boolean }[] = [];
  const tableRows = rows.filter(row => row.kind === 'table_row' && !row.unavailable);
  const layouts = tableLayouts(source, tableRows, (number, reason, first) => {
    reasons.add('第 ' + number + ' 张表' + reason);
    if (blocked || !first || unsafe(first.node.textContent)) return;
    // 仅在编辑明确确认后，将原首行各格的类型改成表头。位置、内容、对齐和宽度保留。
    headerFixes.push({ number, preview: first.text, apply() {
      if (!current()) return false;
      const tr = closeHistory(editor.view.state.tr);
      first.node.forEach((cell, offset) => {
        tr.setNodeMarkup(first.pos + 1 + offset, doc.type.schema.nodes.tableHeader, cell.attrs, cell.marks);
      });
      editor.view.dispatch(tr);
      return editor.view.state.doc === tr.doc;
    } });
  });
  for (const table of layouts) {
    const head = id(table[0]);
    for (const row of table) headers.set(row.index, head);
  }
  if (headers.size !== tableRows.length && !reasons.size) reasons.add('部分表格无法确定列边界或对应表头。');

  // 文字跨段或在原文中已经被切开时，仍须先整体排查，再按单批材料复验。
  const privateText = unsafe(doc.textContent);
  if (privateText) reasons.add('正文可能包含联系方式、个人资料或密钥。');
  if (!blocked && !privateText) {
    for (const indices of bodyBatches(source)) {
      const batch = bodySelection(source, indices);
      if (batch.error) {
        reasons.add(batch.error);
        continue;
      }
      const blocks: Block[] = [];
      const context: Block[] = [];
      for (const row of batch.rows) {
        const repeated = received.has(row.index);
        const block = Object.freeze({
          id: id(row), kind: row.kind, text: row.text, readOnly: repeated || !editable(row, rows),
          ...(headers.has(row.index) ? { tableHeader: headers.get(row.index) } : {}),
        });
        if (repeated) {
          context.push(block);
          continue;
        }
        if (row.context.some(index => !indices.includes(index))) reasons.add('本批无法保留完整的章节或表头。');
        if (!block.readOnly) targets.set(block.id, row);
        blocks.push(block);
        received.add(row.index);
      }
      batches.push(Object.freeze({ context: Object.freeze(context), blocks: Object.freeze(blocks) }));
    }
  }
  const coverage = Object.freeze({
    total: rows.length, included: received.size, readOnly: received.size - targets.size, preservedMedia,
    ...(!blocked && layoutNotes.length ? { layoutNotes: Object.freeze(layoutNotes) } : {}),
    omitted: Object.freeze(omitted), reasons: Object.freeze([...reasons]),
    complete: !reasons.size && received.size === rows.length,
  });

  function apply(reviews: BatchReview[]) {
    if (!current() || !coverage.complete || !Array.isArray(reviews) || reviews.length !== batches.length) return;
    const steps: ReplaceStep[] = [];
    for (const [i, batch] of batches.entries()) {
      const review = reviews[i];
      if (!Array.isArray(review?.covered) || review.covered.length !== batch.blocks.length
        || batch.blocks.some((b, j) => review.covered[j] !== b.id) || !Array.isArray(review.edits)
        || review.edits.length > batch.blocks.length) return;
      for (const edit of review.edits) {
        const { ids, after } = edit || {};
        if (!Array.isArray(ids) || !ids.length || ids.length > batch.blocks.length
          || !Array.isArray(after) || !after.length || after.length > 24) return;
        const start = review.covered.indexOf(ids[0]);
        if (start < 0) return;
        const originals: Row[] = [];
        for (const key of ids) {
          const row = targets.get(key);
          if (!row || review.covered[start + originals.length] !== key) return;
          originals.push(row);
        }
        for (const text of after) {
          if (typeof text !== 'string' || !text.trim() || /[<>\r\n]/.test(text)
            || Array.from(text).length > enhancedLimit || unsafe(text)) return;
        }
        const step = replacement(doc, originals, after);
        if (!step) return;
        steps.push(step);
      }
    }
    if (!steps.length) return;
    return transact(editor, doc, steps);
  }
  return Object.freeze({ batches: Object.freeze(batches), coverage, headerFixes: Object.freeze(headerFixes), current, apply });
}
