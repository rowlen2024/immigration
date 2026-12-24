<template>
  <section v-if="authorized" ref="panel" class="writing" aria-label="AI 文案助手" tabindex="-1">
    <header class="row between">
      <h2><el-icon aria-hidden="true"><MagicStick /></el-icon> AI 文案助手</h2>
      <span class="muted">{{ category ? '项目类目' : pageType === 'news' ? '新闻' : '普通页面' }} · {{ published ? '已发布' : '草稿' }}</span>
    </header>
    <div v-if="canWrite" class="modes" role="group" aria-label="优化范围">
      <button v-for="item in modes" :key="item.key" type="button" :aria-pressed="mode === item.key"
        :disabled="saving || running" @click="switchMode(item.key)">{{ item.label }}</button>
      <button v-if="pageId" type="button" :aria-pressed="mode === 'review'" :disabled="saving || running" @click="switchMode('review')">{{ auditing ? '审核原文' : '手动修订与复审' }}</button>
    </div>
    <div v-else class="single-mode">仅优化 SEO</div>
    <div v-if="!attempt" class="pane">
      <div class="columns">
        <div class="stack">
          <label v-if="mode === 'create'" class="field">文章主题
            <el-input v-model="topic" maxlength="255" placeholder="例如，第一次申请时如何准备材料" aria-label="文章主题" />
          </label>
          <div v-else-if="mode !== 'seo'" class="stack">
            <strong>{{ subject || '请填写下方页面标题' }}</strong>
            <p v-if="source">已读取 {{ source.coverage.included }} / {{ source.coverage.total }} 个文本块，含 {{ source.coverage.readOnly }} 个只读块。保留 {{ source.coverage.preservedMedia }} 个图片或嵌入节点。</p>
            <details v-if="source?.coverage.omitted.length">
              <summary>未覆盖位置</summary>
              <p v-for="item in source.coverage.omitted" :key="item.id">{{ item.id }} · {{ item.reason }}</p>
            </details>
          </div>
          <template v-if="mode !== 'seo'">
            <p v-if="auditing" class="note">直接审核当前标题和正文，无需填写修订意见。AI 会核对政策依据，不改写文章。发现问题后，你可以按核验明细修订。</p>
            <div v-else-if="mode === 'review'" class="note stack">
              <p>在下方表单修改文章标题和正文，然后回到这里提交复审。复审保留你的原文。</p>
              <button type="button" :disabled="!editor || sourceMode" @click="focusBody">去编辑正文</button>
            </div>
            <label v-if="revising && !auditing" class="field">审核问题
              <el-input v-model="issues" type="textarea" :rows="2" aria-label="审核问题" />
            </label>
            <label v-if="!auditing" class="field">{{ revising ? '修订意见（选填）' : mode === 'create' ? '补充要求' : '优化要求' }}
              <el-input v-model="brief" type="textarea" :rows="2" :maxlength="revising ? 2000 : 1000" :aria-label="revising ? '修订意见' : '补充要求'"
                :placeholder="revising && issues ? '已带入审核问题，可在这里补充具体要求' : pageType === 'news' ? '说明事件发生的日期和背景' : '例如，保留办理流程，精简重复的说明'" />
            </label>
            <details :open="revising && !!references">
              <summary>{{ canReadProjects ? '读者、参考资料和关联项目' : '读者和参考资料' }}</summary>
              <div class="stack">
                <label class="field">目标读者<el-input v-model="reader" maxlength="200" aria-label="目标读者" /></label>
                <label class="field">{{ revising ? '政策依据与公开参考资料' : '公开参考资料' }}
                  <el-input v-model="references" type="textarea" :rows="4" maxlength="4000" aria-label="公开参考资料" placeholder="请填写可公开的纯文本，勿粘贴客户档案" />
                </label>
                <div v-if="canReadProjects" class="stack">
                  <strong>引用已发布项目</strong>
                  <PaginatedMultiSelect v-model="projectIds" :load-options="loadOptions" :page-size="20"
                    placeholder="搜索项目名称" aria-label="引用已发布项目" />
                  <p class="muted">最多选 12 个，仅作写作资料，不改变页面关联。</p>
                </div>
              </div>
            </details>
          </template>
          <template v-else>
            <strong>根据当前标题、描述和可选摘录优化搜索文案</strong>
            <p class="muted">不会改动正文，也不会核验整篇文章。</p>
            <el-checkbox v-model="includeExcerpt" :disabled="sourceMode">{{ category ? '附带类目简介摘录' : '附带正文摘录' }}</el-checkbox>
            <el-checkbox v-if="!category" v-model="enhanced" :disabled="!sendingExcerpt">增强摘录（最多 4000 字）</el-checkbox>
            <p v-if="sourceMode" class="note warning">源码尚未应用，已暂停附带正文。</p>
            <p v-if="prepared.partial && sendingExcerpt" class="note warning">仅参考部分{{ category ? '简介' : '正文' }}。未完整覆盖的章节包括{{ prepared.coverage.omitted.join('、') }}。</p>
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
          <strong v-if="auditing">全文与政策依据</strong>
          <strong v-else>{{ mode === 'review' ? '复审手动修订稿' : mode === 'seo' ? '生成搜索文案' : revising ? '按意见修订并审核' : '自动写作与审核' }}</strong>
          <p v-if="auditing">通过后生成 SEO 建议。可保留现有 SEO，采用并保存后才会记录审核结果。</p>
          <p v-else-if="mode === 'review'">重新检索政策依据并逐批审核。问题未解决会退回修订，通过后再生成 SEO 建议。</p>
          <p v-else>{{ mode === 'seo' ? '独立校验标题、描述及组合。' : '检索资料、写作和独立审校。必要时自动修订并复审一次，再生成 SEO。' }}</p>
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
              <p v-if="input.seo?.excerpt">摘录　{{ input.seo.excerpt }}</p>
              <template v-for="(part, index) in source?.batches" :key="index">
                <strong>第 {{ index + 1 }} 批</strong>
                <p v-if="part.context.length" class="muted">承接{{ part.context.map(b => b.text).join(' › ') }}</p>
                <p v-for="row in part.blocks" :key="row.id">{{ row.readOnly ? '只读 · ' : '' }}{{ row.text }}</p>
              </template>
            </div>
            <small>仅发送脱敏文本，自动脱敏可能有遗漏。请移除个人资料和密钥。</small>
          </details>
          <button v-if="revising" ref="reviewButton" type="button" class="primary" :disabled="!!blocked || saving" @click="start">{{ startLabel }}</button>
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
        <p>{{ verifying ? '正在复核原稿、权限和依据…' : progress }}</p>
        <progress v-if="task" :max="task.budget" :value="task.calls" aria-label="已用调用次数" />
      </div>
      <p v-if="task?.reason" class="note warning">{{ task.reason }}</p>
      <p v-if="pendingReview && auditing" class="note warning">原文未改动。下方「核验明细」列出了需要核对的内容。选择 AI 修订会自动带入问题，也可手动修订后再复审。</p>
      <p v-else-if="pendingReview" class="note warning">待核稿仅在本次编辑中保留。请根据核验明细补齐依据后重新生成。原稿未变更。</p>
      <div v-if="pendingReview && pageId && canWrite && !running" class="row">
        <button type="button" :disabled="saving" @click="reviseAgain('ai')">让 AI 按意见修订</button>
        <button type="button" :disabled="saving" @click="reviseAgain('manual')">手动修订</button>
      </div>
      <WritingPreview v-if="!running && task && (task.blocks?.length || task.seo || task.issues?.length || task.checks?.length)"
        :task="task" :blocks="baseline?.blocks ?? attempt.blocks" :subject="baseline?.subject ?? attempt.subject" :content="baseline?.content ?? attempt.content"
        :fields="attempt.fields" :seo-only="mode === 'seo'" />
      <p v-if="task?.state === 'failed' && task.body_approved" class="note warning">正文已通过，SEO 生成失败。可只重试 SEO，或采用正文后自行核对原 SEO。</p>
      <p v-if="auditing && !applied && actions.length && !running && !stale && !expired" class="note">
        选择「仅采用正文」保留当前 SEO。<template v-if="actions.length > 1">如需同时更新 SEO，请核对建议后选择「采用整稿」。</template>再点「保存」记录本次审核。
      </p>
      <p v-if="expired && (!applied || category)" class="note warning">任务已过期，请重新生成。</p>
      <p v-if="applied && !category && !invalidated" class="muted">采用凭证最长有效 15 分钟。长时间校对后，保存时会重新核验，不调用模型。</p>
      <p v-if="error" role="alert" class="note warning">{{ error }}</p>
      <p v-if="wantsRetry && !running" class="muted">已完成步骤会保留。重试可能产生费用{{ extraBudget ? '，本次追加 1 次调用额度' : '' }}。</p>
      <template v-if="!running && (!applied || canCompleteSeo)">
        <p v-for="action in actions.filter(item => item.reason)" :key="action.label" class="muted">{{ action.label }}不可用，{{ action.reason }}</p>
      </template>
    </div>
    <p v-if="notice" role="status" class="note" :class="{ warning: stale || invalidated }">{{ notice }}</p>
    <footer class="row between">
      <span class="muted">{{ published ? '手动保存后会更新官网。' : '采用仅填写表单，仍需手动保存。' }}</span>
      <div v-if="attempt || !revising" class="row">
        <button v-if="!attempt" type="button" class="primary" :disabled="!!blocked || saving" @click="start">{{ startLabel }}</button>
        <button v-else-if="running" type="button" @click="cancel">停止后续步骤</button>
        <template v-else>
          <button type="button" :disabled="saving" @click="restart">返回输入</button>
          <button v-if="wantsRetry" type="button" :disabled="saving || stale || expired" @click="resume(extraBudget)">{{ task?.stage === 'seo' ? '只重试 SEO' : '继续任务' }}</button>
          <button v-if="applied && !invalidated" type="button" :disabled="saving" @click="undo">撤销采用</button>
          <template v-if="!applied || canCompleteSeo">
            <button v-for="action in actions" :key="action.label" type="button" :class="{ primary: action.primary }"
              :disabled="saving || stale || expired || !!action.reason" @click="adopt(action.fields)">{{ action.label }}</button>
          </template>
        </template>
        <button v-if="applied && !category && !invalidated" type="button" :disabled="saving" @click="abandon">放弃核验证明</button>
      </div>
    </footer>
  </section>
