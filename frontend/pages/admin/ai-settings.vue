<template>
  <div>
    <AdminPageHeader title="AI 模型设置" description="页面、新闻、类目及技能测试共用此连接。保存后对下一次请求生效。">
      <template #actions>
        <el-button v-if="allowed" :disabled="!!busy" @click="reload">重新加载</el-button>
      </template>
    </AdminPageHeader>

    <AdminEmptyState v-if="!loaded" title="正在核对权限" action-label="重新检查" @action="loadPermissions" />
    <AdminEmptyState v-else-if="!allowed" title="无权管理 AI 模型设置" />
    <AdminEmptyState v-else-if="!saved" :title="busy ? '正在加载…' : '未能读取模型设置'" />
    <template v-else>
      <section class="admin-card live-config">
        <div>
          <div class="line">
            <h3 class="admin-card-title">当前生效</h3>
            <span :class="['status-pill', saved.enabled ? 'published' : 'draft']">
              {{ saved.enabled ? '已启用' : saved.has_token ? '已停用' : '未配置' }}
            </span>
            <strong v-if="saved.model">{{ saved.provider === 'openai' ? 'OpenAI' : 'Sub2API' }} · {{ saved.model }} · 推理强度 {{ effortLabel(saved.reasoning_effort) }}</strong>
            <span v-if="saved.model" class="admin-row-meta">{{ savedRoute }}</span>
          </div>
          <div v-if="saved.updated_at" class="admin-row-meta">最近更新 · 用户 #{{ saved.updated_by }} · {{ formatDateTime(saved.updated_at) }}</div>
        </div>
        <el-button v-if="saved.enabled" type="danger" plain :disabled="!!busy" @click="stop('disable')">立即停用</el-button>
      </section>
      <el-alert
        v-if="adminHttp" type="warning" show-icon :closable="false"
        title="后台正在使用 HTTP。浏览器与后台之间传输的登录凭据和新 Token 可能被截获或篡改，建议改用 HTTPS。"
      />

      <el-form label-position="top" :disabled="!!busy" @submit.prevent>
        <section class="admin-card">
          <div class="line">
            <h3 class="admin-card-title">连接设置</h3>
            <span class="admin-row-meta">Chat Completions</span>
            <span v-if="dirty" class="admin-row-meta">有未保存修改</span>
          </div>
          <div class="field-grid">
            <el-form-item label="服务渠道">
              <el-radio-group v-model="form.provider" aria-label="服务渠道">
                <el-radio-button value="sub2api">Sub2API</el-radio-button>
                <el-radio-button value="openai">OpenAI（GPT）</el-radio-button>
              </el-radio-group>
              <span v-if="openAI" class="help">请使用单独申请的 OpenAI API Key，API 用量独立计费。</span>
              <span v-else class="help">请使用 Sub2API 签发的 Token，勿填 OpenAI API Key。</span>
            </el-form-item>
            <el-form-item v-if="openAI" label="连接方式">
              <el-radio-group v-model="form.use_proxy" aria-label="连接方式">
                <el-radio-button :value="false">直连</el-radio-button>
                <el-radio-button :value="true" :disabled="!!busy || !saved.proxy_available">服务器代理</el-radio-button>
              </el-radio-group>
              <span v-if="!saved.proxy_available" class="help" :class="{ warning: proxyMissing }">
                {{ proxyMissing ? '已选代理不可用，不会自动直连。' : '' }}请在后端配置 AI_OPENAI_PROXY_URL，重建后端容器后重新加载。
              </span>
              <span v-else class="help">服务器代理仅用于 OpenAI，代理失败时不会自动直连。</span>
            </el-form-item>
            <el-form-item v-else label="连接方式">
              <div class="line">
                <span>{{ internal ? '内网直连' : '直连 Sub2API' }}</span>
                <el-button
                  v-if="saved.sub2api_internal_base_url && !internal" link type="primary"
                  @click="form.base_url = saved.sub2api_internal_base_url"
                >使用内网基址</el-button>
              </div>
              <span v-if="saved.sub2api_internal_base_url" class="help">服务器预设 · {{ saved.sub2api_internal_base_url }}</span>
              <span v-else class="help">如需内网直连，请在后端配置 AI_SUB2API_INTERNAL_BASE_URL。</span>
              <span v-if="internalMissing" class="help warning">此内网地址未获授权，请核对服务器预设或切换至公网基址。</span>
            </el-form-item>
            <el-form-item label="API 基址">
              <el-input v-if="openAI" :model-value="openAIBase" readonly />
              <el-input v-else v-model="form.base_url" placeholder="https://gateway.example/v1" autocomplete="off" />
              <span class="help">{{ endpoint ? '请求地址 · ' + endpoint : '填写公网 HTTP 或 HTTPS 地址，可指定 1–65535 端口及版本前缀' }}</span>
            </el-form-item>
            <el-form-item label="模型 ID">
              <el-input v-model="form.model" :placeholder="openAI ? '请输入 OpenAI 模型 ID' : '请输入网关授权的模型 ID'" />
              <span class="help">区分大小写，修改后须重新测试</span>
            </el-form-item>
            <el-form-item label="推理强度">
              <el-select v-model="form.reasoning_effort" aria-label="推理强度">
                <el-option v-for="option in efforts" :key="option.value" :label="option.label" :value="option.value" />
              </el-select>
              <span class="help">{{ form.reasoning_effort === 'auto'
                ? '政策纠错和纠错技能试跑使用极高（xhigh），SEO 等其他请求使用模型默认值。'
                : '所有任务共用此档位。支持范围因模型和渠道而异，试连只验证 Chat Completions。' }}</span>
            </el-form-item>
          </div>
          <el-alert
            v-if="effortChanged && saved.enabled" type="warning" show-icon :closable="false"
            title="保存新档位后，进行中的政策纠错任务会过期，SEO 技能草稿需要重新测试。"
          />
          <el-alert
            v-if="gatewayHttp" type="warning" show-icon :closable="false"
            title="模型网关使用 HTTP。后台与网关之间传输的 Token 和文案内容可能被截获或篡改，建议使用 HTTPS 网关。"
          />
          <el-form-item :label="openAI ? 'OpenAI API Key' : 'API Token'">
            <div class="line">
              <span>{{ newTarget ? '原连接已配置，原值不可查看' : saved.has_token ? '已配置，原值不可查看' : '未配置' }}</span>
              <el-button v-if="saved.has_token && !newTarget" link type="primary" @click="changeToken">
                {{ replacing ? '取消更换' : '更换 Token' }}
              </el-button>
              <el-button v-if="saved.has_token" link type="danger" @click="stop('clear_token')">清除 Token</el-button>
            </div>
            <el-input
              v-if="replaceToken" v-model="token" type="password" autocomplete="new-password"
              data-1p-ignore data-lpignore="true" data-bwignore
              :aria-label="openAI ? '新 API Key' : '新 Token'" :placeholder="openAI ? '请输入新 API Key' : '请输入新 Token'" class="new-token"
            />
            <span v-if="newTarget" class="help warning">渠道或基址已变更，请重新输入凭据并测试。保存后会替换原连接及凭据，切回时需重新输入。</span>
          </el-form-item>
          <div class="line">
            <el-button :loading="busy === 'test'" :disabled="!ready" @click="test">测试连接</el-button>
            <span class="help-inline">仅发送固定虚构样例，可能产生费用。测试不会应用设置。</span>
          </div>
          <div aria-live="polite">
            <p v-if="ticket" class="tested">测试通过 · {{ ticket.latency_ms }} ms · {{ formatDateTime(ticket.expires_at) }} 前有效</p>
            <p v-else-if="testError" class="warning">{{ testError }}</p>
          </div>
        </section>

        <section class="admin-card">
          <h3 class="admin-card-title">调用限制</h3>
          <div class="field-grid limits">
            <el-form-item v-for="limit in limits" :key="limit.key" :label="limit.label">
              <el-input-number
                v-model="form[limit.key]" :aria-label="limit.label" class="admin-full-width"
                :min="1" :max="limit.key === 'timeout_seconds' ? AI_MAX_TIMEOUT_SECONDS : undefined" :precision="0" controls-position="right"
              />
            </el-form-item>
          </div>
          <div class="admin-row-meta">单次模型请求超时可设为 1–{{ AI_MAX_TIMEOUT_SECONDS }} 秒（最长 {{ AI_MAX_TIMEOUT_SECONDS / 60 }} 分钟），适用于政策纠错、SEO 优化、政策提取和技能测试。每人额度由政策纠错、手动提取政策、SEO 优化和技能测试共享，每天北京时间零点重置。</div>
        </section>
        <div class="admin-drawer-footer">
          <span class="hint" aria-live="polite">{{ help }}</span>
          <el-button :disabled="!!busy || !dirty" @click="restore(saved)">放弃修改</el-button>
          <el-button type="primary" :loading="busy === 'apply'" :disabled="!canApply" @click="apply">
            {{ saved.enabled ? '保存并应用' : '保存并启用' }}
          </el-button>
        </div>
      </el-form>
    </template>
  </div>
