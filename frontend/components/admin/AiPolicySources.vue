<template>
  <el-drawer :model-value="true" append-to-body size="min(740px, 100%)" :title="picker ? '选择已检查来源' : '政策来源监测'"
    :before-close="close" :close-on-click-modal="false">
    <p class="hint">仅允许服务器逐条核准的官方 HTTPS 地址。监测默认关闭，检查只读取公开正文，不调用模型或续延政策核验日期。</p>
    <div v-if="!editing" class="line">
      <span>已登记 {{ total }} 个来源</span>
      <div>
        <el-button :disabled="busy" @click="load(page)">刷新</el-button>
        <el-button v-if="canManage" :disabled="busy" type="primary" @click="edit()">登记来源</el-button>
      </div>
    </div>
    <el-form v-if="editing && canManage" :model="form" label-position="top" :disabled="busy" class="card">
      <el-form-item label="来源名称" required>
        <el-input v-model="form.title" maxlength="180" placeholder="主管机构与文件名" />
      </el-form-item>
      <el-form-item label="核准的完整网址" required>
        <el-input v-model="form.url" maxlength="1500" placeholder="https://" :disabled="!!editing.id" />
      </el-form-item>
      <p class="hint">登记后地址固定。仅支持 UTF-8 网页和纯文本，正文上限 12,000 字，不接受重定向、查询参数或锚点。</p>
      <el-form-item label="自动检查间隔（小时）">
        <el-input-number v-model="form.interval_hours" :min="1" :max="720" :precision="0" />
      </el-form-item>
      <el-checkbox v-model="form.enabled">允许定期检查此来源</el-checkbox>
      <p class="hint">需服务器开启监测后才会定期检查。即使未开启，也可单次手动检查。</p>
      <div class="actions">
        <el-button @click="editing = undefined">取消编辑</el-button>
        <el-button type="primary" :disabled="!valid" :loading="busy" @click="save">保存来源</el-button>
      </div>
    </el-form>
    <template v-else>
      <p v-if="!busy && !rows.length" class="hint">暂无来源。请联系政策管理员登记，或直接粘贴脱敏材料。</p>
      <article v-for="row in rows" :key="row.id" class="card">
        <div class="line">
          <strong>{{ row.title }}</strong>
          <el-tag :type="!row.trusted || row.status === 'failed' ? 'danger' : row.status === 'changed' ? 'warning' : 'info'">
            {{ row.trusted ? states[row.status] : '已不在许可清单' }}
          </el-tag>
        </div>
        <p class="hint">{{ row.url }}</p>
        <p>
          {{ row.monitoring ? '每 '+row.interval_hours+' 小时检查' : row.enabled && row.trusted ? '已启用，服务器自动监测关闭' : '自动监测关闭' }}
          <span v-if="row.monitoring"> · 下次 {{ formatDateTime(row.next_check_at) }}</span>
        </p>
        <p class="hint">上次尝试 {{ row.attempted_at ? formatDateTime(row.attempted_at) : '—' }} · 最近成功 {{ row.checked_at ? formatDateTime(row.checked_at) : '—' }}</p>
        <p v-if="row.status === 'failed'" class="warning">来源不可达或正文不符合读取要求。仍保留上次有效记录，成功检查后才能提取。</p>
        <details v-if="row.changed_at && row.difference" :open="row.status==='changed'">
          <summary>最近一次变化 · {{ formatDateTime(row.changed_at) }} · 首处差异节选</summary>
          <p class="difference">{{ row.difference }}</p>
          <small>变化仅供复核。已有条目请从其编辑页选择本来源，避免重复建档。</small>
        </details>
        <div class="actions">
          <el-button v-if="canManage" :disabled="busy" @click="edit(row)">编辑来源</el-button>
          <el-button v-if="canManage" :disabled="busy || !row.trusted" @click="check(row)">检查一次</el-button>
          <el-button type="primary" plain :disabled="busy || !row.trusted || !row.checked_at || row.status==='failed'"
            @click="emit('select', row)">{{ picker ? '选用材料' : '提取为新政策' }}</el-button>
        </div>
      </article>
      <el-pagination v-if="total>20" :current-page="page" :page-size="20" :total="total"
        :disabled="busy" layout="prev, pager, next" :pager-count="5" @update:current-page="load" />
    </template>
    <template #footer><el-button :disabled="busy" @click="close">关闭来源</el-button></template>
  </el-drawer>
