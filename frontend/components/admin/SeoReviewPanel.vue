<template>
  <el-drawer :model-value="true" size="min(1020px, 100%)" title="优化 SEO 标题与描述"
    :show-close="!busy" :close-on-click-modal="false" :close-on-press-escape="!busy" @close="emit('close')">
    <div class="review-panel">
      <header>
        <div class="line">
          <el-tag v-if="saved" type="success">已保存</el-tag>
          <strong>{{ row.subject }}</strong>
        </div>
        <small>{{ row.path }} · 未保存的修改只在当前会话保留，刷新后清空。</small>
      </header>
      <div class="columns">
        <section>
          <h3>SEO 检查结果</h3>
          <p v-if="row.issues.length" class="warn">{{ row.issues.join('、') }}</p>
          <p>请核对标题、描述与原文是否一致。</p>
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
          <details v-if="!prepared.error">
            <summary>查看将发送的内容</summary>
            <p>主题　{{ prepared.payload.subject }}</p>
            <p>标题　{{ prepared.payload.title || '空' }}</p>
            <p>描述　{{ prepared.payload.description || '空' }}</p>
            <p class="body-text">{{ draft.kind === 'category' ? '简介' : '正文' }}　{{ prepared.payload.body || '空' }}</p>
          </details>
        </section>
        <section>
          <fieldset :disabled="!!busy || !!saved" :inert="!!busy || !!saved">
            <h3>标题与描述</h3>
            <div v-if="note.result" ref="resultBox" tabindex="-1" class="suggestion" :class="{ review: noCandidate }">
              <strong>{{ outcomes[note.result.status] }}</strong>
              <p>{{ note.result.reason }}</p>
              <template v-for="item in note.result.issues" :key="item.code + item.quote">
                <p v-if="item.quote">「{{ item.quote }}」</p>
                <p v-if="item.reason !== note.result.reason">{{ item.reason }}</p>
              </template>
              <p v-for="warning in note.result.warnings" :key="warning" class="warn">{{ warning }}</p>
              <template v-if="note.result.suggestion">
                <div v-for="field in fields" :key="field" class="candidate">
                  <small>{{ field === 'title' ? '建议标题' : '建议描述' }}</small>
                  <p>{{ note.result.suggestion[field] }}</p>
                </div>
                <p v-if="titleError" class="warn">{{ titleError }}</p>
                <div v-if="!saved" class="line">
                  <el-button type="primary" :disabled="!canAdopt('both')" @click="adopt('both')">全部采用</el-button>
                  <el-button :disabled="!canAdopt('title')" @click="adopt('title')">采用标题</el-button>
                  <el-button :disabled="!canAdopt('description')" @click="adopt('description')">采用描述</el-button>
                </div>
              </template>
            </div>
            <details v-if="note.result?.basis?.length">
              <summary>查看生成依据</summary>
              <p v-for="(basis, i) in note.result.basis" :key="i">{{ basis.quote }}</p>
            </details>
            <div ref="editor">
              <label>SEO 标题
                <el-input v-model="note.title" aria-label="SEO 标题" maxlength="128" placeholder="留空时使用页面名称" />
              </label>
              <label>SEO 描述
                <el-input v-model="note.description" type="textarea" :rows="3" aria-label="SEO 描述" maxlength="512" placeholder="留空时沿用官网回退" />
              </label>
            </div>
            <p><small>只更新搜索标题和描述，正文保持不变。</small></p>
            <details v-if="changed" open>
              <summary>修改前后对照</summary>
              <div v-for="key in fields" :key="key">
                <template v-if="draft[key] !== note[key]"><del>{{ draft[key] || '未填写' }}</del><ins>{{ note[key] || '留空回退' }}</ins></template>
              </div>
            </details>
            <small>生成建议会发送脱敏后的完整{{ draft.kind === 'category' ? '简介' : '正文' }}和搜索字段，调用 AI 一次，可能计费。不会自动保存。</small>
            <p v-if="prepared.error" role="alert" class="warn">{{ prepared.error }}</p>
          </fieldset>
        </section>
      </div>
    </div>
    <template #footer>
      <p v-if="message" class="feedback warn" role="alert">{{ message }}</p>
      <p v-if="saved" class="feedback success" role="status">{{ saved }}</p>
      <p v-else-if="!busy && !message && saveHint" class="feedback" :class="{ warn: noCandidate }" role="status">{{ saveHint }}</p>
      <div class="line review-actions">
        <template v-if="!saved">
          <el-button :disabled="!!busy" @click="emit('retain')">{{ hasNext ? '保留原文并继续' : '保留原文' }}</el-button>
          <el-button class="generate" :type="canSave || fieldsToFill.length ? 'default' : 'primary'" :loading="generating"
            :disabled="!!prepared.error || (!!busy && !generating)" @click="emit('suggest', prepared.payload)">
            {{ generating ? '生成中…' : '生成 SEO 建议' }}
          </el-button>
          <el-button v-if="generating" @click="emit('stop')">停止生成</el-button>
          <template v-else>
            <el-button :type="canSave && !canContinue ? 'primary' : 'default'" :disabled="!canSave || !!busy"
              :loading="busy === 'save' && !savingNext" @click="save(false)">
              {{ draft.kind === 'category' ? '到类目编辑器核对' : '保存并复查' }}
            </el-button>
            <el-button v-if="canContinue" :type="canSave ? 'primary' : 'default'" :disabled="!canSave || !!busy"
              :loading="busy === 'save' && savingNext" @click="save(true)">保存并继续</el-button>
          </template>
        </template>
        <el-button v-if="hasNext" :disabled="!!busy" @click="emit('next')">{{ saved ? '下一条' : '暂时跳过' }}</el-button>
        <el-button :disabled="!!busy" @click="emit('close')">返回列表</el-button>
      </div>
    </template>
  </el-drawer>
