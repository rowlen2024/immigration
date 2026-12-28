<template>
  <el-drawer :model-value="true" title="引用诊断" size="min(760px, 100%)" append-to-body
    :before-close="close" :close-on-click-modal="false">
    <section class="diagnosis" :aria-busy="busy">
      <div class="line">
        <strong v-if="item">{{ item.title }} · v{{ item.version }}</strong>
        <span v-else role="status">{{ busy ? '正在核对版本与原文…' : '未取得诊断结果' }}</span>
        <el-button :disabled="busy" @click="load">刷新诊断</el-button>
      </div>
      <p v-if="error" ref="alert" class="warn" role="alert" tabindex="-1">{{ error }}</p>
      <template v-if="item">
        <div class="status" :class="{blocked:item.blocked}">
          <div class="line">
            <el-tag v-if="item.blocked" type="danger">暂停引用</el-tag>
            <el-tag :type="item.status==='attention'?'warning':'info'">
              {{ item.paused ? '已暂停自动维护' : maintenanceStates[item.status] || '等待核验' }}
            </el-tag>
            <small v-if="item.blocked && item.blocked_at">{{ formatDateTime(item.blocked_at) }} 起暂停</small>
          </div>
          <p v-if="item.blocked"><b>暂停原因</b>{{ item.block_reason || '未记录具体原因，请核对原文及操作记录。' }}</p>
          <p><b>当前进度</b>{{ item.reason }}</p>
          <div class="line meta">
            <span v-if="item.checked_on">最近核验 {{ item.checked_on }}</span>
            <span v-if="item.review_due_at">复核期限 {{ item.review_due_at }}</span>
            <span v-if="item.attempts">已尝试 {{ item.attempts }} 次</span>
            <span v-if="item.next_attempt_at && !item.paused && item.status!=='historical'">
              下次尝试 {{ formatDateTime(item.next_attempt_at) }}
            </span>
          </div>
        </div>
        <p v-if="readOnly" class="warn">编辑页有未保存的内容或版本冲突。请先处理草稿，再进行核验。</p>
        <div class="line">
          <el-button v-if="manage" type="primary" :disabled="locked || !item.can_retry"
            :loading="sending==='retry'" @click="submit('retry')">重新核验</el-button>
          <el-button :disabled="busy || stale" @click="emit('open','edit')">修订原政策</el-button>
          <el-button v-if="hasPermission('pages:read')" :disabled="busy" @click="emit('open','impact')">查看文章影响</el-button>
        </div>
        <p v-if="manage && !item.can_retry && item.retry_hint" class="meta">{{ item.retry_hint }}</p>
        <h3>已发布结论</h3>
        <p>{{ item.snapshot.conclusion }}</p>
        <p><b>适用条件</b>{{ item.snapshot.conditions }}</p>
        <p><b>例外</b>{{ item.snapshot.exceptions }}</p>
        <p class="meta">{{ [item.snapshot.jurisdiction, item.snapshot.program, item.snapshot.topic, item.snapshot.subject_type, item.snapshot.event_type].join(' · ') }}</p>
        <p class="meta">{{ item.snapshot.valid_from }} 起适用 · {{ item.snapshot.valid_until ? item.snapshot.valid_until+' 起失效' : '未设止日' }}</p>
        <h3>逐项核对原文</h3>
        <article v-for="(source,index) in item.evidence" :key="index">
          <a v-if="source.url.startsWith('https://')" :href="source.url" target="_blank" rel="noopener noreferrer">
            {{ source.source_title || source.url }} ↗
          </a>
          <p class="meta">{{ source.section }} · <span :class="{warn:source.status!=='ok'}">{{ source.detail }}</span></p>
          <p v-if="item.snapshot.sources[index]?.quote"><b>已发布引文</b>{{ item.snapshot.sources[index]?.quote }}</p>
          <blockquote v-if="source.excerpt">{{ source.excerpt }}</blockquote>
          <blockquote v-if="source.difference" class="difference">{{ source.difference }}</blockquote>
        </article>
        <div v-if="item.blocked" class="review">
          <h3 ref="manualHeading" tabindex="-1">人工核对并恢复引用</h3>
          <p v-if="!publisher" class="meta">需要政策发布权限才能确认原结论。</p>
          <p v-else-if="!item.can_confirm || !item.token" class="meta">
            {{ item.confirm_hint || '当前证据不足，请先处理上方提示或修订原政策。' }}
          </p>
          <template v-else>
            <p>请打开每份原文，确认适用范围、日期、数值和例外仍然成立。若条款已改变，请修订原政策。</p>
            <el-input v-model="reason" type="textarea" :rows="3" :disabled="locked" maxlength="400"
              placeholder="说明变化内容和原结论仍成立的依据" aria-label="恢复引用说明" />
            <el-checkbox v-model="reviewed" :disabled="locked">已核对全部原文，确认原结论仍然成立</el-checkbox>
            <div>
              <el-button type="primary" :disabled="!canConfirm" :loading="sending==='confirm'"
                @click="submit('confirm')">确认并恢复引用</el-button>
            </div>
          </template>
        </div>
      </template>
    </section>
    <template #footer>
      <el-button v-if="item?.blocked && publisher" type="primary" plain :disabled="busy" @click="manualHeading?.focus()">
        {{ item.can_confirm ? '前往人工核对' : '查看核对要求' }}
      </el-button>
      <el-button :disabled="busy" @click="close">关闭诊断</el-button>
    </template>
  </el-drawer>
