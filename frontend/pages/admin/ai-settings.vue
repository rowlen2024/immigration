<template>
  <div>
    <AdminPageHeader title="AI 模型设置" description="页面、新闻、类目及技能试跑共用此连接。保存后对下一次请求生效。">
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
            <strong v-if="saved.model">Sub2API · {{ saved.model }}</strong>
            <span class="admin-row-meta">版本 {{ saved.version }}</span>
          </div>
          <div v-if="saved.updated_at" class="admin-row-meta">最近更新 · 用户 #{{ saved.updated_by }} · {{ formatDateTime(saved.updated_at) }}</div>
        </div>
        <el-button v-if="saved.enabled" type="danger" plain :disabled="!!busy" @click="stop('disable')">立即停用</el-button>
      </section>
      <el-alert v-if="conflict" type="warning" title="设置已被其他人更新，当前修改已保留。重新加载后再操作。" :closable="false" />
      <el-alert
        v-if="adminHttp" type="warning" show-icon :closable="false"
        title="后台正在使用 HTTP。浏览器与后台之间传输的登录凭据和新 Token 可能被截获或篡改，建议改用 HTTPS。"
      />

      <el-form label-position="top" :disabled="!!busy" @submit.prevent>
        <section class="admin-card">
          <div class="line">
            <h3 class="admin-card-title">连接设置</h3>
            <span v-if="dirty" class="admin-row-meta">有未保存修改</span>
          </div>
          <div class="field-grid">
            <el-form-item label="服务渠道">
              <el-input model-value="Sub2API" readonly />
            </el-form-item>
            <el-form-item label="接口协议">
              <el-input model-value="Chat Completions" readonly />
            </el-form-item>
            <el-form-item label="API 基址">
              <el-input v-model="form.base_url" placeholder="https://gateway.example/v1" autocomplete="off" />
              <span class="help">{{ endpoint ? '请求地址 · ' + endpoint : '填写公网 HTTP 或 HTTPS 地址，可指定 1–65535 端口及版本前缀' }}</span>
            </el-form-item>
            <el-form-item label="模型 ID">
              <el-input v-model="form.model" placeholder="请输入网关授权的模型 ID" />
              <span class="help">区分大小写，修改后须重新测试</span>
            </el-form-item>
          </div>
          <el-alert
            v-if="gatewayHttp" type="warning" show-icon :closable="false"
            title="模型网关使用 HTTP。后台与网关之间传输的 Token 和文案内容可能被截获或篡改，建议使用 HTTPS 网关。"
          />
          <el-form-item label="API Token">
            <div class="line">
              <span>{{ saved.has_token ? '已配置，原值不可查看' : '未配置' }}</span>
              <el-button v-if="saved.has_token && !newTarget" link type="primary" @click="changeToken">
                {{ replacing ? '取消更换' : '更换 Token' }}
              </el-button>
              <el-button v-if="saved.has_token" link type="danger" @click="stop('clear_token')">清除 Token</el-button>
            </div>
            <el-input
              v-if="replaceToken" v-model="token" type="password" autocomplete="new-password"
              data-1p-ignore data-lpignore="true" data-bwignore
              aria-label="新 Token" placeholder="请输入新 Token" class="new-token"
            />
            <span v-if="newTarget" class="help warning">基址已变更，请重新输入新 Token 并测试连接。</span>
          </el-form-item>
          <div class="line">
            <el-button :loading="busy === 'test'" :disabled="!ready || conflict" @click="test">测试连接</el-button>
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
          <div class="admin-row-meta">请求超时可设为 1–{{ AI_MAX_TIMEOUT_SECONDS }} 秒。每人额度由文案生成和技能试跑共享，每天北京时间零点重置。</div>
        </section>
        <div class="admin-drawer-footer">
          <span class="hint" aria-live="polite">{{ help }}</span>
          <el-button :disabled="!dirty" @click="restore(saved)">放弃修改</el-button>
          <el-button type="primary" :loading="busy === 'apply'" :disabled="!canApply" @click="apply">
            {{ saved.enabled ? '保存并应用' : '保存并启用' }}
          </el-button>
        </div>
      </el-form>
    </template>
  </div>
