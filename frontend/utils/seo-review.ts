import type { SeoFields, SeoResult } from './seo-input';
import type { AuditRow } from './seo-audit';
import type { CorrectionFilter, CorrectionHandling } from './ai-corrections';

/** 按北京时间展示任务时间。 */
export const reviewTime = new Intl.DateTimeFormat('zh-CN', {
  timeZone: 'Asia/Shanghai',
  dateStyle: 'medium',
  timeStyle: 'medium',
});

/** 各条件独立，页码与统计范围不属于筛选条件。 */
export interface WorkbenchFilters {
  /** 仅按本人在已发布文章上的最新纠错状态筛选。 */
  correction?: CorrectionFilter;
  handling?: CorrectionHandling;
  /** 按编号、标题或路径搜索。 */
  keyword: string;
  /** 限定检查内容类型。 */
  kind: AuditRow['kind'] | 'page,news' | '';
  /** 同时选中多个 SEO 问题时匹配任一项。 */
  issues: string[];
  /** 官网收录状态。 */
  indexable: 'true' | 'false' | '';
  /** 从政策影响清单跳转时定位的文章编号。 */
  focusId?: number;
}

/** 首次进入或重置时使用全站范围。 */
export function emptyFilters(): WorkbenchFilters {
  return {
    keyword: '',
    kind: '',
    issues: [],
    indexable: '',
  };
}

/** 工作台对有权查看的全部记录的 SEO 检查统计。 */
export interface WorkbenchSummary {
  /** 筛选前的记录数。 */
  all: number;
  /** 按问题分别去重的记录数。 */
  issues: Record<string, number>;
}

/** 当前会话内按底稿版本保留的搜索文案编辑状态。 */
export interface ReviewNote extends SeoFields {
  /** 比较手改时只需要两个原始字段，不留存正文。 */
  original: SeoFields;
  /** 打开时的站内检查版本。 */
  revision: string;
  /** 打开时按需取得的完整底稿版本。 */
  baseRevision: string;
  /** 用户选择后才填入编辑框的 SEO 建议。 */
  result?: SeoResult;
}
