<template>
  <el-drawer :model-value="true" size="min(1020px, 100%)" :title="full ? '全文与政策依据' : '标题与描述'"
    :show-close="!busy" :close-on-click-modal="false" :close-on-press-escape="!busy" @close="emit('close')">
    <div class="review-panel">
      <header>
        <div class="line">
          <el-tag :type="saved ? 'success' : 'warning'">{{ saved ? '已保存' : note.stage }}</el-tag>
          <strong>{{ row.subject }}</strong>
        </div>
        <small>{{ row.path }} · 审核意见只在当前会话保留，刷新后清空。</small>
        <p v-if="message" class="warn" role="alert">{{ message }}</p>
        <p v-if="saved" class="success" role="status">{{ saved }}</p>
      </header>
      <div class="columns">
        <section>
          <WritingReviewIssues v-if="sourceReview" :review="sourceReview" />
          <h3 v-else>{{ full && !task ? '审核原因' : '审核问题' }}</h3>
          <p v-if="note.reason || !full" class="warn">{{ note.reason || '请核对标题、描述与原文是否一致。' }}</p>
          <p v-else-if="!task">可使用 AI 政策纠错核对数据库中的已保存原稿。</p>
          <p v-for="item in note.result?.issues" :key="item.code + item.quote">{{ item.quote }} {{ item.reason }}</p>
          <p v-for="item in note.result?.warnings" :key="item">{{ item }}</p>
          <h3>{{ saved ? '保存前的搜索展示' : '当前搜索展示' }}</h3>
          <strong>{{ row.title }}</strong>
          <p>{{ row.description }}</p>
          <small>标题取自{{ row.titleSource }} · 描述取自{{ row.descriptionSource }}</small>
          <details v-if="related.length" open>
            <summary>对照重复或相似页面（{{ related.length }}）</summary>
            <p>这里只比对搜索文案。请先核实文章是否各有用途，保留原文不会删除页面。</p>
            <blockquote v-for="item in related" :key="item.path">
              <strong>{{ item.title }}</strong>
              <p>{{ item.description }}</p>
              <small>{{ item.path }}</small>
            </blockquote>
          </details>
          <details open>
            <summary>查看原文</summary>
            <div class="excerpt"><p v-for="(text, i) in paragraphs" :key="i">{{ text }}</p></div>
            <small v-if="!paragraphs?.length">没有可安全显示的段落，请在编辑器中核对原稿。</small>
          </details>
          <details v-if="task?.blocks?.length">
            <summary>上轮候选稿（尚未采用）</summary>
            <p v-for="b in task.blocks" :key="b.id">{{ b.text }}</p>
          </details>
        </section>
        <section>
          <fieldset :disabled="!!busy || !!saved" :inert="!!busy || !!saved">
            <template v-if="full">
              <h3>{{ canRevise ? '修订要求' : '修订工作稿' }}</h3>
              <p v-if="!canRevise">可直接对已保存的文章进行 AI 政策纠错，也可填写意见，进入编辑器修订工作稿。</p>
              <p v-else-if="!hasOpinion">已找到审核问题，可直接交给 AI 修订，也可以先补充意见。</p>
              <label>修订意见（选填） <small>{{ [...note.opinion].length }}/2000</small>
                <el-input v-model="note.opinion" type="textarea" :rows="4" aria-label="修订意见"
                  placeholder="说明要修改的段落、需要补充的条件或应删除的无据说法" />
              </label>
              <p v-if="hasOpinion">在编辑器核对原稿、意见、参考资料与调用次数后再执行。待核稿可由你人工确认后采用，按手工稿保存。</p>
              <details v-if="priorReferences">
                <summary>上轮政策参考（修订时重新检索）</summary>
                <p>{{ priorReferences }}</p>
              </details>
              <SeoEvidence v-model="note.evidence" :content="draft.content" :limit="limit" />
              <el-button v-if="hasOpinion && note.stage !== '待修订'" @click="note.stage = '待修订'">提交修订意见</el-button>
              <p v-else-if="hasOpinion" class="success">意见已记录。请选择 AI 修订或手动修订，提交后重新审核。</p>
            </template>
            <template v-else>
              <h3>标题与描述</h3>
              <p v-if="note.result?.suggestion" class="suggestion">
                <strong>AI 文案助手建议</strong><br />
                {{ note.result.suggestion.title }}<br />{{ note.result.suggestion.description }}<br />
                <el-button link type="primary" :disabled="!!suggestionError" @click="fill">填入建议</el-button>
                <span v-if="suggestionError" class="warn">{{ suggestionError }}</span>
              </p>
              <details v-if="note.result?.basis?.length">
                <summary>查看生成依据</summary>
                <p v-for="(basis, i) in note.result.basis" :key="i">{{ basis.quote }}</p>
              </details>
              <label>SEO 标题
                <el-input v-model="note.title" aria-label="审核 SEO 标题" maxlength="128" placeholder="留空时使用页面名称" />
              </label>
              <label>SEO 描述
                <el-input v-model="note.description" type="textarea" :rows="3" aria-label="审核 SEO 描述" maxlength="512" placeholder="留空时沿用官网回退" />
              </label>
              <small>手动保存仅更新搜索文案，不会把正文或政策标为已审核。</small>
              <details v-if="changed" open>
                <summary>修改前后对照</summary>
                <div v-for="key in (['title', 'description'] as const)" :key="key">
                  <template v-if="draft[key] !== note[key]"><del>{{ draft[key] || '未填写' }}</del><ins>{{ note[key] || '留空回退' }}</ins></template>
                </div>
              </details>
              <details v-if="note.stage === '待补证' || note.evidence.length || note.exclude" class="supplement" :open="note.stage === '待补证'">
                <summary>补充依据（已选 {{ note.evidence.length }} 项{{ note.exclude ? '，已排除原话' : '' }}）</summary>
                <label>补证原因（仅自己可见）
                  <el-input v-model="note.opinion" aria-label="补证原因" placeholder="例如，缺少放榜日期的来源" />
                </label>
                <SeoEvidence v-model="note.evidence" :content="draft.content" :limit="limit" />
                <label>去掉无依据的表述
                  <el-input v-model="note.exclude" clearable aria-label="去掉无依据的表述" placeholder="粘贴需排除的原话，如「十年最卷」" />
                </label>
                <small>选中依据后仅发送所选片段。排除原话会从主题与搜索字段中去掉这些字，并略过含原话的自动摘录段落。原文不变。</small>
              </details>
              <el-button v-else plain @click="note.stage = '待补证'">退回补证</el-button>
              <details :open="note.stage === '待补证'">
                <summary>预览发送材料 · 调用 AI 文案助手 1 次</summary>
                <p>主题　{{ prepared.payload.subject }}</p>
                <p>标题　{{ prepared.payload.title || '空' }}</p>
                <p>描述　{{ prepared.payload.description || '空' }}</p>
                <p>摘录　{{ prepared.payload.excerpt || '空' }}</p>
              </details>
              <small>确认后发送以上脱敏材料，可能计费。生成后仍需核对，不自动保存。</small>
            </template>
            <p v-if="blocked" role="alert" class="warn">{{ blocked }}</p>
          </fieldset>
        </section>
      </div>
    </div>
    <template #footer>
      <div class="line">
        <el-button v-if="busy === 'rewrite'" @click="emit('stop')">停止生成</el-button>
        <template v-else-if="!busy && !saved">
          <template v-if="full">
            <el-button v-if="allowCorrection" :type="canRevise ? 'default' : 'primary'" @click="emit('audit')">核查已保存原文</el-button>
            <el-button :disabled="!!blocked" @click="revise('manual')">手动修订</el-button>
            <el-button v-if="canRevise" type="primary" :disabled="!!blocked" @click="revise('ai')">{{ !hasOpinion ? '让 AI 按审核问题修订' : note.stage === '待修订' ? '让 AI 按意见修订' : '提交并让 AI 修订' }}</el-button>
          </template>
          <template v-else>
            <el-button @click="retain">保留原文</el-button>
            <el-button :type="canSave ? 'default' : 'primary'" :disabled="!!blocked" @click="emit('rewrite', prepared.payload, prepared.partial)">
              {{ note.stage === '待补证' ? '根据补充依据重新生成' : '生成 SEO 建议' }}
            </el-button>
            <el-button :type="canSave ? 'primary' : 'default'" :disabled="!canSave" @click="save">{{ draft.kind === 'category' ? '到类目编辑器核对' : '保存并复查' }}</el-button>
          </template>
        </template>
        <span v-else-if="busy" role="status">处理中…</span>
        <el-button v-if="hasNext && !busy" @click="emit('next')">下一条</el-button>
        <el-button v-if="!busy" @click="emit('close')">返回列表</el-button>
      </div>
    </template>
  </el-drawer>
