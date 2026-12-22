<template>
  <el-dialog :model-value="true" title="从材料提取草稿" width="min(690px, 94vw)" append-to-body
    :close-on-click-modal="false" :before-close="close">
    <section v-if="proposal">
      <p class="hint" role="status">已调用 {{ proposal.calls }} 次。下方比较当前内容和建议稿，标色处为变更。</p>
      <ul class="gaps"><li v-for="gap in proposal.gaps" :key="gap">{{ gap }}</li></ul>
      <AiPolicySnapshot :data="proposal.draft" :previous="current" />
    </section>
    <el-form v-else :model="scope" label-position="top" :disabled="busy">
      <p class="hint">仅发送下列适用范围和一份脱敏原文。请勿填写个人资料、密钥、网址或网页代码。</p>
      <div class="grid">
        <el-form-item v-for="[key,label,example,limit] in scopeLabels" :key="key" :label="label" required>
          <el-input v-model="scope[key]" :maxlength="limit" :placeholder="example" :aria-label="'提取范围'+label" />
        </el-form-item>
      </div>
      <div class="line">
        <strong>原文材料</strong>
        <el-button type="primary" link @click="picker=true">选择已检查来源</el-button>
        <el-button v-if="chosen" link @click="chosen=undefined">改用粘贴</el-button>
      </div>
      <div v-if="chosen" class="selected">
        <strong>{{ chosen.title }} · 修订 {{ chosen.revision }}</strong>
        <p class="hint">{{ chosen.url }}</p>
        <p>从最近一次成功的快照提取连续安全段落，最多 12,000 字。长文建议粘贴一段原文定位，避免选错章节。</p>
        <el-input v-model="anchor" maxlength="280" aria-label="原文定位词" placeholder="可选，输入原文中的完整短语或小节标题" />
      </div>
      <el-input v-else v-model="material" type="textarea" :rows="7" maxlength="12000" show-word-limit
        aria-label="脱敏原文" placeholder="粘贴公开原文，保留条文小节与日期" />
      <p class="hint">本次上限 1 次模型调用。已发出的请求即使失败也可能计费。建议只在本地预览，不自动保存或发布。</p>
      <AiPolicySources v-if="picker" picker @select="choose" @close="picker=false" />
    </el-form>
    <template #footer>
      <div class="actions">
        <el-button :disabled="busy" @click="close">取消提取</el-button>
        <el-button v-if="proposal" :disabled="busy" type="primary" @click="apply">填入本地草稿</el-button>
        <el-button v-else type="primary" :disabled="!valid" :loading="busy" @click="extract">提取并预览（1 次）</el-button>
      </div>
    </template>
  </el-dialog>
</template>

<script setup lang="ts">
import AiPolicySnapshot from '~/components/admin/AiPolicySnapshot.vue';
import AiPolicySources from '~/components/admin/AiPolicySources.vue';
import { aiTimeoutHint, withAIRequestTimeout } from '~/utils/ai-timeout';
import { scopeLabels,type PolicySourceRecord,type PolicyRule } from '~/utils/ai-policies';

const props=defineProps<{current:PolicyRule;source?:Pick<PolicySourceRecord,'id'|'revision'|'title'|'url'>;sourceIndex?:number}>();
const emit=defineEmits<{close:[];apply:[draft:PolicyRule]}>();
const {jurisdiction,program,topic,subject_type,event_type}=props.current;
const scope=ref({jurisdiction,program,topic,subject_type,event_type});
const material=ref('');
const anchor=ref('');
const chosen=ref(props.source);
const picker=ref(false);
const busy=ref(false);
const proposal=ref<{draft:PolicyRule;gaps:string[];calls:number}>();
const api=useApi();
const notify=useNotify();
const {loadPermissions,hasPermission}=usePermissions();
const valid=computed(()=>scopeLabels.every(([key])=>scope.value[key].trim()) && (chosen.value || material.value.trim()));
function close(){ if(!busy.value)emit('close'); }
function choose(row:PolicySourceRecord){ chosen.value=row;anchor.value='';picker.value=false; }
async function extract() {
  if(busy.value||!valid.value||!hasPermission('ai:policy'))return;
  busy.value=true;
  try {
    const selected=chosen.value;
    const data=await withAIRequestTimeout(signal=>api<{draft:PolicyRule;gaps:string[];calls:number}>('/admin/ai-writing/policy-drafts/extract',{
      method:'POST',retry:0,signal,
      body:{
        scope:Object.fromEntries(Object.entries(scope.value).map(([k,v])=>[k,v.trim()])),budget:1,
        ...(selected?{source_id:selected.id,source_revision:selected.revision,...(anchor.value.trim()?{anchor:anchor.value.trim()}:{})}:{material:material.value.trim()}),
      },
    }));
    if(hasPermission('ai:policy'))proposal.value=data;
  } catch(error) {
    const e=error as {response?:{status:number};data?:{message:string}};
    if(e.response?.status===403)void loadPermissions();
    notify.error(null,e.response?.status===409?'来源已变化，请重新选择材料。':e.data?.message || aiTimeoutHint(error,'提取未完成，原稿未变更'));
  } finally {busy.value=false;}
}
async function apply(){
  if(busy.value||!proposal.value)return;
  busy.value=true;
  try{
    const draft=proposal.value.draft;
    const sources=[...draft.sources];
    for(const [index,previous] of props.current.sources.entries()){
      if(index===props.sourceIndex && chosen.value?.id===props.source?.id && previous.url===props.source?.url)continue;
      if(!Object.values(previous).some(Boolean))continue;
      if(!sources.some(s=>s.url===previous.url && s.section===previous.section && s.quote===previous.quote))sources.push(previous);
    }
    if(sources.length>3){notify.error(null,'合并后超过三项来源，请先在草稿中整理证据。');return;}
    const ok=await notify.confirm('填入建议稿并保留已有的其他证据，请逐一核对适用范围。保存前不会改变团队草稿。继续？').then(()=>true,()=>false);
    if(ok && hasPermission('ai:policy'))emit('apply',{...draft,sources,effective_on:draft.effective_on??''});
  } finally{busy.value=false;}
}
</script>

<style scoped>
.hint {font-size:13px;line-height:1.7;color:var(--color-text-secondary);overflow-wrap:anywhere;margin:8px 0 14px;}
.grid {display:grid;grid-template-columns:repeat(auto-fit,minmax(min(245px,100%),1fr));column-gap:12px;}
.line,.actions {display:flex;align-items:center;gap:10px;flex-wrap:wrap;margin-bottom:10px;}
.actions {justify-content:flex-end;margin:0;}
.actions .el-button+.el-button,.line .el-button+.el-button {margin-left:0;}
.selected,.gaps {border-radius:8px;padding:12px;border:1px solid var(--color-border-light);line-height:1.65;overflow-wrap:anywhere;}
.gaps {background:var(--el-color-warning-light-9);padding-left:28px;margin:0 0 15px;}
</style>
