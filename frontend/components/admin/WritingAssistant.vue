<template>
  <section v-if="authorized" ref="panel" class="writing" aria-label="AI 文案助手" tabindex="-1">
    <header class="row between">
      <h2><el-icon aria-hidden="true"><MagicStick /></el-icon> AI 文案助手</h2>
      <span class="muted">{{ category ? '项目类目' : pageType === 'news' ? '新闻' : '普通页面' }} · {{ published ? '已发布' : '草稿' }}</span>
    </header>
    <div v-if="canWrite" class="modes" role="group" aria-label="优化范围">
      <button v-for="item in modes" :key="item.key" type="button" :aria-pressed="mode === item.key"
        :disabled="saving || running" @click="switchMode(item.key)">{{ item.label }}</button>
      <button v-if="pageId || manualDraft" type="button" :aria-pressed="mode === 'review'" :disabled="saving || running" @click="switchMode('review')">手动修订与复审</button>
    </div>
    <div v-else class="single-mode">仅优化 SEO</div>
    <details v-if="unmapped" class="pane">
      <summary>查看并复制上次工作稿文字（不自动填入）</summary>
      <h3>{{ unmapped.article_title }}</h3>
      <p v-for="block in unmapped.blocks" :key="block.id">{{ block.text }}</p>
    </details>
    <div v-if="!attempt" class="pane">
      <div class="columns">
        <div class="stack">
          <label v-if="mode === 'create'" class="field">文章主题
            <el-input v-model="topic" maxlength="255" placeholder="例如，第一次申请时如何准备材料" aria-label="文章主题" />
          </label>
          <div v-else-if="mode !== 'seo'" class="stack">
            <strong>{{ subject || '请填写下方页面标题' }}</strong>
            <p v-if="source">
              已识别 {{ source.coverage.total }} 个文本块和 {{ source.coverage.preservedMedia }} 个图片或嵌入节点。
              <template v-if="source.coverage.complete">已编入 {{ source.batches.length }} 批，含 {{ source.coverage.readOnly }} 个只读块。</template>
              <template v-else>预检未通过，暂未送审。</template>
            </p>
            <p v-for="note in source?.coverage.layoutNotes" :key="note" class="note warning">{{ note }}</p>
            <details v-for="fix in source?.headerFixes" :key="fix.number">
              <summary>第 {{ fix.number }} 张表缺少表头，预览首行</summary>
              <p>{{ fix.preview }}</p>
              <p>请确认首行是列名。仅将这一行设为表头，不会自动保存或送审。</p>
              <button type="button" :disabled="saving || running || sourceMode"
                @click="fix.apply() ? notify.success('已设为表头，尚未保存。可在编辑器中撤销。') : notify.error(null, '编辑稿已变动，请重新核对首行。')">
                确认将首行设为表头
              </button>
            </details>
            <details v-if="source?.coverage.omitted.length">
              <summary>未覆盖位置</summary>
              <p v-for="item in source.coverage.omitted" :key="item.id">{{ item.id }} · {{ item.reason }}</p>
            </details>
          </div>
          <template v-if="mode !== 'seo'">
            <div v-if="mode === 'review'" class="note stack">
              <p>在下方表单修改文章标题和正文，然后回到这里提交复审。复审保留你的原文。</p>
              <button type="button" :disabled="!editor || sourceMode" @click="focusBody">去编辑正文</button>
            </div>
            <WritingReviewIssues v-if="sourceReview" :review="sourceReview" :batches="parts.length"
              :has-read-only="!!source?.coverage.readOnly" />
            <label v-else-if="revising" class="field">审核问题
              <el-input v-model="issues" type="textarea" :rows="2" aria-label="审核问题" />
            </label>
            <label class="field">
              <span class="row between">{{ revising ? '修订意见（选填）' : mode === 'create' ? '补充要求' : '优化要求' }}
                <small v-if="revising">{{ [...brief].length }}/2000</small>
              </span>
              <el-input v-model="brief" type="textarea" :rows="2" :maxlength="revising ? undefined : 1000" :aria-label="revising ? '修订意见' : '补充要求'"
                :placeholder="revising && (issues || sourceReview) ? '已带入审核问题，可在这里补充具体要求' : pageType === 'news' ? '说明事件发生的日期和背景' : '例如，保留办理流程，精简重复的说明'" />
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
                    placeholder="搜索项目名称" aria-label="引用已发布项目">
                    <template #label="{ value, label }">{{ projectNames.get(value) || label }}</template>
                  </PaginatedMultiSelect>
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
          <strong>{{ mode === 'review' ? '复审手动修订稿' : mode === 'seo' ? '生成搜索文案' : revising ? '按意见修订并审核' : '自动写作与审核' }}</strong>
          <p v-if="mode === 'review'">重新检索政策依据并逐批审核。问题未解决会退回修订，通过后再生成 SEO 建议。</p>
          <p v-else>{{ mode === 'seo' ? '独立校验标题、描述及组合。' : '检索资料、写作和独立审校。必要时自动修订并复审一次，再生成 SEO。' }}</p>
          <p class="muted">{{ estimate }}。通过后台配置的 Sub2API 或 OpenAI 渠道发送，可能产生费用。HTTP 传输可能为明文。</p>
          <details>
            <summary>查看发送内容</summary>
            <div class="material">
              <p>主题　{{ input.subject || '未填写' }}</p>
              <p v-if="input.reader">读者　{{ input.reader }}</p>
              <p v-if="sourceReview">上轮审核问题　共 {{ sourceReview.count }} 项，按任务编号和版本引用，具体内容见审核问题清单。</p>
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
        <button v-else-if="sourceProblem" type="button" :disabled="saving" @click="reviewCurrent">重新审核当前稿</button>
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
        <p v-if="!applied && task && published && pageId && ['review','optimize'].includes(mode) && ['needs_review','failed','done'].includes(task.state)" class="muted">
          送审文字和进度暂存至 {{ reviewTime.format(new Date(task.expires_at)) }}，可在工作台「页面与新闻」重开。服务重启后失效，未提交的编辑和排版不随任务保存。
        </p>
        <p v-if="manual && !applied">{{ manualScope }} 全文尚未通过审核，人工采用后按手工稿保存。</p>
        <p v-else-if="unmatched" class="note warning">候选稿与原稿结构无法完整对应，暂不能采用。原稿已保留。</p>
        <div v-if="applied || manual || actions.length || wantsRetry || pendingReview" class="row">
          <button v-if="manualApplied" type="button" :disabled="saving || !editor || sourceMode" @click="focusBody">去编辑正文</button>
          <button v-if="applied && !invalidated" type="button" :disabled="saving" @click="undo">撤销采用</button>
          <button v-if="applied?.proof && !category && !invalidated" type="button" :disabled="saving" @click="abandon">放弃核验证明</button>
          <template v-if="!applied || canCompleteSeo">
            <button v-for="action in actions" :key="action.label" type="button" :class="{ primary: action.primary }"
              :disabled="saving || stale || expired || !!action.reason" @click="adopt(action.fields)">{{ action.label }}</button>
          </template>
          <button v-if="manual && !applied" type="button" class="primary" :disabled="saving || stale || expired || verifying"
            @click="adoptManual">{{ manualLabel }}</button>
          <button v-if="wantsRetry" type="button" :class="{ primary: !manual && !actions.length }" :disabled="saving || stale || expired"
            @click="resume(extraBudget)">{{ task?.stage === 'seo' ? '只重试 SEO' : '继续任务' }}</button>
          <template v-if="!applied && pendingReview && pageId && canWrite && !recovered">
            <button type="button" :disabled="saving" @click="reviseAgain('ai')">让 AI 按意见修订</button>
            <button type="button" :disabled="saving" @click="reviseAgain('manual')">手动修订</button>
          </template>
        </div>
        <p v-if="wantsRetry" class="muted">{{ task ? retryHint(task, attempt.parts.length) : '创建结果未知，将按原请求编号查询或继续。重试可能产生费用。' }}</p>
        <p v-if="recovered && !applied" class="note">已恢复送审任务。对照基准为当前保存稿。请先核对修改，采用后可继续编辑。待核稿按手工稿处理。</p>
        <p v-if="applied?.proof && !category && !invalidated" class="muted">采用凭证最长有效 15 分钟。长时间校对后，保存时会重新核验，不调用模型。</p>
        <template v-if="!applied || canCompleteSeo">
          <p v-for="action in actions.filter(item => item.reason)" :key="action.label" class="muted">{{ action.label }}不可用，{{ action.reason }}</p>
        </template>
        <WritingPreview v-if="task && (task.blocks?.length || task.seo || task.issues?.length || task.checks?.length)"
          :task="task" :blocks="previewOrigin.blocks" :subject="previewOrigin.subject" :content="previewOrigin.content"
          :fields="attempt.fields" :seo-only="mode === 'seo'" />
      </template>
    </div>
    <p v-if="!attempt && notice" role="status" class="note" :class="{ warning: stale || invalidated }">{{ notice }}</p>
    <footer class="row between">
      <span class="muted">{{ published ? '手动保存后会更新官网。' : '采用仅填写表单，仍需手动保存。' }}</span>
      <div v-if="attempt || !revising" class="row">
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
import { reviewTime } from '~/utils/seo-review';
import { useWritingMaterials, type WritingProps } from '~/composables/useWritingMaterials';
import { manualCandidate, matchesWritingBlocks } from '~/utils/seo-writing-adoption';
import { insertWritingDocument } from '~/utils/seo-writing-document';
import { revisionSource, type RevisionRequest, type takeWritingHandoff } from '~/utils/seo-writing-handoff';
import { redact, type SeoAction } from '~/utils/seo-input';
import PaginatedMultiSelect from './PaginatedMultiSelect.vue';
import WritingPreview from './WritingPreview.vue';
import WritingReviewIssues from './WritingReviewIssues.vue';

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
  topic, reader, brief, issues, sourceReview, sourceProblem, references, projectIds, projectNames, loadOptions, includeProjects, projects, loadingProjects, previewProjects,
  includeExcerpt, enhanced, sendingExcerpt, source, parts, prepared, input, blocked } =
  useWritingMaterials(props, subject, content, title, description);