</template>

<script setup lang="ts">
import type { WritingTask } from '~/composables/useWritingTask';
import type { AuditRow } from '~/utils/seo-audit';
import type { ReviewNote } from '~/utils/seo-review';
import { prepareSeoInput, redact, sensitive, seoEvidencePassages, unmaskedContact, type SeoDraft, type SeoInput } from '~/utils/seo-input';
import { revisionSource, reviewReferences, type RevisionRequest } from '~/utils/seo-writing-handoff';
import WritingReviewIssues from './WritingReviewIssues.vue';
import SeoEvidence from './SeoEvidence.vue';

/** 面板始终以打开时的版本作对照。 */
const props = defineProps<{
  /** 正在处理的站内检查行。 */
  row: AuditRow;
  /** 当前文章或类目的原始编辑字段。 */
  draft: SeoDraft;
  /** 对照结果只在本地展示。 */
  related: Pick<AuditRow, 'path' | 'title' | 'description'>[];
  /** 是否转入全文修订流程。 */
  full: boolean;
  allowCorrection: boolean;
  /** 关闭后仍在本次会话保留的审核进度。 */
  note: ReviewNote;
  /** 批量审核时返回的全文候选。 */
  task?: WritingTask;
  /** 当前进行中的请求。 */
  busy: string;
  /** 请求失败提示。 */
  message: string;
  /** 保存后的复查结果。 */
  saved: string;
  /** 本次筛选是否还有可审核记录。 */
  hasNext: boolean;
}>();
/** 由工作台统一复验权限和原文，发起网络请求。 */
const emit = defineEmits<{
  /** 关闭面板。 */
  close: [];
  /** 进入下一篇。 */
  next: [];
  /** 中止当前调用。 */
  stop: [];
  /** 保存单条 SEO。 */
  save: [];
  /** 将意见交给编辑器。 */
  revise: [request: RevisionRequest];
  /** 仅核查已保存原文，不发送修订意见和参考资料。 */
  audit: [];
  /** 调用单次 SEO 任务。 */
  rewrite: [input: SeoInput, partial: boolean];
}>();
/** 发布修改前的二次确认。 */
const notify = useNotify();
/** 可供人工对照的原文段落。 */
const paragraphs = computed(() => seoEvidencePassages(props.draft.content));
/** 与写作接口相同的摘录字数。 */
const limit = computed(() => props.draft.kind === 'category' ? 1200 : 4000);
/** 原任务的政策线索需在下一次复审重新检索。 */
const priorReferences = computed(() => props.task ? reviewReferences(props.task) : '');
/** 没有具体意见时提供政策纠错入口，避免要求编辑臆测需要修改的内容。 */
const hasOpinion = computed(() => !!props.note.opinion.trim());
/** 批次核验已有明确问题时沿用其结论，列表的状态说明不能单独触发修订。 */
const sourceReview = computed(() => props.task?.state === 'needs_review' ? revisionSource(props.task) : undefined);
const canRevise = computed(() => hasOpinion.value || !!sourceReview.value);
/** 选取内容完整保留，超限时阻止提交。 */
const evidence = computed(() => props.note.evidence.map(item => item.text).join('\n'));
/** 与发送共用同一份脱敏快照。仅移除明确指定的原话，不把修改意见当作证据。 */
const prepared = computed(() => {
  const { draft, note } = props;
  const data = prepareSeoInput({
    ...draft,
    title: note.title,
    description: note.description,
    content: evidence.value ? '' : draft.content,
  });
  const input = data.payload;
  if (evidence.value) input.excerpt = evidence.value;
  if (note.exclude) {
    for (const key of ['subject', 'title', 'description'] as const) input[key] = input[key].replaceAll(note.exclude, '');
    if (!evidence.value) input.excerpt = input.excerpt.split('\n').filter(line => !line.includes(note.exclude)).join('\n');
  }
  data.partial ||= !!(evidence.value || note.exclude);
  return data;
});
/** 仅允许安全的纯文本发送给文案助手。 */
const blocked = computed(() => {
  const { note, full } = props;
  if (full && [...note.opinion].length > 2000) return '修订意见超过 2000 字，请精简后再发送。';
  if ([...evidence.value].length > limit.value) return '依据超出字数上限，请移除部分材料。';
  if (sensitive(evidence.value) || unmaskedContact(evidence.value) || redact(evidence.value) !== evidence.value.replace(/\s+/g, ' ').trim()
    || /[<>]/.test(evidence.value)) return '依据含敏感信息、链接或非纯文本，请移除后重试。';
  if (full) return '';
  if (note.stage === '待补证' && !evidence.value && !note.exclude.trim()) return '请选取依据，或填写需要去掉的无据原话。';
  if (note.exclude && evidence.value.includes(note.exclude)) return '选取的依据也含有这句原话，请重新选择。';
  if (note.exclude && ![props.draft.subject, props.draft.title, props.draft.description, note.title, note.description, ...(paragraphs.value || [])].some(value => value.includes(note.exclude))) {
    return '没有找到这句原话，请核对后重试。';
  }
  return prepared.value.error;
});
/** 只有用户明确选择才把建议写入编辑框。 */
const suggestionError = computed(() => {
  const { note, draft } = props;
  const pair = note.result?.suggestion;
  if (draft.title.includes('{site_name}') && !pair?.title.includes('{site_name}')) return '建议未保留站点名称占位符。';
  if (note.exclude && (pair?.title.includes(note.exclude) || pair?.description.includes(note.exclude))) return '建议仍包含无据原话，请手动修改。';
  return '';
});
/** 对照真实编辑字段，避免把回退文案自动写入空值。 */
const changed = computed(() => props.note.title !== props.draft.title || props.note.description !== props.draft.description);
/** 类目交接需要完整的标题描述组合。 */
const canSave = computed(() => changed.value && (props.draft.kind === 'page' || !!(props.note.title.trim() && props.note.description.trim())));
/** 采用未变动的脱敏字段时恢复原编辑值。 */
function fill() {
  const { note } = props;
  const pair = note.result!.suggestion!;
  for (const key of ['title', 'description'] as const) {
    if (pair[key] !== redact(note[key])) note[key] = pair[key];
  }
  note.stage = '待确认';
}
/** 不调用任何保存或审核接口。 */
function retain() {
  props.note.title = props.draft.title;
  props.note.description = props.draft.description;
  props.note.stage = '保留原文';
  emit('close');
}
/** 单篇保存会立即影响官网展示。 */
async function save() {
  if (props.draft.kind === 'page' && !await notify.confirm('将更新《' + props.row.subject + '》的线上搜索标题和描述，正文不变。确认保存并复查？', '保存搜索文案').then(() => true, () => false)) return;
  emit('save');
}
/** 只有修订才将清单意见和上轮核验问题交给编辑器。 */
function revise(action: RevisionRequest['action']) {
  emit('revise', {
    action,
    ...(sourceReview.value ? { sourceReview: sourceReview.value } : { issues: props.note.reason }),
    opinion: props.note.opinion,
    references: evidence.value,
  });
}
</script>

