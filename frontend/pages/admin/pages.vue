<template>
  <div>
    <AdminPageHeader title="页面管理">
      <template #actions>
        <el-button v-if="fromWorkbench" @click="navigateTo('/admin/seo-workbench')">返回 SEO 工作台</el-button>
        <el-button type="primary" @click="openCreate">新建页面</el-button>
      </template>
    </AdminPageHeader>

    <AdminToolbar>
      <el-input
        v-model="searchQuery"
        placeholder="搜索页面标题..."
        :prefix-icon="Search"
        clearable
        class="admin-search-input"
        @input="onSearch"
      />
      <el-select v-model="statusFilter" placeholder="状态筛选" clearable class="admin-filter-select" @change="loadList">
        <el-option label="全部" value="" />
        <el-option label="已发布" value="published" />
        <el-option label="草稿" value="draft" />
      </el-select>
      <el-select v-model="pageTypeFilter" placeholder="页面类型" clearable class="admin-filter-select" @change="loadList">
        <el-option label="全部" value="" />
        <el-option label="默认" value="default" />
        <el-option label="新闻" value="news" />
      </el-select>
      <el-button :icon="Refresh" circle @click="searchQuery='';statusFilter='';pageTypeFilter='';loadList()" :loading="loading" />
    </AdminToolbar>

    <AdminTableShell :loading="loading">
      <el-table :data="list">
        <el-table-column prop="title" label="标题" min-width="180">
          <template #default="{ row }">
            <div>
              <div class="admin-row-title">{{ row.title }}</div>
              <div class="admin-row-meta">/pages/{{ row.slug }}</div>
            </div>
          </template>
        </el-table-column>
        <el-table-column prop="template" label="模板" width="100">
          <template #default="{ row }">{{ row.template || '—' }}</template>
        </el-table-column>
        <el-table-column prop="page_type" label="类型" width="80">
          <template #default="{ row }">
            <span>{{ row.page_type === 'news' ? '新闻' : '默认' }}</span>
          </template>
        </el-table-column>
        <el-table-column prop="sort_order" label="排序" width="70">
          <template #default="{ row }">{{ row.sort_order ?? '—' }}</template>
        </el-table-column>
        <el-table-column prop="status" label="状态" width="100">
          <template #default="{ row }">
            <span :class="['status-pill', row.status === 'published' ? 'published' : 'draft']">
              {{ row.status === 'published' ? '已发布' : '草稿' }}
            </span>
          </template>
        </el-table-column>
        <el-table-column prop="is_pinned" label="置顶状态" width="100">
          <template #default="{ row }">
            <span :class="['status-pill', row.is_pinned ? 'warning' : 'draft']">
              {{ row.is_pinned ? '已置顶' : '未置顶' }}
            </span>
          </template>
        </el-table-column>
        <el-table-column prop="created_at" label="创建时间" width="160">
          <template #default="{ row }">{{ formatDateTime(row.created_at) }}</template>
        </el-table-column>
        <el-table-column prop="updated_at" label="修改时间" width="160">
          <template #default="{ row }">{{ formatDateTime(row.updated_at) }}</template>
        </el-table-column>
        <el-table-column label="操作" width="240" fixed="right">
          <template #default="{ row }">
            <AdminRowActions>
              <button class="action-btn" type="button" title="预览" aria-label="预览" @click="handlePreview(row)" v-html="getIconSvg('external-link', 16)"></button>
              <el-button
                v-if="row.page_type === 'news' && canReadProjects"
                link
                type="primary"
                @click="activeNews = row"
              >关联项目</el-button>
              <button
                class="action-btn"
                :class="row.status === 'published' ? 'warning' : 'success'"
                :disabled="changingStatus.has(row.id)"
                type="button"
                :title="row.status === 'published' ? '下架' : '发布'"
                :aria-label="row.status === 'published' ? '下架' : '发布'"
                @click="handleToggleStatus(row)"
                v-html="getIconSvg(row.status === 'published' ? 'archive' : 'send', 16)"
              ></button>
              <button class="action-btn" type="button" title="编辑" aria-label="编辑" @click="openEdit(row)" v-html="getIconSvg('pencil', 16)"></button>
              <el-popconfirm title="确定删除该页面？" confirm-button-text="删除" cancel-button-text="取消" @confirm="handleDelete(row.id)">
                <template #reference>
                  <button class="action-btn danger" type="button" title="删除" aria-label="删除" v-html="getIconSvg('trash-2', 16)"></button>
                </template>
              </el-popconfirm>
            </AdminRowActions>
          </template>
        </el-table-column>
      </el-table>
    </AdminTableShell>

    <AdminEmptyState
      v-if="!loading && list.length === 0"
      icon="file-text"
      title="暂无页面"
      description="点击上方按钮创建第一个页面"
      action-label="新建页面"
      @action="openCreate"
    />

    <div class="admin-pagination-wrap" v-if="total > pageSize">
      <el-pagination v-model:current-page="page" :page-size="pageSize" :total="total" layout="total, prev, pager, next" @current-change="loadList" />
    </div>

    <NewsProjectsDrawer
      v-if="activeNews && canReadProjects"
      :key="activeNews.id"
      :news="activeNews"
      :can-write="hasPermission('pages:write')"
      @closed="activeNews = null"
    />

    <CorrectionDrawer v-if="canCorrect && correctionVisible && correctionTarget" :target="correctionTarget"
      editing :save-blocked="correctionBlock" :seo-active="assistant?.hasSession || !!offer"
      @saved="onCorrectionSaved" @close="correctionVisible = false" />
    <el-drawer v-model="drawerVisible" :title="editingId ? '编辑页面' : '新建页面'" size="min(900px, 100%)"
      :before-close="closeEditor" destroy-on-close>
      <SeoHandoffSuggestion
        v-if="offer && drawerVisible"
        ref="handoffPanel"
        v-model:title="form.meta_title"
        v-model:description="form.meta_description"
        :offer="offer"
        :draft="form"
        :saving="saving"
        :source="[form.title, form.slug, form.page_type, form.status, form.content, !!bodyEditor?.isSourceMode()]"
      />
      <div v-if="canCorrect" class="editor-correction">
        <div>
          <strong>查证文章中的政策与官方数据</strong>
          <p v-if="bodyEditor?.isSourceMode()">请先应用或取消源码修改。</p>
          <p v-else>联网核查已保存的标题和正文，未保存的编辑不会发送。</p>
        </div>
        <el-button type="primary" plain :disabled="correctionLocked" @click="correctionVisible = true">AI 政策纠错</el-button>
      </div>
      <el-form ref="formRef" :model="form" :rules="rules" label-position="top">
        <WritingAssistant
          v-if="drawerVisible"
          ref="assistant"
          :handoff-dirty="handoffPanel?.dirty"
          :key="editingId ?? 'new'"
          :subject="form.title"
          :content="form.content"
          v-model:title="form.meta_title"
          v-model:description="form.meta_description"
          :page-id="editingId ? Number(editingId) : undefined"
          :updated-at="editingUpdatedAt"
          :original-revision="editingRevision"
          :page-type="form.page_type"
          :slug="form.slug"
          :source-mode="bodyEditor?.isSourceMode()"
          :published="form.status === 'published'"
          :saving="saving"
        />
        <el-form-item label="标题" prop="title">
          <el-input v-model="form.title" />
        </el-form-item>
        <el-form-item label="标识(slug)" prop="slug">
          <el-input v-model="form.slug">
            <template #suffix>
              <el-button
                link
                type="primary"
                size="small"
                :disabled="!form.title || !form.title.trim()"
                @click="generateSlug"
              >自动生成</el-button>
            </template>
          </el-input>
        </el-form-item>
        <el-form-item label="内容" prop="content">
          <RichEditor ref="bodyEditor" v-model="form.content" body />
        </el-form-item>
        <el-form-item label="封面图片" prop="cover_image">
          <ImageInput v-model="form.cover_image" placeholder="封面图片URL" size-hint="推荐 360×240px (3:2 横向)" context="page-cover" />
        </el-form-item>
        <el-form-item label="文章标签" prop="tags">
          <el-select
            v-model="form.tags"
            multiple
            filterable
            allow-create
            default-first-option
            :multiple-limit="10"
            placeholder="输入标签后按回车创建，最多 10 个"
            style="width: 100%"
          />
        </el-form-item>
        <WritingSeoFields
          v-model:title="form.meta_title"
          v-model:description="form.meta_description"
          :slug="form.slug"
          :saving="saving"
          @optimize="assistant?.openSeo()"
        />
        <el-form-item label="是否置顶" prop="is_pinned">
          <el-switch v-model="form.is_pinned" active-text="是" inactive-text="否" />
        </el-form-item>
        <el-row :gutter="12">
          <el-col :span="8">
            <el-form-item label="模板" prop="template">
              <el-select v-model="form.template">
                <el-option label="默认" value="default" />
                <el-option label="全宽" value="fullwidth" />
                <el-option label="落地页" value="landing" />
              </el-select>
            </el-form-item>
          </el-col>
          <el-col :span="8">
            <el-form-item label="页面类型" prop="page_type">
              <el-select v-model="form.page_type">
                <el-option label="默认" value="default" />
                <el-option label="新闻" value="news" />
              </el-select>
            </el-form-item>
          </el-col>
          <el-col :span="8">
            <el-form-item label="状态" prop="status">
              <el-select v-model="form.status">
                <el-option label="草稿" value="draft" />
                <el-option label="已发布" value="published" />
              </el-select>
            </el-form-item>
          </el-col>
        </el-row>
      </el-form>
      <template #footer>
        <el-alert v-if="saveConflict" type="warning" :closable="false" :title="saveConflict" />
        <AdminDrawerFooter
          :loading="saving"
          @cancel="closeEditor(() => { drawerVisible = false; })"
          @confirm="handleSave"
        />
      </template>
    </el-drawer>
  </div>