</template>

<script setup lang="ts">
import { AI_MAX_TIMEOUT_SECONDS, aiTimeoutHint, withAIRequestTimeout } from '~/utils/ai-timeout';
import { formatDateTime } from '~/utils/date';

definePageMeta({ layout: 'admin', middleware: 'auth' });

const limits = [
  { key: 'timeout_seconds', label: '请求超时（秒）' },
  { key: 'max_concurrent', label: '每人并发' },
  { key: 'per_minute', label: '每人每分钟（次）' },
  { key: 'per_day', label: '每人每天（次）' },
] as const;
type Limits = Record<typeof limits[number]['key'], number>;
interface Settings extends Limits {
  enabled: boolean;
  provider: 'sub2api' | 'openai';
  use_proxy: boolean;
  proxy_available: boolean;
  sub2api_internal_base_url: string;
  base_url: string;
  model: string;
  reasoning_effort: string;
  has_token: boolean;
  updated_by: number;
  updated_at: string | null;
}
interface Ticket { test_ticket: string; expires_at: string; latency_ms: number }

const endpointPath = '/admin/ai-settings';
const openAIBase = 'https://api.openai.com/v1';
const adminHttp = import.meta.client && window.location.protocol === 'http:';
const saved = ref<Settings>();
const form = reactive({
  provider: 'sub2api' as Settings['provider'], use_proxy: false, base_url: '', model: '', reasoning_effort: 'auto',
  timeout_seconds: 10, max_concurrent: 1, per_minute: 5, per_day: 30,
});
const token = ref('');
const replacing = ref(false);
const ticket = ref<Ticket>();
const testError = ref('');
const busy = ref('');
let expiry: ReturnType<typeof setTimeout> | undefined;
let disposed = false;