<style scoped>
.review-panel { font-size: 14px; color: #253e53; line-height: 1.7; overflow-wrap: anywhere; }
.line { display: flex; align-items: center; flex-wrap: wrap; gap: 10px; }
.line .el-button { margin-left: 0; }
.columns { display: grid; grid-template-columns: minmax(0, 4fr) minmax(0, 5fr); gap: 20px; margin-top: 14px; }
.columns > section:first-child { background: #f5f8fc; border-radius: 10px; padding: 14px; align-self: start; }
fieldset { border: none; padding: 0; margin: 0; min-width: 0; }
h3 { font-size: 15px; margin: 14px 0 5px; }
h3:first-child { margin-top: 0; }
small { font-size: 13px; color: #53677b; }
p { margin: 5px 0; white-space: pre-line; }
label, details, .supplement { display: block; margin: 12px 0; }
summary { color: #205989; cursor: pointer; font-weight: 600; }
blockquote, .suggestion { padding: 8px 12px; border-left: 3px solid #4d8a81; background: #eef7f5; margin: 6px 0; }
.excerpt { max-height: 36vh; overflow: auto; }
.warn { color: #965214; }
del, ins, .success { display: block; padding: 6px; background: #ebf7f0; color: #135c43; text-decoration: none; }
del { background: #fff1ee; color: #894939; text-decoration: line-through; }
@media (max-width: 750px) { .columns { grid-template-columns: minmax(0, 1fr); } }
</style>
