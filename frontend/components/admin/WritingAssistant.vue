<template>
  <section v-if="authorized" ref="panel" class="writing" aria-label="AI 文案助手" tabindex="-1">
    <header class="row between">
      <h2><el-icon aria-hidden="true"><MagicStick /></el-icon> AI 文案助手</h2>
      <span class="muted">{{ category ? '项目类目' : pageType === 'news' ? '新闻' : '普通页面' }} · {{ published ? '已发布' : '草稿' }}</span>
    </header>
    <div v-if="canWrite" class="modes" role="group" aria-label="优化范围">
      <button v-for="item in modes" :key="item.key" type="button" :aria-pressed="mode === item.key"
        :disabled="saving || running" @click="switchMode(item.key)">{{ item.label }}</button>
    </div>
    <div v-else class="single-mode">仅优化 SEO</div>
    <div v-if="!attempt" class="pane">
      <div class="columns">
        <div class="stack">
          <label v-if="mode === 'create'" class="field">文章主题
            <el-input v-model="topic" maxlength="255" placeholder="例如，第一次申请时如何准备材料" aria-label="文章主题" />
          </label>
          <template v-if="mode === 'create'">
            <label class="field">
              补充要求
              <el-input v-model="brief" type="textarea" :rows="2" :maxlength="1000" aria-label="补充要求"
                :placeholder="pageType === 'news' ? '说明事件发生的日期和背景' : '例如，列出办理流程和所需材料'" />
            </label>
            <details>
              <summary>{{ canReadProjects ? '读者、参考资料和关联项目' : '读者和参考资料' }}</summary>
              <div class="stack">
                <label class="field">目标读者<el-input v-model="reader" maxlength="200" aria-label="目标读者" /></label>
                <label class="field">公开参考资料
                  <el-input v-model="references" type="textarea" :rows="4" maxlength="4000" aria-label="公开参考资料" placeholder="请填写可公开的纯文本，勿粘贴客户档案" />
                </label>
                <div v-if="canReadProjects" class="stack">
                  <strong>引用已发布项目</strong>
                  <PaginatedMultiSelect v-model="projectIds" :load-options="loadOptions" :page-size="20"
                    placeholder="搜索项目名称" aria-label="引用已发布项目">
                    <template #label="{ value, label }">{{ projectNames.get(value) || label }}</template>
                  </PaginatedMultiSelect>
                  <p class="muted">最多选 12 个，仅作写作资料，不改变页面关联。</p>
                </div>
              </div>
            </details>
          </template>
          <template v-else>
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
          </template>
        </div>
        <aside class="stack">
          <strong>{{ mode === 'seo' ? '生成搜索文案' : '自动写作与审核' }}</strong>
          <p>{{ mode === 'seo' ? '独立校验标题、描述及组合。' : '检索资料、写作和独立审校。必要时自动修订并复审一次，再生成 SEO。' }}</p>
          <p class="muted">{{ estimate }}。通过后台配置的 Sub2API 或 OpenAI 渠道发送，可能产生费用。HTTP 传输可能为明文。</p>
          <details>
            <summary>查看发送内容</summary>
            <div class="material">
              <p>主题　{{ input.subject || '未填写' }}</p>
              <p v-if="input.reader">读者　{{ input.reader }}</p>
              <p v-if="input.brief">要求　{{ input.brief }}</p>
              <p v-if="input.references">资料　{{ input.references }}</p>
              <p v-if="input.project_ids?.length">项目　{{ input.project_ids.map(id => projectNames.get(id)).join('、') }}（名称、地区、简介和适用人群）</p>
              <p>SEO 标题　{{ input.seo?.title || '未填写' }}</p>
              <p>SEO 描述　{{ input.seo?.description || '未填写' }}</p>
              <p v-if="input.seo?.body">{{ category ? '简介' : '正文' }}　{{ input.seo.body }}</p>
            </div>
            <small>仅发送脱敏文本，自动脱敏可能有遗漏。请移除个人资料和密钥。</small>
          </details>
        </aside>
      </div>
      <p v-if="blocked && (mode !== 'create' || topic || baseError || sourceMode || content)" class="note warning" role="alert">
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
      <p v-if="!applied && task?.state === 'failed' && task.body_approved && !running" class="note warning">正文已通过，SEO 生成失败。可只重试 SEO，或采用正文后自行核对原 SEO。</p>
      <p v-if="expired && (!applied || category)" class="note warning">任务已过期，请重新生成。</p>
      <p v-if="notice" role="status" class="note" :class="{ warning: stale || invalidated || manualApplied }">{{ notice }}</p>
      <template v-if="!running">
        <p v-if="!applied && pendingReview" class="note warning">请先核对下方问题和依据。原稿未变更。</p>
        <p v-if="manual && !applied">{{ manualScope }} 全文尚未通过审核，人工采用后按手工稿保存。</p>
        <div v-if="applied || manual || actions.length || wantsRetry || pendingReview" class="row">
          <button v-if="manualApplied" type="button" :disabled="saving || !editor || sourceMode" @click="focusBody">去编辑正文</button>
          <button v-if="applied && !invalidated" type="button" :disabled="saving" @click="undo">撤销采用</button>
          <button v-if="applied?.proof && !category && !invalidated" type="button" :disabled="saving" @click="abandon">放弃核验证明</button>
          <template v-if="!applied || canCompleteSeo">
            <button v-for="action in actions" :key="action.label" type="button" :class="{ primary: action.primary }"
              :disabled="saving || stale || expired || !!action.reason" @click="adopt(action.fields)">{{ action.label }}</button>
          </template>
          <button v-if="manual && !applied" type="button" class="primary" :disabled="saving || stale || expired || verifying"
            @click="adoptManual">采用候选稿</button>
          <button v-if="wantsRetry" type="button" :class="{ primary: !manual && !actions.length }" :disabled="saving || stale || expired"
            @click="resume(extraBudget)">{{ task?.stage === 'seo' ? '只重试 SEO' : '继续任务' }}</button>
        </div>
        <p v-if="wantsRetry" class="muted">{{ task ? retryHint(task) : '创建结果未知，将按原请求编号查询或继续。重试可能产生费用。' }}</p>
        <p v-if="applied?.proof && !category && !invalidated" class="muted">采用凭证最长有效 15 分钟。长时间校对后，保存时会重新核验，不调用模型。</p>
        <template v-if="!applied || canCompleteSeo">
          <p v-for="action in actions.filter(item => item.reason)" :key="action.label" class="muted">{{ action.label }}不可用，{{ action.reason }}</p>
        </template>
        <WritingPreview v-if="task && (task.blocks?.length || task.seo || task.issues?.length || task.checks?.length)"
          :task="task" :subject="attempt.subject" :seo-only="mode === 'seo'" />
      </template>
    </div>
    <p v-if="!attempt && notice" role="status" class="note" :class="{ warning: stale || invalidated }">{{ notice }}</p>
    <footer class="row between">
      <span class="muted">{{ published ? '手动保存后会更新官网。' : '采用仅填写表单，仍需手动保存。' }}</span>
      <div class="row">
        <button v-if="!attempt" type="button" class="primary" :disabled="!!blocked || saving" @click="start">{{ startLabel }}</button>
        <button v-else-if="running" type="button" @click="cancel">停止后续步骤</button>
        <button v-else type="button" :disabled="saving" @click="restart">返回输入</button>
      </div>
    </footer>
  </section>
