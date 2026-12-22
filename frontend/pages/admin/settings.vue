<template>
  <div>
    <AdminPageHeader
      title="网站设置"
      :description="canManagePolicy ? '统一管理站点基础信息、SEO、联系方式、第三方代码和 AI 政策监测' : '统一管理站点基础信息、SEO、联系方式和第三方代码'"
    />

    <AdminEmptyState v-if="!loaded" title="正在核对权限" action-label="重新检查" @action="loadPermissions" />
    <AdminEmptyState v-else-if="!canRead" title="无权查看网站设置" />
    <div v-else class="settings-body admin-panel-shell">
      <AdminLoadingOverlay :show="loading" />
      <AdminEmptyState v-if="loadFailed" title="网站信息读取失败" action-label="重新加载网站信息" @action="load" />

      <el-card v-for="group in siteBaseline ? groups : []" :key="group.key" class="admin-settings-card site-info">
        <template #header>
          <h3 class="admin-card-title">{{ group.label }}</h3>
        </template>

        <el-form label-width="160px" label-position="right" :disabled="!canWrite || saving">
          <el-form-item
            v-for="field in group.fields"
            :key="field.key"
            :label="field.label"
          >
            <div class="admin-field-wrap">
              <div v-if="field.key === 'same_as'" class="array-input">
                <div
                  v-for="(item, idx) in form.same_as"
                  :key="idx"
                  class="array-row"
                >
                  <el-input v-model="form.same_as[idx]" placeholder="https://" />
                  <el-button
                    type="danger"
                    :icon="Delete"
                    circle
                    size="small"
                    @click="removeSameAs(idx)"
                  />
                </div>
                <el-button type="primary" text @click="addSameAs">
                  + 添加链接
                </el-button>
              </div>

              <el-input
                v-else-if="field.textarea"
                v-model="form[field.key]"
                type="textarea"
                :rows="field.rows || 6"
                class="monospace-input"
              />

              <ImageInput
                v-else-if="field.image"
                v-model="form[field.key]"
                :placeholder="field.placeholder"
                :size-hint="field.sizeHint"
                :preview-ratio="field.previewRatio"
                :context="field.context"
              />

              <el-input v-else v-model="form[field.key]" :placeholder="field.placeholder" />

              <el-tooltip
                :content="field.tip"
                placement="right"
                effect="dark"
                raw-content
              >
                <span class="admin-tip-icon" v-html="getIconSvg('help-circle', 14)"></span>
              </el-tooltip>
            </div>
          </el-form-item>
        </el-form>
      </el-card>

      <AiPolicySettings v-if="canManagePolicy" ref="policySettings" :saving="saving" />
      <div v-if="canWrite || canManagePolicy" class="admin-save-bar">
        <p v-if="partial" role="alert" class="partial">AI 政策监测已保存，网站信息保存失败。请核对网站信息后重试。</p>
        <div v-if="siteConflict && canWrite" role="alert" class="partial">
          网站设置已被其他人修改，当前输入已保留。
          <el-button :disabled="loading || saving" @click="compareLatest">核对最新设置</el-button>
        </div>
        <el-button type="primary" size="large" :disabled="!canSave" :loading="saving" @click="save">
          保存设置
        </el-button>
      </div>
      <el-dialog v-model="comparing" title="核对网站设置" width="min(640px, 94vw)" destroy-on-close>
        <p>以下字段在其他窗口有更新。未冲突的修改会合并到表单，请核对后再保存。</p>
        <div v-for="item in changes" :key="item.key" class="site-change">
          <strong>{{ item.label }}</strong>
          <div>最新值</div>
          <pre>{{ displayValue(item.latest) }}</pre>
          <template v-if="item.overlap">
            <div>我的修改</div>
            <pre>{{ displayValue(form[item.key]) }}</pre>
            <el-radio-group v-model="choices[item.key]" :aria-label="item.label">
              <el-radio value="latest">使用最新值</el-radio>
              <el-radio value="mine">保留我的修改</el-radio>
            </el-radio-group>
          </template>
        </div>
        <template #footer>
          <el-button @click="comparing = false">取消</el-button>
          <el-button type="primary" :disabled="needsChoice" @click="mergeLatest">合并到表单</el-button>
        </template>
      </el-dialog>
    </div>
  </div>
