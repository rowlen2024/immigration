<template>
  <div class="rule-diff">
    <div class="field">
      <div v-if="before.markdown === after.markdown" class="admin-row-meta">无变化</div>
      <div v-else class="columns">
        <div v-for="(entries, index) in changes" :key="index">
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
import { type SkillRules } from '~/utils/ai-skills';

const props = defineProps<{ before: SkillRules; after: SkillRules; beforeLabel: string; afterLabel: string }>();

// 按行对齐未变化的文本，标注改写和增删。
function compare(before: string, after: string) {
  // 保留空行与行末换行。
  const split = (text: string) => text.split('\n');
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
// 使用文本插值展示整份规则，避免执行用户输入的标记。
const changes = computed(() => compare(props.before.markdown, props.after.markdown));
</script>

<style scoped>
.rule-diff { font-size: 14px; line-height: 1.75; }
.field { border-bottom: 1px solid var(--color-border); padding: 10px 0; }
.columns { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 16px; }
.columns span { display: block; min-height: 1.75em; white-space: pre-wrap; overflow-wrap: anywhere; }
.columns b { font-size: 12px; margin-right: 5px; }
.added { color: var(--color-success); }
.removed { color: var(--color-danger); }
@media (max-width: 767px) { .columns { grid-template-columns: 1fr; } }
</style>
