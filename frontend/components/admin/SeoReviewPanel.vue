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
        <p v-if="message" class="warn" role="alert">{{ message }}</p>
        <p v-if="saved" class="success" role="status">{{ saved }}</p>
      </header>
      <div class="columns">
        <section>
          <h3>SEO 检查结果</h3>
          <p v-if="row.issues.length" class="warn">{{ row.issues.join('、') }}</p>
          <p v-if="note.result">{{ note.result.reason }}</p>
          <p v-else>请核对标题、描述与原文是否一致。</p>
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
              <el-input v-model="note.title" aria-label="SEO 标题" maxlength="128" placeholder="留空时使用页面名称" />
            </label>
            <label>SEO 描述
              <el-input v-model="note.description" type="textarea" :rows="3" aria-label="SEO 描述" maxlength="512" placeholder="留空时沿用官网回退" />
            </label>
            <small>只更新搜索标题和描述，正文保持不变。</small>
            <details v-if="changed" open>
              <summary>修改前后对照</summary>
              <div v-for="key in (['title', 'description'] as const)" :key="key">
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
      <div class="line">
        <el-button v-if="busy === 'suggest'" @click="emit('stop')">停止生成</el-button>
        <template v-else-if="!busy && !saved">
          <el-button @click="retain">保留原文</el-button>
          <el-button :type="canSave ? 'default' : 'primary'" :disabled="!!prepared.error" @click="emit('suggest', prepared.payload)">生成 SEO 建议</el-button>
          <el-button :type="canSave ? 'primary' : 'default'" :disabled="!canSave" @click="save">{{ draft.kind === 'category' ? '到类目编辑器核对' : '保存并复查' }}</el-button>
        </template>
        <span v-else-if="busy" role="status">处理中…</span>
        <el-button v-if="hasNext && !busy" @click="emit('next')">下一条</el-button>
        <el-button v-if="!busy" @click="emit('close')">返回列表</el-button>
      </div>
    </template>
  </el-drawer>
</template>

<script setup lang="ts">
import type { AuditRow } from '~/utils/seo-audit';
import type { ReviewNote } from '~/utils/seo-review';
import { prepareSeoInput, redact, type SeoDraft, type SeoInput } from '~/utils/seo-input';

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
  /** 保存单条 SEO。 */
  save: [];
  /** 调用单次 SEO 任务。 */
  suggest: [input: SeoInput];
}>();
/** 发布修改前的二次确认。 */
const notify = useNotify();
/** 预览与请求使用同一份完整的脱敏文字。 */
const prepared = computed(() => prepareSeoInput({
  ...props.draft,
  title: props.note.title,
  description: props.note.description,
}));
/** 只有用户明确选择才把建议写入编辑框。 */
const suggestionError = computed(() => {
  const { note, draft } = props;
  const pair = note.result?.suggestion;
  if (draft.title.includes('{site_name}') && !pair?.title.includes('{site_name}')) return '建议未保留站点名称占位符。';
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
}
/** 恢复初始文案，仅关闭面板。 */
function retain() {
  props.note.title = props.draft.title;
  props.note.description = props.draft.description;
  emit('close');
}
/** 单篇保存会立即影响官网展示。 */
async function save() {
  if (props.draft.kind === 'page' && !await notify.confirm('将更新《' + props.row.subject + '》的线上搜索标题和描述，正文不变。确认保存并复查？', '保存搜索文案').then(() => true, () => false)) return;
  emit('save');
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
label, details { display: block; margin: 12px 0; }
summary { color: #205989; cursor: pointer; font-weight: 600; }
blockquote, .suggestion { padding: 8px 12px; border-left: 3px solid #4d8a81; background: #eef7f5; margin: 6px 0; }
.body-text { max-height: 36vh; overflow: auto; }
.warn { color: #965214; }
del, ins, .success { display: block; padding: 6px; background: #ebf7f0; color: #135c43; text-decoration: none; }
del { background: #fff1ee; color: #894939; text-decoration: line-through; }
@media (max-width: 750px) { .columns { grid-template-columns: minmax(0, 1fr); } }
</style>