</template>

<script setup lang="ts">
import { MagicStick } from '@element-plus/icons-vue';
import { useWritingTask, type WritingAdoption, type WritingField, type WritingInput, type WritingTask } from '~/composables/useWritingTask';
import { useWritingMaterials, type WritingProps } from '~/composables/useWritingMaterials';
import { insertWritingDocument } from '~/utils/seo-writing-document';
import { reviewProblems, reviewReferences, type RevisionRequest, type takeWritingHandoff } from '~/utils/seo-writing-handoff';
import type { SeoAction } from '~/utils/seo-input';
import PaginatedMultiSelect from './PaginatedMultiSelect.vue';
import WritingPreview from './WritingPreview.vue';

const props = defineProps<WritingProps & {
  offer?: ReturnType<typeof takeWritingHandoff>;
  /** 工作台交接后编辑器仍有未保存的修改，与助手共用一次离开确认。 */
  handoffDirty?: boolean;
}>();
const subject = defineModel<string>('subject', { required: true });
const content = defineModel<string>('content', { required: true });
const title = defineModel<string>('title', { required: true });
const description = defineModel<string>('description', { required: true });
const { authorized, canWrite, canReadProjects, editor, baseRevision, checkingBase, baseError, readBase, mode,
  topic, reader, brief, issues, references, projectIds, projectNames, loadOptions, includeProjects, projects, loadingProjects, previewProjects,
  includeExcerpt, enhanced, sendingExcerpt, source, parts, prepared, input, blocked } =
  useWritingMaterials(props, subject, content, title, description);
