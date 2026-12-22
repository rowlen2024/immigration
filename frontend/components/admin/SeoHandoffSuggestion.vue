<template>
  <section class="handoff" aria-label="SEO 工作台建议">
    <strong>SEO 工作台建议</strong>
    <p>仅填入 SEO 标题和描述，按手工编辑保存。此建议未经全文审核，请核对后再保存。</p>
    <dl>
      <dt>建议标题</dt><dd>{{ offer.suggestion.title }}</dd>
      <dt>建议描述</dt><dd>{{ offer.suggestion.description }}</dd>
    </dl>
    <div>
      <el-button v-if="applied" :disabled="saving || changed" @click="undo">撤销填入</el-button>
      <el-button v-else type="primary" :loading="checking" :disabled="saving || !!blocked" @click="apply">填入建议</el-button>
      <span role="status">{{ status }}</span>
    </div>
  </section>
</template>

<script setup lang="ts">
import type { SeoOffer } from '~/composables/useSeoHandoff';
import type { SeoFields } from '~/utils/seo-input';
import { useNotify } from '~/composables/useNotify';

const props = defineProps<{ offer: SeoOffer; saving: boolean; source: unknown[] }>();
const title = defineModel<string>('title', { required: true });
const description = defineModel<string>('description', { required: true });
const notify = useNotify();
const original = { title: title.value, description: description.value };
const source = JSON.stringify(props.source);
const checking = ref(false);
const applied = ref(false);
const expired = ref(false);
let disposed = false;
onScopeDispose(() => { disposed = true; });

const equal = (pair: SeoFields) => title.value === pair.title && description.value === pair.description;
const changed = computed(() => !equal(applied.value ? props.offer.suggestion : original));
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
async function apply() {
  if (checking.value || props.saving || applied.value || blocked.value) return;
  checking.value = true;
  try {
    if (!await props.offer.verify()) {
      expired.value = true;
      return;
    }
    if (disposed || props.saving || blocked.value) return;
    setFields(props.offer.suggestion);
    applied.value = true;
  } finally {
    checking.value = false;
  }
}
function undo() {
  if (!applied.value || props.saving || changed.value) return;
  setFields(original);
  applied.value = false;
}

async function confirmSave() {
  if (checking.value) return false;
  if (!applied.value) return true;
  const snapshot = () => JSON.stringify([props.source, title.value, description.value]);
  const before = snapshot();
  if (!await props.offer.verify()) {
    if (!disposed) notify.error(null, '原记录或权限无法核实，请返回工作台重新检查后再保存。');
    return false;
  }
  if (sourceChanged.value && !await notify.confirm('内容已变更，确认 SEO 标题和描述仍与原文一致并继续保存吗？', '保存前复核')
    .then(() => true, () => false)) return false;
  if (disposed || snapshot() !== before) {
    if (!disposed) notify.error(null, '表单已变动，请确认后重新保存。');
    return false;
  }
  return true;
}
defineExpose({ confirmSave });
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