</template>

<script setup lang="ts">
import { Delete } from '@element-plus/icons-vue';
import AiPolicySettings from '~/components/admin/AiPolicySettings.vue';
import ImageInput from '~/components/admin/ImageInput.vue';
import { getIconSvg } from '~/composables/lucideIcons';
import { useNotify } from '~/composables/useNotify';
import type { PublicSiteConfig } from '~/composables/useSiteConfig';

definePageMeta({ layout: 'admin', middleware: ['auth'] });

const notify = useNotify();
const api = useApi();
const { loaded, loadPermissions, hasPermission } = usePermissions();
const canRead = computed(() => loaded.value && hasPermission('settings:read'));
const canWrite = computed(() => canRead.value && hasPermission('settings:write'));
const canManagePolicy = computed(() => canRead.value && ['ai:policy','ai:policy-publish','ai:manage'].every(hasPermission));

interface SiteConfig extends PublicSiteConfig {
  [key: string]: any;
  notification_email: string;
}

const defaultForm = (): SiteConfig => ({
  site_name: '北极星移民',
  site_logo: '',
  site_favicon: '',
  seo_title: '',
  seo_description: '',
  seo_keywords: '',
  og_image: '',
  canonical_base: '',
  hero_title: '',
  organization_name: '',
  organization_description: '',
  organization_logo: '',
  organization_url: '',
  same_as: [],
  contact_phone: '',
  contact_phone_2: '',
  contact_email: '',
  notification_email: '',
  contact_address: '',
  contact_wechat: '',
  contact_wechat_mp: '',
  contact_wechat_video: '',
  ga_tracking_id: '',
  baidu_tongji_id: '',
  custom_head_code: '',
  custom_body_code: '',
  copyright_text: '© {year} {site_name}. All rights reserved.',
  icp_number: '',
  footer_tagline: '',
});

const tips: Record<string, string> = {
  site_name: '网站在导航栏、浏览器标题栏等位置显示的名称',
  site_logo: '网站主 Logo 图片地址，显示在页头导航栏',
  site_favicon: '浏览器标签页和搜索结果显示的小图标，建议上传 192×192px PNG',
  seo_title: '首页搜索结果使用的完整标题，仅用于首页。支持 <code>{site_name}</code> 占位符；内页使用“页面标题 - 网站名称”，页面标题已含网站名称时不重复追加',
  seo_description: '首页使用的默认 Meta 描述；内页没有独立描述时回退此内容，建议 120-160 字',
  hero_title: '首页首屏大标题（页面的 H1），建议 15-25 字，含品牌名与核心业务词。不随首页轮播变化，保证搜索引擎抓到的页面主旨稳定',
  seo_keywords: '页面关键词，用逗号分隔。现代搜索引擎权重已降低，但仍建议填写',
  og_image: '在微信、Facebook 等社交平台分享链接时显示的默认预览图',
  canonical_base: '网站首选访问域名，用于规范搜索引擎索引（如 https://www.example.com）',
  organization_name: '向 Google 知识图谱和 AI 搜索声明的企业法律实体全称',
  organization_description: '用于生成 AI 搜索摘要和知识面板的企业介绍，建议包含成立时间、核心业务和规模',
  organization_logo: 'Google 知识面板展示的 Logo，建议 112×112px 以上高清 PNG',
  organization_url: '声明机构的官方网址，用于多平台交叉验证网站真实性',
  same_as: '与官网关联的社交媒体链接（LinkedIn、公众号、小红书等）。AI 搜索引擎通过双向链接验证实体可信度',
  contact_phone: '网站底部和结构化数据中展示的客服电话',
  contact_phone_2: '网站底部和结构化数据中展示的联系电话',
  contact_email: '网站底部和结构化数据中展示的客服邮箱',
  notification_email: '接收联系咨询通知的运营邮箱，留空时不发送邮件',
  contact_address: '公司办公地址，显示在网站底部',
  contact_wechat: '微信二维码图片，显示在联系我们页面',
  contact_wechat_mp: '微信公众号二维码图片，显示在联系我们页面',
  contact_wechat_video: '企业视频号二维码图片，显示在联系我们页面',
  ga_tracking_id: 'Google Analytics 4 衡量 ID（格式：G-XXXXXXXX），用于网站流量分析',
  baidu_tongji_id: '百度统计站点 ID，用于中国国内流量分析',
  custom_head_code: '插入到每个页面 &lt;head&gt; 标签内的自定义代码（meta 验证标签、第三方脚本等）',
  custom_body_code: '插入到每个页面 &lt;/body&gt; 闭合标签前的自定义代码',
  copyright_text: '页脚版权声明。<code>{year}</code> 动态替换为当前年份，<code>{site_name}</code> 替换为网站名称',
  icp_number: 'ICP 备案号（中国大陆运营网站必需），如 沪ICP备XXXXXXXX号',
  footer_tagline: '网站 Footer 区域显示的标语/简介，用于传达品牌核心价值主张',
};