const normalize = (value: string) => value.trim().replace(/\/+$/, '');
// 仅提示私网 IP 与预设不匹配的情况。完整的目标和 DNS 校验由后端执行。
function privateBase(value: string) {
  try {
    const host = new URL(value).hostname;
    return /^(?:10\.\d+|192\.168|172\.(?:1[6-9]|2\d|3[01]))\.\d+\.\d+$/.test(host)
      || /^\[f[cd][\da-f]{2}:/.test(host);
  } catch {
    return false;
  }
}
const savedRoute = computed(() => {
  const value = saved.value;
  if (value?.provider === 'openai') {
    if (!value.use_proxy) return '直连';
    return value.proxy_available ? '服务器代理' : '服务器代理不可用';
  }
  if (value?.sub2api_internal_base_url && value.base_url === value.sub2api_internal_base_url) return '内网直连';
  return value && privateBase(value.base_url) ? '内网预设不可用' : '直连';
});
const openAI = computed(() => form.provider === 'openai');
const base = computed(() => openAI.value ? openAIBase : normalize(form.base_url));
const internal = computed(() => !openAI.value && !!base.value && base.value === saved.value?.sub2api_internal_base_url);
const internalMissing = computed(() => !openAI.value && !internal.value && privateBase(base.value));
const proxyMissing = computed(() => openAI.value && form.use_proxy && !saved.value?.proxy_available);
const proxyChanged = computed(() => openAI.value && form.use_proxy !== !!saved.value?.use_proxy);
const gatewayHttp = computed(() => /^http:\/\//i.test(base.value));
const endpoint = computed(() => {
  try {
    const authority = /^https?:\/\/([^/]+)/i.exec(base.value)?.[1];
    if (!authority || authority.endsWith(':') || /[@?#%\\\s]/.test(base.value)) return '';
    const url = new URL(base.value);
    // URL 会拒绝非数字和超出 65535 的端口，但允许 0 和空端口。
    if (url.port === '0' || url.pathname.endsWith('/chat/completions')) return '';
    return base.value + '/chat/completions';
  } catch {
    return '';
  }
});
const targetChanged = computed(() => !!saved.value &&
  (form.provider !== saved.value.provider || base.value !== normalize(saved.value.base_url)));
const newTarget = computed(() => saved.value?.has_token && targetChanged.value);
const replaceToken = computed(() => !saved.value?.has_token || newTarget.value || replacing.value);
const efforts = [
  { value: 'auto', label: '按任务使用默认值' },
  { value: 'none', label: '关闭 (none)' },
  { value: 'minimal', label: '最低 (minimal)' },
  { value: 'low', label: '低 (low)' },
  { value: 'medium', label: '中 (medium)' },
  { value: 'high', label: '高 (high)' },
  { value: 'xhigh', label: '极高 (xhigh)' },
  { value: 'max', label: '最高 (max)' },
];
const effortLabel = (value: string) => efforts.find(item => item.value === (value || 'auto'))?.label ?? value;
const effortChanged = computed(() => form.reasoning_effort !== (saved.value?.reasoning_effort || 'auto'));
const dirty = computed(() => !!saved.value && (replacing.value || !!token.value
  || targetChanged.value || proxyChanged.value || effortChanged.value || form.model !== saved.value.model
  || (!openAI.value && form.base_url !== saved.value.base_url)
  || limits.some(({ key }) => form[key] !== saved.value![key])));
const { allowed, loaded, loadPermissions, api, confirm, confirmLeave, notify, handleError } = useAiAdmin('ai:manage', dirty);
const needsTest = computed(() => !saved.value?.enabled || replaceToken.value || proxyChanged.value
  || effortChanged.value || form.model.trim() !== saved.value.model);
const validTimeout = computed(() => Number.isInteger(form.timeout_seconds) && form.timeout_seconds >= 1 && form.timeout_seconds <= AI_MAX_TIMEOUT_SECONDS);
const ready = computed(() => !proxyMissing.value && !internalMissing.value && !!endpoint.value && !!form.model.trim()
  && (!replaceToken.value || !!token.value.trim()) && validTimeout.value);
const help = computed(() => {
  if (proxyMissing.value) return '请恢复服务器代理，或主动选择直连并重新测试';
  if (internalMissing.value) return '请使用服务器预设的内网基址或公网地址';
  if (!validTimeout.value) return `请求超时须为 1–${AI_MAX_TIMEOUT_SECONDS} 秒的整数`;
  if (!ready.value) return '请填写完整的连接信息及有效的 HTTP 或 HTTPS 基址';
  if (!limits.every(({ key }) => Number.isSafeInteger(form[key]) && form[key] > 0)) return '各项限制须为正整数';
  if (form.per_minute > form.per_day) return '每分钟次数不能超过每日次数';
  if (needsTest.value && !ticket.value) return '请先测试连接';
  return '';
});
const canApply = computed(() => !help.value && (!!dirty.value || !saved.value?.enabled));

function resetTest() {
  clearTimeout(expiry);
  ticket.value = undefined;
  testError.value = '';
}
watch([() => form.provider, () => form.use_proxy, () => form.base_url, () => form.model, () => form.reasoning_effort, replacing, token], resetTest, { flush: 'sync' });
// 变更渠道或地址后不得把之前输入但未保存的凭据自动发向新目标。
watch([() => form.provider, base], () => { token.value = ''; }, { flush: 'sync' });
function changeToken() {
  replacing.value = !replacing.value;
  token.value = '';
}
function restore(value: Settings) {
  saved.value = value;
  form.provider = value.provider;
  form.use_proxy = value.provider === 'openai' && !!value.use_proxy;
  form.model = value.model;
  form.reasoning_effort = value.reasoning_effort || 'auto';
  form.base_url = value.provider === 'sub2api' ? value.base_url : '';
  for (const { key } of limits) form[key] = value[key];
  replacing.value = false;
  token.value = '';
  resetTest();
}
function connection() {
  return {
    provider: form.provider, protocol: 'chat_completions',
    ...(openAI.value ? { use_proxy: form.use_proxy } : {}),
    base_url: base.value, model: form.model.trim(),
    reasoning_effort: form.reasoning_effort === 'auto' ? '' : form.reasoning_effort,
    timeout_seconds: form.timeout_seconds,
    ...(replaceToken.value ? { token_action: 'replace', token: token.value.trim() } : { token_action: 'keep' }),
  };
}
async function reload() {
  if (busy.value || !allowed.value || !await confirmLeave()) return;
  busy.value = 'load';
  try {
    const data = await api<Settings>(endpointPath, { retry: 0, cache: 'no-store' });
    if (!allowed.value) return;
    restore(data);
  } catch (e) {
    handleError(e, '读取模型设置失败');
  } finally {
    busy.value = '';
  }
}
watch(allowed, value => {
  if (value) void reload();
  else {
    saved.value = undefined;
    token.value = '';
    resetTest();
  }
}, { immediate: true });
onBeforeUnmount(() => {
  disposed = true;
  resetTest();
  token.value = '';
});

async function test() {
  if (busy.value || !allowed.value || !ready.value) return;
  resetTest();
  busy.value = 'test';
  try {
    const data = await withAIRequestTimeout(signal => api<Ticket>(endpointPath + '/test', {
      method: 'POST', body: connection(), retry: 0, signal,
    }));
    if (disposed || !allowed.value) return;
    ticket.value = data;
    expiry = setTimeout(() => {
      resetTest();
      testError.value = '测试结果已过期，请重新测试。';
    }, Math.max(0, Date.parse(data.expires_at) - Date.now()));
  } catch (e) {
    handleError(e, aiTimeoutHint(e, '连接测试失败'));
    testError.value = '连接未通过，原配置未变。';
  } finally {
    busy.value = '';
  }
}

async function apply() {
  if (!canApply.value || busy.value) return;
  if (needsTest.value && (!ticket.value || Date.parse(ticket.value.expires_at) <= Date.now())) {
    resetTest();
    return;
  }
  await save('apply');
}
async function stop(action: 'disable' | 'clear_token') {
  const message = action === 'disable' ? '立即停止新请求，保留已保存的连接和凭据。'
    : '清除已保存的 Token 并停用模型。之后必须重新录入。';
  if (await confirm(message + (dirty.value ? '未保存的修改也将放弃。' : ''))) await save(action);
}
async function save(action: 'apply' | 'disable' | 'clear_token') {
  if (!saved.value || !allowed.value || busy.value) return;
  busy.value = action;
  const body = action === 'apply' ? {
    ...connection(), action, enabled: true,
    max_concurrent: form.max_concurrent, per_minute: form.per_minute, per_day: form.per_day,
    ...(needsTest.value ? { test_ticket: ticket.value?.test_ticket } : {}),
  } : { action };
  try {
    const value = await api<Settings>(endpointPath, { method: 'PUT', body, retry: 0 });
    restore(value);
    notify.success(action === 'apply' ? '模型设置已生效' : '模型已停用');
  } catch (e) {
    resetTest();
    handleError(e, '操作失败，请核对设置后重试');
  } finally {
    busy.value = '';
  }
}
</script>

<style scoped>
.line, .live-config {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px 14px;
  overflow-wrap: anywhere;
}
.live-config { justify-content: space-between; }
.line .el-button + .el-button { margin-left: 0; }
.field-grid { display: grid; gap: 0 24px; grid-template-columns: repeat(2, minmax(0, 1fr)); margin-top: 20px; }
.limits { grid-template-columns: repeat(4, minmax(0, 1fr)); }
.new-token { margin-top: 8px; }
.help, .help-inline, .hint { color: var(--color-text-secondary); font-size: 13px; line-height: 1.6; }
.help { width: 100%; margin-top: 4px; overflow-wrap: anywhere; }
.hint { margin-right: auto; align-self: center; }
.warning { color: var(--color-warning); }
.tested { color: var(--color-success); }
.warning, .tested { margin-top: 8px; font-size: 13px; }
.el-alert { margin-bottom: 16px; }
@media (max-width: 1050px) { .limits { grid-template-columns: repeat(2, minmax(0, 1fr)); } }
@media (max-width: 767px) { .field-grid { grid-template-columns: minmax(0, 1fr); } }
</style>
