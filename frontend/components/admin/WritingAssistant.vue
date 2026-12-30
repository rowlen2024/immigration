<template>
  <section v-if="authorized" ref="panel" class="writing" aria-label="AI 文案助手" tabindex="-1">
    <header class="row between">
      <h2><el-icon aria-hidden="true"><MagicStick /></el-icon> AI 文案助手</h2>
      <span class="muted">{{ category ? '项目类目' : pageType === 'news' ? '新闻' : '普通页面' }} · {{ published ? '已发布' : '草稿' }}</span>
    </header>
    <div v-if="!attempt" class="pane">
      <div class="columns">
        <div class="stack">
          <strong>优化 SEO 标题和描述</strong>
          <p class="muted">根据当前标题、描述和完整的脱敏{{ category ? '类目简介' : '正文' }}生成建议，不会修改正文或核查政策。</p>
          <template v-if="category && categoryId && canReadProjects">
            <el-checkbox :model-value="includeProjects" :disabled="loadingProjects" @change="previewProjects(!!$event)">附带已发布项目资料</el-checkbox>
            <div v-if="includeProjects">
              <p v-if="projects?.partial" class="warning">仅展示部分项目，不代表完整类目。</p>
              <p v-for="p in projects?.items" :key="p.ref">{{ [p.ref, p.name, p.country, p.tagline, p.target_crowd].filter(Boolean).join(' · ') }}</p>
              <el-button link type="primary" :disabled="loadingProjects" @click="previewProjects(true)">刷新项目预览</el-button>
            </div>
          </template>
        </div>
        <aside class="stack">
          <strong>生成搜索文案</strong>
          <p>可只采用标题、只采用描述或全部采用，保存前可继续修改。</p>
          <p class="muted">调用 1 次。通过后台配置的 Sub2API 或 OpenAI 渠道发送，可能产生费用。HTTP 传输可能为明文。</p>
          <details>
            <summary>查看发送内容</summary>
            <div class="material">
              <p>主题　{{ input.subject || '未填写' }}</p>
              <p>SEO 标题　{{ input.seo.title || '未填写' }}</p>
              <p>SEO 描述　{{ input.seo.description || '未填写' }}</p>
              <p v-if="input.seo.body">{{ category ? '简介' : '正文' }}　{{ input.seo.body }}</p>
            </div>
            <small>仅发送脱敏文本，自动脱敏可能有遗漏。请移除个人资料和密钥。</small>
          </details>
        </aside>
      </div>
      <p v-if="blocked" class="note warning" role="alert">
        {{ blocked }}
        <el-button v-if="baseError" link type="primary" :disabled="checkingBase" @click="readBase">重试</el-button>
      </p>
    </div>
    <div v-else class="pane stack">
      <div v-if="task" class="row between">
        <strong>{{ stageTitle }}</strong>
        <span class="muted">已用 {{ task.calls }} 次 · 剩余 {{ Math.max(0, task.budget - task.calls) }} 次</span>
      </div>
      <div v-if="running" role="status" class="stack">
        <p>{{ progress }}</p>
        <progress v-if="task" :max="task.budget" :value="task.calls" aria-label="已用调用次数" />
      </div>
      <p v-if="!applied && task?.reason && (!running || task.state !== 'failed')" class="note warning" :role="task.state === 'failed' ? 'alert' : undefined">{{ task.reason }}</p>
      <p v-if="error" role="alert" class="note warning">{{ error }}</p>
      <p v-if="expired && (!applied || category)" class="note warning">任务已过期，请重新生成。</p>
      <p v-if="notice" role="status" class="note" :class="{ warning: stale || invalidated }">{{ notice }}</p>
      <template v-if="!running">
        <div v-if="applied || actions.length || wantsRetry" class="row">
          <button v-if="applied && !invalidated" type="button" :disabled="saving" @click="undo">撤销采用</button>
          <button v-if="applied && !category && !invalidated" type="button" :disabled="saving" @click="abandon">放弃核验证明</button>
          <template v-if="!applied || canCompleteSeo">
            <button v-for="action in actions" :key="action.label" type="button" :class="{ primary: action.primary }"
              :disabled="saving || stale || expired || !!action.reason" @click="adopt(action.fields)">{{ action.label }}</button>
          </template>
          <button v-if="wantsRetry" type="button" :class="{ primary: !actions.length }" :disabled="saving || stale || expired"
            @click="resume(extraBudget)">重试 SEO</button>
        </div>
        <p v-if="wantsRetry" class="muted">{{ task ? retryHint(task) : '创建结果未知，将按原请求编号查询或继续。重试可能产生费用。' }}</p>
        <p v-if="applied && !category && !invalidated" class="muted">采用凭证最长有效 15 分钟。长时间校对后，保存时会重新核验，不调用模型。</p>
        <template v-if="!applied || canCompleteSeo">
          <p v-for="action in actions.filter(item => item.reason)" :key="action.label" class="muted">{{ action.label }}不可用，{{ action.reason }}</p>
        </template>
        <WritingPreview v-if="preview" :seo="preview" :subject="attempt.subject" />
      </template>
    </div>
    <p v-if="!attempt && notice" role="status" class="note" :class="{ warning: stale || invalidated }">{{ notice }}</p>
    <footer class="row between">
      <span class="muted">{{ published ? '手动保存后会更新官网。' : '采用仅填写表单，仍需手动保存。' }}</span>
      <div class="row">
        <button v-if="!attempt" type="button" class="primary" :disabled="!!blocked || saving" @click="start">生成 SEO 文案</button>
        <button v-else-if="running" type="button" @click="cancel">{{ verifying ? '取消复验' : '停止生成' }}</button>
        <button v-else type="button" :disabled="saving" @click="restart">返回输入</button>
      </div>
    </footer>
  </section>
