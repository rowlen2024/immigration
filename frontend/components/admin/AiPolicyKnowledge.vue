<template>
  <el-drawer :model-value="true" title="知识库监控" size="min(880px, 100%)" append-to-body
    :close-on-click-modal="false" :before-close="close">
    <div class="line split">
      <div v-if="summary" class="line">
        <el-tag :type="summary.auto_enabled?'success':'info'">自动维护{{ summary.auto_enabled?'已开启':'已关闭' }}</el-tag>
        <span v-if="summary.auto_enabled" class="meta">{{ summary.model_daily_limit ? '模型请求上限 '+summary.model_daily_limit+' 次/天' : '自动模型调用已关闭' }}</span>
      </div>
      <div class="line">
        <el-button :disabled="busy" @click="emit('sources')">查看来源</el-button>
        <el-button :disabled="busy" @click="refresh()">刷新列表</el-button>
      </div>
    </div>
    <template v-if="summary">
      <p>{{ summary.sources }} 个来源 · {{ summary.healthy }} 个正常 · {{ summary.failed }} 个检查失败 · {{ summary.changed }} 个原文变化</p>
      <div class="metrics" role="group" aria-label="政策维护概览">
        <button v-for="t in metrics" :key="t.key" type="button" :disabled="busy"
          :aria-pressed="view===t.key" @click="refresh(t.key,1)">
          {{ t.label }} <strong :class="{warn:t.key==='attention' && t.count}">{{ t.count }}</strong>
        </button>
      </div>
    </template>
    <div v-if="summary" class="line tabs" role="group" aria-label="其他状态与来源">
      <el-button v-for="t in tabs" :key="t.key" :disabled="busy" :type="view===t.key?'primary':'default'" size="small"
        :plain="view===t.key" :aria-pressed="view===t.key" @click="refresh(t.key,1)">{{ t.label }} {{ t.count }}</el-button>
    </div>
    <p v-if="error" class="warn" role="alert">{{ error }}</p>
    <p v-else-if="busy" aria-live="polite">正在核对记录…</p>
    <template v-else>
      <template v-if="view==='links'">
        <p>首次采集记录已有链接。启用自动维护后，系统会处理核准范围内的同站新文件。</p>
        <article v-for="item in links" :key="item.id">
          <div class="line">
            <el-tag :type="tone(item.state)">{{ states[item.state] || '等待处理' }}</el-tag>
            <strong>{{ item.title }}</strong>
          </div>
          <p><a :href="item.url" target="_blank" rel="noopener noreferrer">{{ item.url }}</a></p>
          <p :class="{warn:item.state==='attention'}">{{ item.reason || (!item.trusted?'该地址不在已核准范围内':item.target_id?'已登记来源':'已发现新链接') }}</p>
          <div class="line meta">
            <span>发现于 {{ formatDateTime(item.found_at) }}</span>
            <span v-if="item.attempts">已尝试 {{ item.attempts }} 次</span>
            <span v-if="item.next_attempt_at">下次尝试 {{ formatDateTime(item.next_attempt_at) }}</span>
          </div>
          <details v-if="manage" :open="item.state==='attention'">
            <summary>手动处理</summary>
            <div class="line actions">
              <template v-if="!item.target_id && item.trusted">
                <el-input v-model="names[item.id]" aria-label="新来源名称" placeholder="主管部门及新公告名称" maxlength="180" />
                <el-button :disabled="!names[item.id]?.trim()" @click="decide(item,'monitor')">加入监测</el-button>
              </template>
              <el-button v-else-if="item.trusted && item.target_id && item.target_revision && item.target_status!=='failed' && item.target_status!=='unchecked'"
                @click="emit('extract',{id:item.target_id,revision:item.target_revision,url:item.url,title:item.title})">提取公告</el-button>
              <el-button @click="decide(item,'ignore')">{{ item.target_id?'结束处理':'忽略链接' }}</el-button>
            </div>
          </details>
        </article>
      </template>
      <template v-else-if="view==='research'">
        <p>仅列出历史记录中缺少依据的问题，按检索词合并。可核对候选原文、补充政策后标为已处理。</p>
        <article v-for="r in research" :key="r.id">
          <strong>{{ r.question }}</strong>
          <p>{{ r.occurrences }} 次 · 最近 {{ formatDateTime(r.updated_at) }}</p>
          <template v-if="r.source_id">
            <a :href="r.url" target="_blank" rel="noopener noreferrer">{{ r.source_title }}</a>
            <blockquote>{{ r.excerpt }}</blockquote>
          </template>
          <p v-else>没有仍可使用的原文快照，请补充官方来源。</p>
          <div class="line actions">
            <el-button v-if="r.source_id" @click="emit('extract',{id:r.source_id,revision:r.source_revision,url:r.url,title:r.source_title})">从候选原文提取</el-button>
            <el-button v-if="publish" @click="resolve(r)">标为已处理</el-button>
          </div>
        </article>
      </template>
      <template v-else>
        <p v-if="view==='updated'">近 30 天内更新过内容的政策。状态显示当前核验结果。</p>
        <article v-for="item in policies" :key="item.policy_id">
          <div class="line split">
            <div class="line">
              <el-tag :type="tone(item.status)">{{ states[item.status] || '等待核验' }}</el-tag>
              <strong>{{ item.title }} · v{{ item.version }}</strong>
            </div>
            <div class="line">
              <el-button v-if="manage" link @click="maintenance(item)">{{ item.paused ? '恢复自动维护' : '暂停自动维护' }}</el-button>
              <el-button v-if="item.status!=='historical'" link type="primary" @click="emit('diagnose',item.policy_id)">引用诊断</el-button>
              <el-button link type="primary" @click="emit('policy',item.policy_id)">查看政策</el-button>
            </div>
          </div>
          <p :class="{warn:item.status==='attention'}">{{ item.reason }}</p>
          <p v-if="item.conclusion" class="conclusion">{{ item.conclusion }}</p>
          <div class="line meta">
            <span v-if="item.checked_on">最近核验 {{ item.checked_on }}</span>
            <span v-if="item.last_update_at">内容更新 {{ formatDateTime(item.last_update_at) }}</span>
            <span v-if="item.review_due_at">下次复核 {{ item.review_due_at }}</span>
            <span v-if="item.attempts">已尝试 {{ item.attempts }} 次</span>
            <span v-if="item.next_attempt_at && !item.paused && item.status!=='historical'">{{ item.attempts?'下次尝试':'下次检查' }} {{ formatDateTime(item.next_attempt_at) }}</span>
          </div>
          <details v-for="(e,i) in item.evidence" :key="i">
            <summary>{{ e.section || e.source_title || '原文依据' }} · {{ e.detail }}</summary>
            <a :href="e.url" target="_blank" rel="noopener noreferrer">{{ e.url }}</a>
            <blockquote v-if="e.excerpt">{{ e.excerpt }}</blockquote>
            <blockquote v-if="e.difference">{{ e.difference }}</blockquote>
            <el-button v-if="e.source_revision && e.difference" @click="emit('proposal',item.policy_id,item.version,item.revision,i,{id:e.source_id,title:e.source_title,url:e.url,revision:e.source_revision})">按新原文生成修改建议</el-button>
          </details>
        </article>
      </template>
      <p v-if="!total" class="empty">{{ view==='attention'?'暂无需要处理的异常':'此项暂无记录' }}</p>
      <el-pagination v-if="total>20" :current-page="page" :page-size="20" :total="total"
        layout="prev, pager, next" :pager-count="5" @update:current-page="n=>refresh(view,n)" />
    </template>
    <template #footer><el-button :disabled="busy" @click="close">关闭监控</el-button></template>
  </el-drawer>