</template>

<script setup lang="ts">
import type { AuditRow } from '~/utils/seo-audit';
import type { ReviewNote } from '~/utils/seo-review';
import { prepareSeoInput, redact, type SeoAction, type SeoDraft, type SeoInput } from '~/utils/seo-input';

/** 面板始终以打开时的版本作对照。 */
const props = defineProps<{
  /** 正在处理的站内检查行。 */
  row: AuditRow;
  /** 当前文章或类目的原始编辑字段。 */
  draft: SeoDraft;
  /** 对照结果只在本地展示。 */
  related: Pick<AuditRow, 'path' | 'title' | 'description'>[];
  /** 关闭后仍在本次会话保留的搜索文案。 */
  note: ReviewNote;
  /** 当前进行中的请求。 */
  busy: string;
  /** 请求失败提示。 */
  message: string;
  /** 保存后的复查结果。 */
  saved: string;
  /** 本次筛选是否还有可编辑的搜索文案。 */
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
  /** 放弃本条编辑，保留原文。 */
  retain: [];
  /** 保存单条 SEO，选择继续时等待保存和复查成功。 */
  save: [advance: boolean];
  /** 调用单次 SEO 任务。 */
  suggest: [input: SeoInput];
}>();
/** 发布修改前的二次确认。 */
const notify = useNotify();
const fields = ['title', 'description'] as const;
const generating = computed(() => props.busy === 'suggest');
const canContinue = computed(() => props.draft.kind === 'page' && props.hasNext);
const savingNext = ref(false);
const outcomes = { suggested: 'AI 优化建议', keep: '建议保留当前文案', needs_review: '本次未提供改写', needs_input: '需补充材料' };
const noCandidate = computed(() => ['needs_review', 'needs_input'].includes(props.note.result?.status || ''));
/** 小屏或长对照内容可能把新结果推到可视区外，生成完成后从结果继续操作。 */
const resultBox = ref<HTMLElement>();
const editor = ref<HTMLElement>();
watch(generating, running => {
  if (running || props.message || !resultBox.value) return;
  resultBox.value.focus({ preventScroll: true });
  resultBox.value.scrollIntoView({ block: 'nearest' });
}, { flush: 'post' });

/** 预览与请求使用同一份完整的脱敏文字。 */
const prepared = computed(() => prepareSeoInput({
  ...props.draft,
  title: props.note.title,
  description: props.note.description,
}));
/** 原稿模板与服务端的采用范围都要满足，错误的标题不影响单独采用描述。 */
const titleError = computed(() => {
  const { note, draft } = props;
  const result = note.result;
  if (!result?.suggestion) return '';
  const count = (s: string) => s.split('{site_name}').length - 1;
  if (count(result.suggestion.title) !== count(draft.title) || count(result.suggestion.title) > 1) {
    return '请保留原有的站点名模板并避免重复品牌。';
  }
  return !result.apply?.both.allowed ? result.apply?.both.reason : '';
});
const changed = computed(() => fields.some(key => props.note[key] !== props.draft[key]));
const canSave = computed(() => changed.value && (props.draft.kind === 'page'
  || !!(props.note.title.trim() || props.note.description.trim())));