const form = ref<SiteConfig>(defaultForm());
const loading = ref(false);
const loadFailed = ref(false);
const saving = ref(false);
const partial = ref(false);
const siteBaseline = ref('');
const siteRevision = ref<number>();
const siteConflict = ref(false);
const siteDirty = computed(() => canWrite.value && !!siteBaseline.value && JSON.stringify(form.value) !== siteBaseline.value);
const policySettings = ref<InstanceType<typeof AiPolicySettings>>();
const canSave = computed(() => !saving.value && !loading.value && !siteConflict.value && !policySettings.value?.blocked
  && (siteDirty.value || (canManagePolicy.value && !!policySettings.value?.dirty)));

interface FieldDef {
  key: string;
  label: string;
  placeholder?: string;
  textarea?: boolean;
  rows?: number;
  image?: boolean;
  sizeHint?: string;
  previewRatio?: string;
  context?: string;
  tip: string;
}

interface GroupDef {
  key: string;
  label: string;
  fields: FieldDef[];
}

const groups: GroupDef[] = [
  {
    key: 'basic', label: '基础信息',
    fields: [
      { key: 'site_name', label: '网站名称', placeholder: '北极星移民', tip: tips.site_name },
      { key: 'site_logo', label: '网站 Logo', image: true, placeholder: '/images/logo.png', sizeHint: '推荐 SVG 或 200×60px PNG（透明背景）', previewRatio: '16 / 5', context: 'general', tip: tips.site_logo },
      { key: 'site_favicon', label: 'Favicon', image: true, placeholder: '上传 192×192 PNG 图标', sizeHint: '推荐 192×192px PNG', previewRatio: '1 / 1', context: 'favicon', tip: tips.site_favicon },
    ],
  },
  {
    key: 'seo', label: 'SEO 设置',
    fields: [
      { key: 'seo_title', label: '首页 SEO 标题', placeholder: '{site_name} - 业务描述', tip: tips.seo_title },
      { key: 'seo_description', label: '默认 Meta 描述', placeholder: '120-160 字，说明主营业务与地域', tip: tips.seo_description },
      { key: 'hero_title', label: '首页首屏标题（H1）', placeholder: '15-25 字，含品牌名与核心业务词', tip: tips.hero_title },
      { key: 'seo_keywords', label: '关键词', tip: tips.seo_keywords },
      { key: 'og_image', label: 'OG 分享图', image: true, sizeHint: '推荐 1200×630px (1.91:1)', previewRatio: '1.91 / 1', context: 'og-image', tip: tips.og_image },
      { key: 'canonical_base', label: '首选域名', placeholder: 'https://www.example.com', tip: tips.canonical_base },
    ],
  },
  {
    key: 'geo', label: 'GEO / 结构化数据',
    fields: [
      { key: 'organization_name', label: '机构名称', tip: tips.organization_name },
      { key: 'organization_description', label: '机构描述', tip: tips.organization_description },
      { key: 'organization_logo', label: '机构 Logo', image: true, sizeHint: '推荐 SVG 或 200×60px PNG（透明背景）', previewRatio: '16 / 5', context: 'general', tip: tips.organization_logo },
      { key: 'organization_url', label: '官网 URL', placeholder: 'https://www.example.com', tip: tips.organization_url },
      { key: 'same_as', label: '社交媒体链接', tip: tips.same_as },
    ],
  },
  {
    key: 'contact', label: '联系方式',
    fields: [
      { key: 'contact_phone', label: '客服电话', placeholder: '400-xxx-xxxx', tip: tips.contact_phone },
      { key: 'contact_phone_2', label: '联系电话', placeholder: '400-xxx-xxxx', tip: tips.contact_phone_2 },
      { key: 'contact_email', label: '客服邮箱', placeholder: 'info@example.com', tip: tips.contact_email },
      {
        key: 'notification_email',
        label: '运营通知邮箱',
        placeholder: 'operations@example.com',
        tip: tips.notification_email,
      },
      { key: 'contact_address', label: '公司地址', tip: tips.contact_address },
      { key: 'contact_wechat', label: '微信', image: true, sizeHint: '推荐 500×500px (1:1 正方形)', previewRatio: '1 / 1', context: 'qr-code', tip: tips.contact_wechat },
      { key: 'contact_wechat_mp', label: '微信公众号', image: true, sizeHint: '推荐 500×500px (1:1 正方形)', previewRatio: '1 / 1', context: 'qr-code', tip: tips.contact_wechat_mp },
      { key: 'contact_wechat_video', label: '企业视频号', image: true, sizeHint: '推荐 500×500px (1:1 正方形)', previewRatio: '1 / 1', context: 'qr-code', tip: tips.contact_wechat_video },
    ],
  },
  {
    key: 'third_party', label: '第三方代码',
    fields: [
      { key: 'ga_tracking_id', label: 'Google Analytics ID', placeholder: 'G-XXXXXXXX', tip: tips.ga_tracking_id },
      { key: 'baidu_tongji_id', label: '百度统计 ID', tip: tips.baidu_tongji_id },
      { key: 'custom_head_code', label: '自定义 Head', textarea: true, rows: 6, tip: tips.custom_head_code },
      { key: 'custom_body_code', label: '自定义 Body', textarea: true, rows: 6, tip: tips.custom_body_code },
    ],
  },
  {
    key: 'footer', label: '页脚设置',
    fields: [
      { key: 'copyright_text', label: '版权声明', tip: tips.copyright_text },
      { key: 'icp_number', label: 'ICP 备案号', placeholder: '沪ICP备XXXXXXXX号', tip: tips.icp_number },
      { key: 'footer_tagline', label: '页脚标语', tip: tips.footer_tagline },
    ],
  },
];