</template>

<script setup lang="ts">
import { MagicStick } from '@element-plus/icons-vue';
import { useWritingTask, retryHint, type WritingAdoption, type WritingField } from '~/composables/useWritingTask';
import { useWritingMaterials, type WritingProps } from '~/composables/useWritingMaterials';
import { restoreSeoFields, type SeoAction } from '~/utils/seo-input';
import WritingPreview from './WritingPreview.vue';

const props = defineProps<WritingProps & {
  /** 工作台交接后编辑器仍有未保存的修改，与助手共用一次离开确认。 */
  handoffDirty?: boolean;
}>();
const title = defineModel<string>('title', { required: true });
const description = defineModel<string>('description', { required: true });
const { authorized, canReadProjects, baseRevision, checkingBase, baseError, readBase,
  includeProjects, projects, loadingProjects, previewProjects, input, blocked } = useWritingMaterials(props, title, description);
const { task, running, error, unsupported, start: generate, resume, cancel, reset, verify } = useWritingTask();
const notify = useNotify();
const panel = ref<HTMLElement>();
/** 根据服务端状态显示 SEO 生成进度。 */
const stageTitle = computed(() => {
  const state = task.value;
  if (!state) return '';
  if (state.state === 'failed' && running.value && !verifying.value) return '正在重试 SEO 生成';
  return ({
    running: '任务执行中',
    ready: '生成 SEO 文案',
    waiting: '等待额度',
    failed: 'SEO 文案未生成',
    done: 'SEO 检查完成',
    cancelled: '已停止',
  })[state.state];
});
const progress = computed(() => {
  const state = task.value;
  if (verifying.value) return '正在复核原稿和权限…';
  if (!state) return '正在创建任务…';
  if (state.resume_at && state.state === 'waiting') return '预计 ' + new Date(state.resume_at).toLocaleTimeString() + ' 恢复。';
  return '正在生成 SEO 文案…';
});

const signature = () => JSON.stringify([props.pageId, props.categoryId, props.pageType, props.sourceMode,
  props.subject, props.content, title.value, description.value]);
