<template>
  <section class="seo-editor" aria-label="SEO 文案">
    <el-form-item label="SEO 标题" :prop="category ? 'seo_title' : 'meta_title'">
      <el-input
        v-model="title"
        :maxlength="category ? 128 : undefined"
        :placeholder="category ? '留空时使用类目名称' : '留空时使用页面标题'"
      >
        <template #suffix><span class="seo-count">{{ count(title) }} / 128</span></template>
      </el-input>
    </el-form-item>
    <el-form-item label="SEO 描述" :prop="category ? 'seo_description' : 'meta_description'">
      <el-input
        v-model="description"
        type="textarea"
        :maxlength="category ? 512 : undefined"
        :autosize="{ minRows: 3, maxRows: 8 }"
        :placeholder="category ? '留空时使用类目简介' : '留空时使用正文摘要'"
      />
      <div class="seo-count">{{ count(description) }} / 512</div>
    </el-form-item>

    <p v-if="redirected" class="seo-warning">此页面重定向到独立的「关于我们」页，修改这里的 SEO 文案不会更新 /about。</p>
    <div v-else-if="authorized" class="seo-assistant">
      <div class="seo-row">
        <el-button link type="primary" :aria-expanded="showInput" @click="showInput = !showInput">
          {{ showInput ? '收起发送内容' : '查看发送内容' }}
        </el-button>
        <span class="seo-muted">{{ sendExcerpt ? '自动附带脱敏摘录' : '仅发送主题、标题和描述' }}</span>
        <div class="seo-controls">
          <el-button v-if="pending" @click="cancel">取消生成</el-button>
          <el-button
            class="seo-run" type="primary" :icon="MagicStick" :loading="!!pending"
            :aria-busy="!!pending" :disabled="saving" @click="generate"
          >
            {{ pending ? '生成中…' : runLabel }}
          </el-button>
        </div>
      </div>
      <p class="seo-muted">点击后由 Sub2API 转发给模型。每次生成或换一版都可能计费。</p>
      <p v-if="sourceMode" class="seo-warning">正文源码尚未应用，已暂停附带正文。如需使用，请先应用或取消源码修改。</p>
      <div v-if="showInput" class="seo-input">
        <el-checkbox :model-value="sendExcerpt" :disabled="sourceMode" @change="value => includeExcerpt = !!value">
          {{ category ? '附带类目简介摘录' : '附带正文摘录' }}
        </el-checkbox>
        <p v-if="prepared.error" class="seo-warning">{{ prepared.error }}</p>
        <dl v-else>
          <template v-for="field in inputFields" :key="field">
            <dt>{{ sourceLabels[field] }}</dt>
            <dd>{{ prepared.payload[field] || '未填写' }}</dd>
          </template>
        </dl>
        <p class="seo-muted">请核对发送内容，删除个人资料或密钥。自动脱敏可能有遗漏。</p>
      </div>
      <p v-if="(showInput || result) && sendExcerpt && prepared.partial" class="seo-warning">仅参考部分{{ category ? '简介' : '正文' }}，请核对条件及例外。</p>
      <p v-if="error" role="alert" class="seo-warning">{{ error }}</p>
      <div class="seo-row" role="status">
        <span>{{ pending ? '正在生成，仍可编辑或保存…' : message }}</span>
        <el-button v-if="history.length" link type="primary" :disabled="!!pending || saving" @click="undo">撤销采用</el-button>
      </div>
      <div v-if="result" class="seo-result">
        <p v-if="result.focus"><strong>本页主要回答</strong>　{{ result.focus }}</p>
        <details v-if="result.basis?.length">
          <summary>查看依据</summary>
          <p v-for="(item, index) in result.basis" :key="index">{{ sourceLabels[item.source] }} · {{ item.quote }}</p>
        </details>
        <div v-if="preview" class="seo-preview">
          <span class="seo-muted">搜索展示示意 · {{ count(preview.title) }} 字</span>
          <p class="seo-heading">{{ preview.title }}</p>
          <p>{{ preview.description }}</p>
          <p v-if="!site" class="seo-muted">站点信息暂不可用，未展示品牌后缀与站点默认值。</p>
        </div>
        <p>{{ result.reason }}</p>
        <p v-for="(warning, index) in result.warnings" :key="index" class="seo-warning">{{ warning }}</p>
        <div v-if="preview" class="seo-actions">
          <div v-for="item in actions" :key="item.action">
            <el-button
              :type="item.action === 'both' ? 'primary' : 'default'"
              :disabled="!!item.reason || !!pending || saving"
              @click="apply(item.action)"
            >{{ item.label }}</el-button>
            <p v-if="item.reason" class="seo-muted" tabindex="0" :aria-label="item.label + '不可用，' + item.reason">{{ item.reason }}</p>
          </div>
        </div>
        <p v-if="preview" class="seo-muted">采用只会填入表单。{{ published ? '保存后会更新线上文案。' : '保存后仍为草稿。' }}</p>
      </div>
    </div>
  </section>