</template>

<script setup lang="ts">
import { Search, Refresh } from '@element-plus/icons-vue';
import { ElMessage, type FormInstance, type FormRules } from 'element-plus';
import { useNotify } from '~/composables/useNotify';
import { formatDateTime } from '~/utils/date';
import { generateSlugFromText } from '~/utils/slug';
import ImageInput from '~/components/admin/ImageInput.vue';
import NewsProjectsDrawer from '~/components/admin/NewsProjectsDrawer.vue';
import CorrectionDrawer from '~/components/admin/CorrectionDrawer.vue';
import type { CorrectionTarget, SavedCorrection } from '~/utils/ai-corrections';
import { LEGACY_ABOUT_SLUG } from '~/utils/seo-indexing';
import WritingAssistant from '~/components/admin/WritingAssistant.vue';
import WritingSeoFields from '~/components/admin/WritingSeoFields.vue';
import SeoHandoffSuggestion from '~/components/admin/SeoHandoffSuggestion.vue';
import { useSeoEditorHandoff } from '~/composables/useSeoHandoff';
import RichEditor from '~/components/RichEditor.vue';
import { getIconSvg } from '~/composables/lucideIcons';

definePageMeta({ layout: 'admin', middleware: 'auth' });

const notify = useNotify();
const { hasPermission } = usePermissions();
const canReadProjects = computed(() => hasPermission('pages:read') && hasPermission('projects:read'));
const activeNews = ref<Page | null>(null);

