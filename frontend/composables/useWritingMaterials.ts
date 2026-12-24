import type { Editor } from '@tiptap/core';
import type { WritingInput } from './useWritingTask';
import { useWritingProjects } from './useWritingProjects';
import { prepareSeoInput, redact, sensitive, unmaskedContact } from '~/utils/seo-input';
import { captureWritingDocument, emptyWritingDocument } from '~/utils/seo-writing-document';
import { writingParts, type RevisionSource } from '~/utils/seo-writing-handoff';
import { LEGACY_ABOUT_SLUG } from '~/utils/seo-indexing';

interface ProjectPreview {
  context_revision: string;
  partial: boolean;
  items: { ref: string; name: string; country: string; tagline: string; target_crowd: string }[];
}

export interface WritingProps {
  category?: boolean;
  categoryId?: number | null;
  pageId?: number;
  pageType?: string;
  updatedAt?: string;
  originalRevision?: string;
  slug: string;
  bodyEditor?: () => Editor | undefined;
  sourceMode?: boolean;
  published: boolean;
  saving: boolean;
}

export function useWritingMaterials(props: WritingProps, subject: Ref<string>, content: Ref<string>,
  title: Ref<string>, description: Ref<string>) {
  const api = useApi();
  const { hasPermission } = usePermissions();
  const authorized = computed(() => hasPermission('ai:seo') && hasPermission(props.category ? 'projects:write' : 'pages:write')
    && (!props.pageId || hasPermission('pages:read')) && (props.category || props.slug?.trim().replace(/^\/+|\/+$/g, '') !== LEGACY_ABOUT_SLUG));
  const canWrite = computed(() => !props.category && authorized.value && hasPermission('ai:body'));
  const canReadProjects = computed(() => authorized.value && hasPermission('projects:read'));
  const mode = ref<WritingInput['mode']>(!canWrite.value ? 'seo' : props.pageId ? 'optimize' : 'create');
  const editor = computed(() => props.bodyEditor?.());
  const baseRevision = ref('');
  const baseError = ref('');
  const checkingBase = ref(false);
  const topic = ref(subject.value || '');
  const reader = ref('');
  const brief = ref('');
  /** 无全文任务的列表建议仍可手动补充审核原因。 */
  const issues = ref('');
  const sourceReview = shallowRef<RevisionSource>();
  const sourceProblem = ref('');
  watch(sourceReview, (review, _, onCleanup) => {
    sourceProblem.value = '';
    if (!review) return;
    const ms = Date.parse(review.expires_at) - Date.now();
    const expire = () => { sourceProblem.value = '上轮审核任务已过期或不可用，请重新审核当前稿。'; };
    if (!review.task_id || !review.revision || !(ms > 0)) return expire();
    const timer = setTimeout(expire, ms);
    onCleanup(() => clearTimeout(timer));
  }, { flush: 'sync' });
  const references = ref('');
  const { projectIds, projectNames, loadOptions } = useWritingProjects(canReadProjects);
  const includeProjects = ref(false);
  const projects = shallowRef<ProjectPreview>();
  const projectError = ref('');
  const loadingProjects = ref(false);
  const includeExcerpt = ref(true);
  const enhanced = ref(false);
  const sendingExcerpt = computed(() => includeExcerpt.value && !props.sourceMode);
  const lifetime = new AbortController();
  async function read<T>(request: (signal: AbortSignal) => Promise<T>) {
    const controller = new AbortController();
    const stop = () => controller.abort();
    lifetime.signal.addEventListener('abort', stop, { once: true });
    const timeout = setTimeout(stop, 10000);
    try {
      return await request(controller.signal);
    } finally {
      clearTimeout(timeout);
      lifetime.signal.removeEventListener('abort', stop);
    }
  }

  async function readBase() {
    if (!props.pageId || !authorized.value || checkingBase.value || baseRevision.value) return;
    checkingBase.value = true;
    baseError.value = '';
    try {
      const data = await read(signal => api<{ base_revision: string; updated_at: string }>('/admin/ai-writing/pages/' + props.pageId + '/revision', {
        cache: 'no-store', retry: 0, signal,
      }));
      if (!props.originalRevision || props.originalRevision !== data.base_revision
        || !props.updatedAt || props.updatedAt !== data.updated_at) {
        baseError.value = '列表记录与服务器版本不一致，请关闭编辑器并刷新列表。';
        return;
      }
      baseRevision.value = props.originalRevision;
    } catch {
      baseError.value = '未能核实编辑前的页面版本，请稍后重试。';
    } finally {
      checkingBase.value = false;
    }
  }
  onMounted(readBase);
  watch(authorized, ok => { if (ok) void readBase(); });
  onScopeDispose(() => lifetime.abort());

  async function previewProjects(enabled: boolean) {
    includeProjects.value = enabled;
    projects.value = undefined;
    projectError.value = '';
    if (!enabled || !canReadProjects.value || !props.categoryId) return;
    loadingProjects.value = true;
    try {
      const data = await read(signal => api<ProjectPreview>('/admin/project-categories/seo-context', {
        method: 'POST', body: { category_id: props.categoryId }, retry: 0, signal,
      }));
      if (includeProjects.value && canReadProjects.value) projects.value = data;
    } catch {
      projectError.value = '项目预览失败，可重试或取消附带已发布项目。';
    } finally {
      loadingProjects.value = false;
    }
  }
  watch(canReadProjects, ok => {
    if (!ok) void previewProjects(false);
  });

  /** 手动复审与优化都需要完整提交当前编辑器中的正文。 */
  const existing = computed(() => mode.value === 'optimize' || mode.value === 'review');
  /** 引用审核任务时，brief 全部留给人工意见。 */
  const instructions = computed(() => {
    if (!existing.value || sourceReview.value || !issues.value) return brief.value;
    return '审核问题：' + issues.value + (brief.value ? ' 修订意见：' + brief.value : '');
  });
  const source = computed(() => existing.value && editor.value && !props.sourceMode
    ? captureWritingDocument(editor.value, content.value) : undefined);
  const parts = computed(() => source.value ? writingParts(source.value) : []);
  const prepared = computed(() => prepareSeoInput({
    kind: props.category ? 'category' : 'page', pageType: props.pageType,
    subject: mode.value === 'create' ? topic.value : subject.value || '', title: title.value || '',
    description: description.value || '', content: mode.value === 'seo' && sendingExcerpt.value ? content.value || '' : '',
  }, { enhanced: enhanced.value }));
  const input = computed<WritingInput>(() => {
    const { subject, title, description, excerpt } = prepared.value.payload;
    const seoOnly = mode.value === 'seo';
    const review = existing.value && sourceReview.value;
    return {
      mode: mode.value,
      scene: props.category ? 'seo-category' : props.pageType === 'news' ? 'seo-news' : 'seo-page',
      subject,
      budget: seoOnly ? 1 : 2 + (mode.value === 'review' ? 1 : 4) * Math.max(1, parts.value.length),
      ...(props.pageId && baseRevision.value ? { page_id: props.pageId, base_revision: baseRevision.value } : {}),
      seo: { title, description, ...(seoOnly ? { excerpt, partial: prepared.value.partial } : {}) },
      ...(!seoOnly ? {
        reader: redact(reader.value),
        brief: redact(instructions.value),
        ...(review ? { source_review: { task_id: review.task_id, revision: review.revision } } : {}),
        references: redact(references.value),
        ...(canReadProjects.value && projectIds.value.length ? { project_ids: [...projectIds.value] } : {}),
      } : {}),
      part_count: existing.value ? parts.value.length : 1,
      ...(existing.value ? { blocks: parts.value[0] } : {}),
      ...(props.category && includeProjects.value && projects.value ? {
        category_id: props.categoryId!, context_revision: projects.value.context_revision,
      } : {}),
    };
  });

  const blocked = computed(() => {
    const seo = mode.value === 'seo';
    if (!authorized.value || (!seo && !canWrite.value)) return '当前账号没有此项权限。';
    if (props.pageId && !baseRevision.value) return baseError.value || '正在核实原稿版本…';
    if (!seo && (!editor.value || props.sourceMode)) return '请等待编辑器就绪，或先应用、取消源码修改。';
    if (!seo && mode.value === 'create' && !emptyWritingDocument(editor.value!, content.value)) {
      return '编辑器已有内容，请使用「优化全文」保留原稿和格式。';
    }
    if (mode.value === 'create' && props.pageId) return '已有页面请使用「优化全文」，如需全新稿件请新建页面。';
    if (!seo) {
      if (existing.value && sourceProblem.value) return sourceProblem.value;
      if (!input.value.subject) {
        if ((mode.value === 'create' ? topic.value : subject.value)?.trim()) return prepared.value.error || '主题含有无法发送的内容。';
        return mode.value === 'create' ? '请填写文章主题。' : '请先填写页面标题。';
      }
      if (mode.value === 'review' && input.value.subject !== subject.value) return '标题经脱敏或整理空白后会改变原文，请先手动整理标题再提交复审。';
      for (const [label, value] of [['目标读者', reader.value], ['审核问题', issues.value], ['补充要求', brief.value], ['参考资料', references.value]]) {
        if (sensitive(value) || unmaskedContact(value) || /[<>\p{Cf}]/u.test(value)) return label + '可能包含敏感信息或非纯文本内容。';
      }
      if ([...brief.value].length > 2000) return '修订意见超过 2000 字，请精简后再发送。';
      if ([...input.value.brief!].length > 2000) return '审核原因与意见共 ' + [...input.value.brief!].length + ' 字，请精简至 2000 字以内。';
      if ([...input.value.references!].length > 4000) return '参考资料超过 4000 字，请精简后再发送。';
      if (projectIds.value.length > 12) return '最多选择 12 个已发布项目。';
    }
    if (source.value && !source.value.coverage.complete) return source.value.coverage.reasons.join(' ');
    if (parts.value.length > 24) return '正文超过 24 批，无法在本次预算内全文核验。';
    if (includeProjects.value && !projects.value?.context_revision) return projectError.value || '正在核实关联项目…';
    if (prepared.value.error) return prepared.value.error;
    if (new TextEncoder().encode(JSON.stringify(input.value)).length > 64000) return '材料过长，请精简补充资料。';
    return '';
  });

  return { authorized, canWrite, canReadProjects, editor, baseRevision, checkingBase, baseError, readBase, mode,
    topic, reader, brief, issues, sourceReview, sourceProblem, references, projectIds, projectNames, loadOptions, includeProjects, projects, loadingProjects, previewProjects,
    includeExcerpt, enhanced, sendingExcerpt, source, parts, prepared, input, blocked };
}
