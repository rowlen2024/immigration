<template>
  <div class="contact-page">
    <div class="container">
      <ProjectBreadcrumb :items="breadcrumbs" />

      <h1 class="page-title">联系北极星移民</h1>
      <p class="page-subtitle">留下联系方式，与顾问讨论您的需求。</p>

      <div class="contact-grid">
        <!-- Contact Form -->
        <div class="contact-form-wrapper">
          <div v-if="submitSuccess" ref="successRef" class="success-message" tabindex="-1" role="status">
            <div class="success-icon" aria-hidden="true">&#10003;</div>
            <h3>提交成功</h3>
            <p>顾问会尽快联系您。</p>
            <button type="button" class="public-button public-button--gold" @click="resetForm">再次提交</button>
          </div>

          <form v-else ref="formRef" class="contact-form" novalidate @submit.prevent="handleSubmit">
            <PublicFormField
              v-slot="{ control }"
              id="name"
              class="form-group"
              label="姓名"
              required
              reserve-feedback
              :error="errors.name"
            >
              <input
                v-bind="control"
                v-model="form.name"
                type="text"
                autocomplete="name"
                placeholder="请输入姓名"
                @input="errors.name && validateField('name')"
                @blur="validateField('name')"
              />
            </PublicFormField>

            <PublicFormField
              v-slot="{ control }"
              id="phone"
              class="form-group"
              label="联系电话"
              hint="境外号码请加区号，例如 +852。"
              required
              reserve-feedback
              :error="errors.phone"
            >
              <input
                v-bind="control"
                v-model="form.phone"
                type="tel"
                autocomplete="tel"
                placeholder="请输入联系电话"
                @input="errors.phone && validateField('phone')"
                @blur="validateField('phone')"
              />
            </PublicFormField>

            <PublicFormField
              v-slot="{ control }"
              id="email"
              class="form-group"
              label="邮箱（选填）"
              reserve-feedback
              :error="errors.email"
            >
              <input
                v-bind="control"
                v-model="form.email"
                type="email"
                autocomplete="email"
                placeholder="请输入邮箱"
                @input="errors.email && validateField('email')"
                @blur="validateField('email')"
              />
            </PublicFormField>

            <div class="form-group">
              <PublicSearchSelect
                v-model="selectedProject"
                id="contact-project"
                label="意向项目（选填）"
                placeholder="请选择意向项目"
                search-label="搜索项目"
                search-placeholder="例如 EB-5 或香港"
                :options="projectOptions"
                :remote="pickerState"
                @search="searchProjects"
                @change-page="changeProjectPage"
                :loading="projectListPending"
                :error="projectListError ? '意向项目加载失败，请重试' : undefined"
                @retry="refreshProjectList()"
              />
              <p v-if="projectUnavailable" role="status" class="field-hint">原意向项目已不可用，您可以重新选择或不选项目继续提交。</p>
              <p v-else-if="showProjectPrefillHint" class="field-hint">已根据您浏览的项目预选，可更改。</p>
            </div>

            <PublicFormField v-slot="{ control }" id="message" class="form-group" label="留言（选填）">
              <textarea
                v-bind="control"
                v-model="message"
                class="form-textarea"
                rows="3"
                placeholder="告诉我们您想了解的问题"
              ></textarea>
            </PublicFormField>

            <div v-if="submitError" class="submit-error">
              <span role="alert">{{ submitError }}</span>
              <button type="button" class="public-button retry-btn" :disabled="submitting" @click="handleSubmit">重试</button>
            </div>

            <button
              type="submit"
              class="public-button public-button--gold btn-submit"
              :disabled="submitting"
            >
              <span v-if="submitting" class="spinner" aria-hidden="true"></span>
              {{ submitting ? '提交中...' : '提交咨询' }}
            </button>
            <p class="submission-hint">顾问将使用您填写的联系方式回复本次咨询。</p>
          </form>
          <div v-if="siteConfig?.contact_phone || siteConfig?.contact_wechat" class="contact-quick-links">
            <a v-if="siteConfig?.contact_phone" :href="`tel:${siteConfig.contact_phone}`">拨打咨询热线</a>
            <details v-if="siteConfig?.contact_wechat">
              <summary>微信咨询</summary>
              <img class="contact-qr-img" :src="siteConfig.contact_wechat" alt="微信咨询二维码" loading="lazy" />
            </details>
          </div>
        </div>

        <!-- Contact Info Sidebar -->
        <div class="contact-info">
          <div class="info-section">
            <h3 class="info-title">联系方式</h3>
            <ul class="info-list">
              <li v-if="siteConfig?.contact_phone" class="info-item">
                <span class="info-label">客服电话</span>
                <a :href="`tel:${siteConfig.contact_phone}`" class="info-value">{{ siteConfig.contact_phone }}</a>
              </li>
              <li v-if="siteConfig?.contact_phone_2" class="info-item">
                <span class="info-label">联系电话</span>
                <a :href="`tel:${siteConfig.contact_phone_2}`" class="info-value">{{ siteConfig.contact_phone_2 }}</a>
              </li>
              <!--
              <li class="info-item">
                <span class="info-label">邮箱</span>
                <a v-if="siteConfig?.contact_email" :href="`mailto:${siteConfig.contact_email}`" class="info-value">{{ siteConfig.contact_email }}</a>
              </li>
              -->
              <li v-if="siteConfig?.contact_address" class="info-item">
                <span class="info-label">地址</span>
                <span class="info-value">{{ siteConfig.contact_address }}</span>
              </li>
              <li v-if="siteConfig?.contact_wechat" class="info-item">
                <span class="info-label">微信</span>
                <span class="info-value">
                  <img :src="siteConfig.contact_wechat" alt="微信咨询二维码" class="contact-qr-img" loading="lazy" />
                </span>
              </li>
              <li v-if="siteConfig?.contact_wechat_mp" class="info-item">
                <span class="info-label">微信公众号</span>
                <span class="info-value">
                  <img :src="siteConfig.contact_wechat_mp" alt="微信公众号二维码" class="contact-qr-img" loading="lazy" />
                </span>
              </li>
              <li v-if="siteConfig?.contact_wechat_video" class="info-item">
                <span class="info-label">企业视频号</span>
                <span class="info-value">
                  <img :src="siteConfig.contact_wechat_video" alt="企业视频号二维码" class="contact-qr-img" loading="lazy" />
                </span>
              </li>
            </ul>
          </div>
          <!--
          <div class="info-section">
            <h3 class="info-title">服务时间</h3>
            <div class="info-value">
              <p>周一至周五：9:00 - 18:00</p>
              <p>周六：10:00 - 16:00</p>
              <p>周日及法定节假日：休息</p>
            </div>
          </div>
        -->
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { HOME_BREADCRUMB } from '~/utils/breadcrumb'
import { buildContactPageJsonLd, toJsonLdScripts } from '~/utils/jsonld'