interface PageForm {
  project_id: number | null;
  title: string;
  slug: string;
  content: string;
  cover_image: string;
  meta_title: string;
  meta_description: string;
  template: string;
  page_type: string;
  status: string;
  sort_order: number;
  is_pinned: boolean;
  tags: string[];
}

interface Page extends PageForm {
  id: string;
  base_revision: string;
  created_at: string;
  updated_at: string;
  deleted_at?: string;
}

const list = ref<Page[]>([]);
const loading = ref(false);
const saving = ref(false);
const changingStatus = reactive(new Set<string>());
const page = ref(1);
const pageSize = ref(10);
const total = ref(0);

const drawerVisible = ref(false);
const editingId = ref<string | null>(null);
const formRef = ref<FormInstance>();
const bodyEditor = ref<InstanceType<typeof RichEditor>>();
const assistant = ref<InstanceType<typeof WritingAssistant>>();
const editingUpdatedAt = ref('');
// 表单和打开时的版本一起保留。后台列表刷新、AI 核验都不能替换这个版本。
const editingRevision = ref('');
const saveConflict = ref('');

const searchQuery = ref('');
const statusFilter = ref('');
const pageTypeFilter = ref('');
const handoffPanel = ref<InstanceType<typeof SeoHandoffSuggestion>>();
const { fromWorkbench, offer, takeRequest } = useSeoEditorHandoff<Page>('page', drawerVisible, editingId);
if (fromWorkbench.value) {
  pageSize.value = 20;
  statusFilter.value = 'published';
}

let searchTimer: ReturnType<typeof setTimeout>;
const onSearch = () => {
  clearTimeout(searchTimer);
  searchTimer = setTimeout(() => {
    page.value = 1;
    loadList();
  }, 300);
};

const defaultForm = (): PageForm => ({
  project_id: null,
  title: '',
  slug: '',
  content: '',
  cover_image: '',
  meta_title: '',
  meta_description: '',
  template: 'default',
  page_type: 'default',
  status: 'draft',
  sort_order: 0,
  is_pinned: false,
  tags: [],
});

const form = reactive<PageForm>(defaultForm());