const { task, running, error, unsupported, start: generate, resume, cancel, reset, verify } = useWritingTask();
const notify = useNotify();
const panel = ref<HTMLElement>();
const modes = [
  { key: 'create', label: '生成文章' }, { key: 'optimize', label: '优化全文' }, { key: 'seo', label: '仅优化 SEO' },
] as const;
const labels = { plan: '分析需求和检索资料', create: '撰写文章', optimize: '优化正文', review: '独立审校',
  revise: '修订正文', recheck: '复审核验', seo: '生成 SEO 文案' };
/** 进入修订时保留首次原稿，仅用于展示差异，采用校验始终对照实际送审稿。 */
const baseline = shallowRef<ReturnType<typeof snapshot>>();
/** 工作台发起的原文审核与手动复审共用只读审校流程，首次送审无需提供问题或意见。 */
const auditing = ref(false);
/** 标识通过工作台或复审入口准备的送审稿。 */
const revising = computed(() => !!baseline.value || mode.value === 'review');
const startLabel = computed(() => ({
  create: '开始生成',
  optimize: revising.value ? '确认让 AI 修订' : '开始优化',
  review: auditing.value ? '开始全文审核' : '提交复审',
  seo: '生成 SEO 文案',
})[mode.value]);
const estimate = computed(() => mode.value === 'seo' ? '调用 1 次' : mode.value === 'review' || parts.value.length > 1
  ? '共 ' + parts.value.length + ' 批，最多调用 ' + input.value.budget + ' 次' : '预计调用 4–6 次，最多 6 次');
