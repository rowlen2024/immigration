<template>
  <div>
    <AdminPageHeader title="AI 政策知识库" description="按官方原文维护政策条目。政策更新后可查看受影响的文章，线上内容不会自动修改。">
      <template #actions>
        <el-button v-if="allowed" type="primary" :disabled="busy" @click="knowledgeOpen = true">知识库监控</el-button>
        <el-button v-if="allowed" :disabled="busy" @click="sourcesOpen = true">监测来源</el-button>
        <el-button v-if="canManagePolicySettings" :disabled="busy" @click="navigateTo('/admin/ai-policy-settings')">监测设置</el-button>
        <el-button v-if="allowed" :disabled="busy" @click="create">新增政策</el-button>
      </template>
    </AdminPageHeader>
    <AdminEmptyState v-if="!loaded" title="正在核对权限" action-label="重新检查" @action="loadPermissions" />
    <AdminEmptyState v-else-if="!allowed" title="无权管理 AI 政策知识库" />
    <template v-else>
      <AdminToolbar>
        <el-input v-model="query.keyword" placeholder="搜索编号或标题" aria-label="搜索编号或标题" class="admin-search-input" clearable @keyup.enter="list(1)" />
        <el-select v-model="query.state" style="width: 135px" aria-label="政策状态" placeholder="全部状态" clearable @change="list(1)">
          <el-option v-for="(label,key) of policyStates" :key="key" :value="key" :label="label" />
        </el-select>
        <el-button @click="more = !more">{{ more ? '收起条件' : '更多条件' }}</el-button>
        <el-button :disabled="busy" @click="queue">已到复核日</el-button>
        <el-button type="primary" :disabled="busy" @click="list(1)">查询</el-button>
        <el-button :disabled="busy" @click="reset">重置</el-button>
      </AdminToolbar>
      <div v-if="linkedSource" class="row source-filter">
        <span>关联来源 · {{ linkedSource.title }}</span>
        <el-button type="primary" link :disabled="busy" @click="sourcesOpen=true">返回监测来源</el-button>
        <el-button link :disabled="busy" @click="clearSource">移除来源筛选</el-button>
      </div>
      <div v-if="more" class="criteria row">
        <el-input v-for="f in filterFields" :key="f.key" v-model="query[f.key]" :placeholder="f.label" :aria-label="f.label" clearable @keyup.enter="list(1)" />
        <label>复核日不晚于 <input v-model="query.review_by" aria-label="复核截止日" type="date" /></label>
      </div>
      <AdminTableShell :loading="busy && !open">
        <el-table :data="rows" empty-text="暂无匹配的政策，可新增条目或调整筛选条件">
          <el-table-column label="政策" min-width="204">
            <template #default="{row}">
              <strong>{{ row.title }}</strong>
              <div class="admin-row-meta">{{ row.policy_key }}</div>
              <div v-if="row.blocked && row.state!=='withdrawn'" class="blocked">
                <el-button link type="danger" :disabled="busy" @click="diagnosisId=row.id">暂停引用 · 查看原因</el-button>
                <span v-if="row.block_reason">{{ row.block_reason }}</span>
              </div>
            </template>
          </el-table-column>
          <el-table-column label="适用范围" min-width="180">
            <template #default="{row}">
              {{ [row.jurisdiction, row.program].filter(Boolean).join(' · ') || '待完善' }}
              <div class="admin-row-meta">{{ [row.topic,row.subject_type].filter(Boolean).join(' · ') }}</div>
            </template>
          </el-table-column>
          <el-table-column label="工作状态" min-width="132">
            <template #default="{row}">
              <span :class="['status-pill', row.state === 'published' ? 'published' : row.state === 'review' ? 'warning' : 'draft']">{{ policyStates[row.state] }}</span>
              <div class="admin-row-meta">{{ row.current_version ? '最近发布 v'+row.current_version : '尚未发布' }}</div>
            </template>
          </el-table-column>
          <el-table-column label="主管机构与适用期" min-width="190">
            <template #default="{row}">
              {{ row.authority || '待补充' }}
              <div v-if="row.valid_from" class="admin-row-meta">{{ row.valid_from }} 至 {{ row.valid_until ? row.valid_until+' 前' : '未设止日' }}</div>
            </template>
          </el-table-column>
          <el-table-column label="下次复核" min-width="140">
            <template #default="{row}">
              <span :class="{warn:row.review_due_at && row.review_due_at <= policyDateAfter()}">{{ row.review_due_at || '—' }}</span>
              <div v-if="row.checked_at" class="admin-row-meta">已核 {{ row.checked_at }}</div>
            </template>
          </el-table-column>
          <el-table-column label="最近编辑" min-width="154">
            <template #default="{row}">
              {{ policyActor(row.owner_id) }}
              <div class="admin-row-meta">{{ formatDateTime(row.updated_at) }}</div>
            </template>
          </el-table-column>
          <el-table-column label="操作" width="76" fixed="right">
            <template #default="{row}">
              <el-button type="primary" link :disabled="busy" @click="load(row.id)">查看</el-button>
            </template>
          </el-table-column>
        </el-table>
      </AdminTableShell>
      <div class="admin-pagination-wrap" v-if="total > 20">
        <el-pagination :current-page="page" :page-size="20" :total="total" layout="total, prev, pager, next" @update:current-page="list" />
      </div>
      <AiPolicySources v-if="sourcesOpen" :initial-page="linkedSource?.page" @close="sourcesOpen=false; list()"
        @select="startFromSource" @linked="filterSource" />
      <AiPolicyKnowledge v-if="knowledgeOpen" @close="knowledgeOpen=false; list()"
        @policy="id=>{knowledgeOpen=false; load(id)}" @sources="knowledgeOpen=false; sourcesOpen=true"
        @diagnose="id=>{knowledgeOpen=false; diagnosisId=id}"
        @extract="source=>{knowledgeOpen=false; startFromSource(source)}" @proposal="openProposal" />
      <AiPolicyDiagnosis v-if="diagnosisId" :key="diagnosisId" :policy-id="diagnosisId"
        :read-only="dirty || (conflict && open)" @close="closeDiagnosis" @open="fromDiagnosis" />
      <el-drawer v-model="open" size="min(900px, 100%)" :title="detail?.title || '新增政策'" :before-close="close" destroy-on-close>
        <div class="row" v-if="detail">
          <span class="status-pill draft">{{ policyStates[detail.state] }}</span>
          <span v-if="detail.current">最近发布 v{{ detail.current.version }} · {{ detail.blocked ? '暂停引用' : validityStates[detail.current.state] }}</span>
          <el-button v-if="detail.current && detail.current.state!=='withdrawn' && detail.state!=='withdrawn'" link :disabled="busy"
            :type="detail.blocked ? 'danger' : 'primary'" @click="diagnosisId=detail.id">
            {{ detail.blocked ? '查看原因并处理' : '引用诊断' }}
          </el-button>
          <small>修订 {{ detail.draft_revision }} · 编辑人 {{ policyActor(detail.owner_id) }}</small>
        </div>
        <p v-if="dirty" class="hint">有未保存修改，保存前不会影响团队草稿。</p>
        <p v-if="conflict" class="warn" role="alert">
          共享草稿已变化，请先复制需要保留的本地文字。
          <el-button link type="primary" @click="reload">重新加载</el-button>
        </p>
        <p v-if="detail?.conflicts?.length" class="warn">适用区间重叠，请先处理以下条目再发布。{{ detail.conflicts.join('、') }}</p>
        <el-tabs v-model="tab" @tab-change="tabChanged">
          <el-tab-pane label="编辑草稿" name="edit">
            <div class="suggestion">
              <el-button :disabled="busy || conflict" type="primary" plain @click="extractOpen = true">从材料提取草稿</el-button>
              <span class="hint">选择已检查的来源或粘贴脱敏原文，预览后再填入表单。</span>
            </div>
            <AiPolicyExtract v-if="extractOpen" :current="rule" :source="initialSource" :source-index="sourceIndex" @close="endExtract" @apply="applyProposal" />
            <AiPolicyFields v-model="rule" v-model:code="code" :locked="!!detail" :disabled="busy || conflict" />
          </el-tab-pane>
          <el-tab-pane v-if="detail" label="核对与发布" name="review">
            <p class="hint">请核对官方原文、适用时间、条件与例外。用于关联文章更正的结论应包含适用条件和例外，建议不超过 300 字。标色处为改动项。</p>
            <div class="snapshots">
              <div v-if="detail.current?.snapshot">
                <h3>最近发布版本 v{{ detail.current.version }}</h3>
                <AiPolicySnapshot :data="detail.current.snapshot" />
              </div>
              <div v-if="detail.draft">
                <h3>团队草稿</h3>
                <AiPolicySnapshot :data="detail.draft" :previous="detail.current?.snapshot" />
              </div>
            </div>
            <div v-if="publisher && detail.state==='review'" class="review">
              <el-checkbox v-model="reviewed">已核验来源、适用条件、例外和时间范围</el-checkbox>
            </div>
            <div v-if="publisher" class="review">
              <el-input v-model="reason" type="textarea" :rows="2" maxlength="400" aria-label="审核说明" placeholder="审核说明（发布、退回或撤回时必填）" />
            </div>
            <p v-else-if="detail.state==='review'" class="hint">等待有政策发布权限的审核人员确认。</p>
          </el-tab-pane>
          <el-tab-pane v-if="detail" label="版本历史" name="history">
            <el-table :data="history" empty-text="暂未发布过版本">
              <el-table-column label="版本" min-width="132">
                <template #default="{row}">v{{ row.version }} · {{ validityStates[row.state] }}</template>
              </el-table-column>
              <el-table-column label="发布人" width="88"><template #default="{row}">{{ policyActor(row.reviewer_id) }}</template></el-table-column>
              <el-table-column label="发布时间" min-width="158"><template #default="{row}">{{ formatDateTime(row.published_at) }}</template></el-table-column>
              <el-table-column label="操作" width="90" fixed="right">
                <template #default="{row}"><el-button type="primary" link :disabled="busy" @click="version(row.version)">看详情</el-button></template>
              </el-table-column>
            </el-table>
            <el-pagination v-if="historyTotal > 20" :current-page="historyPage" :page-size="20" :total="historyTotal" layout="prev, pager, next" @update:current-page="loadHistory" />
            <div v-if="selected?.snapshot" class="review">
              <h3>v{{ selected.version }} · {{ selected.title }}</h3>
              <AiPolicySnapshot :data="selected.snapshot" />
              <p v-if="detail.draft" class="hint">已有草稿，处理完成后才可恢复历史版本。</p>
              <el-input v-if="publisher" v-model="reason" type="textarea" :rows="2" maxlength="400" aria-label="版本操作说明" placeholder="恢复或撤回的原因（必填）" />
            </div>
          </el-tab-pane>
          <el-tab-pane v-if="detail?.current && hasPermission('pages:read')" label="文章影响" name="impact">
            <AiPolicyImpact v-if="tab==='impact'" :policy-id="detail.id" />
          </el-tab-pane>
          <el-tab-pane v-if="detail" label="操作记录" name="events">
            <p class="hint">最近 30 次操作</p>
            <div v-for="(event,index) of detail.events" :key="index" class="event">
              <strong>{{ policyActions[event.action] || event.action }} · {{ policyActor(event.actor_id) }}</strong>
              <small>{{ formatDateTime(event.event_at) }} · 修订 {{ event.draft_revision }} {{ event.version ? '· v' + event.version : '' }}</small>
              <div>{{ event.reason }}</div>
            </div>
          </el-tab-pane>
        </el-tabs>
        <template #footer>
          <div class="row right">
            <el-button @click="close()" :disabled="busy">关闭</el-button>
            <template v-if="tab==='edit'">
              <el-button v-if="detail?.draft" type="danger" link :disabled="!canAct" @click="act('discard')">丢弃共享草稿</el-button>
              <el-button v-if="detail?.state==='draft'" :disabled="!canAct" @click="act('submit')">提交审核</el-button>
              <el-button type="primary" :disabled="busy || !dirty || conflict || !rule.title.trim() || !code.trim()" @click="act('save')">保存草稿</el-button>
            </template>
            <template v-if="tab==='review' && publisher">
              <el-button v-if="detail?.current && detail.current.state!=='withdrawn'" type="danger" plain :disabled="!canReview" @click="act('withdraw', detail.current.version)">撤回版本</el-button>
              <template v-if="detail?.state==='review'">
                <el-button :disabled="!canReview" @click="act('return')">退回</el-button>
                <el-button type="primary" :disabled="!canReview || !reviewed || !!detail.conflicts?.length" @click="act('publish')">发布版本</el-button>
              </template>
            </template>
            <template v-if="tab==='history' && selected && publisher">
              <el-button v-if="selected.state!=='withdrawn'" type="danger" plain :disabled="!canReview" @click="act('withdraw',selected.version)">撤回版本</el-button>
              <el-button type="primary" :disabled="!canReview || !!detail?.draft" @click="act('rollback',selected.version)">恢复为草稿</el-button>
            </template>
          </div>
        </template>
      </el-drawer>
    </template>
  </div>