const { task, running, error, unsupported, sourceRejected, start: generate, resume, cancel, reset, verify, checkCandidate } = useWritingTask();
const notify = useNotify();
const panel = ref<HTMLElement>();
const modes = [
  { key: 'create', label: '生成文章' }, { key: 'optimize', label: '优化全文' }, { key: 'seo', label: '仅优化 SEO' },
] as const;
const labels = { plan: '分析需求和检索资料', create: '撰写文章', optimize: '优化正文', review: '独立审校',
  revise: '修订正文', recheck: '复审核验', seo: '生成 SEO 文案' };
/** 进入修订时保留首次原稿，仅用于展示差异，采用校验始终对照实际送审稿。 */
const baseline = shallowRef<ReturnType<typeof snapshot>>();
/** 标识通过工作台或复审入口准备的送审稿。 */
const revising = computed(() => !!baseline.value || mode.value === 'review');
const startLabel = computed(() => ({
  create: '开始生成',
  optimize: revising.value ? '确认让 AI 修订' : '开始优化',
  review: '提交复审',
  seo: '生成 SEO 文案',
})[mode.value]);
const estimate = computed(() => source.value && !source.value.coverage.complete ? '预检未通过，尚未调用模型'
  : mode.value === 'seo' ? '调用 1 次' : mode.value === 'review' || parts.value.length > 1
  ? '共 ' + parts.value.length + ' 批，最多调用 ' + input.value.budget + ' 次' : '预计调用 4–6 次，最多 6 次');