</template>

<script setup lang="ts">
import { MagicStick } from '@element-plus/icons-vue';
import { useWritingTask, retryHint, type WritingAdoption, type WritingField, type WritingInput, type WritingTask } from '~/composables/useWritingTask';
import { useWritingMaterials, type WritingProps } from '~/composables/useWritingMaterials';
import { manualCandidate } from '~/utils/seo-writing-adoption';
import { insertWritingDocument } from '~/utils/seo-writing-document';
import type { SeoAction } from '~/utils/seo-input';
import PaginatedMultiSelect from './PaginatedMultiSelect.vue';
import WritingPreview from './WritingPreview.vue';

const props = defineProps<WritingProps & {
  /** 工作台交接后编辑器仍有未保存的修改，与助手共用一次离开确认。 */
  handoffDirty?: boolean;
}>();
const subject = defineModel<string>('subject', { required: true });
const content = defineModel<string>('content', { required: true });
const title = defineModel<string>('title', { required: true });
const description = defineModel<string>('description', { required: true });
const { authorized, canWrite, canReadProjects, editor, baseRevision, checkingBase, baseError, readBase, mode,
  topic, reader, brief, references, projectIds, projectNames, loadOptions, includeProjects, projects, loadingProjects, previewProjects,
  input, blocked } =
  useWritingMaterials(props, subject, content, title, description);