</template>

<script setup lang="ts">
import { maintenanceStates, type PolicyDiagnosis } from '~/utils/ai-policies';
import { formatDateTime } from '~/utils/date';

const props = defineProps<{ policyId: number; readOnly: boolean }>();
const emit = defineEmits<{close:[changed:boolean]; open:[tab:'edit'|'impact']}>();
const api = useApi();
const notify = useNotify();
const { hasPermission, loadPermissions, canManagePolicySettings: manage } = usePermissions();
const publisher = computed(() => hasPermission('ai:policy') && hasPermission('ai:policy-publish'));
const item = ref<PolicyDiagnosis>();
const manualHeading = ref<HTMLElement>();
const alert = ref<HTMLElement>();
const error = ref('');
const reason = ref('');
const reviewed = ref(false);
const stale = ref(false);
const loading = ref(false);
const sending = ref<'confirm'|'retry'>();
const busy = computed(() => loading.value || !!sending.value);
const locked = computed(() => busy.value || stale.value || props.readOnly);
const canConfirm = computed(() => !locked.value && publisher.value && item.value?.blocked && item.value.can_confirm
  && !!item.value.token && reviewed.value && !!reason.value.trim());
let changed = false;

function close() {
  if (!busy.value) emit('close', changed);
}

async function failure(err:unknown) {
  const e = err as {response?:{status?:number}; data?:{message?:string}};
  const status = e.response?.status;
  // 核对说明不符合要求时保留可编辑状态；版本冲突或提交结果未知时先刷新凭证。
  stale.value = !(sending.value==='confirm' && status===422);
  error.value = status===409 ? '政策或依据已变化，请刷新诊断后重新核对。'
    : status===403 ? '当前账号无权执行此操作。'
    : e.data?.message || '未取得最新结果，请刷新诊断。';
  if (status===403) await loadPermissions();
  await nextTick();
  alert.value?.focus();
}

async function load() {
  if (busy.value || !hasPermission('ai:policy')) return;
  loading.value = true;
  try {
    const data = await api<PolicyDiagnosis>('/admin/ai-policies/'+props.policyId+'/diagnosis');
    if (data.policy_id !== props.policyId || !data.snapshot || !data.version) throw new Error();
    item.value = data;
    error.value = '';
    reason.value = '';
    stale.value = false;
    reviewed.value = false;
  } catch (err) {
    await failure(err);
  } finally {
    loading.value = false;
  }
}

async function submit(action:'confirm'|'retry') {
  const current = item.value;
  const retry = action==='retry';
  if (!current || locked.value || (retry ? !manage.value || !current.can_retry : !canConfirm.value)) return;
  sending.value = action;
  try {
    const prompt = retry ? '按当前依据重新排队核验，可能调用模型。确认继续？'
      : '确认已核对全部原文？操作将记录核对说明并恢复本版本的引用资格。';
    if (!await notify.confirm(prompt).then(()=>true,()=>false)) return;
    if (current!==item.value || props.readOnly || (retry ? !manage.value : !publisher.value)) return;
    const { version, revision, token } = current;
    const body = retry ? {version,revision} : {version,revision,token,reviewed:true,reason:reason.value.trim()};
    await api('/admin/ai-writing/knowledge/'+props.policyId+'/'+action,{method:'POST',retry:0,body});
    changed = true;
    stale.value = true;
    notify.success(retry ? '已加入重新核验队列' : '已确认原结论并恢复引用');
  } catch (err) {
    await failure(err);
    return;
  } finally {
    sending.value = undefined;
  }
  await load();
}

onMounted(load);
</script>

<style scoped>
.diagnosis {font-size:14px;line-height:1.7;overflow-wrap:anywhere;}
.line {display:flex;align-items:center;flex-wrap:wrap;gap:8px 12px;}
.line .el-button+.el-button {margin-left:0;}
.line strong {flex:1;min-width:min(190px,100%);font-size:16px;}
.status {margin:16px 0;padding:16px;border-left:3px solid var(--el-color-primary);background:var(--el-color-primary-light-9);}
.status.blocked {border-color:var(--el-color-danger);background:var(--el-color-danger-light-9);}
.meta,small {color:var(--color-text-secondary);font-size:13px;}
.warn {color:var(--el-color-danger);}
b {margin-right:10px;font-weight:600;}
h3 {font-size:16px;margin:22px 0 8px;}
p {margin:6px 0;}
a {color:var(--color-primary);}
article {padding:12px 0;border-top:1px solid var(--color-border-light);}
blockquote {margin:8px 0;padding:4px 12px;white-space:pre-wrap;border-left:3px solid var(--color-border-light);color:var(--color-text-secondary);}
.difference {background:var(--el-color-warning-light-9);border-color:var(--el-color-warning);}
.review {border-top:1px solid var(--color-border-light);}
.review h3:focus-visible,.warn:focus-visible {outline:2px solid var(--el-color-primary);outline-offset:3px;}
.review .el-checkbox {white-space:normal;height:auto;margin:12px 0;align-items:baseline;}
</style>
