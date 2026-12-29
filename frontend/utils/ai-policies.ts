export interface PolicySource {
  authority: string;
  title: string;
  url: string;
  section: string;
  quote: string;
  language: string;
  issued_on: string;
}

export interface PolicySourceRecord {
  linked_count: number;
  can_reanalyze: boolean;
  reanalyze_hint?: string;
  directory?: boolean;
  intake?: boolean;
  intake_state?: string;
  intake_reason?: string;
  attempts?: number;
  next_attempt_at?: string | null;
  confirmed?: boolean;
  pending?: boolean;
  success_count?: number;
  failure_count?: number;
  last_error?: string;
  confirmed_at?: string;
  parent_id?: number;
  id: number;
  title: string;
  url: string;
  interval_hours: number;
  enabled: boolean;
  revision: number;
  status: 'unchecked' | 'baseline' | 'changed' | 'unchanged' | 'failed';
  trusted: boolean;
  monitoring: boolean;
  difference: string;
  attempted_at?: string;
  checked_at?: string;
  changed_at?: string;
  next_check_at: string;
}

export interface PolicyPageReview {
  page_id: number;
  title: string;
  page_type: string;
  /** 仅评价引用了当前政策或指定版本的文章。 */
  status: 'review' | 'revise' | 'historical' | 'unchanged';
  reason: string;
  suggestion?: string;
  event_date?: string;
  version?: number;
  updated_at: string;
}

export interface PolicyRule {
  title: string;
  jurisdiction: string;
  program: string;
  topic: string;
  subject_type: string;
  event_type: string;
  conditions: string;
  exceptions: string;
  conclusion: string;
  effective_on?: string;
  valid_from: string;
  valid_until: string;
  checked_at: string;
  review_due_at: string;
  example: string;
  counterexample: string;
  sources: PolicySource[];
}

export interface PolicyEvent {
  actor_id: number;
  action: string;
  version: number;
  draft_revision: number;
  reason: string;
  event_at: string;
}

export interface PolicyHistory {
  version: number;
  title: string;
  state: string;
  snapshot?: PolicyRule;
  editor_id: number;
  reviewer_id: number;
  published_at: string;
  supersedes: number;
  events?: PolicyEvent[];
}

export interface PolicyItem {
  id: number;
  policy_key: string;
  title: string;
  jurisdiction: string;
  program: string;
  topic: string;
  subject_type: string;
  state: string;
  current_version: number;
  base_version: number;
  draft_revision: number;
  owner_id: number;
  review_due_at: string;
  updated_at: string;
}

export interface PolicyDetail extends PolicyItem {
  blocked?: boolean;
  current?: PolicyHistory;
  draft?: PolicyRule;
  conflicts: string[];
  events: PolicyEvent[];
}

export interface PolicySummary extends PolicyItem {
  blocked?: boolean;
  block_reason?: string;
  authority: string;
  valid_from: string;
  valid_until: string;
  checked_at: string;
}

export interface PolicyEvidence {
  source_id: number;
  source_title: string;
  source_revision?: number;
  url: string;
  section: string;
  status: string;
  detail: string;
  excerpt?: string;
  difference?: string;
}

export interface PolicyDiagnosis {
  policy_id: number;
  version: number;
  revision: number;
  title: string;
  snapshot: PolicyRule;
  status: string;
  reason: string;
  blocked: boolean;
  block_reason?: string;
  blocked_at?: string;
  paused: boolean;
  attempts: number;
  next_attempt_at?: string;
  checked_on?: string;
  review_due_at?: string;
  evidence: PolicyEvidence[];
  can_retry: boolean;
  retry_hint?: string;
  can_confirm: boolean;
  confirm_hint?: string;
  token?: string;
}

export const policyStates: Record<string, string> = {
  draft: '编辑中', review: '待审核', published: '已发布', withdrawn: '已撤回', empty: '无草稿',
};
export const maintenanceStates: Record<string, string> = {
  normal: '正常维护', updated: '近期更新', attention: '待处理异常', retrying: '重试中',
  future: '待生效', historical: '历史', paused: '已暂停', waiting: '等待处理',
  published: '已发布', linked: '已有相关政策', irrelevant: '无需入库',
};
export const validityStates: Record<string, string> = {
  active: '适用中', expired: '待复核', future: '待生效', historical: '历史版本', withdrawn: '已撤回',
};
export const policyActions: Record<string, string> = {
  retry: '重新核验',
  rebuild: '审核并重建', verify: '复核依据', auto_verify: '自动核验', auto_update: '自动更新',
  auto_create: '自动建档', auto_pause: '暂停自动维护', auto_resume: '恢复自动维护', auto_block: '暂停引用',
  create: '创建', save: '保存草稿', discard: '丢弃草稿', submit: '提交审核', return: '退回',
  publish: '发布', withdraw: '撤回版本', rollback: '恢复为草稿',
};
export function policyActor(id: number) {
  return id === 0 ? '系统' : '#' + id;
}
export const scopeLabels = [
  ['jurisdiction', '地区', '例如香港', 40],
  ['program', '计划', '例如进修', 80],
  ['topic', '事项', '例如就业', 80],
  ['subject_type', '适用对象', '例如受养人', 80],
  ['event_type', '触发事件', '当前、首次签发、申请提交等', 60],
] as const;
export const dates = [
  ['valid_from', '适用起日（含）'],
  ['valid_until', '止日（不含，可留空）'],
  ['checked_at', '核验日'],
  ['review_due_at', '下次复核日'],
  ['effective_on', '官方生效日（可选）'],
] as const;
export const rules = [
  ['conclusion', '建议结论', '含适用对象、限制和例外的完整表述，正文替换建议在 300 字内'],
  ['conditions', '适用条件', '包括限定人群、数值、办理阶段和过渡安排'],
  ['exceptions', '例外与排除范围', '没有例外请明确填“无”'],
  ['example', '适用示例', '使用假设情形，不填写申请人资料'],
  ['counterexample', '反例', '注明不应套用本规则的情形'],
] as const;
export const newPolicySource = (): PolicySource => ({
  title: '', authority: '', language: '中文', issued_on: '', section: '', quote: '', url: '',
});
export const newPolicyRule = (): PolicyRule => ({
  title: '', jurisdiction: '', program: '', topic: '', subject_type: '', event_type: '当前',
  conditions: '', exceptions: '', conclusion: '', effective_on: '', valid_from: '', valid_until: '', checked_at: '',
  review_due_at: '', example: '', counterexample: '', sources: [newPolicySource()],
});

export function policyDateAfter(days = 0) {
  return new Date(Date.now() + (8 + 24 * days) * 3600000).toISOString().slice(0, 10);
}