const { task, running, error, unsupported, start: generate, resume, cancel, reset, verify, checkCandidate } = useWritingTask();
const notify = useNotify();
const panel = ref<HTMLElement>();
const modes = [
  {
    key: 'create',
    label: '生成文章',
  },
  {
    key: 'seo',
    label: '仅优化 SEO',
  },
] as const;
/** 新稿和单独 SEO 任务的阶段名称。 */
const labels = {
  plan: '分析需求和检索资料',
  create: '撰写文章',
  review: '独立审校',
  revise: '修订正文',
  recheck: '复审核验',
  seo: '生成 SEO 文案',
};
/** 按当前操作明确将要生成的内容。 */
const startLabel = computed(() => mode.value === 'seo' ? '生成 SEO 文案' : '开始生成');
/** 展示任务首次执行的模型调用预算。 */
const estimate = computed(() => mode.value === 'seo' ? '调用 1 次' : '预计调用 4–6 次，最多 6 次');
const stageTitle = computed(() => {
  const state = task.value;
  if (!state) return '';
  if (manualApplied.value) return '已人工采用 · 全文待核';
  if (state.state === 'failed' && running.value && !verifying.value) return '正在继续任务';
  return ({ running: '任务执行中', ready: labels[state.stage], waiting: '等待额度',
    failed: labels[state.stage] + '未完成', needs_review: '待核稿', done: '候选稿已生成', cancelled: '已停止' })[state.state];
});
const progress = computed(() => {
  const state = task.value;
  if (verifying.value) return manual.value ? '正在核对候选稿版本和权限…' : '正在复核原稿、权限和依据…';
  if (!state) return '正在创建任务…';
  if (state.resume_at && state.state === 'waiting') return '预计 ' + new Date(state.resume_at).toLocaleTimeString() + ' 恢复。';
  return labels[state.stage] + '…';
});

const signature = () => JSON.stringify([props.pageId, props.categoryId, props.pageType, props.sourceMode,
  subject.value, content.value, title.value, description.value]);
const snapshot = () => ({
  signature: signature(),
  subject: subject.value,
  content: content.value,
  fields: {
    title: title.value,
    description: description.value,
  },
  doc: editor.value?.view.state.doc,
});
const attempt = shallowRef<ReturnType<typeof snapshot>>();
type Applied = { signature: string; undo?: () => boolean } & (
  { proof: WritingAdoption; renewAt: number } | { proof?: undefined }
);
const applied = shallowRef<Applied>();
const manualApplied = computed(() => !!applied.value && !applied.value.proof);
// 返回输入或切换模式后表单中仍保留人工稿，单独采用 SEO 也不能改变正文的审核范围。
const retained = ref<'manual' | 'abandoned'>();
const manualDraft = computed(() => manualApplied.value || retained.value === 'manual');
// 服务端从验证成功时起计 15 分钟。客户端从发起请求起算，提前 30 秒复验以留出保存时间。
const renewAfter = 15 * 60_000 - 30_000;
const invalidated = ref(false);
const stale = ref(false);
const notice = ref('');
const verifying = ref(false);
const pendingReview = computed(() => task.value?.state === 'needs_review');
/** 定位到已采用的候选正文，方便继续人工编辑。 */
function focusBody() {
  editor.value?.commands.focus();
  editor.value?.view.dom.scrollIntoView({ block: 'center' });
}
const canCompleteSeo = computed(() => mode.value === 'seo' && !invalidated.value && applied.value?.proof?.fields.length === 1);
const wantsRetry = computed(() => !applied.value && !pendingReview.value && !unsupported.value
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
    notice.value = manualApplied.value ? '已修改人工采用的内容，撤销已失效。保存时仍按手工稿处理。'
      : '已采用的内容发生变化，撤销已失效。请人工核对后按手工稿保存。';
  } else {
    stale.value = true;
    notice.value = '原稿、材料或权限已变动。为保留当前输入，请返回重新生成。';
  }
}
let writing = false;
watch(signature, invalidate);
watch([authorized, canWrite, canReadProjects], ([allowed, body, projects]) => {
  if (!allowed || (!body && mode.value !== 'seo') || (!projects && (includeProjects.value || projectIds.value.length))) invalidate();
});

