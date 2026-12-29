<template>
  <div>
    <p class="muted">请对照原文决定是否采用。政策事实可通过「政策纠错」另行核查。</p>
    <details v-if="seo.issues?.length" class="issues" :open="seo.issues.length <= 4">
      <summary>文案提示（{{ seo.issues.length }} 条）</summary>
      <p v-for="(issue, i) in seo.issues" :key="i">{{ issue.quote ? '「' + issue.quote + '」' : '' }}{{ issue.reason }}</p>
    </details>
    <aside>
      <template v-if="seo.suggestion">
        <strong>搜索展示示意</strong>
        <p class="headline">{{ formatSeoTitle(seo.suggestion.title || subject, site) }}</p>
        <p>{{ formatSeoDescription(seo.suggestion.description, site) }}</p>
        <p v-if="!site" class="muted">站点信息暂不可用，未展示品牌后缀。</p>
      </template>
      <p v-if="seo.reason">{{ seo.reason }}</p>
      <p v-for="warning in seo.warnings" :key="warning" class="warning">{{ warning }}</p>
      <details v-if="seo.basis?.length || seo.context_basis?.length">
        <summary>查看依据</summary>
        <p v-for="(item, index) in seo.basis" :key="index">{{ item.quote }}</p>
        <p v-for="item in seo.context_basis" :key="item.ref + item.quote">{{ item.ref }} · {{ item.quote }}</p>
      </details>
    </aside>
  </div>
</template>

<script setup lang="ts">
import type { SeoResult } from '~/utils/seo-input';
import { formatSeoTitle, formatSeoDescription, type SeoDisplayConfig } from '~/utils/seo-display';

defineProps<{
  /** 当前任务返回的 SEO 建议、提示与引用。 */
  seo: SeoResult;
  /** 缺少独立标题时用于预览的主题。 */
  subject: string;
}>();
const site = shallowRef<SeoDisplayConfig>();
onMounted(async () => {
  try {
    site.value = (await $fetch<{ data: SeoDisplayConfig }>('/api/v1/site-config', { retry: 0 })).data;
  } catch { /* 搜索展示缺少品牌信息不影响人工编辑。 */ }
});
</script>

<style scoped>
.muted { color: var(--muted); font-size: 13px; }
aside { padding: 14px; border-radius: 10px; background: #f5f8fc; }
p { margin: 6px 0; white-space: pre-wrap; }
.headline { font-weight: 600; font-size: 16px; color: var(--blue); }
.warning, .issues { color: #925008; }
.issues { padding: 8px 12px; background: #fff5e4; border-radius: 7px; margin: 12px 0; }
summary { cursor: pointer; color: var(--blue); padding-block: 4px; }
</style>
