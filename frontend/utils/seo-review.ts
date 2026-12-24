import type { PolicyDetail } from './ai-policies';
import type { SeoFields, SeoResult } from './seo-input';
import type { useApi } from '../composables/useApi';
import { loadReviewSources } from './seo-audit';

/** 待复查文章的服务端分类。 */
export const reviewNames = {
  /** 已有政策或底稿需要重新核对。 */
  review: '依据待核',
  /** 政策影响分析建议修改正文。 */
  revise: '需要修订',
  /** 尚未记录完整审核。 */
  untracked: '待首次审核',
};

/** 站内检查行对应的待复查信息。 */
export interface ArticleReview {
  /** 已发布文章编号。 */
  page_id: number;
  /** 页面原始标题。 */
  title: string;
  /** 服务端判定的类别。 */
  status: keyof typeof reviewNames;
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

/** 复查筛选与政策影响直达均在站内检查列表展示。 */
export interface ReviewPage {
  /** 复查分页或单篇定位。 */
  resource: 'pending' | 'focus';
  /** 待复查清单页码。 */
  page: number;
  /** 限定复查原因。 */
  status?: ArticleReview['status'];
  /** 从政策影响清单定位的指定文章。 */
  focusId?: number;
}

/** 只读当前可见文章的复查信息，或按复查状态直接分页。 */
export function fetchReviews(api: ReturnType<typeof useApi>, signal: AbortSignal, page: number, status?: ArticleReview['status'], ids?: number[]) {
  return api<{
    /** 当前页待复查项。 */
    items: ArticleReview[];
    /** 符合条件的已发布待复查文章数。 */
    total: number;
  }>('/admin/ai-writing/reviews', {
    signal,
    retry: 0,
    cache: 'no-store',
    query: {
      page,
      per_page: 20,
      published: true,
      status,
      ids: ids?.join(','),
    },
  });
}

/** 先分页得到待办编号，只加载这页的已发布原稿。直达时即使文章已完成复查也能定位。 */
export async function scanReviewPage(api: ReturnType<typeof useApi>, signal: AbortSignal, request: ReviewPage) {
  const target = request.focusId ? [request.focusId] : undefined;
  const result = await fetchReviews(api, signal, request.page, request.status, target);
  signal.throwIfAborted();
  const ids = target || result.items.map(item => item.page_id);
  const rows = ids.length ? await loadReviewSources(api, ids, signal) : [];
  return {
    rows,
    total: target ? rows.length : result.total,
    reviews: result.items,
  };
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