// 策划和 SEO 处理整篇。分批步骤始终按本次提交的材料计数，即使编辑器内容后来有变。
function stepLabel(state: WritingTask) {
  const total = attempt.value?.source?.batches.length ?? 1;
  const range = total > 1 && state.stage !== 'plan' && state.stage !== 'seo' ? ' · 第 ' + state.part + ' / ' + total + ' 批' : '';
  return (labels[state.stage] || '当前步骤') + range;
}
const stageTitle = computed(() => {
  const state = task.value;
  if (!state) return '';
  if (manualApplied.value) return '已人工采用 · 全文待核';
  if (state.state === 'failed' && running.value && !verifying.value) return '正在继续任务';
  return ({ uploading: '接收长文', running: '任务执行中', ready: labels[state.stage], waiting: '等待额度',
    failed: stepLabel(state) + '未完成', needs_review: '待核稿', done: '候选稿已生成', cancelled: '已停止' })[state.state];
});
const progress = computed(() => {
  const state = task.value;
  if (verifying.value) return manual.value ? '正在核对候选稿版本和权限…' : '正在复核原稿、权限和依据…';
  if (!state) return '正在创建任务…';
  if (state.resume_at && state.state === 'waiting') return '预计 ' + new Date(state.resume_at).toLocaleTimeString() + ' 恢复。';
  return stepLabel(state) + '…';
});