const snapshot = () => ({
  signature: signature(),
  subject: props.subject,
  // 项目权限撤销后预览会被清空，已附带项目资料的任务须随之失效。
  includeProjects: includeProjects.value,
  sent: { title: input.value.seo.title, description: input.value.seo.description },
  fields: {
    title: title.value,
    description: description.value,
  },
});
const attempt = shallowRef<ReturnType<typeof snapshot>>();
const preview = computed(() => {
  const original = attempt.value;
  const seo = task.value?.seo;
  return original && seo && restoreSeoFields(seo, original.sent, original.fields);
});
/** 已写入表单的搜索文案及其采用证明。 */
interface Applied {
  /** 填入时的材料与字段快照。 */
  signature: string;
  /** 已复验的搜索字段。 */
  proof: WritingAdoption;
  /** 保存前需要再次复验的时间。 */
  renewAt: number;
}
const applied = shallowRef<Applied>();
/** 放弃凭证后表单仍有未保存的文案。 */
const retained = ref(false);
// 服务端从验证成功时起计 15 分钟。客户端从发起请求起算，提前 30 秒复验以留出保存时间。
const renewAfter = 15 * 60_000 - 30_000;
const invalidated = ref(false);
const stale = ref(false);
const notice = ref('');
const verifying = ref(false);
// 已采用一个搜索字段时，可在凭证有效期间补选另一字段。
const canCompleteSeo = computed(() => !invalidated.value && applied.value?.proof.fields.length === 1);
// 尚未采用建议时，按任务状态或创建错误展示重试入口。
const wantsRetry = computed(() => !applied.value && !unsupported.value
  && (task.value ? ['failed', 'waiting', 'running', 'ready'].includes(task.value.state) : !!error.value));
const extraBudget = computed(() => task.value && task.value.calls >= task.value.budget ? 1 : 0);
const expired = ref(false);
let expiryTimer: ReturnType<typeof setTimeout>;
watch(task, state => {
  clearTimeout(expiryTimer);
  expired.value = false;
  if (!state) return;
  const ms = Date.parse(state.expires_at) - Date.now();
  if (ms > 0) expiryTimer = setTimeout(() => { expired.value = true; }, ms);
  else expired.value = true;
});

function capture() {
  invalidated.value = stale.value = false;
  notice.value = '';
  attempt.value = snapshot();
}
async function start() {
  if (blocked.value || running.value || props.saving || attempt.value) return;
  capture();
  await generate(input.value);
}

function invalidate() {
  if (!attempt.value || writing) return;
  if (running.value) cancel();
  if (applied.value) {
    invalidated.value = true;
    notice.value = '已采用的内容发生变化，撤销已失效。请人工核对后按手工稿保存。';
  } else {
    stale.value = true;
    notice.value = '原稿、材料或权限已变动。为保留当前输入，请返回重新生成。';
  }
}
let writing = false;
watch(signature, invalidate);
watch([authorized, canReadProjects], ([allowed, projects]) => {
  if (!allowed || (!projects && attempt.value?.includeProjects)) invalidate();
});

function ready() {
  const item = attempt.value;
  return !!item && !props.saving && !stale.value && !invalidated.value && !expired.value && authorized.value
    && (applied.value?.signature ?? item.signature) === signature();
}

interface Action {
  label: string;
  fields: WritingField[];
  primary: boolean;
  reason: string;
}
const actions = computed<Action[]>(() => {
  const state = task.value;
  const original = attempt.value;
  if (state?.state !== 'done' || !original) return [];
  const result = preview.value;
  const candidate = result?.suggestion;
  const reason = (key: SeoAction) => {
    if (key !== 'description' && original.fields.title?.includes('{site_name}') && !candidate?.title?.includes('{site_name}')) {
      return '请保留站点名称占位符。';
    }
    const rule = result?.apply?.[key];
    return rule?.allowed === true ? '' : rule?.reason || '缺少该组合的校验结果。';
  };
  if (!candidate || result?.status !== 'suggested') return [];
  if (canCompleteSeo.value) {
    const field = applied.value!.proof.fields[0] === 'title' ? 'description' : 'title';
    if (candidate[field] === original.fields[field]) return [];
    return [{
      fields: ['title', 'description'],
      label: field === 'title' ? '再采用标题' : '再采用描述',
      primary: true,
      reason: reason('both'),
    }];
  }
  return (['title', 'description', 'both'] as const).map(action => {
    // 采用凭证只绑定真正替换的字段，未改动的联系方式仍随原稿保存。
    const fields: WritingField[] = action === 'both'
      ? (['title', 'description'] as const).filter(key => candidate[key] !== original.fields[key])
      : [action];
    const check = action === 'both' && fields.length === 1 ? fields[0]! : action;
    return {
      fields,
      label: {
        title: '采用标题',
        description: '采用描述',
        both: '全部采用',
      }[action],
      primary: action === 'both',
      reason: fields.every(key => candidate[key] === original.fields[key]) ? '与当前文案一致。' : reason(action) || reason(check),
    };
  });
});

