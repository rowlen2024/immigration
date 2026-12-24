import type { PolicyDetail } from './ai-policies';
import type { SeoFields, SeoResult } from './seo-input';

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