const stageTitle = computed(() => {
  const state = task.value;
  if (!state) return '';
  if (auditing.value && state.state === 'needs_review') return '全文审核未通过';
  if (auditing.value && state.state === 'done' && state.body_approved) return '全文审核通过';
  return ({ uploading: '接收长文', running: '任务执行中', ready: labels[state.stage], waiting: '等待额度',
    failed: '当前步骤未完成', needs_review: '待核稿', done: '候选稿已生成', cancelled: '已停止' })[state.state];
});
const progress = computed(() => {
  const state = task.value;
  if (!state) return '正在创建任务…';
  if (state.resume_at && state.state === 'waiting') return '预计 ' + new Date(state.resume_at).toLocaleTimeString() + ' 恢复。';
  const range = parts.value.length > 1 ? ' · 第 ' + state.part + ' / ' + parts.value.length + ' 批' : '';
  return (labels[state.stage] || stageTitle.value) + range + '…';
});

const signature = () => JSON.stringify([props.pageId, props.categoryId, props.pageType, props.sourceMode,
  subject.value, content.value, title.value, description.value]);
const snapshot = () => ({
  signature: signature(), subject: subject.value, content: content.value,
  fields: { title: title.value, description: description.value }, blocks: parts.value.flat(),
  source: source.value, doc: editor.value?.view.state.doc,
});
const attempt = shallowRef<ReturnType<typeof snapshot>>();
const applied = shallowRef<{ signature: string; undo?: () => boolean; proof: WritingAdoption; renewAt: number }>();
// 服务端从验证成功时起计 15 分钟。客户端从发起请求起算，提前 30 秒复验以留出保存时间。
const renewAfter = 15 * 60_000 - 30_000;
const invalidated = ref(false);
const stale = ref(false);
const notice = ref('');
const verifying = ref(false);
const pendingReview = computed(() => task.value?.state === 'needs_review');
/** 正文下方的返回入口只在手动修订尚未提交时展示。 */
const editingRevision = computed(() => canWrite.value && mode.value === 'review' && !auditing.value && !attempt.value);
/** 复审按钮与费用预览相邻，编辑正文后可直接返回核对。 */
const reviewButton = ref<HTMLButtonElement>();
/** 将编辑光标送到文章正文，保持现有选区。 */
function focusBody() {
  editor.value?.commands.focus();
  editor.value?.view.dom.scrollIntoView({ block: 'center' });
}
/** 返回本次送审的材料预览，不自动启动审核。 */
function focusReview() {
  reviewButton.value?.scrollIntoView({ block: 'center' });
  if (reviewButton.value?.disabled) panel.value?.focus();
  else reviewButton.value?.focus();
}
const canCompleteSeo = computed(() => mode.value === 'seo' && !invalidated.value && applied.value?.proof.fields.length === 1);
const wantsRetry = computed(() => !applied.value && !pendingReview.value && !unsupported.value
  && (task.value ? ['failed', 'waiting', 'running', 'uploading', 'ready'].includes(task.value.state) : !!error.value));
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
  await generate(input.value, parts.value.slice(1));
}