function ready() {
  const item = attempt.value;
  return !!item && !props.saving && !stale.value && !invalidated.value && !expired.value && authorized.value
    && (mode.value === 'seo' || (canWrite.value && !props.sourceMode && item.doc === editor.value?.view.state.doc))
    && (applied.value?.signature ?? item.signature) === signature();
}

function bodyValid(state: WritingTask) {
  const coverage = state.coverage;
  const original = attempt.value;
  if (!state.body_approved || !original || !state.article_title?.trim() || !state.blocks?.length
    || !coverage || !['no_policy', 'supported'].includes(coverage.status) || coverage.assessed !== coverage.total) return false;
  return mode.value === 'create';
}

/** 仅允许在空白页创作时人工采用未通过审核的完整候选稿。 */
const manual = computed(() => mode.value === 'create' && canWrite.value && task.value && manualCandidate(task.value));
/** 手动采用未通过审核的新稿只会填入正文和文章标题。 */
const manualScope = '填入候选稿的文章标题和正文，保留原 SEO。';

interface Action {
  label: string;
  fields: WritingField[];
  primary: boolean;
  reason: string;
}
const actions = computed<Action[]>(() => {
  const state = task.value;
  const original = attempt.value;
  if (!state || !original || pendingReview.value || !['done', 'failed'].includes(state.state)) return [];
  const result = state.seo;
  const candidate = result?.suggestion;
  const reason = (key: SeoAction) => {
    if (key !== 'description' && original.fields.title?.includes('{site_name}') && !candidate?.title?.includes('{site_name}')) {
      return '请保留站点名称占位符。';
    }
    const rule = result?.apply?.[key];
    return rule?.allowed === true ? '' : rule?.reason || '缺少该组合的校验结果。';
  };
  if (mode.value === 'seo') {
    if (!candidate || result?.status !== 'suggested' || state.state !== 'done') return [];
    if (canCompleteSeo.value) {
      const field = applied.value!.proof!.fields[0] === 'title' ? 'description' : 'title';
      if (candidate[field] === original.fields[field]) return [];
      return [{
        fields: ['title', 'description'], label: field === 'title' ? '再采用标题' : '再采用描述',
        primary: true, reason: reason('both'),
      }];
    }
    return (['title', 'description', 'both'] as const).map(action => {
      const fields: ('title' | 'description')[] = action === 'both' ? ['title', 'description'] : [action];
      return {
        fields, label: { title: '采用标题', description: '采用描述', both: '全部采用' }[action],
        primary: action === 'both',
        reason: fields.every(key => candidate[key] === original.fields[key]) ? '与当前文案一致。' : reason(action),
      };
    });
  }
  if (!bodyValid(state)) return [];
  const both = state.state === 'done' && candidate && result?.status === 'suggested' && !reason('both');
  return both
    ? [{ fields: ['body', 'title', 'description'], label: '采用整稿', primary: true, reason: '' }]
    : [{ fields: ['body'], label: '仅采用正文', primary: true, reason: '' }];
});