const readSite = async () => {
  const data = await api<SiteConfig & { revision: number }>('/admin/site-config', { retry: 0, cache: 'no-store' });
  if (!Number.isSafeInteger(data?.revision) || data.revision < 0) throw new Error('缺少网站设置版本');
  const { revision, ...values } = data;
  return { revision, values: { ...defaultForm(), ...values } as SiteConfig };
};

const comparing = ref(false);
const latest = ref<Awaited<ReturnType<typeof readSite>>>();
const choices = ref<Record<string, string>>({});
const displayValue = (value: unknown) => Array.isArray(value) ? value.join('\n') || '（空）' : value || '（空）';
const changes = computed(() => {
  if (!latest.value || !siteBaseline.value) return [];
  const original = JSON.parse(siteBaseline.value);
  const remote = latest.value.values;
  return groups.flatMap(group => group.fields).flatMap(({ key, label }) => {
    const before = JSON.stringify(original[key]);
    const after = JSON.stringify(remote[key]);
    const mine = JSON.stringify(form.value[key]);
    if (before === after || mine === after) return [];
    return [{ key, label, latest: remote[key], overlap: before !== mine }];
  });
});
const needsChoice = computed(() => changes.value.some(field => field.overlap && !choices.value[field.key]));

const compareLatest = async () => {
  if (loading.value || !canWrite.value) return;
  loading.value = true;
  try {
    const data = await readSite();
    if (!canWrite.value || !siteConflict.value) return;
    latest.value = data;
    choices.value = {};
    comparing.value = true;
  } catch (e) {
    notify.error(e, '读取最新网站设置失败，当前输入已保留');
  } finally {
    loading.value = false;
  }
};