</template>

<script setup lang="ts">
import AiPolicyFields from '~/components/admin/AiPolicyFields.vue';
import AiPolicySnapshot from '~/components/admin/AiPolicySnapshot.vue';
import AiPolicySources from '~/components/admin/AiPolicySources.vue';
import AiPolicyKnowledge from '~/components/admin/AiPolicyKnowledge.vue';
import AiPolicyExtract from '~/components/admin/AiPolicyExtract.vue';
import AiPolicyImpact from '~/components/admin/AiPolicyImpact.vue';
import AiPolicyDiagnosis from '~/components/admin/AiPolicyDiagnosis.vue';
import { formatDateTime } from '~/utils/date';
import {
  policyActions, policyActor, policyStates, validityStates, newPolicyRule, policyDateAfter,
  type PolicyDetail, type PolicySummary, type PolicyHistory, type PolicyRule, type PolicySourceRecord,
} from '~/utils/ai-policies';

definePageMeta({layout: 'admin', middleware: 'auth'});
const endpoint = '/admin/ai-policies';
const emptyQuery = () => ({keyword:'', jurisdiction:'', program:'', topic:'', review_by:'', state:''});
const filterFields = [{key:'jurisdiction',label:'地区'},{key:'program',label:'计划'},{key:'topic',label:'事项'}] as const;
const query = ref(emptyQuery());
const page = ref(1);
const total = ref(0);
const rows = ref<PolicySummary[]>([]);
const more = ref(false);
const busy = ref(false);
const open = ref(false);
const sourcesOpen = ref(false);
const linkedSource = ref<{id:number;title:string;page:number}>();
const diagnosisId = ref<number>();
const knowledgeOpen = ref(false);
const extractOpen = ref(false);
const initialSource = ref<Pick<PolicySourceRecord,'id'|'revision'|'title'|'url'>>();
const sourceIndex = ref<number>();
const tab = ref('edit');
const detail = ref<PolicyDetail>();
const code = ref('');
const rule = ref<PolicyRule>(newPolicyRule());
const baseline = ref('');
const dirty = computed(() => open.value && JSON.stringify([code.value,rule.value]) !== baseline.value);
const conflict = ref(false);
const reason = ref('');
const reviewed = ref(false);
const history = ref<PolicyHistory[]>([]);
const historyPage = ref(1);
const historyTotal = ref(0);
const selected = ref<PolicyHistory>();
const { allowed, loaded, loadPermissions, hasPermission, api, confirm, confirmLeave, handleError, notify } = useAiAdmin('ai:policy',dirty);
const publisher = computed(() => allowed.value && hasPermission('ai:policy-publish'));
// 与监测菜单和直达页共用同一权限判断。
const { canManagePolicySettings } = usePermissions();
const canAct = computed(() => !!detail.value && !busy.value && !dirty.value && !conflict.value);
const canReview = computed(() => canAct.value && publisher.value && !!reason.value.trim());
let serial = 0;