</template>

<script setup lang="ts">
import { formatDateTime } from '~/utils/date';
import type { PolicySourceRecord } from '~/utils/ai-policies';

const props=defineProps<{picker?:boolean}>();
const emit=defineEmits<{close:[]; select:[row:PolicySourceRecord]}>();
const api=useApi();
const notify=useNotify();
const { hasPermission, loadPermissions }=usePermissions();
const canManage=computed(()=>!props.picker && ['ai:policy','ai:policy-publish','ai:manage'].every(hasPermission));
const endpoint='/admin/ai-writing/sources';
const states={unchecked:'尚未检查',baseline:'已建立基准',changed:'正文有变化',unchanged:'本次无变化',failed:'检查失败'};
const rows=ref<PolicySourceRecord[]>([]);
const total=ref(0);
const page=ref(1);
const busy=ref(false);
const editing=ref<{id:number;revision:number}>();
const form=ref({title:'',url:'',enabled:false,interval_hours:24});
const valid=computed(()=>form.value.title.trim() && form.value.url.startsWith('https://') && form.value.interval_hours);
function close() { if (!busy.value) emit('close'); }
function failure(error:unknown) {
  const e=error as {response?:{status:number};data?:{message:string}};
  if(e.response?.status===403) void loadPermissions();
  notify.error(null,e.data?.message || '来源操作失败，请刷新后重试');
}
async function load(n:number) {
  if (busy.value) return;
  busy.value=true;
  try{
    const data=await api<{items:PolicySourceRecord[];total:number}>(endpoint,{query:{page:n,per_page:20}});
    rows.value=data.items;
    page.value=n;
    total.value=data.total;
  } catch(error){failure(error);}
  finally{busy.value=false;}
}
function edit(row?:PolicySourceRecord) {
  editing.value={id:row?.id||0,revision:row?.revision||0};
  form.value={title:row?.title||'',url:row?.url||'',enabled:!!row?.enabled,interval_hours:row?.interval_hours||24};
}
async function save() {
  const current=editing.value;
  if(!current||busy.value||!valid.value||!canManage.value)return;
  busy.value=true;
  try {
    await api(current.id ? endpoint+'/'+current.id : endpoint,{
      method:current.id?'PUT':'POST', retry:0,
      body:{...form.value,title:form.value.title.trim(),url:form.value.url.trim(),...(current.id?{revision:current.revision}:{})},
    });
    editing.value=undefined;
    notify.success('来源已保存');
  } catch(error){failure(error);return;}
  finally{busy.value=false;}
  await load(current.id ? page.value : 1);
}
async function check(row:PolicySourceRecord) {
  if(busy.value||!canManage.value||!row.trusted)return;
  busy.value=true;
  try {
    const confirmed=await notify.confirm('将访问已核准的官方来源，保存正文并比较变化。每个来源至少间隔 5 分钟。确认检查？').then(()=>true,()=>false);
    if(!confirmed||!canManage.value)return;
    const data=await api<PolicySourceRecord>(endpoint+'/'+row.id+'/check',{
      method:'POST',retry:0,timeout:20000,body:{revision:row.revision},
    });
    rows.value=rows.value.map(item=>item.id===row.id?data:item);
    if(data.status==='failed')notify.error(null,'本次检查失败，请查看来源状态');
    else notify.success(states[data.status]);
  } catch(error){failure(error);}
  finally{busy.value=false;}
}
onMounted(()=>load(1));
</script>

<style scoped>
.line,.actions {display:flex;align-items:center;gap:8px;flex-wrap:wrap;}
.line {justify-content:space-between;overflow-wrap:anywhere;}
.actions {justify-content:flex-end;margin-top:16px;}
.actions .el-button+.el-button {margin-left:0;}
.card {border:1px solid var(--color-border-light);border-radius:10px;padding:16px;margin-top:16px;font-size:14px;line-height:1.6;}
.hint,small {font-size:13px;line-height:1.6;color:var(--color-text-secondary);overflow-wrap:anywhere;}
p {margin:8px 0 12px;}
.warning {color:var(--el-color-danger);}
summary {cursor:pointer;color:var(--color-primary);}
.difference {white-space:pre-wrap;overflow-wrap:anywhere;padding:12px;border-left:3px solid var(--el-color-warning);background:var(--el-color-warning-light-9);}
</style>
