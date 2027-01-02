<template>
  <el-drawer :model-value="true" append-to-body size="min(740px, 100%)" :title="picker ? '选择已检查来源' : '政策来源监测'"
    :before-close="close" :close-on-click-modal="false">
    <p v-if="!picker" class="hint">
      {{ manager ? '请在「AI 管理 → AI 政策监测」中核准官方地址和栏目，设置定时监测与自动维护。' : '如需调整采集范围或自动维护设置，请联系管理员。' }}
      启用自动维护后，系统按事项更新和入库，可能调用模型。仅在需要补充遗漏事项时手动提取。
    </p>
    <p v-else class="hint">选择一份已检查的原文，下一步可按政策范围提取草稿。</p>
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
      <p class="hint">登记后地址固定。支持网页、纯文本和文字版 PDF。页码写在政策引文，监测按同一份文件合并。</p>
      <el-form-item label="自动检查间隔（小时）">
        <el-input-number v-model="form.interval_hours" :min="24" :max="720" :precision="0" />
      </el-form-item>
      <el-form-item label="来源用途">
        <el-radio-group v-model="form.mode" aria-label="来源用途">
          <el-radio value="reference">维护关联政策</el-radio>
          <el-radio value="intake">自动处理独立文件</el-radio>
          <el-radio value="directory">跟踪栏目新文件</el-radio>
        </el-radio-group>
      </el-form-item>
      <p v-if="form.mode==='directory'" class="hint">首次采集记录已有链接。开启定期检查和自动维护后，系统会处理核准范围内的同站新文件，可在知识库监控查看进度。</p>
      <p v-else-if="form.mode==='intake'" class="hint">首次采集和正文变化时按事项分析。开启定期检查和自动维护后，系统可提取、核验并发布多条政策。</p>
      <p v-else class="hint">用于已有政策引用的原文。首次登记不扫描整份文件，正文实质变化时维护原政策并识别新增事项。</p>
      <el-checkbox v-model="form.enabled">允许定期检查此来源</el-checkbox>
      <p class="hint">默认每周检查一次，最短一天。开启监测后首次检查自动错峰，全库每五分钟最多检查一个来源。需要立即核对时可手动检查。</p>
      <div class="actions">
        <el-button @click="editing = undefined">取消编辑</el-button>
        <el-button type="primary" :disabled="!valid" :loading="busy" @click="save">保存来源</el-button>
      </div>
    </el-form>
    <template v-else>
      <p v-if="!busy && !rows.length" class="hint">暂无来源。{{ manager ? '请在「监测来源」中登记已核准的网址。' : '请联系管理员登记，或直接粘贴脱敏材料。' }}</p>
      <article v-for="row in rows" :key="row.id" class="card">
        <div class="line">
          <strong class="title">{{ row.title }}</strong>
          <el-tag :type="!row.trusted || row.status === 'failed' ? 'danger' : row.status === 'changed' ? 'warning' : 'info'">
            {{ !row.trusted ? '已不在许可清单' : states[row.status] }}
          </el-tag>
        </div>
        <div class="line meta">
          <span>{{ row.directory ? '公告栏目' : row.intake ? '独立文件' : '关联原文' }}</span>
          <span v-if="row.linked_count!=null">已关联 {{ row.linked_count }} 条政策</span>
          <a :href="row.url" target="_blank" rel="noopener noreferrer" :title="row.url">打开原文 ↗</a>
        </div>
        <p v-if="row.monitoring">
          每 {{ row.interval_hours % 24 === 0 ? row.interval_hours / 24 + ' 天' : row.interval_hours + ' 小时' }}检查 · 最早检查 {{ formatDateTime(row.next_check_at) }}
        </p>
        <p v-else-if="!row.trusted">当前地址未获采集许可。</p>
        <p v-else>{{ row.enabled ? '此来源已启用，全局定时监测已关闭。' : '此来源未启用定期检查。' }}</p>
        <p class="hint">上次尝试 {{ row.attempted_at ? formatDateTime(row.attempted_at) : '—' }} · 最近成功 {{ row.checked_at ? formatDateTime(row.checked_at) : '—' }}</p>
        <p v-if="row.status === 'failed'" class="warning">{{ row.last_error || '原文读取失败' }} · 连续失败 {{ row.failure_count || 1 }} 次。仍保留上次有效记录，成功检查后才能提取。</p>
        <p v-else-if="row.checked_at" class="hint">连续一致 {{ row.success_count || 1 }} 次 · {{ row.confirmed ? '已确认比较基线' : '比较基线未确认' }}</p>
        <div v-if="row.intake || row.intake_state" class="intake">
          <strong :class="{warning:row.intake_state==='attention'}">自动入库 · {{ !row.enabled ? '定期检查已关闭' : maintenanceStates[row.intake_state || 'waiting'] || '等待处理' }}</strong>
          <p v-if="row.intake_reason">{{ row.intake_reason }}</p>
          <small v-if="row.attempts">已尝试 {{ row.attempts }} 次 </small>
          <small v-if="row.enabled && row.next_attempt_at">下次尝试 {{ formatDateTime(row.next_attempt_at) }}</small>
        </div>
        <details v-if="row.changed_at && row.difference" :open="row.status==='changed'">
          <summary>最近一次变化 · {{ formatDateTime(row.changed_at) }} · 首处差异节选</summary>
          <p class="difference">{{ row.difference }}</p>
          <small>可在关联政策中查看核验结果。确认基线只更新比较起点，不会解除暂停引用。</small>
        </details>
        <div v-if="picker" class="actions">
          <el-button type="primary" plain :disabled="busy || !selectable(row)" @click="emit('select', row)">选用材料</el-button>
        </div>
        <template v-else>
          <div class="actions">
            <el-button v-if="row.linked_count>0" type="primary" plain :disabled="busy" @click="emit('linked',row,page)">查看关联政策</el-button>
            <el-button v-if="canManage" :disabled="busy || !row.trusted" @click="check(row)">检查一次</el-button>
            <el-button :disabled="busy" :aria-expanded="expanded===row.id" :aria-controls="'source-tools-'+row.id"
              @click="expanded=expanded===row.id ? undefined : row.id">{{ expanded===row.id ? '收起操作' : '更多操作' }}</el-button>
          </div>
          <div v-if="expanded===row.id" :id="'source-tools-'+row.id" class="tools">
            <a :href="row.url" target="_blank" rel="noopener noreferrer">{{ row.url }}</a>
            <div class="actions">
              <el-button v-if="canManage && !row.directory" :disabled="busy || !row.can_reanalyze" @click="reanalyze(row)">重新分析原文</el-button>
              <el-button :disabled="busy || !selectable(row)" @click="emit('select',row)">手动补充政策</el-button>
              <el-button v-if="canManage" :disabled="busy" @click="edit(row)">编辑来源</el-button>
              <el-button v-if="canManage && row.pending && row.status!=='failed'" :disabled="busy || !row.trusted" @click="confirmBaseline(row)">确认原文基线</el-button>
            </div>
            <p v-if="canManage && !row.directory && row.reanalyze_hint" class="hint">{{ row.reanalyze_hint }}</p>
          </div>
        </template>
      </article>
      <el-pagination v-if="total>20" :current-page="page" :page-size="20" :total="total"
        :disabled="busy" layout="prev, pager, next" :pager-count="5" @update:current-page="load" />
    </template>
    <template #footer><el-button :disabled="busy" @click="close">关闭来源</el-button></template>
  </el-drawer>