const signature = () => JSON.stringify([props.pageId, props.categoryId, props.pageType, props.sourceMode,
  subject.value, content.value, title.value, description.value]);
const snapshot = () => ({
  signature: signature(), subject: subject.value, content: content.value,
  fields: { title: title.value, description: description.value }, parts: parts.value, blocks: parts.value.flat(),
  source: source.value, doc: editor.value?.view.state.doc,
});
const attempt = shallowRef<ReturnType<typeof snapshot>>();
const unmapped = shallowRef<WritingTask>();
const recovered = computed(() => {
  const offer = props.offer;
  return offer && 'task' in offer && task.value?.task_id === offer.task.task_id ? offer.recovered : undefined;
});
watch([authorized, canWrite, canReadProjects], () => { unmapped.value = undefined; });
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
/** 正文下方的返回入口只在手动修订尚未提交时展示。 */
const editingRevision = computed(() => canWrite.value && mode.value === 'review' && !attempt.value);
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
const canCompleteSeo = computed(() => mode.value === 'seo' && !invalidated.value && applied.value?.proof?.fields.length === 1);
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

// 上轮任务在服务器提前失效，或收齐正文后发现不匹配。保留本地材料，不重发旧请求。
watch([sourceRejected, running], ([rejected, busy]) => {
  if (!rejected || busy) return;
  sourceProblem.value = error.value;
  reset();
  attempt.value = undefined;
  nextTick(() => panel.value?.focus());
});

/** 只切换到复审预览，待用户再次确认预算后才调用模型。 */
function reviewCurrent() {
  mode.value = 'review';
  sourceReview.value = undefined;
  notice.value = '已移除失效的审核引用，保留当前稿件和手填资料。请核对后提交复审。';
  nextTick(focusReview);
}

let handedOff = false;
/** 切回可编辑的原稿，未通过的候选内容不会被填入表单。 */
function revise(request: RevisionRequest) {
  baseline.value ??= snapshot();
  reset();
  attempt.value = undefined;
  stale.value = invalidated.value = false;
  notice.value = '';
  mode.value = request.action === 'ai' ? 'optimize' : 'review';
  sourceReview.value = request.sourceReview;
  issues.value = request.issues || '';
  brief.value = request.opinion;
  references.value = request.references;
  if (request.reader !== undefined) reader.value = request.reader;
  if (canReadProjects.value && request.projects) {
    for (const item of request.projects) projectNames.set(item.id, item.name);
    projectIds.value = request.projects.map(item => item.id);
  }
  nextTick(() => panel.value?.focus());
}