const buildPagePayload = (source: PageForm, tags: string[] = source.tags): PageForm => ({
  project_id: source.project_id,
  title: source.title,
  slug: source.slug,
  content: source.content,
  cover_image: source.cover_image,
  meta_title: source.meta_title,
  meta_description: source.meta_description,
  template: source.template,
  page_type: source.page_type,
  status: source.status,
  sort_order: source.sort_order,
  is_pinned: source.is_pinned,
  tags: [...tags],
});

const rules: FormRules = {
  title: [{ required: true, message: '请输入标题', trigger: 'blur' }],
  slug: [{ required: true, message: '请输入标识', trigger: 'blur' }],
};

let listRequest = 0;
const loadList = async () => {
  const request = ++listRequest;
  const locate = takeRequest();
  loading.value = true;
  try {
    const api = useApi();
    let url = `/admin/pages?page=${page.value}&per_page=${pageSize.value}`;
    if (searchQuery.value) url += `&title=${encodeURIComponent(searchQuery.value)}`;
    if (statusFilter.value) url += `&status=${statusFilter.value}`;
    if (pageTypeFilter.value) url += `&page_type=${encodeURIComponent(pageTypeFilter.value)}`;
    const data = await api<{ items: Page[]; total: number }>(url, locate ? { cache: 'no-store', retry: 0 } : {});
    if (request !== listRequest) return;
    list.value = data.items ?? [];
    total.value = data.total ?? 0;
    await locate?.(openEdit, () => request === listRequest && !searchQuery.value && !pageTypeFilter.value
      && page.value === 1 && statusFilter.value === 'published');
  } catch {
    if (request !== listRequest) return;
    list.value = [];
    ElMessage.error('加载页面列表失败');
  } finally {
    if (request === listRequest) loading.value = false;
  }
};

const openCreate = () => {
  editingId.value = null;
  editingUpdatedAt.value = '';
  editingRevision.value = '';
  saveConflict.value = '';
  Object.assign(form, defaultForm());
  drawerVisible.value = true;
};

const openEdit = (row: Page) => {
  editingId.value = row.id;
  editingUpdatedAt.value = row.updated_at;
  editingRevision.value = row.base_revision;
  saveConflict.value = '';
  Object.assign(form, buildPagePayload(row));
  originalBody.value = { title: row.title, content: row.content };
  correctionTarget.value = ['news', 'default'].includes(row.page_type) && row.slug.trim().replace(/^\/+|\/+$/g, '') !== LEGACY_ABOUT_SLUG
    ? { pageId: Number(row.id), title: row.title, revision: row.base_revision } : undefined;
  drawerVisible.value = true;
};

// 纠错只提交保存稿中的指定片段，编辑器的其他字段仍由用户单独保存。
const correctionApi = useCorrections();
const correctionTarget = shallowRef<CorrectionTarget>();
const correctionVisible = ref(false);
const originalBody = shallowRef<Pick<PageForm, 'title' | 'content'>>();
const correctionLocked = computed(() => saving.value || !!bodyEditor.value?.isSourceMode() || !!assistant.value?.writingBusy);
const canCorrect = computed(() => correctionApi.allowed.value && !!editingId.value && !!editingRevision.value
  && !!correctionTarget.value && drawerVisible.value);
const correctionBlock = computed(() => {
  if (correctionLocked.value) return '编辑器正在处理其他操作，请稍后再保存。';
  const original = originalBody.value;
  if (!original || form.title !== original.title || form.content !== original.content) {
    return '编辑器中有未保存的标题或正文。请先保存或撤销这些编辑，再核查最新稿。';
  }
  if (handoffPanel.value?.dirty) return '工作台转交的表单有未保存的修改。请先保存或撤销这些编辑，再核查最新稿。';
  return '';
});
watch(drawerVisible, open => {
  if (open) return;
  originalBody.value = correctionTarget.value = undefined;
  correctionVisible.value = false;
});
watch(correctionApi.allowed, value => { if (!value) correctionVisible.value = false; });
function onCorrectionSaved(article: SavedCorrection) {
  void loadList();
  if (article.page_id !== Number(editingId.value) || !drawerVisible.value) return;
  if (correctionBlock.value) {
    saveConflict.value = '纠错已保存，编辑期间的本地改动仍在表单中。请先复制修改，再打开最新稿核对。';
    return;
  }
  // 原工作台建议只适用于旧底稿，已填入或手动改过的表单由上方检查保护。
  offer.value = undefined;
  form.title = article.title;
  form.content = article.content;
  originalBody.value = { title: article.title, content: article.content };
  editingRevision.value = article.base_revision;
  editingUpdatedAt.value = article.updated_at;
  correctionTarget.value = { pageId: article.page_id, title: article.title, revision: article.base_revision };
  saveConflict.value = '';
}