</template>

<script setup lang="ts">
import { maintenanceStates as states, type PolicySourceRecord, type PolicyEvidence } from '~/utils/ai-policies';
import { formatDateTime } from '~/utils/date';

interface Progress { reason:string; attempts:number; next_attempt_at?:string|null }
interface PolicyCard extends Progress {
  policy_id:number; version:number; revision:number; title:string; status:string; paused:boolean;
  checked_on:string; last_update_at?:string|null; review_due_at:string; conclusion:string;
  evidence:PolicyEvidence[];
}
interface List<T> { items:T[]; total:number }
interface Summary extends List<PolicyCard> {
  published:number; normal:number; updated:number; attention:number; retrying:number; future:number; historical:number; paused:number;
  sources:number; healthy:number; failed:number; changed:number; discovered:number; missing:number; auto_enabled:boolean; model_daily_limit:number;
}
interface Discovery extends Progress {
  id:number; title:string; trusted:boolean; url:string; state:string;
  found_at:string; target_id?:number; target_revision?:number; target_status?:string;
}
interface Research {
  id:number; question:string; source_id:number; source_title:string; source_revision:number;
  url:string; excerpt:string; occurrences:number; updated_at:string;
}
type Source=Pick<PolicySourceRecord,'id'|'revision'|'title'|'url'>;
const emit=defineEmits<{close:[];policy:[id:number];diagnose:[id:number];sources:[];extract:[source:Source];proposal:[id:number,version:number,revision:number,index:number,source:Source]}>();
const api=useApi();
const notify=useNotify();
const {hasPermission,loadPermissions,canManagePolicySettings:manage}=usePermissions();
const publish=computed(()=>hasPermission('ai:policy') && hasPermission('ai:policy-publish'));
const endpoint='/admin/ai-writing/knowledge';
const view=ref('');
const page=ref(1);
const busy=ref(false);
const error=ref('');
const total=ref(0);
const summary=ref<Summary>();
const policies=ref<PolicyCard[]>([]);
const links=ref<Discovery[]>([]);
const names=ref<Record<number,string>>({});
const research=ref<Research[]>([]);
function tone(status:string) {
  if(status==='attention')return 'danger';
  if(status==='retrying')return 'warning';
  if(status==='normal')return 'success';
  return status==='updated'?'primary':'info';
}
const metrics=computed(()=>[
  {key:'',label:'全部政策',count:summary.value?.published},
  {key:'normal',label:states.normal,count:summary.value?.normal},
  {key:'updated',label:states.updated,count:summary.value?.updated},
  {key:'attention',label:states.attention,count:summary.value?.attention},
]);
const tabs=computed(()=>[
  {key:'waiting',label:states.waiting,count:undefined},
  {key:'retrying',label:states.retrying,count:summary.value?.retrying},
  {key:'future',label:states.future,count:summary.value?.future},
  {key:'historical',label:states.historical,count:summary.value?.historical},
  {key:'paused',label:states.paused,count:summary.value?.paused},
  {key:'links',label:'栏目动态',count:summary.value?.discovered},
  {key:'research',label:'历史待补资料',count:summary.value?.missing},
]);
function close(){if(!busy.value)emit('close');}
function failure(e:unknown){
  const result=e as {response?:{status:number};data?:{message:string}};
  if(result.response?.status===403)void loadPermissions();
  error.value=result.data?.message||'记录已变化或加载失败，请刷新重试。';
}
async function refresh(tab=view.value,n=page.value){
  if(busy.value)return;
  busy.value=true;
  error.value='';
  policies.value=[];
  view.value=tab;
  const query={page:n,per_page:20};
  try{
    if(tab==='links'){
      const list=await api<List<Discovery>>(endpoint+'/links',{query});
      links.value=list.items;
      total.value=list.total;
      if(summary.value)summary.value.discovered=total.value;
    }else if(tab==='research'){
      const list=await api<List<Research>>(endpoint+'/research',{query});
      research.value=list.items;
      total.value=list.total;
      if(summary.value)summary.value.missing=total.value;
    }else{
      const list=await api<Summary>(endpoint,{query:{...query,status:tab}});
      policies.value=list.items;
      summary.value=list;
      total.value=list.total;
    }
    page.value=n;
  }catch(e){failure(e);}
  finally{busy.value=false;}
}
async function post(path:string,body:Record<string,unknown>,prompt:string,permission=manage) {
  if(busy.value||!permission.value)return;
  busy.value=true;
  try{
    const ok=await notify.confirm(prompt).then(()=>true,()=>false);
    if(!ok||!permission.value)return;
    await api(endpoint+path,{method:'POST',body,retry:0});
    notify.success('操作已记录');
  }catch(e){failure(e);return;}
  finally{busy.value=false;}
  await refresh(view.value,1);
}
function decide(item:Discovery,action:'monitor'|'ignore'){
  if(!manage.value)return;
  const prompt=action==='monitor'?'加入监测后，系统可自动提取、核验并发布新政策。确认加入？'
    :item.target_id?'结束处理会取消本栏目为该文件安排的自动入库，保留已登记的来源。确认结束？':'确认忽略这个链接？';
  return post('/links/'+item.id,{action,title:names.value[item.id]?.trim()||''},prompt);
}
function resolve(item:Research){
  return post('/research/'+item.id+'/resolve',{occurrences:item.occurrences},'确认已处理这条记录？确认后将从历史待补资料中移除。',publish);
}
function maintenance(item:PolicyCard){
  const {version,revision,paused}=item;
  const prompt=paused?'恢复后按「AI 管理 → AI 政策监测」中的设置排队核验。确认恢复自动维护？':'暂停后系统不会自动核验和更新该政策。已核依据到期后将暂停引用。确认暂停？';
  return post('/'+item.policy_id+'/maintenance',{version,revision,paused:!paused},'《'+item.title+'》v'+version+' · '+prompt);
}
onMounted(()=>refresh());
</script>

