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

/** 工作台交接的审核或修订材料，交接本身不授权模型调用。 */
export interface RevisionRequest {
  /** 审核原文、按意见交给 AI 修订或手动修订。 */
  action: 'audit' | 'ai' | 'manual';
  /** 需要解决的审核问题。 */
  issues: string;
  /** 审核人给出的修改意见。 */
  opinion: string;
  /** 仅用于辅助检索和写作的公开资料，不充当复审凭证。 */
  references: string;
}

/** 复审未通过时，保留具体问题位置以便下一轮修订逐条核对。 */
export function reviewProblems(task: WritingTask) {
  const unresolved = (task.checks || []).filter(check => !['context', 'supported'].includes(check.status));
  return [...new Set([task.reason, ...(task.issues || []), ...unresolved.map(check => check.ref + ' ' + check.reason)])]
    .filter(Boolean).join('\n');
}

/** 只转交检索线索和适用范围，正式依据由新任务在服务端重新检索。 */
export function reviewReferences(task: WritingTask) {
  return (task.evidence || []).map(item => [
    item.title + ' v' + item.version, item.jurisdiction, item.program, item.topic, item.subject_type,
    item.event_type, item.conclusion, item.conditions, item.exceptions,
  ].filter(Boolean).join(' · ')).join('\n');
}

/** 交接任务结果和预填修订材料互斥，只有前者可进入采用流程。 */
type Offer = {
  /** 既有任务只用于预览、复验和采用。 */
  task: WritingTask;
} | {
  /** 新的修订请求不提供采用凭证。 */
  request: RevisionRequest;
};

/** 同次编辑器导航携带的页面版本与会话约束。 */
type Transfer = Offer & {
  /** 本次导航的页面编号。 */
  pageId: number;
  /** 核对正文是否仍与打开时一致。 */
  originalHTML: string;
  /** 审核时的底稿版本。 */
  baseRevision: string;
  /** 交接过期的毫秒时间戳。 */
  expires: number;
  /** 验证创建交接的登录会话。 */
  valid: () => boolean;
  /** 撤销待领取的交接和定时器。 */
  clear: () => void;
};

let pending: Transfer | undefined;

// 和 useSeoHandoff 同次导航使用。正文只在本浏览器内存暂存，不随路由、服务端状态或本地缓存传递。
export function setWritingHandoff(pageId: number, task: WritingTask, originalHTML: string, baseRevision: string) {
  if (!task.blocks?.length) {
    pending?.clear();
    return;
  }
  stageOffer(pageId, originalHTML, baseRevision, { task: JSON.parse(JSON.stringify(task)) });
}

/** 将修订要求交给同次导航的编辑器，用户核对材料和预算后才执行。 */
export function setRevisionHandoff(pageId: number, originalHTML: string, baseRevision: string, request: RevisionRequest) {
  stageOffer(pageId, originalHTML, baseRevision, {
    request: { ...request },
  });
}

/** 所有交接沿用同一个会话、单次消费和三十秒过期机制。 */
function stageOffer(pageId: number, originalHTML: string, baseRevision: string, offer: Offer) {
  if (!import.meta.client) return;
  pending?.clear();
  const auth = useAdminSeoSession();
  const session = auth.session.value;
  if (!auth.valid(session) || !pageId || !baseRevision) return;
  const scope = effectScope(true);
  const clear = () => {
    if (pending?.clear === clear) pending = undefined;
    window.clearTimeout(timer);
    scope.stop();
  };
  const timer = window.setTimeout(clear, 30000);
  pending = {
    ...offer,
    pageId,
    originalHTML,
    baseRevision,
    clear,
    expires: Date.now() + 30000,
    valid: () => auth.valid(session),
  };
  scope.run(() => watch(auth.session, clear, { flush: 'sync' }));
}

export function takeWritingHandoff() {
  const entry = pending;
  entry?.clear();
  if (entry && Date.now() < entry.expires && entry.valid()) return entry;
}