/** 联系页面的稳定面包屑路径。 */
const breadcrumbs = [
  HOME_BREADCRUMB,
  { label: '联系我们', href: '/contact' },
]

useSeo({
  title: '联系我们',
  description: '联系北极星移民，获取专业投资移民咨询。电话、微信、邮箱、地址等联系方式一应俱全。',
  breadcrumbs,
});

const { siteConfig } = useMygoSiteConfig();
const route = useRoute();

/**
 * 联系页描述。结构化数据的 description 复用同一份文案，
 * 保证 JSON-LD 与页面 meta description 一致，也避免两处维护。
 */
const contactDescription = '联系北极星移民，获取专业投资移民咨询。电话、微信、邮箱、地址等联系方式一应俱全。';

// 联系页结构化数据：便于本地商户与联系面板富结果。
useHead(() => {
  const sc = siteConfig.value;
  if (!sc) return {};

  return {
    script: toJsonLdScripts(
      buildContactPageJsonLd(
        `联系我们${sc.site_name?.trim() ? ` - ${sc.site_name.trim()}` : ''}`,
        contactDescription,
        {
          '@type': 'ContactPoint',
          telephone: sc.contact_phone || '',
          email: sc.contact_email || '',
          contactType: 'customer service',
          areaServed: 'CN',
          availableLanguage: ['zh-CN', 'en'],
          ...(sc.contact_address ? { address: { '@type': 'PostalAddress', streetAddress: sc.contact_address } } : {}),
        },
      ),
    ),
  };
});

/** 单个公开项目选项。 */
interface ProjectOption {
  /** 用于咨询和对比的原始路径。 */
  slug: string;
  /** 公开展示名称。 */
  name: string;
}

/** 官网项目选项保留原始分页响应。 */
interface ProjectPage {
  /** 当前页的可见项目。 */
  data: ProjectOption[];
  /** 筛选后的分页统计。 */
  pagination: {
    /** 匹配项目的总数。 */
    total: number;
  };
}