/** 继续处理本轮核验问题，并保留编辑已经补充的资料。 */
function reviseAgain(action: RevisionRequest['action']) {
  revise({
    action,
    sourceReview: revisionSource(task.value!),
    opinion: brief.value,
    references: references.value,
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
  if (offer.recovered) {
    const previous = offer.recovered;
    if (previous.original || previous.page_id !== props.pageId || previous.base_revision !== baseRevision.value
      || previous.task.task_id !== offer.task.task_id || (previous.project_ids?.length && !canReadProjects.value)) {
      notice.value = '工作稿版本或权限已变化，请重新检查。';
      return;
    }
    reader.value = previous.reader || '';
    brief.value = previous.brief || '';
    references.value = previous.references || '';
    projectIds.value = previous.project_ids || [];
  }
  // 工作台与编辑器有不同的节点编号。按同一份原稿重建完整编号，后续重试仍能核对剩余批次。
  const incoming = offer.task.blocks ?? [];
  const prefix = incoming[0]?.id.match(/^W\d+\./)?.[0];
  let index = 0;
  const mapped = parts.value.map(part => part.map(block => ({ ...block, id: prefix + String(++index) })));
  const blocks = mapped.flat();
  if (!source.value?.coverage.complete || !prefix || !(offer.task.body_approved
    ? matchesWritingBlocks(offer.task, blocks) : manualCandidate(offer.task, mapped))) {
    if (offer.recovered) unmapped.value = offer.task;
    notice.value = '无法对应工作台原稿结构，已保留当前正文。' + (unmapped.value ? '可展开工作稿逐段复制，再提交复审。' : '');
    return;
  }
  // 服务端的核验位置、重试与凭证沿用工作台 ID，编辑器位置只供本地落笔。
  attempt.value = { ...snapshot(), parts: mapped, blocks };
  task.value = offer.task;
});

function invalidate() {
  if (!attempt.value || writing) return;
  if (running.value) cancel();
  if (applied.value) {
    invalidated.value = true;
    notice.value = manualApplied.value ? '已修改人工采用的内容，撤销已失效。保存时仍按手工稿处理。'
      : '已采用的内容发生变化，旧撤销已失效。保存前需重新审核或选择按手工稿保存。';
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
  if (!original.source?.coverage.complete) return false;
  if (mode.value === 'review' && state.article_title !== original.subject) return false;
  return matchesWritingBlocks(state, original.blocks, mode.value === 'review');
}

const manual = computed(() => {
  const state = task.value;
  const original = attempt.value;
  if (!state || !original || mode.value === 'seo' || !canWrite.value) return null;
  if (mode.value !== 'create' && !original.source?.coverage.complete) return null;
  if (mode.value === 'review' && (state.article_title !== original.subject
    || !matchesWritingBlocks(state, original.blocks, true))) return null;
  return manualCandidate(state, original.parts);
});
const unmatched = computed(() => !applied.value && !manual.value && mode.value !== 'seo' && canWrite.value
  && !task.value?.body_approved && !!task.value?.blocks?.length && (pendingReview.value || task.value.state === 'failed'));
const manualLabel = computed(() => manual.value?.kind === 'partial' ? '采用已优化部分' : '采用候选稿');
const manualScope = computed(() => {
  if (manual.value?.kind === 'partial') {
    return '仅填入前 ' + manual.value.completed + ' 批的改动，其余正文、文章标题和 SEO 保留原文。';
  }
  return mode.value === 'review' ? '保留本次手动修订的文章标题和正文。' : '填入候选稿的文章标题和正文，保留原 SEO。';
});
// 部分稿只和本轮送出的原稿比较，避免把前几轮的手改也算作本次替换。
const previewOrigin = computed(() => manual.value?.kind === 'partial' ? attempt.value! : baseline.value ?? attempt.value!);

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
  const original = attempt.value!;
  if (!editor.value || !state.blocks?.length || !(manualFill ? manual.value : bodyValid(state))) return;
  if (mode.value === 'create') return insertWritingDocument(editor.value, content.value, state.blocks);
  const source = original.source;
  if (!source?.current()) return;
  const local = source.batches.flatMap(batch => batch.blocks);
  const replacements = new Map(state.blocks.map((item, i) => [local[i].id, item.text]));
  const reviews = source.batches.map(batch => ({
    covered: batch.blocks.map(item => item.id),
    // 未返回的后续批次没有编辑操作，保留原节点、标记和媒体。
    edits: batch.blocks.flatMap(item => {
      const text = replacements.get(item.id);
      return text == null || text === item.text ? [] : [{ ids: [item.id], after: [text] }];
    }),
  }));
  return reviews.some(item => item.edits.length) ? source.apply(reviews) : { undo: source.current };
}

const publicationHint = () => props.published ? '保存后将更新官网。' : '';
const layoutHint = () => attempt.value?.source?.coverage.layoutNotes?.join(' ') || '';
async function adoptManual() {
  const state = task.value;
  const candidate = manual.value;
  if (!state || !candidate || !ready() || applied.value || running.value || verifying.value) return;
  if (!await confirm(manualScope.value + layoutHint() + '全文尚未通过审核，请人工核对。确认采用到编辑器吗？本次不会自动保存。' + publicationHint())) return;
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
    if (candidate.kind === 'candidate') subject.value = state.article_title!;
    await nextTick();
    applied.value = { signature: signature(), undo: handle.undo };
    notice.value = (candidate.kind === 'partial' ? '已填入前 ' + candidate.completed + ' 批的改动，其余原文已保留。'
      : '已采用候选稿，原 SEO 已保留。') + '尚未保存。按手工稿保存不会记录正文审核通过。';
  } finally {
    writing = verifying.value = false;
  }
}