let handedOff = false;
/** 切回可编辑的原稿，未通过的候选内容不会被填入表单。 */
function revise(request: RevisionRequest) {
  baseline.value ??= snapshot();
  reset();
  attempt.value = undefined;
  stale.value = invalidated.value = false;
  notice.value = '';
  auditing.value = request.action === 'audit';
  mode.value = request.action === 'ai' ? 'optimize' : 'review';
  issues.value = request.issues;
  brief.value = request.opinion;
  references.value = request.references;
  nextTick(() => panel.value?.focus());
}

/** 继续处理本轮核验问题，并保留编辑已经补充的资料。 */
function reviseAgain(action: RevisionRequest['action']) {
  revise({
    action,
    issues: reviewProblems(task.value!),
    opinion: brief.value,
    references: references.value || reviewReferences(task.value!),
  });
}

watch([baseRevision, editor], () => {
  const offer = props.offer;
  if (handedOff || !offer || !baseRevision.value || !editor.value || attempt.value) return;
  handedOff = true;
  if (!offer.valid() || !canWrite.value || Date.now() >= offer.expires || props.pageId !== offer.pageId
    || content.value !== offer.originalHTML || baseRevision.value !== offer.baseRevision) {
    notice.value = '工作台原稿、版本或权限已变化，请重新检查。';
    return;
  }
  if ('request' in offer) {
    revise(offer.request);
    return;
  }
  // 工作台和编辑器的节点身份不同。只接受同文、同版本和同序完整编号的一次性交接。
  const blocks = parts.value.flat();
  const incoming = offer.task.blocks ?? [];
  const prefix = incoming[0]?.id.match(/^W\d+\./)?.[0];
  if (!source.value?.coverage.complete || !prefix || incoming.length !== blocks.length || incoming.some((item, index) =>
    item.id !== prefix + (index + 1) || item.kind !== blocks[index].kind || (blocks[index].read_only && item.text !== blocks[index].text))) {
    notice.value = '无法对应工作台原稿结构，已保留当前正文。';
    return;
  }
  // 服务端的核验位置、重试与凭证沿用工作台 ID，编辑器位置只供本地落笔。
  attempt.value = { ...snapshot(), blocks: blocks.map((block, i) => ({ ...block, id: incoming[i].id })) };
  task.value = offer.task;
});

function invalidate() {
  if (!attempt.value || writing) return;
  if (running.value) cancel();
  if (applied.value) {
    invalidated.value = true;
    notice.value = '已采用的内容发生变化，旧撤销已失效。保存前需重新审核或选择按手工稿保存。';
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
  if (mode.value === 'create') return true;
  if (!original.source?.coverage.complete || original.blocks.length !== state.blocks.length) return false;
  if (mode.value === 'review' && state.article_title !== original.subject) return false;
  return state.blocks.every((block, i) => {
    const row = original.blocks[i];
    return block.id === row.id && block.kind === row.kind && (mode.value !== 'review' && !row.read_only || block.text === row.text);
  });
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
      const field = applied.value!.proof.fields[0] === 'title' ? 'description' : 'title';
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
  // 原文审核允许只记录已通过的正文，更新搜索标题和描述需另行选择。
  const choices: Action[] = [];
  if (!both || auditing.value) choices.push({
    fields: ['body'],
    label: '仅采用正文',
    primary: true,
    reason: '',
  });
  if (both) choices.push({
    fields: ['body', 'title', 'description'],
    label: '采用整稿',
    primary: !auditing.value,
    reason: '',
  });
  return choices;
});