/** 访客手动选择后不再按来源项目覆盖。 */
const projectOverride = ref<string | null>(null);
/** 选择失效时保留其余表单内容，提示重新选择。 */
const projectUnavailable = ref(false);
/** 将来源和对比路径合并为一次精确查询，手动更换后只核对当前选择。 */
const projectSlugs = computed(() => {
  const primary = projectOverride.value ?? route.query.project;
  if (typeof primary !== 'string' || !primary || primary === 'other') return [];
  const secondary = route.query.compare;
  return primary === route.query.project && typeof secondary === 'string' && secondary && secondary !== primary
    ? [primary, secondary] : [primary];
});

/** 只有打开选择器时才读取候选项目。 */
const projectQuery = ref<{
  /** 从第一页开始搜索。 */
  page: number;
  /** 原样交给服务端匹配名称和路径。 */
  keyword: string;
} | null>(null);
/** 每次只取一页意向项目。 */
const projectPageSize = 20;
/** 预填信息与候选列表独立刷新，搜索和翻页不影响已选项。 */
const selectionKey = 'public:projects:options:contact';
/** 仅弹窗打开时参与版本刷新。 */
const pageKey = 'public:projects:options:contact-page';
usePublicDataFreshness(() => (projectQuery.value ? [selectionKey, pageKey] : [selectionKey]).map(dataKey => ({
  versionKey: 'public:projects:list',
  dataKey,
})));

/** 按原始路径定位预填项目，返回空列表时不回填链接中的无效项目。 */
const {
  data: publishedProjects,
  pending: projectListPending,
  error: projectListError,
  refresh: refreshProjectList,
} = await useAsyncData(selectionKey, async (_app, { signal }) => {
  const slugs = projectSlugs.value;
  if (!slugs.length) return [];
  const response = await $fetch<ProjectPage>('/api/v1/projects/options', {
    query: {
      slug: slugs,
      page: 1,
      per_page: slugs.length,
    },
    signal,
  });
  return response.data;
}, { watch: [projectSlugs] });

/** 分页选项不进入首屏，后一次搜索取消仍在途的旧查询。 */
const { data: candidates, pending: loadingPage, error: pageError } = useAsyncData(pageKey, (_app, { signal }) => {
  if (!projectQuery.value) return Promise.resolve(null);
  return $fetch<ProjectPage>('/api/v1/projects/options', {
    query: {
      ...projectQuery.value,
      per_page: projectPageSize,
    },
    signal,
  });
}, {
  server: false,
  watch: [projectQuery],
});

/** 打开或输入搜索词回到第一页，关闭时取消未完成的查询。 */
function searchProjects(keyword: string | null) {
  projectQuery.value = keyword === null ? null : {
    page: 1,
    keyword,
  };
}

/** 保留关键词翻页，重复当前页可重试失败的请求。 */
function changeProjectPage(page: number) {
  projectQuery.value = {
    page,
    keyword: projectQuery.value!.keyword,
  };
}

// 项目下架可能让正在查看的末页消失，按本次查询总数回到最后一个有效页。
watch(candidates, result => {
  if (!result || !projectQuery.value) return;
  const lastPage = Math.max(1, Math.ceil(result.pagination.total / projectPageSize));
  if (projectQuery.value.page > lastPage) changeProjectPage(lastPage);
});

/** 空搜索保留两种非项目意向，搜索时仅显示匹配项。 */
const projectOptions = computed(() => {
  const keyword = projectQuery.value?.keyword ?? '';
  const options = (candidates.value?.data ?? []).map(item => ({
    value: item.slug,
    label: item.name,
  }));
  if ('暂不选择'.includes(keyword)) options.unshift({
    value: '',
    label: '暂不选择',
  });
  if ('其他或尚不确定'.includes(keyword) || 'other'.includes(keyword.toLowerCase())) options.push({
    value: 'other',
    label: '其他或尚不确定',
  });
  return options;
});

const form = reactive({
  name: '',
  phone: '',
  email: '',
});

/** 链接预选仅使用公开接口实际返回的同路径项目。 */
const sourceProject = computed(() => publishedProjects.value?.find(({ slug }) => slug === route.query.project));
/** 下架或未命中的对比方不参与自动留言。 */
const sourceComparison = computed(() => publishedProjects.value?.find(({ slug }) => slug === route.query.compare));
const messageOverride = ref<string | null>(null);
const selectedProject = computed({
  get: () => projectOverride.value ?? sourceProject.value?.slug ?? '',
  set: (value) => {
    projectOverride.value = value;
    projectUnavailable.value = false;
  },
});
/** 仅在成功刷新后清除已下架的手动选项，网络失败时保留原选择。 */
watch(publishedProjects, rows => {
  const slug = projectOverride.value;
  if (rows && slug && slug !== 'other' && !rows.some(item => item.slug === slug)) {
    projectOverride.value = '';
    projectUnavailable.value = true;
  }
});

