<template>
  <el-card class="admin-settings-card" role="region" aria-label="AI 政策监测">
    <template #header>
      <div class="line">
        <h3 class="admin-card-title">监测设置</h3>
        <el-tag v-if="revision !== undefined" size="small" :type="revision ? 'success' : 'info'">
          {{ revision ? '后台配置' : '环境变量' }}
        </el-tag>
      </div>
    </template>
    <p v-if="loading" role="status">正在读取监测配置…</p>
    <el-form v-else-if="revision !== undefined" :model="form" label-position="top" :disabled="saving" class="settings" @submit.prevent>
      <p class="origin">
        {{ revision ? '当前使用后台保存的配置，修改后无需重启。' : '当前沿用环境变量。首次保存后，六项设置都由后台管理。' }}
      </p>
      <div class="grid switches">
        <div>
          <div class="line">
            <strong>定时监测</strong>
            <el-switch v-model="form.monitor" aria-label="定时监测" />
          </div>
          <p>开启后按计划检查原文。请在「AI 政策知识库 → 监测来源」登记来源，并允许定期检查。</p>
        </div>
        <div>
          <div class="line">
            <strong>自动维护</strong>
            <el-switch v-model="form.review" aria-label="自动维护" />
          </div>
          <p v-if="form.review">仅在定时监测开启时生效。系统会维护已有政策，并从新文件和有实质变化的关联原文中查找新增事项。核验通过后自动发布，官网文章保持原样。</p>
          <p v-else>关闭后暂停自动核验和发布。已发现实质变化的依据仍会暂停引用。</p>
          <p v-if="form.monitor && form.review && body.model_daily_limit >= 2" class="warning">自动调用模型可能产生费用。</p>
        </div>
      </div>
      <section>
        <div class="line">
          <strong>允许采集的官方来源</strong>
          <small>{{ body.source_urls.length }} 个网址 · {{ body.source_prefixes.length }} 个目录</small>
        </div>
        <p>仅限系统认可的官方 HTTPS 地址。每行一条，也可用空格分隔。</p>
        <el-form-item label="完整网址">
          <el-input v-model="form.urls" type="textarea" :rows="3" aria-label="完整网址" spellcheck="false"
            placeholder="https://www.immd.gov.hk/hks/services/visas/residence_as_dependant.html" />
        </el-form-item>
        <el-form-item label="栏目目录">
          <el-input v-model="form.prefixes" type="textarea" :rows="2" aria-label="栏目目录" spellcheck="false"
            placeholder="https://www.immd.gov.hk/hks/services/visas/" />
        </el-form-item>
        <p>目录需以 / 结尾，不能填网站根目录。跟踪栏目时，系统可发现授权目录下的同站新文件。</p>
        <p v-if="!body.source_urls.length && !body.source_prefixes.length" class="warning">两项都留空时，所有来源都无法采集。</p>
      </section>
      <div class="grid models">
        <div>
          <el-form-item label="每日自动模型请求上限">
            <el-input v-model="form.limit" inputmode="numeric" aria-label="每日自动模型请求上限">
              <template #suffix>次 / 天</template>
            </el-input>
          </el-form-item>
          <p>填 0 停用自动模型调用，原文未变时仍可核验。新内容完整核对至少需 2 次，另受站点限额约束。</p>
        </div>
        <div>
          <el-form-item label="本地嵌入模型（可选）">
            <el-input v-model="form.model" aria-label="本地嵌入模型" placeholder="例如 bge-m3" spellcheck="false" clearable />
          </el-form-item>
          <p>用于优化写作检索排序。仅填后端在 127.0.0.1:11434 可用的模型名，留空或超时使用全文检索。</p>
        </div>
      </div>
    </el-form>
    <div class="feedback" v-if="!loading && (conflict || error || issue)" role="alert">
      <span>{{ conflict ? '配置已被其他人修改，请先复制需保留的内容，再重新加载。' : error || issue }}</span>
      <el-button v-if="conflict || revision === undefined" :disabled="saving" link type="primary" @click="load">重新加载监测配置</el-button>
    </div>
  </el-card>
  <div class="admin-save-bar">
    <el-button type="primary" size="large" :loading="saving" :disabled="!canSave" @click="save">保存监测设置</el-button>
  </div>
</template>

<script setup lang="ts">
interface Settings {
  source_urls:string[];
  source_prefixes:string[];
  monitor_enabled:boolean;
  auto_review:boolean;
  model_daily_limit:number;
  embed_model:string;
  revision:number;
}