/** 未改动的脱敏字段和未选择的字段都保留编辑框原值。 */
const fieldsToFill = computed(() => {
  const { note } = props;
  const pair = note.result?.suggestion;
  if (!pair) return [];
  return fields.filter(key => note.result?.apply?.[key].allowed && pair[key] !== note[key] && pair[key] !== redact(note[key]));
});
function canAdopt(action: SeoAction) {
  if (props.busy || props.saved || !props.note.result?.apply?.[action].allowed) return false;
  if (action !== 'description' && titleError.value) return false;
  return action === 'both' ? fieldsToFill.value.length > 0 : fieldsToFill.value.includes(action);
}
async function adopt(action: SeoAction) {
  const { note } = props;
  const pair = note.result?.suggestion;
  if (!pair || !canAdopt(action)) return;
  for (const key of fieldsToFill.value) {
    if (action === 'both' || action === key) note[key] = pair[key];
  }
  await nextTick();
  editor.value?.scrollIntoView({ block: 'nearest' });
}

const saveHint = computed(() => {
  const { note } = props;
  if (canSave.value) return '已修改，尚未保存。请确认编辑框中的标题和描述。';
  if (changed.value) return '请至少填写一项 SEO 文案，再到类目编辑器核对。';
  if (canAdopt('both') || fields.some(canAdopt)) return '采用只会填入编辑框。可继续修改，确认后再保存。';
  if (titleError.value) return '建议标题的模板有误，可手动修改后保存。';
  if (noCandidate.value) return '本次没有可采用的建议。可手动修改标题或描述，也可保留原文。';
  if (note.result) return '标题和描述与原文相同，无需保存。';
  return '可直接修改标题或描述，也可先生成建议。';
});

/** 单篇保存会立即影响官网展示。 */
async function save(advance: boolean) {
  if (!canSave.value || props.busy || props.saved) return;
  if (props.draft.kind === 'page' && !await notify.confirm('将更新《' + props.row.subject +
    '》的线上搜索标题和描述，正文不变。' + (advance ? '确认保存并继续下一条？' : '确认保存并复查？'), '保存搜索文案')
    .then(() => true, () => false)) return;
  savingNext.value = advance;
  emit('save', advance);
}
</script>

<style scoped>
.review-panel { font-size: 14px; color: #253e53; line-height: 1.7; overflow-wrap: anywhere; }
.line { display: flex; align-items: center; flex-wrap: wrap; gap: 10px; }
.line .el-button { margin-left: 0; }
.generate { min-width: 126px; }
.feedback { font-size: 14px; line-height: 1.5; margin: 0 0 10px; color: #53677b; text-align: left; overflow-wrap: anywhere; }
.columns { display: grid; grid-template-columns: minmax(0, 4fr) minmax(0, 5fr); gap: 20px; margin-top: 14px; }
.columns > section:first-child { background: #f5f8fc; border-radius: 10px; padding: 14px; align-self: start; }
fieldset { border: none; padding: 0; margin: 0; min-width: 0; }
h3 { font-size: 15px; margin: 14px 0 5px; }
h3:first-child { margin-top: 0; }
small { font-size: 13px; color: #53677b; }
p { margin: 5px 0; white-space: pre-line; }
label, details { display: block; margin: 12px 0; }
summary { color: #205989; cursor: pointer; font-weight: 600; }
blockquote, .suggestion { padding: 8px 12px; border-left: 3px solid #4d8a81; background: #eef7f5; margin: 6px 0; }
.candidate { margin: 10px 0; }
.candidate small { font-weight: 600; }
.candidate p { margin: 0; }
.suggestion.review { border-color: #b77e30; background: #fff7e9; }
.suggestion.review strong { color: #965214; }
.suggestion:focus-visible { outline: 2px solid #205989; outline-offset: 2px; }
.body-text { max-height: 36vh; overflow: auto; }
.warn { color: #965214; }
del, ins, .success { display: block; padding: 6px; background: #ebf7f0; color: #135c43; text-decoration: none; }
del { background: #fff1ee; color: #894939; text-decoration: line-through; }
@media (max-width: 750px) { .columns { grid-template-columns: minmax(0, 1fr); } }
@media (max-width: 560px) {
  .review-actions { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 8px; }
  .review-actions .el-button { min-width: 0; padding-inline: 5px; }
}
</style>
