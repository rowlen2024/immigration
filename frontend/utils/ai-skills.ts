import type { SeoInput, SeoResult } from '~/utils/seo-input';

export const ruleFields = [
  { key: 'steps', title: '内容判断步骤', required: true },
  { key: 'requirements', title: '写作要求', required: true },
  { key: 'positive_example', title: '正例', required: false },
  { key: 'negative_example', title: '反例及原因', required: false },
] as const;

export type SkillRules = Record<typeof ruleFields[number]['key'], string>;

export const writingSkillsPath = '/admin/ai-writing/skills';
const stages: Record<string, string> = {
  plan: '策划', create: '创作', optimize: '优化', review: '事实审核', recheck: '复审', revise: '修订', seo: 'SEO',
};
const scenes: Record<string, string> = { 'seo-page': '普通页面', 'seo-news': '新闻资讯', 'seo-category': '项目类目' };
export function trialScope(item: { stage: string; scene: string }) {
  return [stages[item.stage] || item.stage, scenes[item.scene] || item.scene].join(' · ');
}

export interface SkillRow {
  key: string;
  name: string;
  scope: string;
  active_version: number;
  draft_revision: number;
  has_draft: boolean;
  updated_by: number;
  updated_at: string;
}
interface Versions {
  dependencies: Record<string, number>;
  model_settings_version: number;
  suite_version: number;
}
export interface SkillSample {
  stage: string;
  id: string;
  name: string;
  scene: string;
  input: SeoInput;
}
export type SkillTests = Record<string, {
  test_id: string;
  passed: boolean;
  message: string;
  updated_by: number;
  updated_at: string;
}>;
export interface SkillDetail extends SkillRow, Versions {
  base_version: number;
  can_test: boolean;
  initial: SkillRules;
  active: SkillRules;
  draft: SkillRules | null;
  samples: SkillSample[];
  tests: SkillTests;
}
export interface SkillVersion extends Versions {
  key: string;
  version: number;
  note: string;
  edited_by: number;
  published_by: number;
  published_at: string;
  rollback_from: number;
  tests: SkillTests;
}
export type PublishedSkill = SkillVersion & { rules: SkillRules };
export interface SkillTrial extends Versions {
  stage: string;
  preview?: string;
  sample_kind: 'required' | 'custom';
  active_version: number;
  draft_revision: number;
  target: 'active' | 'draft';
  scene: string;
  test_id: string;
  passed: boolean;
  message: string;
  result: SeoResult;
  latency_ms: number;
  tests: SkillTests;
}

export function skillVersions(detail: SkillDetail) {
  const { active_version, draft_revision, dependencies, model_settings_version, suite_version } = detail;
  return { active_version, draft_revision, dependencies, model_settings_version, suite_version };
}

const names: Record<string, string> = {
  'writing-common': '通用写作规范', 'writing-create': '文章创作', 'writing-optimize': '全文优化',
  'writing-review': '事实审核', 'writing-revise': '自动修订', 'writing-seo': 'SEO 优化',
};
export function describeVersions(value: Versions) {
  const entries = Object.entries(value.dependencies || {}).sort(([a], [b]) => a.localeCompare(b));
  return [...entries.map(([key, v]) => (names[key] || key) + ' v' + v),
    '模型配置 v' + value.model_settings_version, '内置样例 v' + value.suite_version].join(' · ');
}

export const rulesMatch = (a: SkillRules, b: SkillRules) => ruleFields.every(({ key }) => a[key] === b[key]);
