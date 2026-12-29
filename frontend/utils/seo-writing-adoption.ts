import type { WritingTask } from '~/composables/useWritingTask';

/** 新稿仅接受长度符合约定的单行纯文本。 */
function validText(text: string, limit: number) {
  return typeof text === 'string' && !!text.trim() && !/[<>\r\n]/.test(text) && Array.from(text).length <= limit;
}

/** 允许将已生成但未通过审校的新稿作为手工稿填入。 */
export function manualCandidate(task: WritingTask) {
  return !task.body_approved && ['failed', 'needs_review'].includes(task.state)
    && ['review', 'revise', 'recheck'].includes(task.stage) && validText(task.article_title ?? '', 255)
    && !!task.blocks?.length && task.blocks.length <= 24 && task.blocks.every((block, i) => block.id === 'B' + (i + 1)
      && ['paragraph', 'heading', 'list_item'].includes(block.kind) && validText(block.text, 4000));
}