</template>

<script setup lang="ts">
import { AI_MAX_TIMEOUT_SECONDS, AI_REQUEST_TIMEOUT_MS } from '~/utils/ai-timeout';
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
  version: number;
  enabled: boolean;
  base_url: string;
  model: string;
  has_token: boolean;
  updated_by: number;
  updated_at: string | null;
}
interface Ticket { test_ticket: string; expires_at: string; latency_ms: number }

const endpointPath = '/admin/ai-settings';
const adminHttp = import.meta.client && window.location.protocol === 'http:';
const saved = ref<Settings>();
const form = reactive({ base_url: '', model: '', timeout_seconds: 10, max_concurrent: 1, per_minute: 5, per_day: 30 });
const token = ref('');
const replacing = ref(false);
const ticket = ref<Ticket>();
const testError = ref('');
const conflict = ref(false);
const busy = ref('');
let expiry: ReturnType<typeof setTimeout> | undefined;
let disposed = false;

const normalize = (value: string) => value.trim().replace(/\/+$/, '');
const base = computed(() => normalize(form.base_url));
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
const newTarget = computed(() => saved.value?.has_token && base.value !== normalize(saved.value.base_url));
const replaceToken = computed(() => !saved.value?.has_token || newTarget.value || replacing.value);
const dirty = computed(() => !!saved.value && (replacing.value || !!token.value
  || form.model !== saved.value.model || form.base_url !== saved.value.base_url
  || limits.some(({ key }) => form[key] !== saved.value![key])));
const { allowed, loaded, loadPermissions, api, confirm, confirmLeave, notify, handleError } = useAiAdmin('ai:manage', dirty);
const needsTest = computed(() => !saved.value?.enabled || replaceToken.value || form.model.trim() !== saved.value.model);
const validTimeout = computed(() => Number.isInteger(form.timeout_seconds) && form.timeout_seconds >= 1 && form.timeout_seconds <= AI_MAX_TIMEOUT_SECONDS);
const ready = computed(() => !!endpoint.value && !!form.model.trim() && (!replaceToken.value || !!token.value.trim()) && validTimeout.value);
const help = computed(() => {
  if (conflict.value) return '请重新加载后核对版本';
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
watch([() => form.base_url, () => form.model, replacing, token], resetTest, { flush: 'sync' });
// 变更地址后不得把之前输入但未保存的凭据自动发向新目标。
watch(base, () => { token.value = ''; }, { flush: 'sync' });
function changeToken() {
  replacing.value = !replacing.value;
  token.value = '';
}
function restore(value: Settings) {
  saved.value = value;
  form.model = value.model;
  form.base_url = value.base_url;
  for (const { key } of limits) form[key] = value[key];
  replacing.value = false;
  token.value = '';
  resetTest();
}
function connection() {
  return {
    version: saved.value!.version, provider: 'sub2api', protocol: 'chat_completions',
    base_url: base.value, model: form.model.trim(), timeout_seconds: form.timeout_seconds,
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
    conflict.value = false;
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
  if (busy.value || !allowed.value || !ready.value || conflict.value) return;
  resetTest();
  busy.value = 'test';
  try {
    const data = await api<Ticket>(endpointPath + '/test', {
      method: 'POST', body: connection(), retry: 0, timeout: AI_REQUEST_TIMEOUT_MS,
    });
    if (disposed || !allowed.value) return;
    ticket.value = data;
    expiry = setTimeout(() => {
      resetTest();
      testError.value = '测试结果已过期，请重新测试。';
    }, Math.max(0, Date.parse(data.expires_at) - Date.now()));
  } catch (e) {
    conflict.value = handleError(e, '连接测试失败') === 409;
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
  } : { version: saved.value.version, action };
  try {
    const value = await api<Settings>(endpointPath, { method: 'PUT', body, retry: 0 });
    restore(value);
    conflict.value = false;
    notify.success(action === 'apply' ? '模型设置已生效' : '模型已停用');
  } catch (e) {
    resetTest();
    conflict.value = handleError(e, '操作失败，请核对设置后重试') === 409;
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