</template>

<script setup lang="ts">
import { formatDateTime } from '~/utils/date';
import { aiTimeoutHint, withAIRequestTimeout } from '~/utils/ai-timeout';
import { maintenanceStates, type PolicySourceRecord } from '~/utils/ai-policies';

const props=defineProps<{picker?:boolean; initialPage?:number}>();
const emit=defineEmits<{close:[]; select:[row:PolicySourceRecord]; linked:[row:PolicySourceRecord,page:number]}>();
const api=useApi();
const notify=useNotify();
const { canManagePolicySettings: manager, loadPermissions }=usePermissions();
const canManage=computed(()=>!props.picker && manager.value);
const endpoint='/admin/ai-writing/sources';
const states={unchecked:'尚未检查',baseline:'已建立基准',changed:'正文有变化',unchanged:'本次无变化',failed:'检查失败'};
const rows=ref<PolicySourceRecord[]>([]);
const total=ref(0);
const page=ref(1);
const busy=ref(false);
const expanded=ref<number>();
const editing=ref<{id:number;revision:number}>();
const form=ref({title:'',url:'',enabled:true,mode:'intake',interval_hours:168});
const valid=computed(()=>form.value.title.trim() && form.value.url.startsWith('https://') && form.value.interval_hours);
function close() { if (!busy.value) emit('close'); }
function selectable(row:PolicySourceRecord) {
  return row.trusted && !!row.checked_at && row.status!=='failed';
}
function failure(error:unknown) {
  const e=error as {response?:{status:number};data?:{message:string}};
  if(e.response?.status===403) void loadPermissions();
  notify.error(null,e.response?.status===409?'来源或任务已变化，请刷新列表后重试。':e.data?.message || aiTimeoutHint(error,'来源操作失败，请刷新后重试'));
}
async function load(n:number) {
  if (busy.value) return;
  busy.value=true;
  try{
    const data=await api<{items:PolicySourceRecord[];total:number}>(endpoint,{query:{page:n,per_page:20}});
    if(n!==page.value)expanded.value=undefined;
    rows.value=data.items;
    page.value=n;
    total.value=data.total;
  } catch(error){failure(error);}
  finally{busy.value=false;}
}
function edit(row?:PolicySourceRecord) {
  editing.value={id:row?.id||0,revision:row?.revision||0};
  form.value={title:row?.title||'',url:row?.url||'',enabled:row?.enabled ?? true,
    mode:row?.directory?'directory':!row||row.intake?'intake':'reference',interval_hours:row?.interval_hours||168};
}
async function save() {
  const current=editing.value;
  if(!current||busy.value||!valid.value||!canManage.value)return;
  busy.value=true;
  try {
    const {mode,title,url,enabled,interval_hours}=form.value;
    await api(current.id ? endpoint+'/'+current.id : endpoint,{
      method:current.id?'PUT':'POST', retry:0,
      body:{title:title.trim(),url:url.trim(),enabled,interval_hours,directory:mode==='directory',intake:mode==='intake',
        ...(current.id?{revision:current.revision}:{})},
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
    const data=await withAIRequestTimeout(signal=>api<PolicySourceRecord>(endpoint+'/'+row.id+'/check',{
      method:'POST',retry:0,signal,body:{revision:row.revision},
    }));
    rows.value=rows.value.map(item=>item.id===row.id?data:item);
    if(data.status==='failed')notify.error(null,'本次检查失败，请查看来源状态');
    else notify.success(states[data.status]);
  } catch(error){failure(error);return;}
  finally{busy.value=false;}
  await load(page.value);
}
async function confirmBaseline(row:PolicySourceRecord) {
  if (busy.value || !canManage.value) return;
  busy.value=true;
  try {
    const ok=await notify.confirm('确认已打开原文并核对本次变化？这将更新比较基线，不会发布政策或延长复核日。').then(()=>true,()=>false);
    if(!ok || !canManage.value)return;
    const item=await api<PolicySourceRecord>(endpoint+'/'+row.id+'/confirm',{method:'POST',retry:0,body:{revision:row.revision}});
    rows.value=rows.value.map(r=>r.id===item.id?item:r);
    notify.success('已确认来源基线');
  } catch(error){failure(error);return;}
  finally{busy.value=false;}
  await load(page.value);
}
async function reanalyze(row:PolicySourceRecord) {
  if(busy.value || !canManage.value || row.directory || !row.can_reanalyze)return;
  busy.value=true;
  try {
    const ok=await notify.confirm('将重新分析最近一次采集的原文，可能消耗模型额度并发布新政策。确认加入队列？').then(()=>true,()=>false);
    if(!ok || !canManage.value)return;
    await api(endpoint+'/'+row.id+'/reanalyze',{method:'POST',retry:0,body:{revision:row.revision}});
    row.can_reanalyze=false;
    notify.success('已加入原文分析队列');
  } catch(error){failure(error);return;}
  finally{busy.value=false;}
  await load(page.value);
}
onMounted(()=>load(props.initialPage || 1));
</script>

<style scoped>
.line,.actions {display:flex;align-items:center;gap:8px;flex-wrap:wrap;}
.line {justify-content:space-between;overflow-wrap:anywhere;}
.title {flex:1;min-width:min(180px,100%);font-size:15px;}
.meta {justify-content:flex-start;gap:4px 16px;margin-top:6px;font-size:13px;color:var(--color-text-secondary);}
.tools {margin-top:12px;padding-top:10px;border-top:1px solid var(--color-border-light);overflow-wrap:anywhere;}
.tools .actions {margin-top:8px;}
a {color:var(--color-primary);}
.actions {justify-content:flex-end;margin-top:16px;}
.actions .el-button+.el-button {margin-left:0;}
.card {border:1px solid var(--color-border-light);border-radius:10px;padding:16px;margin-top:16px;font-size:14px;line-height:1.6;}
.hint,small {font-size:13px;line-height:1.6;color:var(--color-text-secondary);overflow-wrap:anywhere;}
p {margin:8px 0 12px;}
.warning {color:var(--el-color-danger);}
.intake {margin:10px 0;border-left:3px solid var(--color-border-light);padding-left:12px;overflow-wrap:anywhere;}
.intake p {margin:4px 0;}
summary {cursor:pointer;color:var(--color-primary);}
.difference {white-space:pre-wrap;overflow-wrap:anywhere;padding:12px;border-left:3px solid var(--el-color-warning);background:var(--el-color-warning-light-9);}
@media(max-width:600px) {
  .card {padding:12px;}
  .actions {justify-content:flex-start;}
  .actions .el-button {padding-inline:10px;}
}
</style>