<style scoped>
.metrics {display:grid;grid-template-columns:repeat(4,minmax(0,1fr));gap:10px;}
.metrics button,article {border:1px solid var(--color-border-light);border-radius:10px;padding:14px;}
.metrics button {text-align:left;cursor:pointer;color:var(--color-text-secondary);font:inherit;font-size:13px;background:var(--color-bg-surface);}
.metrics button[aria-pressed=true],.metrics button:hover {border-color:var(--el-color-primary);background:var(--el-color-primary-light-9);}
.metrics strong {display:block;font-size:22px;line-height:1.5;color:var(--color-text);font-variant-numeric:tabular-nums;}
.metrics strong.warn {color:var(--el-color-danger);}
.line {display:flex;align-items:center;flex-wrap:wrap;gap:8px;}
.split {justify-content:space-between;}
.tabs,.actions {margin-top:14px;}
.tabs .el-button {min-height:30px;}
.line .el-button+.el-button {margin-left:0;}
.meta,p,blockquote {font-size:13px;line-height:1.7;color:var(--color-text-secondary);margin:8px 0;}
.meta {gap:4px 16px;}
.conclusion {font-size:14px;color:var(--color-text);}
details {font-size:13px;border-top:1px solid var(--color-border-light);padding-top:8px;margin-top:8px;}
summary,a {cursor:pointer;color:var(--color-primary);}
article {font-size:14px;line-height:1.65;margin:12px 0;overflow-wrap:anywhere;}
blockquote {border-left:3px solid var(--color-border-light);padding-left:12px;white-space:pre-line;}
.warn {color:var(--el-color-danger);}
.empty {text-align:center;padding:32px 0;}
@media(max-width:600px){
  .metrics {grid-template-columns:repeat(2,minmax(0,1fr));}
  .metrics button {display:flex;align-items:center;justify-content:space-between;padding:8px 10px;flex-wrap:wrap;}
  .metrics strong {font-size:19px;}
}
</style>