function applyBody(state: WritingTask, manualFill = false) {
  if (!editor.value || !state.blocks?.length || !(manualFill ? manual.value : bodyValid(state))) return;
  return insertWritingDocument(editor.value, content.value, state.blocks);
}

const publicationHint = () => props.published ? '保存后将更新官网。' : '';
async function adoptManual() {
  const state = task.value;
  const candidate = manual.value;
  if (!state || !candidate || !ready() || applied.value || running.value || verifying.value) return;
  if (!await confirm(manualScope + '全文尚未通过审核，请人工核对。确认采用到编辑器吗？本次不会自动保存。' + publicationHint())) return;
  if (state !== task.value || !ready() || applied.value || running.value || verifying.value) return;
  verifying.value = true;
  try {
    if (!await checkCandidate() || !ready() || task.value !== state || applied.value) return;
    writing = true;
    const handle = applyBody(state, true);
    if (!handle) {
      notice.value = '正文结构、可见性或校验范围无法对应。已保留原稿。';
      return;
    }
    subject.value = state.article_title!;
    await nextTick();
    applied.value = { signature: signature(), undo: handle.undo };
    notice.value = '已采用候选稿，原 SEO 已保留。尚未保存。按手工稿保存不会记录正文审核通过。';
  } finally {
    writing = verifying.value = false;
  }
}