// 监测配置使用自己的修订号和保存状态。
const saving = ref(false);
const endpoint = '/admin/ai-writing/knowledge/settings';
const revision = ref<number>();
const form = reactive({urls:'', prefixes:'', monitor:false, review:true, limit:'', model:''});
const baseline = ref('');
const loading = ref(false);
const conflict = ref(false);
const error = ref('');
const split = (raw:string) => raw.split(/\s+/).filter(Boolean);
const body = computed<Settings>(() => ({
  source_urls:split(form.urls), source_prefixes:split(form.prefixes),
  monitor_enabled:form.monitor, auto_review:form.review, model_daily_limit:Number(form.limit),
  embed_model:form.model.trim(), revision:revision.value ?? 0,
}));
// 仅改变网址之间的空白时，不应把原先沿用的环境配置固化到数据库。
const snapshot = computed(() => JSON.stringify({ ...body.value, model_daily_limit:form.limit.trim() }));
const dirty = computed(() => revision.value !== undefined && snapshot.value !== baseline.value);
const { canManagePolicySettings, loadPermissions } = usePermissions();
// 重新加载也需要保护尚未保存的修改。
const confirmLeave = useAdminLeaveGuard(dirty);
// 使用后台接口解包后的七项监测字段。
const api = useApi();
// 保存成功后提示当前操作的结果。
const notify = useNotify();
const issue = computed(() => {
  if (revision.value === undefined) return '';
  const data = body.value;
  if (new TextEncoder().encode(JSON.stringify(data)).length > 65536) return '配置超过 64 KiB，请精简来源列表。';
  const invalid = data.source_urls.findIndex(url => !/^https:\/\/[^/]+\/[^?\\]*$/.test(url));
  if (invalid >= 0) return '第 ' + (invalid + 1) + ' 个网址需填写完整的 HTTPS 地址，不能包含查询参数。';
  const prefix = data.source_prefixes.findIndex(url => !/^https:\/\/[^/]+\/[^/?#%\\]+(?:\/[^/?#%\\]+)*\/$/.test(url));
  if (prefix >= 0) return '第 ' + (prefix + 1) + ' 个目录需填写以 / 结尾的 HTTPS 子目录。';
  if (!/^\d+$/.test(form.limit.trim()) || !Number.isSafeInteger(data.model_daily_limit)) return '每日请求上限请填写非负整数。';
  if (data.embed_model && (!/^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,63}(:[a-zA-Z0-9_.-]{1,32})?$/.test(data.embed_model) || /cloud/i.test(data.embed_model))) {
    return '请填写有效的本地嵌入模型名，例如 bge-m3，或留空。';
  }
  return '';
});
// 版本冲突时保留编辑区内容，待核对并重载后才能提交。
const canSave = computed(() => canManagePolicySettings.value && dirty.value && !loading.value
  && !saving.value && !conflict.value && !issue.value);

function restore(data:Settings) {
  form.urls = data.source_urls.join('\n');
  form.prefixes = data.source_prefixes.join('\n');
  form.monitor = data.monitor_enabled;
  form.review = data.auto_review;
  form.limit = String(data.model_daily_limit);
  form.model = data.embed_model;
  revision.value = data.revision;
  baseline.value = snapshot.value;
  conflict.value = false;
  error.value = '';
}
function failure(reason:unknown, fallback:string) {
  const e = reason as {response?:{status:number};data?:{message:string}};
  if (e.response?.status === 403) void loadPermissions();
  conflict.value = e.response?.status === 409;
  error.value = e.data?.message || fallback;
}
async function load() {
  if (loading.value || saving.value || !await confirmLeave() || !canManagePolicySettings.value) return;
  loading.value = true;
  try {
    restore(await api<Settings>(endpoint,{retry:0}));
  } catch (reason) { failure(reason,'读取配置失败，请重新加载。'); }
  finally { loading.value = false; }
}
async function save() {
  if (!canSave.value) return;
  saving.value = true;
  try {
    restore(await api<Settings>(endpoint,{method:'PUT',retry:0,body:body.value}));
    notify.success('监测设置已保存');
  } catch (reason) {
    failure(reason,'监测配置保存失败，请核对后重试。');
  } finally {
    saving.value = false;
  }
}
watch(form, () => { error.value = ''; });
onMounted(load);
</script>

<style scoped>
.settings p,small,.feedback {font-size:13px;line-height:1.6;color:var(--color-text-secondary);overflow-wrap:anywhere;}
.settings p {margin:4px 0 0;}
.settings .origin {margin:0 0 10px;}
.line,.feedback {display:flex;align-items:center;justify-content:space-between;gap:8px;flex-wrap:wrap;}
.line strong {font-size:15px;color:var(--color-text);}
.grid {display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:18px;}
.switches {background:var(--color-bg-surface-muted);border-radius:var(--radius-md);padding:10px 14px 14px;}
section {padding:16px 0;border-bottom:1px solid var(--color-border-light);}
.settings .el-form-item {margin:12px 0 0;}
.settings :deep(.el-form-item__label) {margin-bottom:5px;}
.settings .warning {color:var(--color-warning);}
.feedback {color:var(--color-danger);text-align:left;margin-top:12px;}
@media (max-width:767px) {
  .grid {grid-template-columns:1fr;gap:8px;}
  .models {gap:0;}
}
</style>
