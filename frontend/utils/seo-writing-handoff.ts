import { Editor } from '@tiptap/core';
import { Blockquote } from '@tiptap/extension-blockquote';
import { Bold } from '@tiptap/extension-bold';
import { BulletList } from '@tiptap/extension-bullet-list';
import { Code } from '@tiptap/extension-code';
import { Document } from '@tiptap/extension-document';
import { HardBreak } from '@tiptap/extension-hard-break';
import { Heading } from '@tiptap/extension-heading';
import { Italic } from '@tiptap/extension-italic';
import { Link } from '@tiptap/extension-link';
import { ListItem } from '@tiptap/extension-list-item';
import { OrderedList } from '@tiptap/extension-ordered-list';
import { Paragraph } from '@tiptap/extension-paragraph';
import { Text } from '@tiptap/extension-text';
import { Table, TableRow, TableCell, TableHeader } from '@tiptap/extension-table';
import { Image } from '@tiptap/extension-image';
import { TextStyle, Color } from '@tiptap/extension-text-style';
import { Highlight } from '@tiptap/extension-highlight';
import { TextAlign } from '@tiptap/extension-text-align';
import { Youtube } from '@tiptap/extension-youtube';
import { Underline } from '@tiptap/extension-underline';
import { effectScope, watch } from 'vue';
import { useAdminSeoSession } from '~/composables/useAuth';
import type { WritingBlock, WritingTask } from '~/composables/useWritingTask';
import { linkRelAttrs } from './internal-link';
import { captureWritingDocument } from './seo-writing-document';

export function writingParts(source: ReturnType<typeof captureWritingDocument>): WritingBlock[][] {
  return source.batches.map(batch => batch.blocks.map(block => ({
    id: block.id, kind: block.kind, text: block.text, read_only: block.readOnly,
    ...(block.tableHeader ? { table_header: block.tableHeader } : {}),
  })));
}

// 工作台只读取未挂载的文档。无法按正文编辑器规则保真往返的旧稿由快照标为不完整。
export function captureWritingHTML(html: string) {
  const editor = new Editor({
    element: null,
    content: html,
    extensions: [
      Document, Paragraph, Text, Bold, Italic, Blockquote, BulletList, OrderedList, ListItem,
      Code, HardBreak, Underline, Table, TableRow, TableCell, TableHeader, Image, TextStyle, Color,
      Highlight.configure({ multicolor: true }), TextAlign.configure({ types: ['heading', 'paragraph'] }),
      Youtube.configure({ controls: true }),
      Heading.extend({ addAttributes() { return { ...this.parent?.(), id: { default: null } }; } }),
      Link.extend({
        addAttributes() { return { ...this.parent?.(), id: { default: null } }; },
        renderHTML(args) {
          const attrs = args.HTMLAttributes;
          return this.parent!({ ...args, HTMLAttributes: { ...attrs, ...linkRelAttrs(attrs.href, attrs) } });
        },
      }).configure({ HTMLAttributes: { target: null, rel: null } }),
    ],
  });
  try {
    const source = captureWritingDocument(editor, html);
    return { parts: writingParts(source), coverage: source.coverage };
  } finally {
    editor.destroy();
  }
}

interface Transfer {
  pageId: number;
  task: WritingTask;
  originalHTML: string;
  baseRevision: string;
  expires: number;
  valid: () => boolean;
  clear: () => void;
}

let pending: Transfer | undefined;

// 和 useSeoHandoff 同次导航使用。正文只在本浏览器内存暂存，不随路由、服务端状态或本地缓存传递。
export function setWritingHandoff(pageId: number, task: WritingTask, originalHTML: string, baseRevision: string) {
  if (!import.meta.client) return;
  pending?.clear();
  const auth = useAdminSeoSession();
  const session = auth.session.value;
  if (!auth.valid(session) || !pageId || !baseRevision || !task.blocks?.length) return;
  const scope = effectScope(true);
  const clear = () => {
    if (pending?.clear === clear) pending = undefined;
    window.clearTimeout(timer);
    scope.stop();
  };
  const timer = window.setTimeout(clear, 30000);
  pending = {
    pageId, task: JSON.parse(JSON.stringify(task)), originalHTML, baseRevision, clear,
    expires: Date.now() + 30000, valid: () => auth.valid(session),
  };
  scope.run(() => watch(auth.session, clear, { flush: 'sync' }));
}

export function takeWritingHandoff() {
  const entry = pending;
  entry?.clear();
  if (entry && Date.now() < entry.expires && entry.valid()) return entry;
}