/** 弹窗选项与触发按钮的名称分别来自分页和精确查询。 */
const pickerState = computed(() => ({
  selectedLabel: selectedProject.value === 'other' ? '其他或尚不确定'
    : publishedProjects.value?.find(item => item.slug === selectedProject.value)?.name,
  page: projectQuery.value?.page ?? 1,
  pages: Math.ceil((candidates.value?.pagination.total ?? 0) / projectPageSize),
  pending: loadingPage.value,
  failed: !!pageError.value,
}));
const showProjectPrefillHint = computed(() => projectOverride.value === null && !!sourceProject.value);
const comparisonMessage = computed(() => {
  const primary = sourceProject.value;
  const secondary = sourceComparison.value;
  if (!primary || !secondary || primary.slug === secondary.slug || selectedProject.value !== primary.slug) return '';
  return `我想咨询「${primary.name}」与「${secondary.name}」的对比。`;
});
const message = computed({
  get: () => messageOverride.value ?? comparisonMessage.value,
  set: (value) => { messageOverride.value = value; },
});

const fields = ['name', 'phone', 'email'] as const;
type ContactField = typeof fields[number];
const errors = reactive<Partial<Record<ContactField, string>>>({});
const formRef = ref<HTMLFormElement | null>(null);
const successRef = ref<HTMLElement | null>(null);
const submitting = ref(false);
const submitSuccess = ref(false);
const submitError = ref<string | null>(null);

function phoneNumber(value: string) {
  return value.replace(/[\s()-]/g, '');
}

function fieldError(field: ContactField) {
  const value = form[field].trim();
  switch (field) {
    case 'name':
      if (!value) return '请输入姓名';
      if (value.length < 2) return '姓名至少 2 个字符';
      break;
    case 'phone':
      if (!value) return '请输入电话号码';
      if (!/^(1\d{10}|\+[1-9]\d{6,14})$/.test(phoneNumber(value))) {
        return '请输入有效的联系电话，境外号码请加区号';
      }
      break;
    case 'email':
      if (value && !/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(value)) return '请输入有效的邮箱地址';
      break;
  }
}

function validateField(field: ContactField) {
  const error = fieldError(field);
  if (error) errors[field] = error;
  else delete errors[field];
}

async function handleSubmit() {
  if (submitting.value) return;
  fields.forEach(validateField);
  if (fields.some((field) => errors[field])) {
    await nextTick();
    formRef.value?.querySelector<HTMLElement>('[aria-invalid="true"]')?.focus();
    return;
  }

  submitting.value = true;
  submitError.value = null;

  try {
    await $fetch('/api/v1/leads', {
      method: 'POST',
      body: {
        name: form.name.trim(),
        phone: phoneNumber(form.phone),
        email: form.email.trim(),
        interested_project: selectedProject.value,
        message: message.value.trim(),
        source: 'website_contact',
      },
    });
    submitSuccess.value = true;
    await nextTick();
    successRef.value?.focus();
  } catch (error) {
    // 提交前可能刚好下架，保留手写内容，由访客确认是否改选后再提交。
    if ((error as { status?: number }).status === 409) {
      projectOverride.value = '';
      projectUnavailable.value = true;
      await nextTick();
      formRef.value?.querySelector<HTMLElement>('#contact-project')?.focus();
      return;
    }
    submitError.value = '提交失败，请稍后重试';
  } finally {
    submitting.value = false;
  }
}

async function resetForm() {
  form.name = '';
  form.phone = '';
  form.email = '';
  projectOverride.value = null;
  projectUnavailable.value = false;
  messageOverride.value = null;
  submitSuccess.value = false;
  submitError.value = null;
  fields.forEach((field) => delete errors[field]);
  await nextTick();
  formRef.value?.querySelector<HTMLInputElement>('#name')?.focus();
}

</script>

<style scoped>
.page-title {
  font-size: 36px;
  font-weight: 700;
  color: var(--text-primary);
  margin-bottom: 12px;
}

.page-subtitle {
  font-size: 16px;
  color: var(--text-secondary);
  margin-bottom: 40px;
}

