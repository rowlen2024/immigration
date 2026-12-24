<template>
  <section class="review-issues" aria-label="审核问题">
    <div class="heading">
      <strong>审核问题</strong>
      <span>共 {{ review.count }} 项</span>
    </div>
    <div class="items">
      <p v-for="issue in review.issues" :key="issue">{{ issue }}</p>
      <details v-for="group in review.groups" :key="group.reason">
        <summary>{{ group.reason }} <span>{{ group.refs.length }} 处</span></summary>
        <p>上轮位置　{{ group.refs.map(location).join('、') }}</p>
      </details>
    </div>
    <small v-if="batches">全文问题随各批核对，具体位置按 {{ batches }} 批分配。审核问题不占修订意见字数。</small>
    <small v-if="hasReadOnly">只读块参与审核，如需修改，请手动编辑正文后复审。</small>
  </section>
</template>

<script setup lang="ts">
import type { RevisionSource } from '~/utils/seo-writing-handoff';

defineProps<{ review: RevisionSource; batches?: number; hasReadOnly?: boolean }>();

/** 使用上轮编号，不能将调整过的当前正文位置当成旧稿位置。 */
function location(ref: string) {
  if (ref === 'H1') return '文章标题（H1）';
  const match = /^(?:W\d+\.|B)(\d+)(?:\.S(\d+))?$/.exec(ref);
  return match ? '第 ' + match[1] + ' 块' + (match[2] ? '第 ' + match[2] + ' 句' : '') + '（' + ref + '）' : ref;
}
</script>

<style scoped>
.review-issues { min-width: 0; overflow-wrap: anywhere; }
.heading { display: flex; align-items: center; justify-content: space-between; gap: 8px; }
.heading span, small, details p { color: #536680; font-size: 13px; }
.items { margin-top: 6px; max-height: 240px; overflow: auto; border: 1px solid #dae3ef; border-radius: 7px; background: white; }
.items > * { padding: 8px 12px; }
.items > * + * { border-top: 1px solid #e8edf5; }
p { margin: 0; white-space: pre-line; }
summary { cursor: pointer; }
summary:focus-visible { outline: 2px solid #155ccc; outline-offset: 2px; }
summary::marker, summary span { color: #155ccc; }
summary span { white-space: nowrap; font-size: 13px; }
details p { margin: 6px 0 0 16px; }
small { display: block; margin-top: 4px; }
</style>
