<template>
  <div class="rule-diff">
    <div v-for="field in changes" :key="field.key" class="field">
      <strong>{{ field.title }}</strong>
      <div v-if="field.same" class="admin-row-meta">无变化</div>
      <div v-else class="columns">
        <div v-for="(entries, index) in field.lines" :key="index">
          <div class="admin-row-meta">{{ index ? afterLabel : beforeLabel }}</div>
          <span v-if="!entries.length">—</span>
          <span v-for="(item, i) in entries" :key="i" :class="{ added: index && item.label, removed: !index && item.label }">
            <b v-if="item.label">{{ item.label }}</b>{{ item.text }}
          </span>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ruleFields, type SkillRules } from '~/utils/ai-skills';

const props = defineProps<{ before: SkillRules; after: SkillRules; beforeLabel: string; afterLabel: string }>();

// 对齐未变化的句子，两个锚点间成对的修改标为改写，多出的句子标为增加或删除。
function compare(before: string, after: string) {
  const split = (text: string) => text.split(/(?<=[。！？；\n])/u).filter(Boolean);
  const a = split(before);
  const b = split(after);
  const left = a.map(text => ({ text, label: '删除' }));
  const right = b.map(text => ({ text, label: '增加' }));
  let i = 0;
  let j = 0;
  while (i < a.length && j < b.length) {
    if (a[i] === b[j]) {
      left[i++].label = '';
      right[j++].label = '';
      continue;
    }
    const oldPosition = a.indexOf(b[j], i + 1);
    const newPosition = b.indexOf(a[i], j + 1);
    if (newPosition >= 0 && (oldPosition < 0 || newPosition - j <= oldPosition - i)) j++;
    else if (oldPosition >= 0) i++;
    else {
      left[i++].label = '改写前';
      right[j++].label = '改写后';
    }
  }
  return [left, right];
}
const changes = computed(() => ruleFields.map(({ key, title }) => ({
  key, title, same: props.before[key] === props.after[key], lines: compare(props.before[key], props.after[key]),
})));
</script>

<style scoped>
.rule-diff { font-size: 14px; line-height: 1.75; }
.field { border-bottom: 1px solid var(--color-border); padding: 10px 0; }
.columns { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 16px; }
.columns span { white-space: pre-wrap; overflow-wrap: anywhere; }
.columns b { font-size: 12px; margin-right: 5px; }
.added { color: var(--color-success); }
.removed { color: var(--color-danger); }
@media (max-width: 767px) { .columns { grid-template-columns: 1fr; } }
</style>
