import type { SeoInput, SeoResult } from '~/utils/seo-input';

// SkillRules 是所有编辑、展示和发布操作使用的单份文档。
export interface SkillRules {
  /** markdown 保存原始文本，标题不参与解析。 */
  markdown: string;
}

export const writingSkillsPath = '/admin/ai-writing/skills';
// 内置测试场景对应的页面类型。
const scenes: Record<string, string> = { 'seo-page': '普通页面', 'seo-news': '新闻资讯', 'seo-category': '项目类目' };
// 返回技能测试列表中展示的场景名称。
export function trialScope(item: { scene: string }) {
  return 'SEO · ' + scenes[item.scene];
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
  suite_version: number;
}
export interface SkillSample {
  stage: 'seo';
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
  stage: 'seo';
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
  const { active_version, draft_revision, dependencies, suite_version } = detail;
  return { active_version, draft_revision, dependencies, suite_version };
}

const names: Record<string, string> = {
  'writing-common': '通用文案规范',
  'writing-seo': 'SEO 优化',
};
export function describeVersions(value: Versions) {
  if (value.suite_version === 0) return '全文核查与自校使用同一版本';
  const entries = Object.entries(value.dependencies || {}).sort(([a], [b]) => a.localeCompare(b));
  return [...entries.map(([key, v]) => (names[key] || key) + ' v' + v),
    '内置样例 v' + value.suite_version].join(' · ');
}

// 比较文档原文，保留空行和缩进。
export const rulesMatch = (a: SkillRules, b: SkillRules) => a.markdown === b.markdown;