async function list(n = page.value) {
  if (!allowed.value || open.value) return;
  const ticket = ++serial;
  busy.value = true;
  try {
    const data = await api<{items:PolicySummary[];total:number}>(endpoint,{
      query:{...query.value,source_id:linkedSource.value?.id,page:n,per_page:20},
    });
    if (ticket !== serial || !allowed.value) return;
    page.value = n;
    rows.value = data.items;
    total.value = data.total;
  } catch (error) {
    if (ticket === serial) handleError(error,'加载政策失败');
  } finally {
    if (ticket === serial) busy.value = false;
  }
}

function reset() {
  linkedSource.value = undefined;
  query.value = emptyQuery();
  more.value = false;
  void list(1);
}
function filterSource(row:PolicySourceRecord,sourcePage:number) {
  if (!allowed.value || busy.value) return;
  sourcesOpen.value=false;
  linkedSource.value={id:row.id,title:row.title,page:sourcePage};
  rows.value=[];
  total.value=0;
  query.value=emptyQuery();
  more.value=false;
  void list(1);
}
function clearSource() {
  linkedSource.value=undefined;
  void list(1);
}
async function closeDiagnosis(changed:boolean) {
  const id=diagnosisId.value;
  diagnosisId.value=undefined;
  if (!open.value) await list();
  else if (changed && id && !dirty.value && !conflict.value) await load(id);
}
async function fromDiagnosis(target:'edit'|'impact') {
  const id=diagnosisId.value;
  if (!id || !allowed.value || busy.value) return;
  diagnosisId.value=undefined;
  // 诊断可能从已有编辑页打开，不覆盖尚未保存的草稿。
  if (!open.value || !dirty.value && !conflict.value) await load(id);
  if (detail.value?.id===id && (target==='edit' || hasPermission('pages:read'))) tab.value=target;
}
function queue() {
  query.value = {...emptyQuery(),review_by:policyDateAfter()};
  more.value = true;
  void list(1);
}
function show(data?:PolicyDetail) {
  detail.value = data;
  code.value = data?.policy_key ?? '';
  rule.value = JSON.parse(JSON.stringify(data?.draft ?? data?.current?.snapshot ?? newPolicyRule()));
  rule.value.effective_on ??= '';
  baseline.value = JSON.stringify([code.value,rule.value]);
  conflict.value = false;
  reviewed.value = false;
  reason.value = '';
  selected.value = undefined;
  history.value = [];
  tab.value = data?.state==='review' ? 'review' : 'edit';
  open.value = true;
}
function create() {
  if (!busy.value && allowed.value) show();
}
function startFromSource(source:Pick<PolicySourceRecord,'id'|'revision'|'title'|'url'>) {
  if (busy.value || !allowed.value) return;
  sourcesOpen.value=false;
  show();
  initialSource.value=source;
  extractOpen.value=true;
}
async function openProposal(id:number,version:number,revision:number,index:number,source:Pick<PolicySourceRecord,'id'|'revision'|'title'|'url'>){
  knowledgeOpen.value=false;
  await load(id);
  if(!open.value || detail.value?.id!==id || tab.value!=='edit')return;
  if(detail.value.current_version!==version || detail.value.draft_revision!==revision || rule.value.sources[index]?.url!==source.url){
    notify.error(null,'政策版本或来源已变化，请刷新知识库监控并核对原文。');
    return;
  }
  sourceIndex.value=index;
  initialSource.value=source;
  extractOpen.value=true;
}
function endExtract() {
  sourceIndex.value=undefined;
  initialSource.value=undefined;
  extractOpen.value=false;
}
function applyProposal(draft:PolicyRule) {
  if (!allowed.value || !open.value || conflict.value || busy.value) return;
  rule.value=draft;
  notify.success('已填入本地草稿，请核对后保存');
  endExtract();
}
async function load(id:number) {
  if (busy.value || !allowed.value) return;
  busy.value = true;
  try {
    const data = await api<PolicyDetail>(endpoint + '/' + id);
    if (allowed.value) show(data);
  } catch (error) { handleError(error,'读取政策失败'); }
  finally { busy.value = false; }
}
async function reload() {
  if (detail.value && await confirmLeave()) await load(detail.value.id);
}
async function close(done?:()=>void) {
  if (busy.value || !await confirmLeave()) return;
  endExtract();
  if (done) done();
  open.value = false;
  detail.value = undefined;
  await list();
}
watch(allowed,value => {
  if (value) void list();
  else {
    serial++;
    busy.value=false;
    sourcesOpen.value=false;
    knowledgeOpen.value=false;
    diagnosisId.value=undefined;
    linkedSource.value=undefined;
    endExtract();
    rows.value=[];
    detail.value=undefined;
    open.value=false;
  }
},{immediate:true});

