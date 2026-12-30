import { ElMessageBox } from 'element-plus';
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

/** 只恢复改动过的字段，包括主动清空和已填入编辑框的建议。 */
function edits(note: ReviewNote) {
  const changes: Partial<SeoFields> = {};
  if (note.title !== note.original.title) changes.title = note.title;
  if (note.description !== note.original.description) changes.description = note.description;
  return Object.keys(changes).length ? changes : undefined;
}

/** 工作台与接收建议的编辑器共用当前登录会话。只有实际保存成功才能完成对应条目。 */
export function useSeoReviewSession() {
  const notes = useState<Record<string, ReviewNote>>('seo-review-notes', () => ({}));
  const cache = useState<Batch | null>('seo-workbench-queue', () => null);

  function invalidateNote(key: string, editing: boolean) {
    const note = notes.value[key];
    if (!note) return;
    delete note.result;
    if (!editing && !edits(note)) delete notes.value[key];
  }

  async function openNote(row: AuditRow, draft: SeoFields & { baseRevision: string }, signal: AbortSignal, result?: SeoResult) {
    const previous = notes.value[row.key];
    if (previous?.baseRevision === draft.baseRevision) {
      previous.revision = row.revision;
      return previous;
    }
    if (previous) delete previous.result;
    let changes = previous && edits(previous);
    if (changes) {
      const choice = await ElMessageBox.confirm(
        '原文已更新。恢复时只带回上次改过的 SEO 字段，其他字段沿用最新原文。请核对后再保存。',
        '有未保存的 SEO 修改', {
          confirmButtonText: '恢复上次修改', cancelButtonText: '使用最新原文',
          distinguishCancelAndClose: true, type: 'warning',
        },
      ).then(() => 'restore', action => action === 'cancel' ? 'discard' : 'close');
      if (choice === 'close' || signal.aborted || notes.value[row.key] !== previous) return;
      if (choice === 'discard') changes = undefined;
    }
    const original = { title: draft.title, description: draft.description };
    notes.value[row.key] = {
      revision: row.revision, baseRevision: draft.baseRevision, original, ...original, ...changes, result,
    };
    return notes.value[row.key];
  }

  function startEntry(entry: Entry) {
    if (entry.phase !== 'ready') return false;
    entry.phase = 'sending';
    return true;
  }

  function failEntry(entry: Entry, message: string) {
    if (entry.phase !== 'sending') return;
    entry.phase = 'error';
    entry.message = message;
  }

  /** 初次生成和面板重新生成共用同一结果，只更新同一底稿上的建议。 */
  function completeEntry(entry: Entry, input: SeoInput, result: SeoResult) {
    if (!['sending', 'done', 'kept'].includes(entry.phase)) return;
    entry.phase = 'done';
    entry.input = input;
    entry.result = result;
    const note = notes.value[entry.row.key];
    if (note && note.baseRevision === entry.baseRevision) note.result = result;
  }

  function markKept(entry: Entry) {
    if (entry.phase === 'done') entry.phase = 'kept';
  }

  function markOpened(entry: Entry) {
    if (entry.phase !== 'saved' && entry.phase !== 'stale') entry.phase = 'opened';
  }

  function markStale(entry: Entry, message: string) {
    if (entry.phase === 'saved') return;
    entry.phase = 'stale';
    entry.message = message;
    entry.input = entry.result = entry.original = undefined;
  }

  function ignoreEntry(entry: Entry) {
    if (['done', 'ready', 'error'].includes(entry.phase)) entry.phase = 'ignored';
  }

  /** 撤销忽略或从编辑器返回时，保留失败状态和重新排队入口。 */
  function restoreEntry(entry: Entry) {
    if (!['ignored', 'kept', 'opened'].includes(entry.phase)) return;
    entry.phase = entry.result ? 'done' : entry.message ? 'error' : 'ready';
  }

  function requeue(entry: Entry) {
    if (entry.phase !== 'error') return;
    entry.result = undefined;
    entry.message = '';
    entry.phase = 'ready';
  }

  function markSaved(row: AuditRow, baseRevision: string) {
    if (notes.value[row.key]?.baseRevision === baseRevision) delete notes.value[row.key];
    const entry = cache.value?.entries.find(e => e.row.key === row.key && e.row.revision === row.revision);
    if (!entry || (entry.baseRevision && entry.baseRevision !== baseRevision)) return;
    entry.phase = 'saved';
    entry.input = entry.result = entry.original = undefined;
    entry.message = '';
  }

  return { cache, notes, openNote, invalidateNote, startEntry, failEntry, completeEntry,
    markKept, markOpened, markStale, ignoreEntry, restoreEntry, requeue, markSaved };
}
