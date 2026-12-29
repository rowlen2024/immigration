<template>
  <section class="handoff" aria-label="SEO 工作台建议">
    <strong>SEO 工作台建议</strong>
    <template v-if="offer.disabled">
      <p role="alert">权限已变化，工作台建议已停用。已保留手动修改。{{ applied ? '请先撤除建议，再按手工稿保存。' : '可按手工稿保存。' }}</p>
      <el-button v-if="applied" :disabled="saving" @click="discardSuggestion">撤除建议，保留手改</el-button>
    </template>
    <template v-else>
      <p>仅填入 SEO 标题和描述，按手工编辑保存。请核对后再保存。</p>
      <dl>
        <dt>建议标题</dt><dd>{{ offer.suggestion.title || '留空，沿用官网回退' }}</dd>
        <dt>建议描述</dt><dd>{{ offer.suggestion.description || '留空，沿用官网回退' }}</dd>
      </dl>
      <div>
        <el-button v-if="applied" :disabled="saving || changed" @click="undo">撤销填入</el-button>
        <template v-else>
          <el-button type="primary" :loading="checking" :disabled="saving || !!blocked" @click="apply()">填入建议</el-button>
          <template v-if="offer.suggestion.title !== original.title && offer.suggestion.description !== original.description">
            <el-button :disabled="checking || saving || !!blocked" @click="apply('title')">仅采用标题</el-button>
            <el-button :disabled="checking || saving || !!blocked" @click="apply('description')">仅采用描述</el-button>
          </template>
        </template>
        <span role="status">{{ status }}</span>
      </div>
    </template>
  </section>
</template>

<script setup lang="ts">
import type { SeoOffer } from '~/composables/useSeoHandoff';
import type { SeoFields } from '~/utils/seo-input';
import { useNotify } from '~/composables/useNotify';

const props = defineProps<{
  offer: SeoOffer;
  saving: boolean;
  source: unknown[];
  /** 编辑器整份表单，包含未用于生成建议的手改字段。 */
  draft: object;
}>();
const title = defineModel<string>('title', { required: true });
const description = defineModel<string>('description', { required: true });
const notify = useNotify();
const original = { title: title.value, description: description.value };
const source = JSON.stringify(props.source);
// 离开时保护交接期间的全部修改，包括标签和类目问答。
const originalDraft = JSON.stringify(props.draft);
// 应用和撤销建议也会修改表单，按最终值判断是否仍需提示。
const dirty = computed(() => originalDraft !== JSON.stringify(props.draft));
const checking = ref(false);
const applied = shallowRef<SeoFields>();
const expired = ref(false);
let disposed = false;
onScopeDispose(() => { disposed = true; });

const equal = (pair: SeoFields) => title.value === pair.title && description.value === pair.description;
const changed = computed(() => !equal(applied.value || original));
const sourceChanged = computed(() => source !== JSON.stringify(props.source));
const blocked = computed(() => {
  if (expired.value) return '原记录或权限无法核实，请返回工作台重新检查。';
  if (changed.value || sourceChanged.value) return '编辑内容已变动，无法填入原建议。';
  if (equal(props.offer.suggestion)) return '与原文一致。';
  if (original.title?.includes('{site_name}') && !props.offer.suggestion.title.includes('{site_name}')) {
    return '建议未保留站点名称占位符。';
  }
  return '';
});
const status = computed(() => {
  if (!applied.value) return blocked.value || '只填入 SEO 标题和描述，需手动保存。';
  if (changed.value) return '已手动修改 SEO，不再自动撤销。';
  return sourceChanged.value ? '内容已变动，请复核 SEO。' : '已填入，尚未保存。';
});

function setFields(pair: SeoFields) {
  title.value = pair.title;
  description.value = pair.description;
}
async function apply(field?: keyof SeoFields) {
  if (checking.value || props.saving || applied.value || blocked.value) return;
  checking.value = true;
  try {
    if (!await props.offer.verify()) {
      expired.value = true;
      return;
    }
    if (disposed || props.saving || props.offer.disabled || blocked.value) return;
    const pair = props.offer.suggestion;
    applied.value = field ? { ...original, [field]: pair[field] } : pair;
    setFields(applied.value);
  } finally {
    checking.value = false;
  }
}
function undo() {
  if (!applied.value || props.saving || changed.value) return;
  setFields(original);
  applied.value = undefined;
}

// 撤权后逐字段移除仍与建议相同的内容，手动改写过的字段保持原样。
function discardSuggestion() {
  if (title.value === applied.value?.title) title.value = original.title;
  if (description.value === applied.value?.description) description.value = original.description;
  applied.value = undefined;
}

async function confirmSave() {
  if (checking.value) return false;
  if (!applied.value) return true;
  if (props.offer.disabled) {
    notify.error(null, '请先撤除已停用的建议，再按手工稿保存。');
    return false;
  }
  const snapshot = () => JSON.stringify([props.source, title.value, description.value]);
  const before = snapshot();
  if (!await props.offer.verify()) {
    if (!disposed) notify.error(null, props.offer.disabled ? '工作台建议已停用，未保存。' : '原记录或权限无法核实，请返回工作台重新检查后再保存。');
    return false;
  }
  if (sourceChanged.value && !await notify.confirm('内容已变更，确认 SEO 标题和描述仍与原文一致并继续保存吗？', '保存前复核')
    .then(() => true, () => false)) return false;
  if (disposed || props.offer.disabled || snapshot() !== before) {
    if (!disposed) notify.error(null, '表单已变动，请确认后重新保存。');
    return false;
  }
  return true;
}
function saved() {
  if (applied.value && !equal(original) && !props.offer.disabled) props.offer.saved();
}
defineExpose({ confirmSave, saved, dirty });
</script>

<style scoped>
.handoff {
  margin-bottom: 18px;
  padding: 12px 16px;
  background: var(--el-color-primary-light-9);
  border: 1px solid var(--el-color-primary-light-7);
  border-radius: var(--radius-md);
  font-size: 13px;
  line-height: 1.65;
}
.handoff dl { display: grid; grid-template-columns: max-content minmax(0, 1fr); gap: 4px 12px; margin: 8px 0; }
.handoff dt, .handoff span { color: var(--color-text-secondary); }
.handoff dd { margin: 0; white-space: pre-wrap; overflow-wrap: anywhere; }
.handoff div { display: flex; align-items: center; flex-wrap: wrap; gap: 8px 12px; }
</style>
