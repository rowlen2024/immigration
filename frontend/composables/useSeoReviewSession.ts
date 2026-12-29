import type { AuditRow } from '~/utils/seo-audit';
import type { SeoFields, SeoInput, SeoResult } from '~/utils/seo-input';
import type { ReviewNote } from '~/utils/seo-review';

type Phase = 'ready' | 'sending' | 'done' | 'error' | 'stale' | 'ignored' | 'kept' | 'opened' | 'saved';
/** 一条待生成或已返回的搜索文案。 */
export interface Entry {
  /** 在列表中选中的记录和版本。 */
  row: AuditRow;
  /** 任务状态。 */
  phase: Phase;
  /** 失败或无法发送的原因。 */
  message: string;
  /** 用户确认的脱敏内容。 */
  input?: SeoInput;
  /** 生成、交接和采用前再次核对的完整版本。 */
  baseRevision?: string;
  /** 脱敏前的搜索字段，仅用于对照和恢复未改动的字段。 */
  original?: SeoFields;
  /** 当前记录的 SEO 生成结果。 */
  result?: SeoResult;
}
/** 仅暂存在当前登录会话的 SEO 批次。 */
interface Batch {
  /** 创建批次时的会话编号。 */
  session: number;
  /** 按选择顺序保存的条目。 */
  entries: Entry[];
  /** 已确认的调用次数。 */
  sent: number;
}

/** 工作台与接收建议的编辑器共用当前登录会话。只有实际保存成功才能完成对应条目。 */
export function useSeoReviewSession() {
  const notes = useState<Record<string, ReviewNote>>('seo-review-notes', () => ({}));
  const cache = useState<Batch | null>('seo-workbench-queue', () => null);

  function markSaved(row: AuditRow, baseRevision: string) {
    if (notes.value[row.key]?.baseRevision === baseRevision) delete notes.value[row.key];
    const entry = cache.value?.entries.find(e => e.row.key === row.key && e.row.revision === row.revision);
    if (!entry || (entry.baseRevision && entry.baseRevision !== baseRevision)) return;
    entry.phase = 'saved';
    entry.input = entry.result = undefined;
    entry.message = '';
  }

  return { cache, notes, markSaved };
}