async function adopt(fields: WritingField[]) {
  const state = task.value;
  if (!state || !ready() || running.value || verifying.value || (applied.value && !canCompleteSeo.value)) return;
  verifying.value = true;
  try {
    const renewAt = Date.now() + renewAfter;
    // 补齐第二个 SEO 字段时，即使响应丢失，服务端也可能已替换原凭证。
    if (applied.value) applied.value.renewAt = 0;
    const revision = await verify(fields);
    if (!revision || !ready() || task.value !== state || props.saving) return;
    writing = true;
    const seo = state.seo?.suggestion;
    if (seo && fields.includes('title')) title.value = seo.title;
    if (seo && fields.includes('description')) description.value = seo.description;
    await nextTick();
    applied.value = {
      signature: signature(),
      renewAt,
      proof: {
        task_id: state.task_id,
        adoption_revision: revision,
        base_revision: baseRevision.value,
        fields,
      },
    };
    notice.value = '已填入表单。尚未保存。';
  } finally {
    writing = verifying.value = false;
  }
}

async function undo() {
  const last = applied.value;
  const before = attempt.value;
  if (!last || !before || invalidated.value || props.saving || writing || last.signature !== signature()) return;
  writing = true;
  try {
    title.value = before.fields.title;
    description.value = before.fields.description;
    await nextTick();
    applied.value = undefined;
    reset();
    attempt.value = undefined;
    notice.value = '已撤销本次采用。';
  } finally {
    writing = false;
  }
}

const confirm = (text: string) => notify.confirm(text, 'AI 文案助手').then(() => true, () => false);
// 关闭面板前，提示仍在生成或尚未采用的建议。
const pendingCandidate = computed(() => !!attempt.value && !applied.value && (!!task.value?.seo || running.value));
function confirmDiscardCandidate() {
  return !pendingCandidate.value || confirm('SEO 建议尚未采用。确定放弃建议并停止当前任务吗？');
}
async function confirmClose() {
  if (applied.value || retained.value || props.handoffDirty) return confirm('已填入的文案尚未保存。确定离开并丢弃本次修改吗？');
  return confirmDiscardCandidate();
}
function keepManualDraft() {
  retained.value = true;
  applied.value = undefined;
  attempt.value = undefined;
  reset();
  notice.value = '表单内容已保留，后续将按手工稿保存。';
}
async function abandon() {
  if (!await confirm('放弃本次核验证明，仅保留表单内容并按手工稿保存吗？')) return false;
  keepManualDraft();
  return true;
}
async function restart() {
  if (props.saving || running.value) return false;
  if (applied.value) return abandon();
  if (!await confirmDiscardCandidate()) return false;
  reset();
  notice.value = '';
  stale.value = invalidated.value = false;
  attempt.value = undefined;
  return true;
}
/** 从搜索字段定位到建议面板。 */
function openSeo() {
  panel.value?.focus();
  panel.value?.scrollIntoView({ block: 'nearest' });
}

