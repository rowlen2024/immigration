import type { WritingBlock, WritingTask } from '~/composables/useWritingTask';
import { enhancedLimit } from './seo-input';

/** 判断返回的正文能否逐块对应本次送出的原稿。只读块和手动复审稿必须原样返回。 */
export function matchesWritingBlocks(task: WritingTask, original: WritingBlock[], unchanged = false) {
  const blocks = task.blocks;
  return !!blocks?.length && blocks.length === original.length && blocks.every((block, i) => {
    const row = original[i];
    return block.id === row.id && block.kind === row.kind
      && (unchanged || row.read_only ? block.text === row.text : validText(block.text, enhancedLimit));
  });
}

function validText(text: string, limit: number) {
  return typeof text === 'string' && !!text.trim() && !/[<>\r\n]/.test(text) && Array.from(text).length <= limit;
}

/** 仅判断人工填回的范围，不授予审核凭证。新稿没有原文批次。 */
export function manualCandidate(task: WritingTask, parts: WritingBlock[][]) {
  const blocks = task.blocks;
  if (task.body_approved !== false || !blocks?.length || !task.task_id || !task.revision
    || !['failed', 'needs_review'].includes(task.state) || !Number.isInteger(task.part) || task.part < 1) return null;

  if (task.stage === 'optimize') {
    // part 是失败的批次。只接受此前所有完整批次，不能根据返回块数猜测截断位置。
    const completed = task.part - 1;
    if (task.state !== 'failed' || completed < 1 || task.part > parts.length
      || !matchesWritingBlocks(task, parts.slice(0, completed).flat())) return null;
    return { kind: 'partial' as const, completed };
  }

  if (!['review', 'revise', 'recheck'].includes(task.stage) || task.part > Math.max(1, parts.length)
    || !validText(task.article_title ?? '', 255)) return null;
  const valid = parts.length ? matchesWritingBlocks(task, parts.flat())
    : blocks.length <= 24 && blocks.every((block, i) => block.id === 'B' + (i + 1)
      && ['paragraph', 'heading', 'list_item'].includes(block.kind) && validText(block.text, enhancedLimit));
  return valid ? { kind: 'candidate' as const, completed: parts.length || 1 } : null;
}