async function act(action:string,target?:number) {
  if (busy.value || !allowed.value || conflict.value || (action!=='save' && !canAct.value)) return;
  if (action==='save' && rule.value.effective_on && rule.value.valid_from && rule.value.effective_on > rule.value.valid_from) {
    notify.error(null, '适用起日不能早于官方生效日');
    return;
  }
  const item = detail.value;
  const release = ['publish','withdraw','rollback','return'].includes(action);
  if (release && !canReview.value) return;
  const messages:Record<string,string> = {
    discard:'丢弃团队共享草稿？此操作不会撤回已发布政策。',
    publish:'发布后将按此版本评估关联文章，现有文章不会被修改。确认发布？',
    withdraw:'撤回后，引用此版本的文章可能需要复核。确认撤回 v'+target+'？',
    rollback:'恢复 v'+target+' 为待核草稿？需重新核验来源和提交审核。',
  };
  if (messages[action] && !await confirm(messages[action])) return;
  if (item!==detail.value || !allowed.value || busy.value) return;
  const part = action==='save' || action==='discard' ? 'draft' : action==='submit' || action==='return' ? 'review' : action;
  const body = item ? {
    base_version:item.base_version, draft_revision:item.draft_revision,
    ...(part==='draft'||part==='review' ? {action} : {}),
    ...(action==='save' ? {draft:rule.value} : {}),
    ...(release ? {reason:reason.value.trim()} : {}),
    ...(target ? {target_version:target} : {}),
    ...(action==='publish' ? {reviewed:reviewed.value} : {}),
  } : {policy_key:code.value.trim(),draft:rule.value};
  busy.value = true;
  try {
    const data = await api<PolicyDetail>(item ? endpoint + '/' + item.id + '/' + part : endpoint,{
      method:item && part==='draft' ? 'PUT' : 'POST', body, retry:0,
    });
    if (allowed.value) {
      show(data);
      notify.success(policyActions[action]+'成功');
    }
  } catch (error) {
    const status=handleError(error,'操作失败，请稍后重试');
    if (item && status===409) conflict.value=true;
  } finally {busy.value=false;}
}
function tabChanged(name:string|number) {
  reason.value = '';
  reviewed.value=false;
  if (name==='history') void loadHistory(1);
}
async function loadHistory(n:number) {
  if (!detail.value || busy.value) return;
  selected.value=undefined;
  busy.value=true;
  try {
    const data=await api<{items:PolicyHistory[];total:number}>(endpoint+'/'+detail.value.id+'/versions',{query:{page:n,per_page:20}});
    history.value=data.items;
    historyTotal.value=data.total;
    historyPage.value=n;
  } catch(error){handleError(error,'加载版本历史失败');}
  finally{busy.value=false;}
}
async function version(v:number){
  if (!detail.value || busy.value) return;
  busy.value=true;
  try {
    selected.value=await api<PolicyHistory>(endpoint+'/'+detail.value.id+'/versions/'+v);
    reason.value='';
  } catch(error){handleError(error,'读取版本失败');}
  finally{busy.value=false;}
}
</script>