</template>

<script setup lang="ts">
import { MagicStick } from '@element-plus/icons-vue';
import { AI_REQUEST_TIMEOUT_MS } from '~/utils/ai-timeout';
import { prepareSeoInput, type SeoAction, type SeoFields, type SeoResult } from '~/utils/seo-input';
import { formatSeoDescription, formatSeoTitle, type SeoDisplayConfig } from '~/utils/seo-display';
import { extractSummary } from '~/utils/richtext';

const props = defineProps<{
  kind: 'page' | 'category';
  subject: string;
  content: string;
  slug: string;
  pageType?: string;
  sourceMode?: boolean;
  saving: boolean;
  published: boolean;
}>();
const title = defineModel<string>('title', { default: '' });
const description = defineModel<string>('description', { default: '' });
const api = useApi();
const notify = useNotify();
const { hasPermission, loadPermissions } = usePermissions();
const category = computed(() => props.kind === 'category');
const authorized = computed(() => hasPermission('ai:seo') && hasPermission(category.value ? 'projects:write' : 'pages:write'));
const redirected = computed(() => !category.value && props.slug?.trim().replace(/^\/+|\/+$/g, '') === 'about');
const count = (text: string) => Array.from(text).length;
const seenPreview = useState('seo-send-preview-seen', () => false);
const showInput = ref(!seenPreview.value);
const includeExcerpt = ref(true);
const sendExcerpt = computed(() => includeExcerpt.value && !props.sourceMode);
const sourceLabels = computed(() => ({
  subject: category.value ? '类目名称' : '页面标题',
  title: 'SEO 标题',
  description: 'SEO 描述',
  excerpt: category.value ? '简介摘录' : '正文摘录',
}));
const inputFields = computed(() => sendExcerpt.value
  ? ['subject', 'title', 'description', 'excerpt'] as const
  : ['subject', 'title', 'description'] as const);
const fields = (): SeoFields => ({ title: title.value, description: description.value });
const prepared = computed(() => prepareSeoInput({
  kind: props.kind,
  pageType: props.pageType,
  subject: props.subject || '',
  ...fields(),
  content: sendExcerpt.value ? props.content || '' : '',
}));
const site = shallowRef<SeoDisplayConfig>();
const result = shallowRef<SeoResult>();
const message = ref('');
const error = ref('');
const pending = shallowRef<AbortController>();
const runLabel = computed(() => result.value ? '换一版' : title.value.trim() || description.value.trim() ? 'AI 优化' : '生成 SEO 文案');
const history = ref<Partial<SeoFields>[]>([]);
const labels = { suggested: '优化建议', keep: '建议保留原文', needs_input: '需要补充信息', needs_review: '请先核实材料' };
const keys = ['title', 'description'] as const;
let expected = fields();
let original = fields();

const stop = () => {
  pending.value?.abort();
  pending.value = undefined;
};
const cancel = () => {
  stop();
  message.value = '已取消生成，原稿已保留。';
};
const invalidate = () => {
  if (pending.value || result.value) message.value = '材料已更改，旧建议已停用。';
  stop();
  result.value = undefined;
  error.value = '';
};
watch([() => props.subject, () => props.content, () => props.slug, () => props.pageType,
  () => props.sourceMode, includeExcerpt, authorized], invalidate);
