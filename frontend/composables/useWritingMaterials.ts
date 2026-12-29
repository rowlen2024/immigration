import type { WritingInput } from './useWritingTask';
import { prepareSeoInput } from '~/utils/seo-input';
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
  /** 页面标题或类目名称，只作为生成依据。 */
  subject: string;
  /** 当前正文或类目简介，只作为生成依据。 */
  content: string;
  sourceMode?: boolean;
  published: boolean;
  saving: boolean;
}

// 收集当前表单的 SEO 材料，按编辑权限获取底稿版本和可选的项目预览。
export function useWritingMaterials(props: WritingProps, title: Ref<string>, description: Ref<string>) {
  const api = useApi();
  const { hasPermission } = usePermissions();
  const authorized = computed(() => hasPermission('ai:seo') && hasPermission(props.category ? 'projects:write' : 'pages:write')
    && (!props.pageId || hasPermission('pages:read')) && (props.category || props.slug?.trim().replace(/^\/+|\/+$/g, '') !== LEGACY_ABOUT_SLUG));
  const canReadProjects = computed(() => authorized.value && hasPermission('projects:read'));
  const baseRevision = ref('');
  const baseError = ref('');
  const checkingBase = ref(false);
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
    const revision = props.originalRevision;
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
      // 首次读取尚未完成时也可能保存了纠错稿。旧请求结束后再核对新版本。
      if (revision !== props.originalRevision && !lifetime.signal.aborted) void readBase();
    }
  }
  onMounted(readBase);
  watch(() => props.originalRevision, () => {
    baseRevision.value = '';
    void readBase();
  });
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
    subject: props.subject || '',
    title: title.value || '',
    description: description.value || '',
    content: props.content || '',
  }));
  /** 已有页面绑定底稿版本，类目可附带关联项目的预览凭证。 */
  const input = computed<WritingInput>(() => {
    const { subject, title, description, body } = prepared.value.payload;
    return {
      mode: 'seo',
      scene: props.category ? 'seo-category' : props.pageType === 'news' ? 'seo-news' : 'seo-page',
      subject,
      budget: 1,
      ...(props.pageId && baseRevision.value ? {
        page_id: props.pageId,
        base_revision: baseRevision.value,
      } : {}),
      seo: {
        title,
        description,
        body,
      },
      ...(props.category && includeProjects.value && projects.value ? {
        category_id: props.categoryId!,
        context_revision: projects.value.context_revision,
      } : {}),
    };
  });

  /** 在生成前提示编辑解决尚未应用的源码和外发材料问题。 */
  const blocked = computed(() => {
    if (!authorized.value) return '当前账号没有此项权限。';
    if (props.pageId && !baseRevision.value) return baseError.value || '正在核实原稿版本…';
    if (props.sourceMode) return '源码尚未应用，请先应用或取消修改。';
    if (includeProjects.value && !projects.value?.context_revision) return projectError.value || '正在核实关联项目…';
    if (prepared.value.error) return prepared.value.error;
    return '';
  });

  return { authorized, canReadProjects, baseRevision, checkingBase, baseError, readBase, includeProjects, projects, loadingProjects,
    previewProjects, input, blocked };
}
