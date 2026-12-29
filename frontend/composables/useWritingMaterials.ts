import type { Editor } from '@tiptap/core';
import type { WritingInput } from './useWritingTask';
import { useWritingProjects } from './useWritingProjects';
import { prepareSeoInput, redact, sensitive, unmaskedContact } from '~/utils/seo-input';
import { emptyWritingDocument } from '~/utils/seo-writing-document';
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
  /** 正文创作只向有权限的新建页面开放。 */
  const canWrite = computed(() => !props.pageId && !props.category && authorized.value && hasPermission('ai:body'));
  const canReadProjects = computed(() => authorized.value && hasPermission('projects:read'));
  /** 已有页面、类目和仅有 SEO 权限的用户直接进入搜索文案模式。 */
  const mode = ref<WritingInput['mode']>(canWrite.value ? 'create' : 'seo');
  const editor = computed(() => props.bodyEditor?.());
  const baseRevision = ref('');
  const baseError = ref('');
  const checkingBase = ref(false);
  const topic = ref(subject.value || '');
  const reader = ref('');
  const brief = ref('');
  const references = ref('');
  const { projectIds, projectNames, loadOptions } = useWritingProjects(canReadProjects);
  const includeProjects = ref(false);
  const projects = shallowRef<ProjectPreview>();
  const projectError = ref('');
  const loadingProjects = ref(false);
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

  /** 文章的当前编辑稿和类目简介均按页面中的可见顺序发送。 */
  const prepared = computed(() => prepareSeoInput({
    kind: props.category ? 'category' : 'page',
    pageType: props.pageType,
    subject: mode.value === 'create' ? topic.value : subject.value || '',
    title: title.value || '',
    description: description.value || '',
    content: mode.value === 'seo' ? content.value || '' : '',
  }));
  /** 新稿从空白页面创建，单独 SEO 使用文案、正文及已有页面的版本。 */
  const input = computed<WritingInput>(() => {
    const { subject, title, description, body } = prepared.value.payload;
    const seoOnly = mode.value === 'seo';
    return {
      mode: mode.value,
      scene: props.category ? 'seo-category' : props.pageType === 'news' ? 'seo-news' : 'seo-page',
      subject,
      budget: seoOnly ? 1 : 6,
      ...(props.pageId && baseRevision.value ? {
        page_id: props.pageId,
        base_revision: baseRevision.value,
      } : {}),
      seo: {
        title,
        description,
        ...(seoOnly ? { body } : {}),
      },
      ...(!seoOnly ? {
        reader: redact(reader.value),
        brief: redact(brief.value),
        references: redact(references.value),
        ...(canReadProjects.value && projectIds.value.length ? { project_ids: [...projectIds.value] } : {}),
      } : {}),
      ...(props.category && includeProjects.value && projects.value ? {
        category_id: props.categoryId!,
        context_revision: projects.value.context_revision,
      } : {}),
    };
  });

  /** 在生成前提示编辑解决尚未应用的源码和外发材料问题。 */
  const blocked = computed(() => {
    const seo = mode.value === 'seo';
    if (!authorized.value || (!seo && !canWrite.value)) return '当前账号没有此项权限。';
    if (props.pageId && !baseRevision.value) return baseError.value || '正在核实原稿版本…';
    if (props.sourceMode) return '源码尚未应用，请先应用或取消修改。';
    if (!seo) {
      if (!editor.value) return '请等待编辑器就绪。';
      if (!emptyWritingDocument(editor.value, content.value)) return '编辑器已有内容，生成新稿需要空白页面。';
      if (!input.value.subject) {
        if (topic.value.trim()) return prepared.value.error || '主题含有无法发送的内容。';
        return '请填写文章主题。';
      }
      for (const [label, value] of [['目标读者', reader.value], ['补充要求', brief.value], ['参考资料', references.value]]) {
        if (sensitive(value) || unmaskedContact(value) || /[<>\p{Cf}]/u.test(value)) return label + '可能包含敏感信息或非纯文本内容。';
      }
      if ([...input.value.references!].length > 4000) return '参考资料超过 4000 字，请精简后再发送。';
      if (projectIds.value.length > 12) return '最多选择 12 个已发布项目。';
    }
    if (includeProjects.value && !projects.value?.context_revision) return projectError.value || '正在核实关联项目…';
    if (prepared.value.error) return prepared.value.error;
    return '';
  });

  return { authorized, canWrite, canReadProjects, editor, baseRevision, checkingBase, baseError, readBase, mode,
    topic, reader, brief, references, projectIds, projectNames, loadOptions, includeProjects, projects, loadingProjects,
    previewProjects, input, blocked };
}