watch(() => props.saving, value => { if (value && pending.value) cancel(); });
watch([title, description], () => {
  const current = fields();
  const edited = keys.filter(key => current[key] !== expected[key]);
  if (!edited.length) return;
  // 手改过的字段即使改回原值，也不再允许撤销动作覆盖。
  for (const entry of history.value) for (const key of edited) delete entry[key];
  history.value = history.value.filter(entry => Object.keys(entry).length);
  expected = current;
  invalidate();
});
onBeforeUnmount(stop);

const loadSite = async () => {
  if (site.value) return;
  try {
    const response = await $fetch<{ data: SeoDisplayConfig }>('/api/v1/site-config', { retry: 0 });
    site.value = response.data;
  } catch {
    // 公开品牌信息不可用不影响原稿、生成与保存。
  }
};

const failures: Record<number, string> = {
  400: '无法处理输入，请检查发送内容和长度。',
  403: '当前账号无权生成，已保留原稿。',
  422: '内容可能含个人资料或敏感信息，请检查后重试。',
  429: '调用频率过高或额度已用完，请稍后重试。',
  502: '模型未返回有效建议，请稍后重试。',
  503: 'AI 服务暂不可用，请联系管理员检查模型设置和技能。',
  504: '生成超时，请稍后重试。',
};
function validResult(data: SeoResult) {
  if (!data || !Object.hasOwn(labels, data.status) || typeof data.reason !== 'string'
    || !Array.isArray(data.warnings) || !Array.isArray(data.basis)) return false;
  if (data.status !== 'suggested') return !data.suggestion && !data.apply;
  const pair = data.suggestion;
  return pair && keys.every(key => typeof pair[key] === 'string' && pair[key].trim())
    && count(pair.title) <= 128 && count(pair.description) <= 512
    && data.apply?.both?.allowed === true;
}

const generate = async () => {
  if (pending.value || props.saving || redirected.value || !authorized.value) return;
  const { payload, error: inputError } = prepared.value;
  if (inputError) {
    showInput.value = true;
    return;
  }
  seenPreview.value = true;
  const request = new AbortController();
  // 使用自有 signal 时 ofetch 不会启动内置超时。
  const timeout = setTimeout(() => request.abort(), AI_REQUEST_TIMEOUT_MS);
  pending.value = request;
  const before = fields();
  message.value = error.value = '';
  try {
    const endpoint = category.value ? '/admin/project-categories/seo-suggestions' : '/admin/pages/seo-suggestions';
    const data = await api<SeoResult>(endpoint, {
      method: 'POST', body: payload, signal: request.signal, retry: 0,
    });
    if (pending.value !== request) return;
    if (!validResult(data)) {
      error.value = failures[502];
      return;
    }
    // 模型原样返回脱敏字段时，不把清理后的空格或联系方式覆盖回原稿。
    if (data.suggestion) {
      for (const key of keys) {
        if (data.suggestion[key] === payload[key]) data.suggestion[key] = before[key];
      }
    }
    original = before;
    result.value = data;
    showInput.value = false;
    message.value = labels[data.status];
    if (data.status === 'suggested') void loadSite();
  } catch (err: any) {
    if (pending.value !== request) return;
    const status = request.signal.aborted ? 504 : err?.response?.status;
    error.value = failures[status] || '生成失败，请检查网络后重试。';
    if (status === 403) {
      result.value = undefined;
      notify.error(null, failures[403]);
      await loadPermissions();
    }
  } finally {
    clearTimeout(timeout);
    if (pending.value === request) pending.value = undefined;
  }
};