async function confirmSave() {
  const snapshot = signature();
  if (writing || verifying.value) return false;
  if (!await confirmDiscardCandidate()) return false;
  if (running.value) cancel();
  const current = applied.value;
  if (!current) return snapshot === signature();
  if (invalidated.value || !authorized.value || !task.value || snapshot !== current.signature || (props.category && expired.value)) {
    if (!await confirm('稿件已修改或核验已失效。确认放弃 SEO 采用凭证并按手工稿保存吗？' + (props.published ? '保存后将更新官网。' : ''))) return false;
    if (snapshot !== signature()) return false;
    keepManualDraft();
  } else if (!props.category && (expired.value || Date.now() >= current.renewAt)) {
    // 采用时服务端可能已延长任务有效期。沿用原任务和字段，仅更新凭证，不重新填入搜索文案。
    const state = task.value;
    verifying.value = true;
    try {
      const renewAt = Date.now() + renewAfter;
      const revision = await verify(current.proof.fields);
      if (!revision) {
        if (error.value) notify.error(null, '复验未通过，表单已保留，尚未保存。' + error.value);
        return false;
      }
      if (task.value !== state || current !== applied.value || invalidated.value
        || !authorized.value || snapshot !== signature()) return false;
      current.proof.adoption_revision = revision;
      current.renewAt = renewAt;
    } finally {
      verifying.value = false;
    }
  }
  return snapshot === signature();
}
function proof() {
  return !invalidated.value && !props.category && applied.value?.signature === signature() ? applied.value.proof : undefined;
}
function beforeUnload(event: BeforeUnloadEvent) {
  if (!applied.value && !retained.value && !pendingCandidate.value && !props.handoffDirty) return;
  event.preventDefault();
  event.returnValue = true;
}
onMounted(() => window.addEventListener('beforeunload', beforeUnload));
onBeforeUnmount(() => {
  clearTimeout(expiryTimer);
  window.removeEventListener('beforeunload', beforeUnload);
});
defineExpose({
  confirmSave,
  proof,
  confirmClose,
  openSeo,
  // 生成或复验 SEO 建议时，暂不允许纠错修改底稿。
  writingBusy: computed(() => running.value || verifying.value),
  hasSession: computed(() => !!(attempt.value || retained.value)),
});
</script>

<style scoped>
.writing {
  --blue: #155ccc; --line: #dae3ef; --muted: #536680;
  container-type: inline-size;
  color: #1c2b44;
  border-radius: 13px;
  overflow: hidden;
  border: 1px solid var(--line);
  margin: 0 0 20px;
  background: white;
  font-size: 14px;
  line-height: 1.6;
  overflow-wrap: anywhere;
}
.writing:focus-visible, button:focus-visible { outline: 2px solid var(--blue); outline-offset: 2px; }
header { padding: 18px 22px 10px; }
h2 { display: flex; align-items: center; gap: 8px; margin: 0; font-size: 18px; font-weight: 650; }
h2 .el-icon { color: var(--blue); font-size: 22px; }
p { margin: 0; }
small, .muted { font-size: 13px; color: var(--muted); font-weight: 400; }
.row { display: flex; flex-wrap: wrap; align-items: center; gap: 10px; }
.between { justify-content: space-between; }
button { padding: 8px 12px; border-radius: 7px; border: 1px solid var(--line); font: inherit; color: inherit; cursor: pointer; background: white; }
button:disabled { opacity: .55; cursor: not-allowed; }
button:enabled:hover { color: var(--blue); background: #edf5ff; border-color: var(--blue); }
button.primary { padding-inline: 20px; color: white; background: #155acc; border-color: #155acc; }
button.primary:enabled:hover { background: #114da9; color: white; }
.pane { padding: 20px 22px; }
.columns { display: grid; grid-template-columns: minmax(0, 1.6fr) minmax(235px, 1fr); gap: 22px; }
.stack { display: flex; flex-direction: column; gap: 12px; min-width: 0; }
.stack :deep(.el-checkbox) { white-space: normal; margin: 0; height: auto; }
aside { align-self: start; background: #f5f8fc; border-radius: 9px; padding: 14px; }
summary { color: var(--blue); font-size: 13px; cursor: pointer; padding: 4px 0; }
.material { white-space: pre-wrap; max-height: 300px; overflow: auto; }
.material p { margin: 6px 0; }
.note { padding: 10px 14px; background: #edf5ff; border-radius: 7px; }
.writing > .note { margin: 0 18px 14px; }
.warning { background: #fff5e4; color: #925008; }
.columns + .note { margin-top: 14px; }
progress { width: 100%; accent-color: var(--blue); height: 8px; }
footer { border-top: 1px solid var(--line); padding: 14px 22px; }
footer .row { margin-left: auto; justify-content: flex-end; }
@container (max-width:640px) {
  .columns { grid-template-columns: minmax(0,1fr); gap: 16px; }
  header, .pane, footer { padding: 14px; }
  footer .row { margin: 0; width: 100%; }
  footer button { flex: 1 0 auto; }
}
</style>