<style scoped>
.row {display:flex;flex-wrap:wrap;gap:10px;align-items:center;}
.suggestion {display:flex;flex-wrap:wrap;gap:12px;align-items:center;margin-bottom:16px;}
.row.right {justify-content:flex-end;}
.row .el-button + .el-button {margin-left:0;}
.source-filter {margin:0 0 16px;padding:10px 14px;background:var(--el-color-primary-light-9);font-size:14px;overflow-wrap:anywhere;}
.source-filter span {flex:1;min-width:min(220px,100%);}
.blocked {display:grid;justify-items:start;gap:3px;margin-top:5px;}
.blocked span {font-size:13px;line-height:1.5;color:var(--color-text-secondary);overflow-wrap:anywhere;}
.criteria {margin:0 0 16px;}
.criteria .el-input {max-width:158px;}
.criteria input {border:1px solid var(--color-border-light);border-radius:4px;padding:6px;color:inherit;background:var(--color-bg-surface);}
small,.hint {font-size:13px;line-height:1.7;color:var(--color-text-secondary);}
.warn {font-size:14px;color:var(--el-color-danger);overflow-wrap:anywhere;}
.snapshots {display:grid;grid-template-columns:repeat(auto-fit,minmax(min(320px,100%),1fr));gap:20px;}
h3 {font-size:16px;margin:10px 0;}
.review,.event {padding:16px 0;border-top:1px solid var(--color-border-light);}
.review {display:grid;gap:12px;}
.event {display:grid;gap:6px;overflow-wrap:anywhere;}
</style>