const candidate = computed(() => result.value?.status === 'suggested' ? result.value.suggestion : undefined);
const preview = computed(() => {
  const pair = candidate.value;
  if (!pair) return;
  const description = pair.description.trim() || (category.value ? props.content?.trim() : extractSummary(props.content, 160));
  return {
    title: formatSeoTitle(pair.title || props.subject, site.value),
    description: formatSeoDescription(description, site.value),
  };
});
const compose = (action: SeoAction): SeoFields => ({
  title: action === 'description' ? title.value : candidate.value!.title,
  description: action === 'title' ? description.value : candidate.value!.description,
});
const blockReason = (action: SeoAction) => {
  const pair = compose(action);
  if (keys.every(key => pair[key] === fields()[key])) return '与当前文案一致';
  if (pair.title !== original.title && original.title.includes('{site_name}') && !pair.title.includes('{site_name}')) {
    return '请保留站点名称占位符';
  }
  // 先单独采用一项，再采用另一项时，校验的是最终完整组合。
  const combination = action === 'both' || (pair.title !== original.title && pair.description !== original.description)
    ? 'both' : action;
  const rule = result.value?.apply?.[combination];
  if (rule?.allowed === true) return '';
  return typeof rule?.reason === 'string' && rule.reason.trim() ? rule.reason : '缺少该组合的校验结果';
};
const actions = computed(() => (['title', 'description', 'both'] as const).map(action => ({
  action, label: { title: '采用标题', description: '采用描述', both: '全部采用' }[action], reason: blockReason(action),
})));
const write = (pair: SeoFields) => {
  expected = pair;
  title.value = pair.title;
  description.value = pair.description;
};
const apply = (action: SeoAction) => {
  if (!authorized.value || !candidate.value || pending.value || props.saving || blockReason(action)) return;
  const next = compose(action);
  const entry: Partial<SeoFields> = {};
  for (const key of keys) if (next[key] !== fields()[key]) entry[key] = fields()[key];
  history.value.push(entry);
  write(next);
  message.value = '已填入表单，尚未保存。';
};
const undo = () => {
  const entry = history.value.pop();
  if (!entry) return;
  const next = { ...fields(), ...entry };
  if (candidate.value && !keys.every(key => next[key] === original[key] || next[key] === candidate.value![key])) invalidate();
  write(next);
  message.value = '已撤销上一步采用。';
};
</script>

<style scoped>
.seo-editor {
  min-width: 0;
  margin-bottom: 18px;
  font-size: 13px;
  line-height: 1.65;
  overflow-wrap: anywhere;
}
.seo-editor :deep(.el-form-item:last-of-type) { margin-bottom: 8px; }
.seo-count { margin-left: auto; font-variant-numeric: tabular-nums; font-size: 12px; line-height: 20px; }
.seo-count, .seo-muted { color: var(--color-text-muted); font-size: 12px; }
.seo-editor p, .seo-editor dl { margin: 0; }
.seo-editor .seo-warning { color: var(--color-warning); }
.seo-row, .seo-actions { display: flex; flex-wrap: wrap; align-items: center; gap: 6px 12px; }
.seo-controls { display: flex; align-items: center; margin-left: auto; }
.seo-row[role="status"] { color: var(--color-primary); font-weight: 500; }
.seo-assistant { display: grid; grid-template-columns: minmax(0, 1fr); gap: 6px; }
.seo-input, .seo-result {
  padding: 12px 16px;
  border-radius: var(--radius-md);
  border: 1px solid var(--color-border-light);
  background: var(--color-bg-light);
}
.seo-input dl { display: grid; grid-template-columns: max-content minmax(0, 1fr); gap: 3px 12px; margin-bottom: 6px; }
.seo-input dt { color: var(--color-text-secondary); }
.seo-input dd { margin: 0; white-space: pre-wrap; }
.seo-result { display: grid; gap: 8px; background: var(--el-color-primary-light-9); border-color: var(--el-color-primary-light-7); }
.seo-result summary { cursor: pointer; color: var(--color-primary); }
.seo-preview { padding: 12px; border-radius: var(--radius-sm); background: var(--color-bg-surface); font-size: 14px; }
.seo-preview .seo-heading { color: var(--color-primary-hover); font-size: 17px; margin: 3px 0; }
.seo-actions { align-items: flex-start; }
.seo-actions > div { flex: 1 1 110px; min-width: 0; }
.seo-actions .el-button { width: 100%; }
.seo-actions .seo-muted { margin-top: 4px; }
@media (max-width: 520px) {
  .seo-controls { flex: 1 0 100%; }
  .seo-run { flex: 1; }
  .seo-input, .seo-result { padding: 10px; }
  .seo-assistant .el-button { min-height: 40px; }
}
</style>
