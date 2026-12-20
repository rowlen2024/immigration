<template>
  <div class="snapshot">
    <strong>{{ data.title }}</strong>
    <dl>
      <template v-for="[key,label] in [...scopeLabels,...dates,...rules]" :key="key">
        <dt>{{ label }}</dt>
        <dd :class="{ changed: previous && (previous[key] ?? '') !== (data[key] ?? '') }">{{ data[key] || (key === 'effective_on' ? '未注明' : '未填写') }}</dd>
      </template>
    </dl>
    <div v-for="(source,i) of data.sources" :key="i" :class="['source', {changed: previous && JSON.stringify(previous.sources[i]) !== JSON.stringify(source)}]">
      <a v-if="source.url.startsWith('https://')" :href="source.url" target="_blank" rel="noopener noreferrer">
        {{ source.title || source.url }}
      </a>
      <p>{{ [source.authority, source.language, source.issued_on, source.section].filter(Boolean).join(' · ') }}</p>
      <blockquote>{{ source.quote }}</blockquote>
    </div>
    <p v-if="previous && previous.sources.length > data.sources.length" class="changed">原有来源数量减少，请核对依据。</p>
  </div>
</template>

<script setup lang="ts">
import { dates, rules, scopeLabels, type PolicyRule } from '~/utils/ai-policies';

defineProps<{ data: PolicyRule; previous?: PolicyRule }>();
</script>

<style scoped>
.snapshot { line-height: 1.6; font-size: 14px; overflow-wrap: anywhere; }
dl { display: grid; grid-template-columns: minmax(6em,32%) 1fr; gap: 8px; }
dt, .source p { color: var(--color-text-secondary); font-size: 13px; }
dd, blockquote { margin: 0; white-space: pre-wrap; }
.source { padding: 12px 0; border-top: 1px solid var(--color-border-light); }
.source p { margin: 4px 0; }
a { color: var(--color-primary); }
.changed { background: var(--el-color-warning-light-9); }
</style>