const mergeLatest = () => {
  if (!latest.value || needsChoice.value || !canWrite.value) return;
  for (const field of changes.value) {
    if (!field.overlap || choices.value[field.key] === 'latest') form.value[field.key] = field.latest;
  }
  siteRevision.value = latest.value.revision;
  siteBaseline.value = JSON.stringify(latest.value.values);
  comparing.value = siteConflict.value = partial.value = false;
  latest.value = undefined;
};

const load = async () => {
  if (!canRead.value || loading.value) return;
  loading.value = true;
  loadFailed.value = false;
  try {
    const data = await readSite();
    if (!canRead.value) return;
    siteRevision.value = data.revision;
    form.value = data.values;
    siteBaseline.value = JSON.stringify(form.value);
  } catch {
    loadFailed.value = true;
  } finally {
    loading.value = false;
  }
};

const save = async () => {
  if (!canSave.value) return;
  const snapshot = siteDirty.value ? JSON.stringify(form.value) : '';
  const policy = policySettings.value;
  saving.value = true;
  partial.value = false;
  let policySaved = false;
  try {
    // 两组设置独立授权与持久化。先提交带修订号的监测配置，冲突时保留两组输入。
    if (canManagePolicy.value && policy?.dirty) {
      policySaved = await policy.save();
      if (!policySaved) return;
    }
    if (snapshot) {
      if (!canWrite.value) throw new Error('无权修改网站信息');
      const revision = siteRevision.value;
      if (revision === undefined) throw new Error('请重新加载网站信息');
      const saved = await api<{ revision: number }>('/admin/site-config', {
        method: 'PUT', body: { ...JSON.parse(snapshot), revision }, retry: 0,
      });
      if (!canRead.value) return;
      if (saved?.revision !== revision + 1) throw new Error('请核对网站设置版本');
      siteRevision.value = saved.revision;
      siteBaseline.value = snapshot;
    }
    notify.success('设置已保存');
  } catch (e: any) {
    partial.value = policySaved;
    if (e?.response?.status === 409 && canWrite.value) siteConflict.value = true;
    else if (!policySaved) notify.error(e, '保存失败');
  } finally {
    saving.value = false;
  }
};

const addSameAs = () => {
  if (!Array.isArray(form.value.same_as)) form.value.same_as = [];
  form.value.same_as.push('');
};
const removeSameAs = (idx: number) => form.value.same_as.splice(idx, 1);

watch(canRead, allowed => {
  if (allowed) void load();
  else {
    siteBaseline.value = '';
    siteRevision.value = undefined;
    comparing.value = siteConflict.value = partial.value = false;
    latest.value = undefined;
    form.value = defaultForm();
  }
}, { immediate: true });
</script>

<style scoped>
.settings-body {
  position: relative;
}

.partial {
  color: var(--color-warning);
  margin-bottom: 12px;
}

.site-change {
  margin-top: 16px;
}

.site-change pre {
  margin: 4px 0 10px;
  padding: 8px;
  max-height: 10rem;
  overflow: auto;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  background: var(--el-fill-color-light);
}

@media (max-width: 767px) {
  .site-info :deep(.el-form-item) {
    display: block;
  }
  .site-info :deep(.el-form-item__label) {
    width: auto !important;
    justify-content: flex-start;
  }
}

.monospace-input :deep(textarea) {
  font-family: 'Courier New', Courier, monospace;
  font-size: 13px;
}

.array-input {
  flex: 1;
}

.array-row {
  display: flex;
  gap: 8px;
  margin-bottom: 8px;
  align-items: center;
}

.admin-tip-icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 20px;
  height: 20px;
  border-radius: 50%;
  background: var(--color-border-light);
  color: var(--color-text-muted);
  cursor: help;
  flex-shrink: 0;
  margin-left: 6px;
  transition: background 0.15s, color 0.15s;
}

.admin-tip-icon:hover {
  background: var(--color-text-muted);
  color: #fff;
}
</style>
