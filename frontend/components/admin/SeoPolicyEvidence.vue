<template>
  <div class="evidence">
    <strong>{{ check.id }} · {{ check.title }} · v{{ check.version }}</strong>
    <p>{{ [check.jurisdiction, check.program, check.topic, check.subject_type, check.event_type].filter(Boolean).join(' · ') }}</p>
    <p>{{ check.conclusion }}</p>
    <p v-if="check.conditions">条件　{{ check.conditions }}</p>
    <p v-if="check.exceptions">例外　{{ check.exceptions }}</p>
    <p v-if="showDates">官方生效日　{{ check.effective_on || '未注明' }}</p>
    <p>适用期　{{ check.valid_from || '起日未注明' }} 至 {{ check.valid_until ? check.valid_until + '（不含）' : '未注明止日' }}</p>
    <div v-for="source in check.sources" :key="source.url + source.section">
      <a v-if="/^https:\/\//i.test(source.url)" :href="source.url" target="_blank" rel="noopener noreferrer">
        {{ source.authority }} · {{ source.title }}
      </a>
      {{ source.section }}
      <blockquote>{{ source.quote }}</blockquote>
    </div>
    <small>最近核验　{{ check.checked_at }}</small>
  </div>
</template>

<script setup lang="ts">
import type { PolicyCheck } from '~/utils/seo-policy';

defineProps<{ check: PolicyCheck; showDates?: boolean }>();
</script>

<style scoped>
.evidence { background: var(--color-bg-surface); border-radius: var(--radius-sm); padding: 10px; }
p { margin: 0; }
small { color: var(--color-text-muted); font-size: 12px; }
a { color: var(--color-primary); cursor: pointer; }
blockquote { margin: 4px 0; color: var(--color-text-secondary); }
</style>