async function adopt(fields: WritingField[]) {
  const state = task.value;
  if (!state || !ready() || running.value || verifying.value || (applied.value && !canCompleteSeo.value)) return;
  const savedSEO = recovered.value?.seo;
  const restoreTitle = savedSEO && !fields.includes('title') && redact(title.value) !== savedSEO.title;
  const restoreDescription = savedSEO && !fields.includes('description') && redact(description.value) !== savedSEO.description;
  const hint = [layoutHint(), restoreTitle ? '同步送审时的 SEO 标题「' + (savedSEO.title || '空') + '」。' : '',
    restoreDescription ? '同步送审时的 SEO 描述「' + (savedSEO.description || '空') + '」。' : ''].join('');
  if (fields.includes('body') && hint) {
    if (!await confirm(hint + '确认按上述内容填入编辑器吗？本次不会保存。')) return;
    if (!ready() || state !== task.value || running.value || verifying.value || applied.value) return;
  }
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
    if (body && restoreTitle) title.value = savedSEO.title;
    if (body && restoreDescription) description.value = savedSEO.description;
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
/** 在提交复审前关闭编辑器也需保护手改的正文。 */
const revisedDraft = computed(() => !!baseline.value && baseline.value.signature !== signature());
function confirmDiscardCandidate() {
  return !pendingCandidate.value || confirm('候选稿尚未采用，未提交的编辑和排版会丢失。确定离开并停止后续步骤吗？');
}
async function confirmClose() {
  if (applied.value || retained.value || props.handoffDirty || revisedDraft.value) return confirm('已填入的文案尚未保存。确定离开并丢弃本次修改吗？');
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
    sourceReview.value = undefined;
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
  if (next === 'review') baseline.value ??= snapshot();
  if (next === 'create' || next === 'seo') {
    baseline.value = undefined;
    sourceReview.value = undefined;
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
  if (!applied.value && manual.value && !running.value && !stale.value && !expired.value) {
    const state = task.value;
    const hint = mode.value === 'review' ? '本次复审未通过。'
      : '候选内容尚未填入。要使用它，请点「取消」，再点「' + manualLabel.value + '」。';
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
    if ((revisedDraft.value || (attempt.value && mode.value !== 'seo')) &&
      !await confirm('尚未采用复审结果。请核对标题、正文、SEO 和事实依据。确认按手工稿保存吗？这不会记录正文审核通过。' + publicationHint())) return false;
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
  if (!applied.value && !retained.value && !pendingCandidate.value && !props.handoffDirty && !revisedDraft.value) return;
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
  // 政策纠错与写作独立。正在生成时禁止改稿，有候选时由编辑器提示再清空。
  writingBusy: computed(() => running.value || verifying.value),
  hasSession: computed(() => !!(attempt.value || applied.value || baseline.value || retained.value || brief.value || reader.value || references.value || projectIds.value.length)),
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