function applyBody(state: WritingTask) {
  const original = attempt.value!;
  if (!editor.value || !state.blocks?.length || !bodyValid(state)) return;
  if (mode.value === 'create') return insertWritingDocument(editor.value, content.value, state.blocks);
  const source = original.source;
  if (!source?.current()) return;
  const local = source.batches.flatMap(batch => batch.blocks);
  const replacements = new Map(state.blocks.map((item, i) => [local[i].id, item.text]));
  const reviews = source.batches.map(batch => ({
    covered: batch.blocks.map(item => item.id),
    edits: batch.blocks.flatMap(item => item.text === replacements.get(item.id)
      ? [] : [{ ids: [item.id], after: [replacements.get(item.id)!] }]),
  }));
  return reviews.some(item => item.edits.length) ? source.apply(reviews) : { undo: source.current };
}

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
    notice.value = auditing.value
      ? (fields.length === 1 ? '已保留当前 SEO。' : '已填入 SEO 建议。') + '请点「保存」记录本次审核。'
      : (body && fields.length === 1 ? '已填入文章标题和正文，请核对原 SEO。' : '已填入表单。') + '尚未保存。';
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
    if (last.proof.fields.includes('body')) {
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
/** 在提交复审前关闭编辑器也需保护手改的正文。 */
const revisedDraft = computed(() => !!baseline.value && baseline.value.signature !== signature());
let retained = false;
function confirmDiscardCandidate() {
  return !pendingCandidate.value || confirm('未采用的候选稿只在本次编辑中保留。确定离开并停止后续步骤吗？');
}
async function confirmClose() {
  if (applied.value || retained || props.handoffDirty || revisedDraft.value) return confirm('已填入的文案尚未保存。确定离开并丢弃本次修改吗？');
  return confirmDiscardCandidate();
}
function keepManualDraft() {
  retained = true;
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
async function switchMode(next: WritingInput['mode']) {
  if (mode.value === next || !await restart()) return;
  if (auditing.value) {
    auditing.value = false;
    baseline.value = undefined;
  }
  mode.value = next;
  if (next === 'review') baseline.value ??= snapshot();
  if (next === 'create' || next === 'seo') {
    baseline.value = undefined;
    issues.value = '';
  }
}
async function openSeo() {
  await switchMode('seo');
  panel.value?.focus();
  panel.value?.scrollIntoView({ block: 'nearest' });
}

async function confirmSave() {
  const snapshot = signature();
  if (writing || verifying.value) return false;
  // 首审通过但还未采用时，普通保存不会携带正文核验凭证。
  if (auditing.value && !applied.value && task.value?.body_approved) {
    if (!await confirm('尚未采用审核结果。要记录本次审核，请点「取消」，先选「仅采用正文」或「采用整稿」，再保存。确定只保存手工稿吗？')) return false;
    return snapshot === signature();
  }
  if (!await confirmDiscardCandidate()) return false;
  if (running.value) cancel();
  const current = applied.value;
  if (!current) {
    if (revisedDraft.value && !await confirm('尚未采用复审结果。确认按手工稿保存吗？这不会记录正文审核通过。')) return false;
    return snapshot === signature();
  }
  if (invalidated.value || !authorized.value || !task.value || snapshot !== current.signature || (props.category && expired.value)) {
    if (!await confirm('稿件已修改或核验已失效。确认已人工复核，放弃 AI 证明并按手工稿保存吗？')) return false;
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
  if (!applied.value && !retained && !pendingCandidate.value && !props.handoffDirty && !revisedDraft.value) return;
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
  editingRevision,
  focusReview,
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