const canCloseEditor = async () => !saving.value && !correctionVisible.value && (!assistant.value || await assistant.value.confirmClose());
const closeEditor = async (done: () => void) => { if (await canCloseEditor()) done(); };
onBeforeRouteLeave(canCloseEditor);

const responseStatus = (error: unknown) => (error as { response?: { status: number } } | null)?.response?.status;

const handleSave = async () => {
  if (saving.value || correctionVisible.value) return;
  if (editingId.value && !editingRevision.value) {
    saveConflict.value = '缺少页面版本，未保存。请先复制修改，再刷新列表重新编辑。';
    return;
  }
  const valid = await formRef.value?.validate().catch(() => false);
  if (!valid || !await bodyEditor.value?.confirmSave()) return;

  const normalizedTags = [...new Set((form.tags ?? []).map(tag => tag.trim()).filter(Boolean))];
  if (normalizedTags.length > 10) {
    ElMessage.warning('文章标签最多可添加 10 个');
    return;
  }
  form.tags = normalizedTags;
  saving.value = true;
  try {
    if (handoffPanel.value && !await handoffPanel.value.confirmSave()) return;
    if (assistant.value && !await assistant.value.confirmSave()) return;
    const adoption = assistant.value?.proof();
    const payload = { ...buildPagePayload(form, normalizedTags), ...(adoption ? { ai_adoption: adoption } : {}) };
    const api = useApi();
    if (editingId.value) {
      await api(`/admin/pages/${editingId.value}`, {
        method: 'PUT',
        body: adoption ? payload : { ...payload, base_revision: editingRevision.value },
      });
      handoffPanel.value?.saved();
      notify.success('更新成功');
    } else {
      await api('/admin/pages', { method: 'POST', body: payload });
      notify.success('创建成功');
    }
    drawerVisible.value = false;
    loadList();
  } catch (e) {
    const status = responseStatus(e);
    if (editingId.value && (status === 409 || status === 404)) {
      saveConflict.value = status === 409
        ? '页面版本或 SEO 采用凭证已变化，未保存。表单已保留，请先复制修改，再打开最新稿核对。'
        : '页面或 SEO 任务已失效，未保存。表单已保留，请先复制修改，再核对页面是否存在。';
      void loadList();
    }
    notify.error(e, editingId.value ? '更新页面失败' : '创建页面失败');
  } finally {
    saving.value = false;
  }
};

const handlePreview = (row: Page) => {
  window.open(`/preview/page/${row.slug}`, '_blank');
};

const handleToggleStatus = async (row: Page) => {
  if (changingStatus.has(row.id)) return;
  if (!row.base_revision) {
    notify.error(null, '缺少页面版本，请刷新列表后重新核对。');
    return;
  }
  const newStatus = row.status === 'published' ? 'draft' : 'published';
  changingStatus.add(row.id);
  try {
    const api = useApi();
    await api(`/admin/pages/${row.id}/status`, {
      method: 'PUT',
      body: { status: newStatus, base_revision: row.base_revision },
    });
    notify.success(newStatus === 'published' ? '已发布' : '已下架');
    await loadList();
  } catch (e) {
    const status = responseStatus(e);
    if (status === 409 || status === 404) {
      notify.error(null, status === 409 ? '页面已变化，未切换状态。请核对最新稿后再操作。' : '页面已不存在，未切换状态。');
      await loadList();
    } else notify.error(e, '操作失败');
  } finally {
    changingStatus.delete(row.id);
  }
};

const handleDelete = async (id: string) => {
  try {
    const api = useApi();
    await api(`/admin/pages/${id}`, { method: 'DELETE' });
    notify.success('已删除');
    loadList();
  } catch (e) {
    notify.error(e, '删除页面失败');
  }
};

const generateSlug = () => {
  if (!form.title || !form.title.trim()) {
    ElMessage.warning('请先输入标题');
    return;
  }
  const slug = generateSlugFromText(form.title);
  if (!slug) {
    ElMessage.warning('未识别到可生成 slug 的有效内容');
    return;
  }
  form.slug = slug;
};

onMounted(loadList);

onBeforeUnmount(() => {
  clearTimeout(searchTimer);
  listRequest++;
});
</script>

<style scoped>
.editor-correction { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; padding: 12px 14px; background: #f0f8f6; border: 1px solid #d1e7e2; border-radius: 10px; margin-bottom: 14px; color: #174b44; font-size: 14px; }
.editor-correction > div { flex: 1 1 235px; }
.editor-correction p { font-size: 13px; color: #486762; margin: 4px 0 0; line-height: 1.5; }
.editor-correction .el-button { margin: 0; }
</style>