async function adopt(fields: WritingField[]) {
  const state = task.value;
  if (!state || !ready() || running.value || verifying.value || (applied.value && !canCompleteSeo.value)) return;
  verifying.value = true;
  try {
    const renewAt = Date.now() + renewAfter;
    // 补齐第二个 SEO 字段时，即使响应丢失，服务端也可能已替换原凭证。
    if (applied.value?.proof) applied.value.renewAt = 0;
    const revision = await verify(fields);
    if (!revision || !ready() || task.value !== state || props.saving) return;
    writing = true;
    const body = fields.includes('body');
    const handle = body ? applyBody(state) : undefined;
    if (body && !handle) {
      notice.value = '正文结构、可见性或校验范围无法对应。已保留原稿。';
      return;
    }
    if (body) subject.value = state.article_title!;
    const seo = state.seo?.suggestion;
    if (seo && fields.includes('title')) title.value = seo.title;
    if (seo && fields.includes('description')) description.value = seo.description;
    await nextTick();
    applied.value = {
      signature: signature(), undo: handle?.undo, renewAt,
      proof: { task_id: state.task_id, adoption_revision: revision, base_revision: baseRevision.value, fields },
    };
    notice.value = (body && fields.length === 1 ? '已填入文章标题和正文，请核对 SEO。' : '已填入表单。') + '尚未保存。';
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
    if (last.undo && !last.undo()) {
      invalidated.value = true;
      notice.value = '原稿已变动，无法撤销。';
      return;
    }
    if (!last.proof || last.proof.fields.includes('body')) {
      subject.value = before.subject;
      content.value = before.content;
    }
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
const pendingCandidate = computed(() => !!attempt.value && !applied.value && (!!task.value?.blocks?.length || !!task.value?.seo || running.value));
function confirmDiscardCandidate() {
  return !pendingCandidate.value || confirm('候选稿尚未采用，未提交的编辑和排版会丢失。确定离开并停止后续步骤吗？');
}
async function confirmClose() {
  if (applied.value || retained.value || props.handoffDirty) return confirm('已填入的文案尚未保存。确定离开并丢弃本次修改吗？');
  return confirmDiscardCandidate();
}
function keepManualDraft() {
  if (manualApplied.value) retained.value = 'manual';
  else retained.value ??= 'abandoned';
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
  if (manualApplied.value) {
    keepManualDraft();
    return true;
  }
  if (applied.value) return abandon();
  if (!await confirmDiscardCandidate()) return false;
  reset();
  notice.value = '';
  stale.value = invalidated.value = false;
  attempt.value = undefined;
  return true;
}
async function switchMode(next: WritingInput['mode']) {
  if (mode.value === next || !await restart()) return;
  mode.value = next;
}
async function openSeo() {
  await switchMode('seo');
  panel.value?.focus();
  panel.value?.scrollIntoView({ block: 'nearest' });
}

async function confirmSave() {
  const snapshot = signature();
  if (writing || verifying.value) return false;
  if (!applied.value && manual.value && !running.value && !stale.value && !expired.value) {
    const state = task.value;
    const hint = '候选内容尚未填入。要使用它，请点「取消」，再点「采用候选稿」。';
    const save = await confirm(hint + '确认只将当前表单按手工稿保存吗？这不会记录正文审核通过。' + publicationHint());
    return save && state === task.value && !applied.value && snapshot === signature();
  }
  if (!await confirmDiscardCandidate()) return false;
  if (running.value) cancel();
  const current = applied.value;
  if (manualDraft.value && !current?.proof?.fields.includes('body')) {
    if (!await confirm('全文尚未通过审核。确认按手工稿保存吗？这不会记录正文审核通过。' + publicationHint())) return false;
    if (snapshot !== signature() || current !== applied.value) return false;
    if (!current?.proof) return true;
  }
  if (!current) {
    if (attempt.value && mode.value === 'create' &&
      !await confirm('尚未采用生成结果。请核对标题、正文、SEO 和事实依据。确认按手工稿保存吗？这不会记录正文审核通过。' + publicationHint())) return false;
    return snapshot === signature();
  }
  if (!current.proof || invalidated.value || !authorized.value || !task.value || snapshot !== current.signature || (props.category && expired.value)) {
    if (!await confirm('稿件已修改或核验已失效。确认已人工复核，放弃 AI 证明并按手工稿保存吗？本次不记录审核通过。' + publicationHint())) return false;
    if (snapshot !== signature()) return false;
    keepManualDraft();
  } else if (!props.category && (expired.value || Date.now() >= current.renewAt)) {
    // 采用时服务端可能已延长任务有效期。沿用原任务和字段，仅更新凭证，不重新填入正文。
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
  // 政策纠错与写作独立。正在生成时禁止改稿，有候选时由编辑器提示再清空。
  writingBusy: computed(() => running.value || verifying.value),
  hasSession: computed(() => !!(attempt.value || applied.value || retained.value || brief.value || reader.value || references.value || projectIds.value.length)),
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
.row, .modes { display: flex; flex-wrap: wrap; align-items: center; gap: 10px; }
.between { justify-content: space-between; }
.modes, .single-mode { padding: 0 22px; gap: 25px; border-bottom: 1px solid var(--line); }
.single-mode { padding-bottom: 12px; color: var(--blue); }
button { padding: 8px 12px; border-radius: 7px; border: 1px solid var(--line); font: inherit; color: inherit; cursor: pointer; background: white; }
button:disabled { opacity: .55; cursor: not-allowed; }
button:enabled:hover { color: var(--blue); background: #edf5ff; border-color: var(--blue); }
button.primary { padding-inline: 20px; color: white; background: #155acc; border-color: #155acc; }
button.primary:enabled:hover { background: #114da9; color: white; }
.modes button { background: none; border: none; border-radius: 0; color: var(--muted); padding: 8px 1px 10px; border-bottom: 3px solid transparent; }
.modes [aria-pressed=true] { color: var(--blue); border-color: var(--blue); font-weight: 650; }
.pane { padding: 20px 22px; }
.columns { display: grid; grid-template-columns: minmax(0, 1.6fr) minmax(235px, 1fr); gap: 22px; }
.stack { display: flex; flex-direction: column; gap: 12px; min-width: 0; }
.field { font-weight: 600; }
.field :deep(.el-input), .field :deep(.el-textarea) { display: flex; margin-top: 6px; font-weight: 400; }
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
  .modes { padding: 0 12px; gap: 0; justify-content: space-between; }
  .modes button { font-size: 13px; }
  footer .row { margin: 0; width: 100%; }
  footer button { flex: 1 0 auto; }
}
</style>