.contact-grid {
  display: grid;
  grid-template-columns: 1.2fr 0.8fr;
  gap: 48px;
  margin-bottom: 48px;
}

/* Form */
.contact-form {
  background-color: var(--bg-white);
  padding: 32px;
  border: 1px solid var(--color-border);
  border-radius: var(--radius-lg);
}

.form-group {
  margin-bottom: 16px;
}

.form-group.public-form-field--reserve-feedback {
  margin-bottom: 8px;
}

.form-textarea {
  resize: vertical;
  min-height: 88px;
}

.field-hint,
.submission-hint {
  margin-top: 6px;
  color: var(--color-text-secondary);
  font-size: 13px;
}

.submit-error {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  background-color: var(--color-danger-soft);
  color: var(--color-danger);
  padding: 12px 16px;
  border-radius: var(--radius-md);
  font-size: 14px;
  margin-bottom: 16px;
}

.retry-btn {
  flex-shrink: 0;
}

.btn-submit {
  width: 100%;
  font-size: 16px;
  font-weight: 700;
}

.spinner {
  display: inline-block;
  width: 16px;
  height: 16px;
  border: 2px solid transparent;
  border-top-color: currentColor;
  border-right-color: currentColor;
  border-radius: 50%;
  animation: spin 0.6s linear infinite;
  margin-right: 6px;
  vertical-align: middle;
}

@keyframes spin {
  to { transform: rotate(360deg); }
}

/* Success Message */
.success-message {
  text-align: center;
  padding: 60px 40px;
  background-color: var(--bg-white);
  border-radius: var(--radius-lg);
  box-shadow: var(--shadow-sm);
}

.success-icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 80px;
  height: 80px;
  border-radius: 50%;
  background-color: var(--color-success-soft);
  color: var(--color-success);
  font-size: 36px;
  margin-bottom: 20px;
}

.success-message h3 {
  font-size: 24px;
  font-weight: 700;
  color: var(--text-primary);
  margin-bottom: 8px;
}

.success-message p {
  font-size: 16px;
  color: var(--text-secondary);
  margin-bottom: 28px;
}

/* Contact Info */
.contact-info {
  display: flex;
  flex-direction: column;
  gap: 32px;
}

.contact-quick-links {
  display: none;
}

.info-section {
  background-color: var(--bg-light);
  padding: 28px;
  border-radius: var(--radius-lg);
}

.info-title {
  font-size: 18px;
  font-weight: 700;
  color: var(--text-primary);
  margin-bottom: 16px;
  padding-bottom: 12px;
  border-bottom: 2px solid var(--accent);
}

.info-list {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.info-item {
  display: flex;
  gap: 12px;
  font-size: 14px;
}

.info-label {
  font-weight: 600;
  color: var(--text-primary);
  white-space: nowrap;
  width: 80px;
  flex-shrink: 0;
}

.info-value {
  color: var(--text-secondary);
  line-height: 1.8;
}

.info-value a {
  color: var(--primary);
  transition: color 0.2s ease;
}

.info-value a:hover {
  color: var(--accent-dark);
}

.contact-qr-img {
  width: 120px;
  aspect-ratio: 1;
  object-fit: contain;
  border-radius: var(--radius-sm);
  border: 1px solid var(--border-color);
}

@media (max-width: 1023px) {
  .page-title {
    font-size: 32px;
  }

  .contact-grid {
    grid-template-columns: 1fr 1fr;
    gap: 32px;
  }

  .contact-qr-img {
    width: 100px;
  }
}

@media (max-width: 767px) {
  .page-title {
    font-size: 28px;
  }

  .page-subtitle {
    font-size: 15px;
    margin-bottom: 24px;
  }

  .contact-grid {
    grid-template-columns: 1fr;
    gap: 16px;
  }

  .contact-info {
    display: none;
  }

  .contact-form {
    padding: 0;
    border: 0;
  }

  .contact-quick-links {
    display: flex;
    flex-wrap: wrap;
    align-items: flex-start;
    gap: 8px 16px;
    margin-top: 14px;
    padding-top: 4px;
    border-top: 1px solid var(--color-border);
    color: var(--color-primary);
    font-size: 14px;
    font-weight: 600;
  }

  .contact-quick-links a,
  .contact-quick-links summary {
    min-height: 44px;
    padding-block: 11px;
    cursor: pointer;
  }

  .success-message {
    padding: 40px 24px;
  }

  .success-icon {
    width: 64px;
    height: 64px;
    font-size: 28px;
  }

  .contact-qr-img {
    width: 100px;
  }
}
</style>
