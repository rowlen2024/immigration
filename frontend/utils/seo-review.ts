import type { PolicyDetail } from './ai-policies';
import type { SeoFields, SeoResult } from './seo-input';
import type { useApi } from '../composables/useApi';
import type { AuditRow } from './seo-audit';
import type { WritingTask } from '../composables/useWritingTask';

/** 审核记录、统计和通过时间统一使用北京时间。 */
export const reviewTime = new Intl.DateTimeFormat('zh-CN', { timeZone: 'Asia/Shanghai', dateStyle: 'medium', timeStyle: 'medium' });

/** 全局待办分组，单独的 SEO 复核沿用原有 seo_review 凭证。 */
export const reviewNames = {
  untracked: '未审查',
  evidence: '待补证',
  revise: '待修订',
  review: '待复核',
  seo: '仅 SEO 待核',
};
export type ReviewReason = keyof typeof reviewNames;

export type ReviewProgress = Pick<WritingTask, 'task_id' | 'state' | 'stage' | 'part' | 'expires_at' | 'body_approved'> & {
  original: boolean;
  parts: number;
  missing: number;
  created_at: string;
};

export function progressLabel(progress: ReviewProgress) {
  if (progress.state === 'needs_review') return progress.missing ? '核对 ' + progress.missing + ' 处缺证' : '查看待核稿';
  if (progress.body_approved && ['done', 'failed'].includes(progress.state)) return '查看通过稿';
  if (progress.state === 'running') return '查询进度';
  if (progress.stage === 'plan') return '继续检索';
  if (progress.stage === 'seo') return '继续生成 SEO';
  return '继续第 ' + progress.part + ' / ' + progress.parts + ' 批';
}

/** 仅在服务端明确返回 approved 时展示通过。 */
export interface ArticleReview {
  /** 已发布文章编号。 */
  page_id: number;
  /** 页面原始标题。 */
  title: string;
  /** 服务端判定的类别。 */
  status: Exclude<ReviewReason, 'seo'> | 'approved';
  approved_at?: string;
  progress?: ReviewProgress[];
  /** 政策或原文变动的原因。 */
  reason: string;
  /** 已明确的修订建议。 */
  suggestion?: string;
  /** 只有整篇文章仅 SEO 待核时才支持单独确认。 */
  seo_review?: SeoFields & {
    /** 确认用户见到的这一版搜索文案。 */
    base_revision: string;
  };
}

/** 各条件独立，页码与统计范围不属于筛选条件。 */
export interface WorkbenchFilters {
  keyword: string;
  kind: AuditRow['kind'] | '';
  state: 'approved' | 'pending' | '';
  reasons: ReviewReason[];
  issues: string[];
  indexable: 'true' | 'false' | 'unknown' | '';
  focusId?: number;
}

export function emptyFilters(): WorkbenchFilters {
  return { keyword: '', kind: '', state: '', reasons: [], issues: [], indexable: '' };
}

export interface WorkbenchSummary {
  all: number;
  pending?: number;
  approved?: number;
  issues: Record<string, number>;
  reasons?: Partial<Record<ReviewReason, number>>;
}

/** 跨来源检查只取当前页的文章状态，与页面和新闻使用同一判定。 */
export function fetchReviews(api: ReturnType<typeof useApi>, signal: AbortSignal, ids: number[]) {
  return api<{ items: ArticleReview[]; total: number }>('/admin/seo-workbench/reviews', {
    signal,
    retry: 0,
    cache: 'no-store',
    query: { ids: ids.join(',') },
  });
}

/** 审核者勾选的脱敏片段，政策片段还需按原版本复验。 */
export interface ReviewEvidence {
  /** 发送预览中的完整文字。 */
  text: string;
  /** 政策记录编号，正文摘录不携带。 */
  policy?: number;
  /** 审核时查看的已发布版本。 */
  version?: number;
}

/** 在当前浏览器会话内按文章、审核范围和底稿版本暂存的审核记录。 */
export interface ReviewNote extends SeoFields {
  /** 打开审核时的站内检查版本。 */
  revision: string;
  /** 仅供核对的问题说明。 */
  reason: string;
  /** 本轮审核意见。 */
  opinion: string;
  /** 准备提交的原文或政策片段。 */
  evidence: ReviewEvidence[];
  /** 不再用于生成的无据表述。 */
  exclude: string;
  /** 当前审核的下一步，保留原文只作本地记录。 */
  stage: '审核中' | '待补证' | '待修订' | '待确认' | '保留原文';
  /** 当前独立 SEO 任务返回的建议，用户选择后才填入编辑框。 */
  result?: SeoResult;
}

/** 仅引用当前适用版本，带上适用范围和例外，不读取草稿、内部备注或原始网址。 */
export function policyExcerpt(item: PolicyDetail): ReviewEvidence | undefined {
  const current = item.current;
  if (current?.state !== 'active' || !current.snapshot) return;
  const rule = current.snapshot;
  return {
    policy: item.id,
    version: current.version,
    text: [
      '政策参考 · ' + rule.title + ' v' + current.version,
      [rule.jurisdiction, rule.program, rule.topic, rule.subject_type, rule.event_type].filter(Boolean).join(' · '),
      '适用期 ' + rule.valid_from + (rule.valid_until ? ' 至 ' + rule.valid_until + ' 前' : ' 起'),
      rule.conclusion, '条件 ' + rule.conditions, '例外 ' + rule.exceptions,
      ...rule.sources.map(source => [source.authority, source.title, source.section, source.quote].filter(Boolean).join(' · ')),
    ].join('\n'),
  };
}
