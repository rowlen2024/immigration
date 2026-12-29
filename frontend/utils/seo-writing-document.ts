import type { Editor } from '@tiptap/core';
import type { WritingBlock } from '~/composables/useWritingTask';
import { closeHistory } from '@tiptap/pm/history';
import { Fragment, Slice, type Node as PMNode } from '@tiptap/pm/model';
import { ReplaceStep } from '@tiptap/pm/transform';
import { redact, sensitive, unmaskedContact } from './seo-input';

/** 新稿不能把敏感信息或未经处理的标记写入编辑器。 */
function unsafe(text: string) {
  return sensitive(text) || unmaskedContact(text) || redact(text) !== text.replace(/\s+/g, ' ').trim()
    || /[\p{Cf}\p{Cs}\u0000-\u0008\u000b-\u001f\u007f]|<[^>]+>/u.test(text);
}

// 空白编辑器也必须没有图片、附件、空表格或旧稿遗留的标记。新稿只按节点白名单构造。
export function emptyWritingDocument(editor: Editor, html: string) {
  const { doc } = editor.view.state;
  if (!editor.isEditable || !doc.eq(doc.type.createAndFill()!)) return false;
  if (!html || html === editor.getHTML()) return true;
  // 仅比较空白编辑器实际产生的节点，避免覆盖编辑器无法识别的原始内容。
  const original = document.createElement('template');
  original.innerHTML = html;
  /** 以当前编辑器的空文档作为比较基准。 */
  const empty = document.createElement('template');
  empty.innerHTML = editor.getHTML();
  return original.content.isEqualNode(empty.content);
}

/** 一次性填入新稿，只有文档未继续编辑时允许整稿撤销。 */
export function insertWritingDocument(editor: Editor, html: string, blocks: WritingBlock[]) {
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
      || Array.from(text).length > 4000 || unsafe(text)) return;
    if (kind !== 'list_item') flush();
    const paragraph = schema.nodes.paragraph.createChecked(null, schema.text(text));
    if (kind === 'list_item') items.push(schema.nodes.listItem.createChecked(null, paragraph));
    else if (kind === 'heading') nodes.push(schema.nodes.heading.createChecked({ level: 2 }, schema.text(text)));
    else if (kind === 'paragraph') nodes.push(paragraph);
    else return;
  }
  flush();
  /** 用一次可逆的替换填入整份新稿。 */
  const step = new ReplaceStep(0, doc.content.size, new Slice(Fragment.fromArray(nodes), 0, 0));
  /** 分隔编辑器撤销记录，避免自动链接改变新稿内容。 */
  const tr = closeHistory(editor.view.state.tr).setMeta('preventAutolink', true);
  if (tr.maybeStep(step).failed || unsafe(tr.doc.textContent)) return;
  editor.view.dispatch(tr);
  if (editor.view.state.doc !== tr.doc) return;
  return {
    /** 撤销仅恢复本次新稿写入前的空白文档。 */
    undo() {
      if (editor.isDestroyed || !editor.isEditable || editor.view.state.doc !== tr.doc) return false;
      const reverse = closeHistory(editor.view.state.tr).setMeta('preventAutolink', true);
      if (reverse.maybeStep(step.invert(doc)).failed || !reverse.doc.eq(doc)) return false;
      editor.view.dispatch(reverse);
      return editor.view.state.doc.eq(doc);
    },
  };
}
